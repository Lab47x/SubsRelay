package setup

import (
	"testing"

	"github.com/lab47x/agenticid/internal/provider"
)

// TestProviderLabel checks that prompts name providers as the picker does.
func TestProviderLabel(t *testing.T) {
	for name, want := range map[string]string{provider.NameCodex: "Codex", provider.NameClaude: "Claude Code", "lab": "lab"} {
		if got := providerLabel(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}
