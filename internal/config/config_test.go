package config

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServerSecret(t *testing.T) {
	t.Setenv("AGID_HOME", t.TempDir())
	first, err := ServerSecret()
	if err != nil || len(first) != 32 {
		t.Fatalf("new secret: %d bytes, %v", len(first), err)
	}
	again, err := ServerSecret()
	if err != nil || !bytes.Equal(first, again) {
		t.Fatalf("secret changed between reads: %v", err)
	}
}

// TestServerSecretDamaged checks that a short secret file is reported, not
// replaced, since replacing it would break every API key.
func TestServerSecretDamaged(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AGID_HOME", home)
	p := filepath.Join(home, "secret")
	os.WriteFile(p, []byte("short"), 0o600)
	if _, err := ServerSecret(); err == nil || !strings.Contains(err.Error(), "damaged") {
		t.Fatalf("err = %v, want a damaged-file error", err)
	}
	if b, _ := os.ReadFile(p); string(b) != "short" {
		t.Fatalf("the damaged file was replaced: %q", b)
	}
}

// TestWriteFileAtomicCleansUp checks that a failed rename leaves no .tmp copy
// behind, since a leftover copy of secrets.json would hold every provider key.
func TestWriteFileAtomicCleansUp(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "secrets.json")
	// A non-empty folder at the target path makes the rename fail.
	os.MkdirAll(filepath.Join(target, "x"), 0o700)
	if err := writeFileAtomic(target, []byte(`{"k":"v"}`), 0o600); err == nil {
		t.Fatal("rename onto a folder should fail")
	}
	if _, err := os.Stat(target + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("temp copy left behind: %v", err)
	}
}

func TestPrivatePathsCoverTempCopies(t *testing.T) {
	have := map[string]bool{}
	for _, p := range PrivatePaths("/data/.agenticid") {
		have[filepath.Base(p)] = true
	}
	for _, n := range []string{"secrets.json.tmp", "secret.tmp", "config.toml.tmp", "state.db-journal"} {
		if !have[n] {
			t.Errorf("PrivatePaths misses %s", n)
		}
	}
}

func TestCheckSource(t *testing.T) {
	c := Default()
	c.Local = []LocalSource{{Name: "ollama", BaseURL: "http://127.0.0.1:11434/v1"}}
	if err := c.CheckSource(c.Local[0]); err != nil {
		t.Fatal(err)
	}
	for _, src := range []LocalSource{
		{Name: "Ollama", BaseURL: "http://127.0.0.1:11434/v1"},
		{Name: "a/b", BaseURL: "http://127.0.0.1:11434/v1"},
		{Name: "codex", BaseURL: "http://127.0.0.1:11434/v1"},
		{Name: "openrouter", BaseURL: "http://127.0.0.1:11434/v1"},
		{Name: "lab", BaseURL: "127.0.0.1:11434"},
		{Name: "lab", BaseURL: "ftp://host/v1"},
		{Name: "lab", BaseURL: "http://user:pw@host/v1"},
	} {
		if c.CheckSource(src) == nil {
			t.Errorf("%+v accepted", src)
		}
	}
	c.Local = append(c.Local, LocalSource{Name: "ollama", BaseURL: "http://other/v1"})
	if c.CheckSource(c.Local[1]) == nil {
		t.Error("a second source named ollama accepted")
	}
	if got := c.Source("ollama"); got == nil || got.BaseURL != "http://127.0.0.1:11434/v1" {
		t.Errorf("Source = %+v", got)
	}
}

func TestSettingsDirs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("AGID_HOME", filepath.Join(home, "data"))
	c := Default()
	if got, want := c.ClaudeSettingsDir(), filepath.Join(home, "data", "settings", "claude-code"); got != want {
		t.Errorf("Claude default = %s, want %s", got, want)
	}
	if got, want := c.CodexSettingsDir(), filepath.Join(home, "data", "settings", "codex"); got != want {
		t.Errorf("Codex default = %s, want %s", got, want)
	}
	c.Claude.SettingsDir, c.Codex.SettingsDir = "~/.claude", " /srv/codex "
	if got, want := c.ClaudeSettingsDir(), filepath.Join(home, ".claude"); got != want {
		t.Errorf("Claude set = %s, want %s", got, want)
	}
	if got := c.CodexSettingsDir(); got != "/srv/codex" {
		t.Errorf("Codex set = %s", got)
	}
	found := false
	for _, p := range PrivatePaths(Home()) {
		found = found || p == SettingsRoot(Home())
	}
	if !found {
		t.Error("PrivatePaths misses the settings folders")
	}
}

func TestManagedCLIs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AGID_HOME", home)
	c := Default()
	if c.ClaudeManaged() != "" || c.CodexManaged() != "" {
		t.Fatal("copies are off by default")
	}
	c.Codex.Managed, c.CLIUpdates = true, "off"
	if c.CodexManaged() != filepath.Join(home, "cli") || c.ClaudeManaged() != "" {
		t.Fatalf("codex %q claude %q", c.CodexManaged(), c.ClaudeManaged())
	}
	if err := c.Save(); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil || !got.Codex.Managed || got.CLIUpdates != "off" {
		t.Fatalf("reloaded %+v, %v", got.Codex, err)
	}
	if err := os.WriteFile(Path("config.toml"), []byte("cli_updates = \"weekly\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "cli_updates") {
		t.Fatalf("err = %v", err)
	}
}
