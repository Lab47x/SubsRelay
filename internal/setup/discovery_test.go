package setup

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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
	// Paths typed in or saved by an older version: kept while they exist.
	w.cfg.Claude.Binary = bin
	w.cfg.Antigravity.Binary = missing
	if err := w.cfg.Save(); err != nil {
		t.Fatal(err)
	}
	c, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Claude.Binary != bin || c.Codex.Binary != "" || c.Antigravity.Binary != "" {
		t.Fatalf("kept %q, %q and %q: want only the existing path", c.Claude.Binary, c.Codex.Binary, c.Antigravity.Binary)
	}
	// A bare name is left to the PATH lookup.
	c.Claude.Binary = "claude-beta"
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	if c, err = config.Load(); err != nil || c.Claude.Binary != "claude-beta" {
		t.Fatalf("bare name dropped: %q %v", c.Claude.Binary, err)
	}
}

// TestUnknownProviderFirst reports a typo in AGID_PROVIDERS as one, before
// anything is installed or checked.
func TestUnknownProviderFirst(t *testing.T) {
	for _, tc := range []struct{ providers, sources string }{
		{"claud", ""}, // alone, this used to report "no provider is ready"
		{"lab", "lab=http://lab.example/v1"},
	} {
		t.Run(tc.providers, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("AGID_HOME", dir)
			t.Setenv("AGID_WORKSPACE", filepath.Join(dir, "workspace"))
			t.Setenv("AGID_INSTALL", "")
			t.Setenv("AGID_FIRST_KEY_NAME", "")
			t.Setenv("AGID_PROVIDERS", tc.providers)
			t.Setenv("AGID_SOURCES", tc.sources)
			old := findSources
			findSources = func(context.Context) []provider.FoundSource { return nil }
			t.Cleanup(func() { findSources = old })
			err := Run(context.Background(), Options{NonInteractive: true})
			unknown := err != nil && strings.Contains(err.Error(), "unknown provider")
			if unknown != (tc.sources == "") {
				t.Fatalf("got %v", err)
			}
			if unknown && config.Exists() {
				t.Fatal("saved a configuration")
			}
		})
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

// TestListenAddressCheckedBeforeSaving: a listen address without a port is
// refused and no config.toml is written.
func TestListenAddressCheckedBeforeSaving(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGID_HOME", dir)
	t.Setenv("AGID_WORKSPACE", filepath.Join(dir, "workspace"))
	t.Setenv("AGID_INSTALL", "")
	t.Setenv("AGID_FIRST_KEY_NAME", "")
	t.Setenv("AGID_PROVIDERS", "lab")
	t.Setenv("AGID_SOURCES", "lab=http://lab.example/v1")
	t.Setenv("AGID_LISTEN", "127.0.0.1")
	old := findSources
	findSources = func(context.Context) []provider.FoundSource { return nil }
	t.Cleanup(func() { findSources = old })
	err := Run(context.Background(), Options{NonInteractive: true})
	if err == nil || !strings.Contains(err.Error(), `listen address "127.0.0.1"`) {
		t.Fatalf("got %v", err)
	}
	if config.Exists() {
		t.Fatal("saved a configuration with a bad listen address")
	}
}

// TestRediscoverClearsSavedPaths: `agid providers --rediscover` forgets
// saved binary paths even when they still exist; without it they stay.
func TestRediscoverClearsSavedPaths(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AGID_HOME", filepath.Join(dir, "data"))
	t.Setenv("AGID_WORKSPACE", filepath.Join(dir, "workspace"))
	t.Setenv("AGID_INSTALL", "")
	t.Setenv("AGID_FIRST_KEY_NAME", "")
	t.Setenv("AGID_LISTEN", "")
	t.Setenv("PATH", dir)
	t.Setenv("AGID_PROVIDERS", "lab")
	t.Setenv("AGID_SOURCES", "lab=http://lab.example/v1")
	old := findSources
	findSources = func(context.Context) []provider.FoundSource { return nil }
	t.Cleanup(func() { findSources = old })
	bin := filepath.Join(dir, "pinned-cli")
	if err := os.WriteFile(bin, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, rediscover := range []bool{false, true} {
		cfg := config.Default()
		cfg.Claude.Binary, cfg.Codex.Binary, cfg.Antigravity.Binary = bin, bin, bin
		if err := cfg.Save(); err != nil {
			t.Fatal(err)
		}
		if err := Run(context.Background(), Options{NonInteractive: true, Rediscover: rediscover}); err != nil {
			t.Fatal(err)
		}
		c, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		want := bin
		if rediscover {
			want = ""
		}
		if c.Claude.Binary != want || c.Codex.Binary != want || c.Antigravity.Binary != want {
			t.Fatalf("rediscover %v: %q %q %q", rediscover, c.Claude.Binary, c.Codex.Binary, c.Antigravity.Binary)
		}
	}
}
