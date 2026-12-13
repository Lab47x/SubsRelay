package setup

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lab47x/agenticid/internal/config"
)

// TestNonInteractiveRefusesParentWorkspace checks that setup refuses an
// AGID_WORKSPACE that contains the data folder, which the server would refuse
// on every run, before it saves or installs anything.
func TestNonInteractiveRefusesParentWorkspace(t *testing.T) {
	parent := t.TempDir()
	t.Setenv("AGID_HOME", filepath.Join(parent, ".agenticid"))
	t.Setenv("AGID_WORKSPACE", parent)
	t.Setenv("AGID_INSTALL", "")
	w := &Wizard{ctx: context.Background(), cfg: config.Default(), sec: &config.Secrets{}}
	err := w.runNonInteractive()
	if err == nil || !strings.Contains(err.Error(), "contains AgenticID's data folder") {
		t.Fatalf("err = %v, want the run-folder refusal", err)
	}
	if config.Exists() {
		t.Fatal("setup saved config.toml despite the refused folder")
	}
}

// TestLoginGoesToAgenticIDsFolder checks that a sign-in step points the CLI
// at AgenticID's settings folder, not the Owner's, and drops shell API keys
// that would make the CLI skip the sign-in.
func TestLoginGoesToAgenticIDsFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "settings", "codex")
	step := LoginCodex("codex", dir, true)
	if step.Env["CODEX_HOME"] != dir || step.Display != "codex login --device-auth" {
		t.Fatalf("step = %+v", step)
	}
	env := withEnv([]string{"CODEX_HOME=/owner/.codex", "OPENAI_API_KEY=sk-x", "PATH=/bin"}, step.Env)
	joined := strings.Join(env, " ")
	if !strings.Contains(joined, "CODEX_HOME="+dir) || strings.Contains(joined, "/owner/.codex") ||
		strings.Contains(joined, "OPENAI_API_KEY") || !strings.Contains(joined, "PATH=/bin") {
		t.Fatalf("env = %v", env)
	}
	if c := LoginClaude("claude", dir); c.Env["CLAUDE_CONFIG_DIR"] != dir {
		t.Fatalf("claude step = %+v", c)
	}
}
