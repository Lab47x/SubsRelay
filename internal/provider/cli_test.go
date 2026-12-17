package provider

import (
	"context"
	"github.com/lab47x/agenticid/internal/managed"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// TestNpmNativeCodex checks that the native codex.exe inside a global npm
// install is found next to the npm folder that holds the codex.cmd shim.
func TestNpmNativeCodex(t *testing.T) {
	for _, tc := range []struct {
		goarch, pkg, triple string
	}{
		{"amd64", "codex-win32-x64", "x86_64-pc-windows-msvc"},
		{"arm64", "codex-win32-arm64", "aarch64-pc-windows-msvc"},
	} {
		npm := t.TempDir()
		if got := npmNativeCodex(npm, tc.goarch); got != "" {
			t.Fatalf("empty npm folder: %q", got)
		}
		exe := filepath.Join(npm, "node_modules", "@openai", "codex", "node_modules", "@openai", tc.pkg,
			"vendor", tc.triple, "bin", "codex.exe")
		os.MkdirAll(filepath.Dir(exe), 0o755)
		os.WriteFile(exe, []byte("MZ"), 0o755)
		if got := npmNativeCodex(npm, tc.goarch); got != exe {
			t.Fatalf("%s: got %q, want %q", tc.goarch, got, exe)
		}
	}
}

// TestNpmNativeClaude checks that the native claude.exe of a global npm
// install is found: bin/claude.exe once the postinstall has copied it there,
// else the platform package's own copy, and never the text placeholder.
func TestNpmNativeClaude(t *testing.T) {
	write := func(p, body string) {
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o755)
	}
	for _, tc := range []struct{ goarch, pkg string }{
		{"amd64", "claude-code-win32-x64"},
		{"arm64", "claude-code-win32-arm64"},
	} {
		npm := t.TempDir()
		modules := filepath.Join(npm, "node_modules", "@anthropic-ai")
		placeholder := filepath.Join(modules, "claude-code", "bin", "claude.exe")
		write(placeholder, "echo Run the postinstall") // install scripts skipped
		if got := npmNativeClaude(npm, tc.goarch); got != "" {
			t.Fatalf("%s: placeholder only: %q", tc.goarch, got)
		}
		nested := filepath.Join(modules, "claude-code", "node_modules", "@anthropic-ai", tc.pkg, "claude.exe")
		write(nested, "MZ nested")
		if got := npmNativeClaude(npm, tc.goarch); got != nested {
			t.Fatalf("%s: got %q, want the nested platform copy %q", tc.goarch, got, nested)
		}
		beside := filepath.Join(modules, tc.pkg, "claude.exe")
		write(beside, "MZ beside")
		if got := npmNativeClaude(npm, tc.goarch); got != beside {
			t.Fatalf("%s: got %q, want the platform package beside it %q", tc.goarch, got, beside)
		}
		write(placeholder, "MZ copied by postinstall")
		if got := npmNativeClaude(npm, tc.goarch); got != placeholder {
			t.Fatalf("%s: got %q, want bin/claude.exe after postinstall", tc.goarch, got)
		}
	}
}

// fakeCLI writes a shell script that answers --version, and runs body for
// any other command.
func fakeCLI(t *testing.T, name, version, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script fake")
	}
	bin := filepath.Join(t.TempDir(), name)
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo '" + version + "'; exit 0; fi\n" + body + "\n"
	os.WriteFile(bin, []byte(script), 0o755)
	return bin
}

// Answer the app-server handshake and account/read, then wait for shutdown.
func fakeCodexAccount(account string) string {
	return `[ "$1" = app-server ] || exit 1
read -r init
echo '{"id":1,"result":{}}'
read -r initialized
read -r account
echo '{"id":2,"result":{"account":` + account + `}}'
read -r done`
}

// TestCheck checks what each CLI adapter reports as ready, for setup,
// doctor, the dashboard and runs alike.
func TestCheck(t *testing.T) {
	// The sign-in check runs under the same minimal environment as runs: a
	// variable SafeEnv drops must not reach it.
	t.Setenv("OPENAI_API_KEY", "leak")
	signedIn := `if [ -n "$OPENAI_API_KEY" ]; then echo leaked; exit 3; fi; echo '{"loggedIn":true,"authMethod":"claude.ai"}'`
	loggedOut := `echo '{"loggedIn":false}'`
	codexIn := `if [ -n "$OPENAI_API_KEY" ]; then echo leaked; exit 3; fi; ` + fakeCodexAccount(`{"type":"chatgpt"}`)
	codexOut := fakeCodexAccount("null")
	ctx := context.Background()
	cases := []struct {
		name string
		got  Readiness
		want Readiness
	}{
		{"claude ready", (&Claude{Binary: fakeCLI(t, "claude", "2.1.345 (Claude Code)", signedIn)}).Check(ctx),
			Readiness{Version: "2.1.345", SignedIn: true, Ready: true, Detail: "signed in (claude.ai)"}},
		{"claude signed out", (&Claude{Binary: fakeCLI(t, "claude", "2.1.345 (Claude Code)", loggedOut)}).Check(ctx),
			Readiness{Version: "2.1.345", Detail: "not signed in"}},
		{"claude too old", (&Claude{Binary: fakeCLI(t, "claude", "2.1.200 (Claude Code)", signedIn)}).Check(ctx),
			Readiness{Version: "2.1.200", TooOld: true}},
		{"claude with an API key", (&Claude{Binary: fakeCLI(t, "claude", "2.1.345 (Claude Code)", loggedOut), ExtraEnv: map[string]string{"ANTHROPIC_API_KEY": "k"}}).Check(ctx),
			Readiness{Version: "2.1.345", SignedIn: true, Ready: true, Detail: "uses an Anthropic API key"}},
		{"codex ready", (&Codex{Binary: fakeCLI(t, "codex", "codex-cli 0.175.0", codexIn)}).Check(ctx),
			Readiness{Version: "0.175.0", SignedIn: true, Ready: true, Detail: "Logged in using ChatGPT"}},
		{"codex signed out", (&Codex{Binary: fakeCLI(t, "codex", "codex-cli 0.175.0", codexOut)}).Check(ctx),
			Readiness{Version: "0.175.0", Detail: ErrCodexSignIn.Error()}},
		{"codex too old", (&Codex{Binary: fakeCLI(t, "codex", "codex-cli 0.120.0", codexIn)}).Check(ctx),
			Readiness{Version: "0.120.0", TooOld: true}},
		{"missing", (&Codex{Binary: filepath.Join(t.TempDir(), "codex")}).Check(ctx), Readiness{}},
	}
	for _, c := range cases {
		g := c.got
		if g.Version != c.want.Version || g.TooOld != c.want.TooOld || g.SignedIn != c.want.SignedIn || g.Ready != c.want.Ready ||
			(c.want.Detail != "" && g.Detail != c.want.Detail) {
			t.Errorf("%s: got %+v, want %+v", c.name, g, c.want)
		}
		if c.want.TooOld && !strings.Contains(g.Detail, "too old") {
			t.Errorf("%s: detail %q should say why", c.name, g.Detail)
		}
		if c.name == "missing" && (g.Path != "" || !strings.Contains(g.Detail, "not found")) {
			t.Errorf("missing CLI: %+v", g)
		}
	}
}

