package setup

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/provider"
	"os"
	"runtime"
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

// TestNonInteractiveSources checks that AGID_PROVIDERS can pick a model
// server setup found, and AGID_SOURCES can add any.
func TestNonInteractiveSources(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AGID_HOME", filepath.Join(home, ".agenticid"))
	t.Setenv("AGID_WORKSPACE", filepath.Join(home, "ws"))
	t.Setenv("AGID_INSTALL", "")
	t.Setenv("AGID_PROVIDERS", "ollama,lmstudio")
	t.Setenv("AGID_SOURCES", "lab=http://10.0.0.5:8000/v1/")
	old := findSources
	findSources = func(context.Context) []provider.FoundSource {
		return []provider.FoundSource{{Kind: "Ollama", Name: "ollama", BaseURL: "http://127.0.0.1:11434/v1", Models: []string{"qwen3:8b"}}}
	}
	t.Cleanup(func() { findSources = old })
	w := &Wizard{ctx: context.Background(), cfg: config.Default(), sec: &config.Secrets{}}
	if err := w.runNonInteractive(); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Local) != 2 || cfg.Local[0].Name != "ollama" || cfg.Local[0].BaseURL != "http://127.0.0.1:11434/v1" ||
		cfg.Local[1].Name != "lab" || cfg.Local[1].BaseURL != "http://10.0.0.5:8000/v1" {
		t.Fatalf("sources %+v", cfg.Local)
	}

	// Running setup again keeps them and does not add Ollama twice.
	w = &Wizard{ctx: context.Background(), cfg: cfg, sec: &config.Secrets{}}
	if err := w.runNonInteractive(); err != nil {
		t.Fatal(err)
	}
	if cfg, _ = config.Load(); len(cfg.Local) != 2 {
		t.Fatalf("after a second run: %+v", cfg.Local)
	}

	t.Setenv("AGID_SOURCES", "codex=http://x/v1")
	w = &Wizard{ctx: context.Background(), cfg: cfg, sec: &config.Secrets{}}
	if err := w.runNonInteractive(); err == nil || !strings.Contains(err.Error(), "taken") {
		t.Fatalf("a reserved name: %v", err)
	}
}

func TestChooseSourcesNames(t *testing.T) {
	w := &Wizard{cfg: config.Default(), sec: &config.Secrets{SourceKeys: map[string]string{"old": "k"}}}
	w.cfg.Local = []config.LocalSource{{Name: "old", BaseURL: "http://a/v1"}, {Name: "ollama", BaseURL: "http://b/v1"}}
	w.found = []provider.FoundSource{{Kind: "Ollama", Name: "ollama", BaseURL: "http://127.0.0.1:11434/v1"}}
	w.chooseSources(func(v string) bool { return v != sourceValue("old") })
	if len(w.cfg.Local) != 2 || w.cfg.Local[0].Name != "ollama" || w.cfg.Local[1].Name != "ollama2" || w.sec.SourceKeys["old"] != "" {
		t.Fatalf("sources %+v keys %v", w.cfg.Local, w.sec.SourceKeys)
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

// TestNonInteractiveInstallsCopies checks that AGID_INSTALL=1 installs
// SubsRelay's own copy of a missing CLI and switches the configuration to it
// rather than to a path that changes with each update.
func TestNonInteractiveInstallsCopies(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fake")
	}
	home := t.TempDir()
	t.Setenv("AGID_HOME", filepath.Join(home, ".agenticid"))
	t.Setenv("AGID_WORKSPACE", filepath.Join(home, "ws"))
	t.Setenv("AGID_INSTALL", "1")
	t.Setenv("AGID_PROVIDERS", "codex")
	t.Setenv("PATH", t.TempDir()) // no codex of the Owner's
	t.Setenv("HOME", home)
	old := installCopy
	var installed []string
	installCopy = func(_ context.Context, name string) (string, error) {
		installed = append(installed, name)
		dir := filepath.Join(config.CLIRoot(config.Home()), name, "0.180.0", "bin")
		os.MkdirAll(dir, 0o755)
		script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'codex-cli 0.180.0'; exit 0; fi\necho 'Logged in using ChatGPT'\n"
		os.WriteFile(filepath.Join(dir, "codex"), []byte(script), 0o755)
		os.WriteFile(filepath.Join(config.CLIRoot(config.Home()), name, "current"), []byte("0.180.0\n"), 0o644)
		return "0.180.0", nil
	}
	t.Cleanup(func() { installCopy = old })
	findSources = func(context.Context) []provider.FoundSource { return nil }
	t.Cleanup(func() { findSources = provider.FindSources })

	w := &Wizard{ctx: context.Background(), cfg: config.Default(), sec: &config.Secrets{}}
	if err := w.runNonInteractive(); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(installed, ",") != "codex" || !cfg.Codex.Enabled || !cfg.Codex.Managed || cfg.Codex.Binary != "" {
		t.Fatalf("installed %v, codex config %+v", installed, cfg.Codex)
	}
	if cfg.Claude.Enabled || cfg.Claude.Managed {
		t.Fatalf("claude config %+v", cfg.Claude)
	}
}
