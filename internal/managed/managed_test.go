package managed

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/ProtonMail/go-crypto/openpgp"
)

func TestEmbeddedClaudeKey(t *testing.T) {
	keys := claudeKeys() // panics if the key is not the published one
	if fmt.Sprintf("%X", keys[0].PrimaryKey.Fingerprint) != claudeFingerprint {
		t.Fatal("wrong key")
	}
}

func TestPlatformNames(t *testing.T) {
	for _, c := range []struct {
		goos, goarch string
		musl         bool
		claude       string
		codex        string
	}{
		{"darwin", "arm64", false, "darwin-arm64", "aarch64-apple-darwin"},
		{"darwin", "amd64", false, "darwin-x64", "x86_64-apple-darwin"},
		{"linux", "amd64", false, "linux-x64", "x86_64-unknown-linux-musl"},
		{"linux", "arm64", true, "linux-arm64-musl", "aarch64-unknown-linux-musl"},
		{"windows", "amd64", false, "win32-x64", "x86_64-pc-windows-msvc"},
		{"windows", "arm64", false, "win32-arm64", "aarch64-pc-windows-msvc"},
	} {
		if got, _ := claudePlatform(c.goos, c.goarch, c.musl); got != c.claude {
			t.Errorf("claudePlatform(%s, %s) = %q, want %q", c.goos, c.goarch, got, c.claude)
		}
		if got, _ := codexTarget(c.goos, c.goarch); got != c.codex {
			t.Errorf("codexTarget(%s, %s) = %q, want %q", c.goos, c.goarch, got, c.codex)
		}
	}
	if _, err := claudePlatform("linux", "386", false); err == nil {
		t.Error("386 should have no build")
	}
	if _, err := codexTarget("freebsd", "amd64"); err == nil {
		t.Error("freebsd should have no build")
	}
	if programPath(Codex, "windows") != filepath.Join("bin", "codex.exe") || programPath(Claude, "windows") != "claude.exe" {
		t.Error("windows program paths")
	}
}

func TestVersions(t *testing.T) {
	if !Less("2.1.99", "2.1.100") || Less("2.1.100", "2.1.99") || Less("1.0.0", "1.0.0") || !Less("0.9.9", "1.0.0-alpha.1") {
		t.Error("Less")
	}
	if ParseVersion("codex-cli 0.171.0\n") != "0.171.0" || ParseVersion("2.1.332 (Claude Code)") != "2.1.332" {
		t.Error("ParseVersion")
	}
	for _, v := range []string{"../1.2.3", "1.2", "1.2.3/x", "v1.2.3", "1.2.3 "} {
		if versionRe.MatchString(v) {
			t.Errorf("%q should not pass as a version", v)
		}
	}
}

// fakeProgram is a script that answers --version like the real CLI.
func fakeProgram(t *testing.T, line string) []byte {
	if runtime.GOOS == "windows" {
		t.Skip("fake programs are shell scripts")
	}
	return []byte("#!/bin/sh\necho '" + line + "'\n")
}

func hexSum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// fakeClaude is a Claude Code release server.
type fakeClaude struct {
	t       *testing.T
	signer  *openpgp.Entity
	mu      sync.Mutex
	stable  string
	files   map[string][]byte // path -> body
	gets    []string
	breakIt func(version string, manifest *claudeManifest, binary *[]byte)
}

