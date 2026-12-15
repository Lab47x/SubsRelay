// Package update finds SubsRelay's newest release and replaces the running
// program with it, checked against the release's checksums, the same way the
// installers at subsrelay.com/install.sh and install.ps1 do.
package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// DefaultBase is where releases are published.
const DefaultBase = "https://subsrelay.com/download"

// Base is the download address: AGID_DOWNLOAD_BASE, as for the installers,
// or DefaultBase.
func Base() string {
	if b := strings.TrimSpace(os.Getenv("AGID_DOWNLOAD_BASE")); b != "" {
		return strings.TrimSuffix(b, "/")
	}
	return DefaultBase
}

var tagRE = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$`)

// maxArchive bounds a download; a release archive is a few tens of MB.
const maxArchive = 200 << 20

// Latest returns the newest release's tag, such as "v1.0.1".
func Latest(ctx context.Context, client *http.Client, base string) (string, error) {
	b, err := get(ctx, client, base+"/latest", 1<<10)
	if err != nil {
		return "", fmt.Errorf("could not find the latest SubsRelay release: %w", err)
	}
	tag := strings.TrimSpace(string(b))
	if !tagRE.MatchString(tag) {
		return "", fmt.Errorf("unexpected release name %q", tag)
	}
	return tag, nil
}

// Newer reports whether release tag is newer than the running version, such
// as "1.0.0" (what release builds report) or "v1.0.0". A development build,
// whose version is not a release number, is never behind.
func Newer(tag, current string) bool {
	t, ok1 := parse(tag)
	c, ok2 := parse(current)
	if !ok1 || !ok2 {
		return false
	}
	for i := 0; i < 3; i++ {
		if t.n[i] != c.n[i] {
			return t.n[i] > c.n[i]
		}
	}
	// 1.0.1 is newer than 1.0.1-rc.1; pre-releases are not ordered further.
	return t.pre == "" && c.pre != ""
}

type semver struct {
	n   [3]int
	pre string
}

func parse(v string) (semver, bool) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if !tagRE.MatchString("v" + v) {
		return semver{}, false
	}
	var s semver
	v, s.pre, _ = strings.Cut(v, "-")
	for i, p := range strings.SplitN(v, ".", 3) {
		s.n[i], _ = strconv.Atoi(p)
	}
	return s, true
}

// Archive is the release file for a system, as the installers name it.
func Archive(goos, goarch string) string {
	if goos == "windows" {
		return "agid_windows_" + goarch + ".zip"
	}
	return "agid_" + goos + "_" + goarch + ".tar.gz"
}

// Install downloads release tag for goos/goarch from base, checks it against
// the release's checksums.txt, and puts its program at exe, replacing the one
// there. On Windows the running program can't be overwritten, but it can be
// renamed: it moves aside to exe.old-<random>, which a later update removes.
func Install(ctx context.Context, client *http.Client, base, tag, goos, goarch, exe string) error {
	if !tagRE.MatchString(tag) {
		return fmt.Errorf("unexpected release name %q", tag)
	}
	file := Archive(goos, goarch)
	sums, err := get(ctx, client, base+"/"+tag+"/checksums.txt", 1<<20)
	if err != nil {
		return fmt.Errorf("could not download checksums.txt, so nothing was installed: %w", err)
	}
	want := ""
	for _, line := range strings.Split(string(sums), "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[1] == file {
			want = strings.ToLower(f[0])
		}
	}
	if want == "" {
		return fmt.Errorf("checksums.txt has no entry for %s", file)
	}
	archive, err := get(ctx, client, base+"/"+tag+"/"+file, maxArchive)
	if err != nil {
		return fmt.Errorf("could not download %s: %w", file, err)
	}
	sum := sha256.Sum256(archive)
	if hex.EncodeToString(sum[:]) != want {
		return fmt.Errorf("checksum mismatch for %s, so nothing was installed", file)
	}
	name := "agid"
	if goos == "windows" {
		name = "agid.exe"
	}
	prog, err := extract(archive, file, name)
	if err != nil {
		return err
	}
	return replace(exe, prog, goos)
}

func get(ctx context.Context, client *http.Client, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%s is larger than expected", url)
	}
	return b, nil
}

// extract returns the program called name at the top of the archive.
func extract(archive []byte, file, name string) ([]byte, error) {
	if strings.HasSuffix(file, ".zip") {
		zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			if path.Clean(f.Name) == name {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer rc.Close()
				return io.ReadAll(io.LimitReader(rc, maxArchive))
			}
		}
		return nil, fmt.Errorf("%s has no %s", file, name)
	}
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%s has no %s", file, name)
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag == tar.TypeReg && path.Clean(h.Name) == name {
			return io.ReadAll(io.LimitReader(tr, maxArchive))
		}
	}
}

// replace puts prog at exe: written beside it first, then renamed over it,
// so a failed update leaves the old program in place.
func replace(exe string, prog []byte, goos string) error {
	dir := filepath.Dir(exe)
	tmp, err := os.CreateTemp(dir, ".agid-update-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(prog); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return err
	}
	if goos != "windows" {
		return os.Rename(tmp.Name(), exe)
	}
	RemoveOld(exe)
	aside := exe + ".old-" + randomSuffix()
	if err := os.Rename(exe, aside); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(tmp.Name(), exe); err != nil {
		_ = os.Rename(aside, exe)
		return err
	}
	return nil
}

// RemoveOld deletes programs that earlier updates moved aside on Windows.
// One that still runs can't be deleted yet, and is left for next time.
func RemoveOld(exe string) {
	old, _ := filepath.Glob(exe + ".old-*")
	for _, p := range old {
		_ = os.Remove(p)
	}
}

func randomSuffix() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
