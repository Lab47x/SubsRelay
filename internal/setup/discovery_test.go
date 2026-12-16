package setup

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/provider"
)

func TestInitialConfigUsesManagedCopy(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGID_HOME", dir)
	root := filepath.Join(dir, "cli", "codex")
	bin := filepath.Join(root, "1.2.3", "bin", "codex")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if err := os.MkdirAll(filepath.Dir(bin), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, nil, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "current"), []byte("1.2.3"), 0600); err != nil {
		t.Fatal(err)
	}
	if c := InitialConfig(); !c.Codex.Managed || c.Claude.Managed {
		t.Fatal("wrong managed copy")
	}
}

func TestDiscoveryAndPins(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGID_HOME", dir)
	t.Setenv("PATH", dir)
	t.Setenv("PNPM_HOME", filepath.Join(dir, "pnpm"))
	bin := filepath.Join(os.Getenv("PNPM_HOME"), "test-cli")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if err := os.MkdirAll(filepath.Dir(bin), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, nil, 0700); err != nil {
		t.Fatal(err)
	}
	if got := provider.FindBinary("test-cli"); got != bin {
		t.Fatalf("found %q, want %q", got, bin)
	}
	w := Wizard{cfg: config.Default()}
	missing := filepath.Join(dir, "missing")
	w.useCLI(provider.NameCodex, provider.Readiness{Path: missing})
	w.cfg.Claude.Binary = missing
	if err := w.cfg.Save(); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Claude.Binary != missing || c.Codex.Binary != "" {
		t.Fatal("should only forget auto-detected paths")
	}
}

func TestNoReadyProviderPreservesConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGID_HOME", dir)
	t.Setenv("AGID_PROVIDERS", "codex")
	t.Setenv("AGID_INSTALL", "")
	t.Setenv("AGID_SOURCES", "")
	t.Setenv("AGID_WORKSPACE", filepath.Join(dir, "workspace"))
	cfg := config.Default()
	cfg.Claude.Binary = filepath.Join(dir, "missing")
	cfg.Codex.Binary = cfg.Claude.Binary
	cfg.Antigravity.Binary = cfg.Claude.Binary
	cfg.OpenRouter.Enabled = true
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	if err := Run(context.Background(), Options{NonInteractive: true}); err == nil {
		t.Fatal("stale OpenRouter counted as Codex")
	}
	c, err := config.Load()
	if err != nil || !c.OpenRouter.Enabled {
		t.Fatalf("previous config lost, err %v", err)
	}
}
