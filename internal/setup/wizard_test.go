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
