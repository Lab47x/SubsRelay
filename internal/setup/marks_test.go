package setup

import (
	"testing"

	"github.com/lab47x/agenticid/internal/provider"
)

// TestMark keeps ✗ for problems to fix; a provider that is simply not set
// up yet gets the neutral ○.
func TestMark(t *testing.T) {
	for _, c := range []struct {
		s    provider.Readiness
		want string
	}{
		{provider.Readiness{Ready: true, Path: "/bin/claude", SignedIn: true}, okS},
		{provider.Readiness{Detail: "not installed"}, offS},
		{provider.Readiness{Detail: provider.AntigravityOnMac}, offS},
		{provider.Readiness{Path: "/bin/claude", Detail: "not signed in"}, offS},
		{provider.Readiness{Path: "/bin/claude", TooOld: true, Detail: "too old"}, badS},
		{provider.Readiness{Detail: "only the npm launcher claude.cmd was found"}, badS},
	} {
		if got := mark(c.s); got != c.want {
			t.Errorf("mark(%+v) = %q, want %q", c.s, got, c.want)
		}
	}
}