func TestParseVersion(t *testing.T) {
	for in, want := range map[string]string{"codex-cli 0.175.0": "0.175.0", "2.1.300 (Claude Code)": "2.1.300", "codex-cli 1.2.0-alpha.1\nextra": "1.2.0-alpha.1", "no version": ""} {
		if got := parseVersion(in); got != want {
			t.Errorf("parseVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

// managedCopy puts a fake CLI where SubsRelay keeps its own copy of cli,
// under root, and names it current.
func managedCopy(t *testing.T, root, cli, version, versionLine, body string) string {
	t.Helper()
	prog := fakeCLI(t, "prog", versionLine, body)
	b, _ := os.ReadFile(prog)
	rel := "claude"
	if cli == managed.Codex {
		rel = filepath.Join("bin", "codex")
	}
	dst := filepath.Join(root, cli, version, rel)
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, b, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, cli, "current"), []byte(version+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dst
}

// TestManagedCopy checks that a CLI set to SubsRelay's own copy runs that
// copy whatever else is installed, follows its updates, and runs Claude Code
// with its own updater off.
func TestManagedCopy(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	signedIn := `if [ -z "$DISABLE_AUTOUPDATER" ]; then echo '{"loggedIn":false}'; exit 0; fi; echo '{"loggedIn":true,"authMethod":"claude.ai"}'`
	prog := managedCopy(t, root, managed.Claude, "2.1.340", "2.1.340 (Claude Code)", signedIn)
	own := fakeCLI(t, "claude", "2.1.200 (Claude Code)", signedIn)

	extra := map[string]string{"X": "1"}
	c := &Claude{Binary: own, Managed: root, ExtraEnv: extra}
	r := c.Check(ctx)
	if r.Path != prog || !r.Managed || r.Version != "2.1.340" || !r.Ready {
		t.Fatalf("check: %+v", r)
	}
	env, _ := c.env()
	if !slices.Contains(env, "DISABLE_AUTOUPDATER=1") || !slices.Contains(env, "DISABLE_UPDATES=1") {
		t.Fatalf("env %v", env)
	}
	if len(extra) != 1 {
		t.Fatalf("env changed the adapter's own map: %v", extra)
	}

	// An update switches new runs to the new version.
	next := managedCopy(t, root, managed.Claude, "2.1.341", "2.1.341 (Claude Code)", signedIn)
	if p, _ := c.program(); p != next {
		t.Fatalf("after update: %q", p)
	}

	// Without the copy, the check says how to get it back.
	r = (&Codex{Managed: root}).Check(ctx)
	if r.Path != "" || !r.Managed || !strings.Contains(r.Detail, "agid cli install codex") {
		t.Fatalf("missing copy: %+v", r)
	}

	// A copy too old for SubsRelay says to update it with agid.
	managedCopy(t, root, managed.Codex, "0.120.0", "codex-cli 0.120.0", "echo 'Logged in using ChatGPT'")
	r = (&Codex{Managed: root}).Check(ctx)
	if !r.TooOld || !strings.Contains(r.Detail, "agid cli update codex") {
		t.Fatalf("old copy: %+v", r)
	}
}

// TestPathDirs keeps only absolute folders: an empty or relative PATH entry,
// or an APPDATA that isn't set, would make the npm search look in the
// current folder.
func TestPathDirs(t *testing.T) {
	abs := t.TempDir()
	sep := string(os.PathListSeparator)
	t.Setenv("PATH", sep+"."+sep+abs+sep+filepath.Join("rel", "bin")+sep)
	if got := pathDirs(filepath.Join(os.Getenv("NO_SUCH_VAR"), "npm"), filepath.Join(abs, "npm")); !slices.Equal(got, []string{abs, filepath.Join(abs, "npm")}) {
		t.Fatalf("pathDirs = %q", got)
	}
}
