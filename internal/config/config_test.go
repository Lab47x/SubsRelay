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