func newFakeClaude(t *testing.T) (*fakeClaude, *httptest.Server) {
	signer, err := openpgp.NewEntity("Test release key", "", "release@example.test", nil)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeClaude{t: t, signer: signer, files: map[string][]byte{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, srv
}

func (f *fakeClaude) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gets = append(f.gets, r.URL.Path)
	if r.URL.Path == "/stable" {
		fmt.Fprintln(w, f.stable)
		return
	}
	b, ok := f.files[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Write(b)
}

// release publishes version for this machine, signed by signer.
func (f *fakeClaude) release(version string, signer *openpgp.Entity, armored bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	platform, err := claudePlatform(runtime.GOOS, runtime.GOARCH, false)
	if err != nil {
		f.t.Skip(err)
	}
	bin := fakeProgram(f.t, version+" (Claude Code)")
	m := claudeManifest{Version: version, Platforms: map[string]struct {
		Binary   string `json:"binary"`
		Checksum string `json:"checksum"`
		Size     int64  `json:"size"`
	}{}}
	e := m.Platforms[platform]
	e.Binary, e.Checksum, e.Size = programPath(Claude, runtime.GOOS), hexSum(bin), int64(len(bin))
	m.Platforms[platform] = e
	if f.breakIt != nil {
		f.breakIt(version, &m, &bin)
	}
	manifest, _ := json.Marshal(m)
	var sig bytes.Buffer
	if armored {
		err = openpgp.ArmoredDetachSign(&sig, signer, bytes.NewReader(manifest), nil)
	} else {
		err = openpgp.DetachSign(&sig, signer, bytes.NewReader(manifest), nil)
	}
	if err != nil {
		f.t.Fatal(err)
	}
	f.files["/"+version+"/manifest.json"] = manifest
	f.files["/"+version+"/manifest.json.sig"] = sig.Bytes()
	f.files["/"+version+"/"+platform+"/"+e.Binary] = bin
	f.stable = version
}

func testInstaller(t *testing.T) *Installer {
	in := New(filepath.Join(t.TempDir(), "cli"))
	in.GOOS, in.GOARCH, in.Musl = runtime.GOOS, runtime.GOARCH, false
	return in
}

func claudeInstaller(t *testing.T) (*Installer, *fakeClaude) {
	f, srv := newFakeClaude(t)
	in := testInstaller(t)
	in.ClaudeBase, in.ClaudeKeys = srv.URL, openpgp.EntityList{f.signer}
	return in, f
}

func TestInstallClaude(t *testing.T) {
	ctx := context.Background()
	in, f := claudeInstaller(t)
	f.release("2.1.340", f.signer, false)
	var said []string
	in.Say = func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) }

	v, err := in.Install(ctx, Claude, "")
	if err != nil {
		t.Fatal(err)
	}
	if v != "2.1.340" || in.Copies.Version(Claude) != "2.1.340" {
		t.Fatalf("installed %q, current %q", v, in.Copies.Version(Claude))
	}
	prog := in.Copies.Program(Claude)
	if prog != filepath.Join(in.Copies.Root, "claude-code", "2.1.340", "claude") {
		t.Fatalf("program %q", prog)
	}
	if fi, err := os.Stat(prog); err != nil || fi.Mode()&0o100 == 0 {
		t.Fatalf("program not executable: %v", err)
	}
	if len(said) != 1 || !strings.Contains(said[0], "Downloading Claude Code 2.1.340") {
		t.Errorf("progress lines %q", said)
	}
	if entries, _ := os.ReadDir(in.Copies.Dir(Claude)); len(entries) != 2 {
		t.Errorf("leftovers in the CLI folder: %v", entries) // 2.1.340 and current only
	}

	// Installing the version in use again downloads nothing.
	n := len(f.gets)
	if v, err := in.Install(ctx, Claude, "2.1.340"); err != nil || v != "2.1.340" || len(f.gets) != n {
		t.Fatalf("reinstall: %q %v, %d new requests", v, err, len(f.gets)-n)
	}
}

func TestClaudeArmoredSignature(t *testing.T) {
	in, f := claudeInstaller(t)
	f.release("2.1.340", f.signer, true)
	if _, err := in.Install(context.Background(), Claude, ""); err != nil {
		t.Fatal(err)
	}
}

