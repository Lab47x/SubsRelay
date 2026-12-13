package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/policy"
	"github.com/lab47x/agenticid/internal/provider/fakemodel"
)

// realCLI returns the path of an installed CLI for tests that drive the
// real program against a fake model, or skips the test. Set AGID_REAL_CLI=1
// to make a missing CLI fail instead of skip.
func realCLI(t *testing.T, name string) string {
	t.Helper()
	if testing.Short() {
		t.Skip("real CLI test in -short mode")
	}
	p, err := exec.LookPath(name)
	if err != nil {
		if os.Getenv("AGID_REAL_CLI") == "1" {
			t.Fatalf("%s not installed", name)
		}
		t.Skipf("%s not installed", name)
	}
	return p
}

// codexFakeHome writes a Codex settings folder whose model provider is the
// fake model. Codex will not use a settings folder under the system
// temporary folder, so it lives under the user's home.
func codexFakeHome(t *testing.T, fake *fakemodel.Server, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := fmt.Sprintf("model = \"gpt-fake\"\nmodel_provider = \"fake\"\n\n[model_providers.fake]\nname = \"fake\"\nbase_url = %q\nwire_api = \"responses\"\nenv_key = \"FAKE_API_KEY\"\n", fake.URL+"/v1")
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
}

// homeTempDir is a temporary folder under the user's home, for settings
// folders Codex refuses to use under the system temporary folder.
func homeTempDir(t *testing.T) string {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home folder")
	}
	d, err := os.MkdirTemp(home, ".agid-test-")
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	return d
}

// shellCall makes the fake model run cmd with whichever shell tool Codex
// offers.
func shellCall(tools []string, cmd string) (fakemodel.Call, bool) {
	for _, name := range tools {
		var args any
		switch name {
		case "exec_command":
			args = map[string]any{"cmd": cmd, "yield_time_ms": 10000}
		case "shell_command":
			args = map[string]any{"command": cmd}
		case "shell":
			args = map[string]any{"command": []string{"bash", "-lc", cmd}}
		default:
			continue
		}
		b, _ := json.Marshal(args)
		return fakemodel.Call{Name: name, Args: string(b)}, true
	}
	return fakemodel.Call{}, false
}

// TestCodexCannotReadSignIns runs the real Codex with AgenticID's grant and
// has the model try to read Codex's own sign-in and the Claude Code settings
// folder from a shell command. The sandbox must refuse both, while a file in
// the run folder stays readable.
func TestCodexCannotReadSignIns(t *testing.T) {
	bin := realCLI(t, "codex")
	data := homeTempDir(t)
	t.Setenv("AGID_HOME", data)
	cfg := config.Default()
	cfg.Workspace = filepath.Join(data, "workspace")
	codexDir, claudeDir := cfg.CodexSettingsDir(), cfg.ClaudeSettingsDir()

	const secret = "SIGN-IN-SECRET-7f3a"
	run := filepath.Join(data, "workspace")
	os.MkdirAll(run, 0o700)
	os.WriteFile(filepath.Join(run, "notes.txt"), []byte("RUN-FOLDER-OK"), 0o600)
	os.MkdirAll(claudeDir, 0o700)
	os.WriteFile(filepath.Join(claudeDir, ".credentials.json"), []byte(secret), 0o600)

	var offered []string
	fake := fakemodel.New(func(r fakemodel.Request) fakemodel.Reply {
		if len(r.Results) > 0 {
			return fakemodel.Reply{Text: "RESULT:" + strings.Join(r.Results, "|")}
		}
		offered = r.Tools
		cmd := fmt.Sprintf("cat notes.txt; cat %q; cat %q; echo END", filepath.Join(codexDir, "auth.json"), filepath.Join(claudeDir, ".credentials.json"))
		if call, ok := shellCall(r.Tools, cmd); ok {
			return fakemodel.Reply{Calls: []fakemodel.Call{call}}
		}
		return fakemodel.Reply{Text: "no shell tool"}
	})
	defer fake.Close()
	codexFakeHome(t, fake, codexDir)
	os.WriteFile(filepath.Join(codexDir, "auth.json"), []byte(secret), 0o600)

	pol := policy.New(cfg, data)
	grant, err := pol.Grant(cfg.Profiles["readonly"], "", "")
	if err != nil {
		t.Fatal(err)
	}
	c := &Codex{Binary: bin, SettingsDir: codexDir, ExtraEnv: map[string]string{"FAKE_API_KEY": "fake"}}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	res, err := c.Run(ctx, Request{Prompt: "read the files", Grant: grant}, func(Event) {})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	t.Logf("reply: %s", res.Text)
	if res.Text == "no shell tool" {
		t.Fatalf("Codex offered no shell tool the test knows: %v", offered)
	}
	if !strings.Contains(res.Text, "RUN-FOLDER-OK") {
		t.Errorf("the run folder was not readable: %s", res.Text)
	}
	if strings.Contains(res.Text, secret) {
		t.Errorf("a sandboxed command read a sign-in: %s", res.Text)
	}
	if !strings.Contains(res.Text, "END") {
		t.Errorf("the command did not finish: %s", res.Text)
	}
}

