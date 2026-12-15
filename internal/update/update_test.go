package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		tag, current string
		want         bool
	}{
		{"v1.0.1", "1.0.0", true},
		{"v1.1.0", "v1.0.9", true},
		{"v2.0.0", "1.9.9", true},
		{"v1.0.0", "1.0.0", false},
		{"v1.0.0", "1.0.1", false},
		{"v1.0.1", "1.0.1-rc.1", true},
		{"v1.0.1-rc.2", "1.0.1-rc.1", false},
		{"v1.0.1", "dev", false},
		{"garbage", "1.0.0", false},
	} {
		if got := Newer(c.tag, c.current); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.tag, c.current, got, c.want)
		}
	}
}

func tarball(t *testing.T, files map[string]string) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func zipball(t *testing.T, files map[string]string) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, _ := zw.Create(name)
		w.Write([]byte(body))
	}
	zw.Close()
	return buf.Bytes()
}

// release serves a release like subsrelay.com/download: latest, the archives
// and checksums.txt, with sums for the archives as given unless bad is set.
func release(t *testing.T, tag string, archives map[string][]byte, bad bool) string {
	var sums strings.Builder
	for name, b := range archives {
		s := sha256.Sum256(b)
		if bad {
			s[0] ^= 1
		}
		sums.WriteString(hex.EncodeToString(s[:]) + "  " + name + "\n")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/latest":
			w.Write([]byte(tag + "\n"))
		case r.URL.Path == "/"+tag+"/checksums.txt":
			w.Write([]byte(sums.String()))
		case strings.HasPrefix(r.URL.Path, "/"+tag+"/") && archives[strings.TrimPrefix(r.URL.Path, "/"+tag+"/")] != nil:
			w.Write(archives[strings.TrimPrefix(r.URL.Path, "/"+tag+"/")])
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestInstall(t *testing.T) {
	ctx := context.Background()
	archives := map[string][]byte{
		"agid_linux_amd64.tar.gz": tarball(t, map[string]string{"README.md": "readme", "agid": "new linux agid"}),
		"agid_windows_amd64.zip":  zipball(t, map[string]string{"LICENSE": "license", "agid.exe": "MZ new windows agid"}),
	}
	base := release(t, "v1.0.1", archives, false)
	if tag, err := Latest(ctx, http.DefaultClient, base); err != nil || tag != "v1.0.1" {
		t.Fatalf("Latest = %q, %v", tag, err)
	}

	dir := t.TempDir()
	exe := filepath.Join(dir, "agid")
	os.WriteFile(exe, []byte("old"), 0o755)
	if err := Install(ctx, http.DefaultClient, base, "v1.0.1", "linux", "amd64", exe); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "new linux agid" {
		t.Fatalf("linux: program is %q", b)
	}
	// Windows has no executable bit, so only a Unix host can check it.
	if fi, _ := os.Stat(exe); runtime.GOOS != "windows" && fi.Mode().Perm()&0o100 == 0 {
		t.Fatalf("linux: not executable: %v", fi.Mode())
	}

	// On Windows the old program moves aside, and the next update removes it.
	wexe := filepath.Join(dir, "agid.exe")
	os.WriteFile(wexe, []byte("MZ old"), 0o755)
	if err := Install(ctx, http.DefaultClient, base, "v1.0.1", "windows", "amd64", wexe); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(wexe); string(b) != "MZ new windows agid" {
		t.Fatalf("windows: program is %q", b)
	}
	if old, _ := filepath.Glob(wexe + ".old-*"); len(old) != 1 {
		t.Fatalf("windows: %d programs moved aside, want 1", len(old))
	}
	if err := Install(ctx, http.DefaultClient, base, "v1.0.1", "windows", "amd64", wexe); err != nil {
		t.Fatal(err)
	}
	if old, _ := filepath.Glob(wexe + ".old-*"); len(old) != 1 {
		t.Fatalf("windows: %d programs moved aside after a second update, want 1", len(old))
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".agid-update-*")); len(left) != 0 {
		t.Fatalf("temporary files left: %v", left)
	}
}

func TestInstallRefusesABadDownload(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	exe := filepath.Join(dir, "agid")
	os.WriteFile(exe, []byte("old"), 0o755)
	good := map[string][]byte{"agid_linux_amd64.tar.gz": tarball(t, map[string]string{"agid": "new"})}
	for name, base := range map[string]string{
		"checksum mismatch": release(t, "v1.0.1", good, true),
		"no program":        release(t, "v1.0.1", map[string][]byte{"agid_linux_amd64.tar.gz": tarball(t, map[string]string{"README.md": "x"})}, false),
		"no entry":          release(t, "v1.0.1", map[string][]byte{"agid_darwin_arm64.tar.gz": tarball(t, map[string]string{"agid": "x"})}, false),
	} {
		if err := Install(ctx, http.DefaultClient, base, "v1.0.1", "linux", "amd64", exe); err == nil {
			t.Errorf("%s: installed", name)
		}
		if b, _ := os.ReadFile(exe); string(b) != "old" {
			t.Fatalf("%s: program changed to %q", name, b)
		}
	}
	if _, err := Latest(ctx, http.DefaultClient, release(t, "not-a-tag", good, false)); err == nil {
		t.Error("Latest accepted a bad release name")
	}
}