func TestClaudeRefusesBadReleases(t *testing.T) {
	other, err := openpgp.NewEntity("Someone else", "", "x@example.test", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name    string
		signer  func(f *fakeClaude) *openpgp.Entity
		breakIt func(version string, m *claudeManifest, bin *[]byte)
		after   func(f *fakeClaude)
		want    string
	}{
		{name: "other key", signer: func(*fakeClaude) *openpgp.Entity { return other }, want: "not signed by Anthropic"},
		{name: "no signature", after: func(f *fakeClaude) { delete(f.files, "/2.1.340/manifest.json.sig") }, want: "no signature"},
		{name: "manifest changed after signing", after: func(f *fakeClaude) {
			f.files["/2.1.340/manifest.json"] = bytes.Replace(f.files["/2.1.340/manifest.json"], []byte(`"size":`), []byte(`"size": `), 1)
		}, want: "not signed by Anthropic"},
		{name: "binary swapped", after: func(f *fakeClaude) {
			for p, b := range f.files {
				if strings.HasSuffix(p, "/claude") {
					evil := bytes.Clone(b)
					evil[len(evil)-3] ^= 1 // same size, different bytes
					f.files[p] = evil
				}
			}
		}, want: "checksum"},
		{name: "manifest for another version", breakIt: func(_ string, m *claudeManifest, _ *[]byte) { m.Version = "2.1.339" }, want: "for version"},
		{name: "path in binary name", breakIt: func(_ string, m *claudeManifest, _ *[]byte) {
			for k, e := range m.Platforms {
				e.Binary = "../claude"
				m.Platforms[k] = e
			}
		}, want: "unexpected manifest entry"},
		{name: "program reports another version", breakIt: func(_ string, m *claudeManifest, bin *[]byte) {
			*bin = []byte("#!/bin/sh\necho '2.1.1 (Claude Code)'\n")
			for k, e := range m.Platforms {
				e.Checksum, e.Size = hexSum(*bin), int64(len(*bin))
				m.Platforms[k] = e
			}
		}, want: "reports version"},
	} {
		t.Run(c.name, func(t *testing.T) {
			in, f := claudeInstaller(t)
			f.breakIt = c.breakIt
			signer := f.signer
			if c.signer != nil {
				signer = c.signer(f)
			}
			f.release("2.1.340", signer, false)
			if c.after != nil {
				c.after(f)
			}
			_, err := in.Install(context.Background(), Claude, "")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
			if in.Copies.Version(Claude) != "" {
				t.Fatal("a refused release became current")
			}
			entries, _ := os.ReadDir(in.Copies.Dir(Claude))
			if len(entries) != 0 {
				t.Fatalf("left behind: %v", entries)
			}
		})
	}
}

func TestUpdateKeepsPreviousVersion(t *testing.T) {
	ctx := context.Background()
	in, f := claudeInstaller(t)

	if from, to, err := in.Update(ctx, Claude); err != nil || from != "" || to != "" {
		t.Fatalf("update with no copy: %q %q %v", from, to, err)
	}
	f.release("2.1.340", f.signer, false)
	if _, err := in.Install(ctx, Claude, ""); err != nil {
		t.Fatal(err)
	}
	if from, to, err := in.Update(ctx, Claude); err != nil || from != "2.1.340" || to != "2.1.340" {
		t.Fatalf("update when current: %q %q %v", from, to, err)
	}
	f.release("2.1.341", f.signer, false)
	if from, to, err := in.Update(ctx, Claude); err != nil || from != "2.1.340" || to != "2.1.341" {
		t.Fatalf("update: %q %q %v", from, to, err)
	}
	f.release("2.1.342", f.signer, false)
	if _, to, err := in.Update(ctx, Claude); err != nil || to != "2.1.342" {
		t.Fatalf("second update: %q %v", to, err)
	}
	var dirs []string
	entries, _ := os.ReadDir(in.Copies.Dir(Claude))
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, e.Name())
		}
	}
	if strings.Join(dirs, ",") != "2.1.341,2.1.342" {
		t.Fatalf("kept %v, want the one in use and the one before it", dirs)
	}

	// The stable channel moving back does not downgrade.
	f.mu.Lock()
	f.stable = "2.1.341"
	f.mu.Unlock()
	if from, to, err := in.Update(ctx, Claude); err != nil || from != "2.1.342" || to != "2.1.342" {
		t.Fatalf("downgrade: %q %q %v", from, to, err)
	}

	if err := in.Remove(Claude); err != nil || in.Copies.Program(Claude) != "" {
		t.Fatalf("remove: %v", err)
	}
}

// fakeCodex serves Codex releases the way releases.openai.com and GitHub do.
type fakeCodex struct {
	mu       sync.Mutex
	latest   string
	files    map[string][]byte // path -> body
	records  map[string][]byte // metadata path -> record
	failMeta map[string]bool   // metadata paths answering 500
}

func (f *fakeCodex) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failMeta[r.URL.Path] {
		http.Error(w, "down", http.StatusInternalServerError)
		return
	}
	if b, ok := f.records[r.URL.Path]; ok {
		w.Write(b)
		return
	}
	if b, ok := f.files[r.URL.Path]; ok {
		w.Write(b)
		return
	}
	http.NotFound(w, r)
}