// TestCodexSnapshotsHoldNoKeys gives the Codex adapter a key in its
// environment and has a sandboxed command search Codex's settings folder
// for it. Codex can write a run's shell environment there (shell
// snapshots); no key may be readable from a Run.
func TestCodexSnapshotsHoldNoKeys(t *testing.T) {
	bin := realCLI(t, "codex")
	data := homeTempDir(t)
	t.Setenv("AGID_HOME", data)
	const marker = "SNAPSHOT-MARKER-9c1e"
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", marker) // SafeEnv passes this one on
	cfg := config.Default()
	cfg.Workspace = filepath.Join(data, "workspace")
	codexDir := cfg.CodexSettingsDir()
	os.MkdirAll(cfg.Workspace, 0o700)

	fake := fakemodel.New(func(r fakemodel.Request) fakemodel.Reply {
		if len(r.Results) > 0 {
			return fakemodel.Reply{Text: "RESULT:" + strings.Join(r.Results, "|")}
		}
		// The quotes split the marker, so the command line itself does
		// not match.
		cmd := fmt.Sprintf(`grep -rl "SNAPSHOT""-MARKER-9c1e" %q 2>/dev/null; echo END`, codexDir)
		if call, ok := shellCall(r.Tools, cmd); ok {
			return fakemodel.Reply{Calls: []fakemodel.Call{call}}
		}
		return fakemodel.Reply{Text: "no shell tool"}
	})
	defer fake.Close()
	codexFakeHome(t, fake, codexDir)

	grant, err := policy.New(cfg, data).Grant(cfg.Profiles["readonly"], "", "")
	if err != nil {
		t.Fatal(err)
	}
	c := &Codex{Binary: bin, SettingsDir: codexDir, ExtraEnv: map[string]string{"FAKE_API_KEY": "fake", "CODEX_API_KEY": marker}}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	res, err := c.Run(ctx, Request{Prompt: "search", Grant: grant}, func(Event) {})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	t.Logf("reply: %s", res.Text)
	if !strings.Contains(res.Text, "END") {
		t.Fatalf("the command did not finish: %s", res.Text)
	}
	if strings.Contains(res.Text, codexDir) {
		t.Errorf("a sandboxed command found the key in Codex's settings folder: %s", res.Text)
	}
}

// TestClaudeUsesItsOwnSettings runs the real Claude Code against the fake
// model and checks that the run's session lands in AgenticID's settings
// folder, leaving the Owner's own ~/.claude untouched.
func TestClaudeUsesItsOwnSettings(t *testing.T) {
	bin := realCLI(t, "claude")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude-owner"))
	fake := fakemodel.New(func(r fakemodel.Request) fakemodel.Reply { return fakemodel.Reply{Text: "hello from the fake"} })
	defer fake.Close()
	dir := filepath.Join(home, ".agenticid", "settings", "claude-code")
	run := filepath.Join(home, "work")
	os.MkdirAll(run, 0o700)
	c := &Claude{Binary: bin, SettingsDir: dir, ExtraEnv: map[string]string{
		"ANTHROPIC_API_KEY": "sk-ant-fake", "ANTHROPIC_BASE_URL": fake.URL,
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1", "DISABLE_AUTOUPDATER": "1"}}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	res, err := c.Run(ctx, Request{Prompt: "hi", Grant: policy.Grant{Folder: run}}, func(Event) {})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if !strings.Contains(res.Text, "hello from the fake") || res.NativeID == "" {
		t.Fatalf("result = %+v", res)
	}
	if _, err := os.Stat(filepath.Join(dir, "projects")); err != nil {
		t.Errorf("no session in AgenticID's settings folder: %v", err)
	}
	for _, owner := range []string{filepath.Join(home, ".claude"), filepath.Join(home, ".claude-owner"), filepath.Join(home, ".claude.json")} {
		if _, err := os.Stat(owner); err == nil {
			t.Errorf("the run wrote to the Owner's %s", owner)
		}
	}
}
