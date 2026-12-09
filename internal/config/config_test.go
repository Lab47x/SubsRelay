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