type tarEntry struct {
	name, link string
	body       string
	mode       int64
	typ        byte
}

func tarGz(t *testing.T, entries []tarEntry) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Mode: e.mode, Size: int64(len(e.body)), Typeflag: e.typ, Linkname: e.link}
		if h.Typeflag == 0 {
			h.Typeflag = tar.TypeReg
		}
		if h.Typeflag != tar.TypeReg {
			h.Size = 0
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			tw.Write([]byte(e.body))
		}
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

// codexPackage is a package like the real one: bin/codex and its helpers.
func codexPackage(t *testing.T, version string) []byte {
	return tarGz(t, []tarEntry{
		{name: "bin/", typ: tar.TypeDir, mode: 0o755},
		{name: "bin/codex", body: string(fakeProgram(t, "codex-cli "+version)), mode: 0o755},
		{name: "bin/codex-code-mode-host", body: "#!/bin/sh\n", mode: 0o755},
		{name: "codex-path/rg", body: "#!/bin/sh\n", mode: 0o755},
		{name: "codex-package.json", body: "{}", mode: 0o644},
	})
}

// publish puts version on both servers. pkg replaces the package served
// from releases.openai.com only, after the record's digest is computed.
func (f *fakeCodex) publish(t *testing.T, version string, pkg []byte, openaiPkg []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	target, err := codexTarget(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Skip(err)
	}
	asset := "codex-package-" + target + ".tar.gz"
	sums := []byte(hexSum(pkg) + "  " + asset + "\n" + strings.Repeat("0", 64) + "  codex-package-other.tar.gz\n")
	type a struct {
		Name   string `json:"name"`
		Digest string `json:"digest"`
	}
	rec, _ := json.Marshal(map[string]any{"tag_name": "rust-v" + version, "assets": []a{
		{asset, "sha256:" + hexSum(pkg)}, {codexSums, "sha256:" + hexSum(sums)}, {"codex-npm-x.tgz", "sha256:" + strings.Repeat("1", 64)},
	}})
	if openaiPkg == nil {
		openaiPkg = pkg
	}
	f.files["/openai/releases/"+version+"/"+asset] = openaiPkg
	f.files["/openai/releases/"+version+"/"+codexSums] = sums
	f.files["/gh/download/rust-v"+version+"/"+asset] = pkg
	f.files["/gh/download/rust-v"+version+"/"+codexSums] = sums
	f.records["/openai/releases/"+version+"/release.json"] = rec
	f.records["/gh/api/releases/tags/rust-v"+version] = rec
	f.records["/openai/channels/latest"] = rec
	f.records["/gh/api/releases/latest"] = rec
}

func codexInstaller(t *testing.T) (*Installer, *fakeCodex) {
	f := &fakeCodex{files: map[string][]byte{}, records: map[string][]byte{}, failMeta: map[string]bool{}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	in := testInstaller(t)
	in.CodexBase = srv.URL + "/openai"
	in.CodexGitHubAPI = srv.URL + "/gh/api"
	in.CodexGitHubDownload = srv.URL + "/gh/download"
	return in, f
}

func TestInstallCodex(t *testing.T) {
	ctx := context.Background()
	in, f := codexInstaller(t)
	f.publish(t, "0.180.0", codexPackage(t, "0.180.0"), nil)
	var said []string
	in.Say = func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) }
	v, err := in.Install(ctx, Codex, "")
	if err != nil {
		t.Fatal(err)
	}
	if v != "0.180.0" || in.Copies.Program(Codex) != filepath.Join(in.Copies.Root, "codex", "0.180.0", "bin", "codex") {
		t.Fatalf("installed %q at %q", v, in.Copies.Program(Codex))
	}
	if !isFile(filepath.Join(in.Copies.Root, "codex", "0.180.0", "codex-path", "rg")) {
		t.Error("helpers not unpacked")
	}
	if len(said) != 1 || !strings.Contains(said[0], "from releases.openai.com") {
		t.Errorf("progress %q", said)
	}
	if latest, err := in.Latest(ctx, Codex); err != nil || latest != "0.180.0" {
		t.Errorf("Latest = %q, %v", latest, err)
	}
}

