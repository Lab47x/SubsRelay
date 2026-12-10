package provider

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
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

// TestCheck checks what each CLI adapter reports as ready, for setup,
// doctor, the dashboard and runs alike.
func TestCheck(t *testing.T) {
	// The sign-in check runs under the same minimal environment as runs: a
	// variable SafeEnv drops must not reach it.
	t.Setenv("OPENAI_API_KEY", "leak")
	signedIn := `if [ -n "$OPENAI_API_KEY" ]; then echo leaked; exit 3; fi; echo '{"loggedIn":true,"authMethod":"claude.ai"}'`
	loggedOut := `echo '{"loggedIn":false}'`
	codexIn := `if [ -n "$OPENAI_API_KEY" ]; then echo leaked; exit 3; fi; echo 'Logged in using ChatGPT'`
	codexOut := `echo 'Not logged in'; exit 1`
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
			Readiness{Version: "0.175.0", Detail: "Not logged in"}},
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