func TestCodexFallsBackToGitHub(t *testing.T) {
	t.Run("record unavailable", func(t *testing.T) {
		in, f := codexInstaller(t)
		f.publish(t, "0.180.0", codexPackage(t, "0.180.0"), nil)
		f.failMeta["/openai/channels/latest"] = true
		f.failMeta["/openai/releases/0.180.0/release.json"] = true
		var said []string
		in.Say = func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) }
		if _, err := in.Install(context.Background(), Codex, ""); err != nil {
			t.Fatal(err)
		}
		if len(said) != 1 || !strings.Contains(said[0], "from GitHub") {
			t.Errorf("progress %q", said)
		}
	})
	t.Run("package does not match", func(t *testing.T) {
		in, f := codexInstaller(t)
		f.publish(t, "0.180.0", codexPackage(t, "0.180.0"), codexPackage(t, "6.6.6"))
		if v, err := in.Install(context.Background(), Codex, "0.180.0"); err != nil || v != "0.180.0" {
			t.Fatalf("%q %v", v, err)
		}
	})
}

func TestCodexRefusesBadReleases(t *testing.T) {
	ctx := context.Background()
	t.Run("checksum list disagrees", func(t *testing.T) {
		in, f := codexInstaller(t)
		f.publish(t, "0.180.0", codexPackage(t, "0.180.0"), nil)
		for p, b := range f.files {
			if strings.HasSuffix(p, codexSums) {
				f.files[p] = append(b, 'x') // no longer matches the record's digest
			}
		}
		_, err := in.Install(ctx, Codex, "")
		if err == nil || !strings.Contains(err.Error(), "checksum") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("package swapped on both servers", func(t *testing.T) {
		in, f := codexInstaller(t)
		f.publish(t, "0.180.0", codexPackage(t, "0.180.0"), nil)
		evil := codexPackage(t, "0.180.0")
		evil = append(evil[:len(evil):len(evil)], 0) // trailing garbage, different digest
		for p := range f.files {
			if strings.HasSuffix(p, ".tar.gz") {
				f.files[p] = evil
			}
		}
		_, err := in.Install(ctx, Codex, "")
		if err == nil || !strings.Contains(err.Error(), "does not match the published") {
			t.Fatalf("err = %v", err)
		}
		if in.Copies.Version(Codex) != "" {
			t.Fatal("installed")
		}
	})
	t.Run("record for another version", func(t *testing.T) {
		in, f := codexInstaller(t)
		f.publish(t, "0.180.0", codexPackage(t, "0.180.0"), nil)
		f.records["/openai/releases/0.179.0/release.json"] = f.records["/openai/channels/latest"]
		f.records["/gh/api/releases/tags/rust-v0.179.0"] = f.records["/openai/channels/latest"]
		_, err := in.Install(ctx, Codex, "0.179.0")
		if err == nil || !strings.Contains(err.Error(), "record is for version 0.180.0") {
			t.Fatalf("err = %v", err)
		}
	})
	for _, c := range []struct {
		name    string
		entries []tarEntry
		want    string
	}{
		{"path outside", []tarEntry{{name: "../evil", body: "x", mode: 0o644}}, "refusing path"},
		{"absolute path", []tarEntry{{name: "/tmp/evil", body: "x", mode: 0o644}}, "refusing path"},
		{"link", []tarEntry{{name: "bin/codex", typ: tar.TypeSymlink, link: "/bin/sh"}}, "refusing"},
		{"no program", []tarEntry{{name: "README", body: "x", mode: 0o644}}, "has no bin/codex"},
	} {
		t.Run(c.name, func(t *testing.T) {
			in, f := codexInstaller(t)
			f.publish(t, "0.180.0", tarGz(t, c.entries), nil)
			_, err := in.Install(ctx, Codex, "")
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(in.Copies.Root), "evil")); err == nil {
				t.Fatal("wrote outside the folder")
			}
		})
	}
}

func TestUnknownCLI(t *testing.T) {
	in := testInstaller(t)
	if _, err := in.Install(context.Background(), "antigravity", ""); err == nil {
		t.Fatal("installed an unknown CLI")
	}
	if _, err := in.Install(context.Background(), Codex, "../1.2.3"); err == nil {
		t.Fatal("accepted a path as a version")
	}
}
