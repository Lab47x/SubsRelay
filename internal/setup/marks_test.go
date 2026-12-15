package setup

import (
	"slices"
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

// TestSignInChoices covers setup's one sign-in question: what is offered and
// what is picked first.
func TestSignInChoices(t *testing.T) {
	const claude, codex = provider.NameClaude, provider.NameCodex
	for _, c := range []struct {
		name, desc, auth string
		signedIn, saved  bool
		keys             []string // option values, in order
		first            string   // the option's label that starts with this, for the keep option
		want             string
	}{
		{claude, "subscription, signed in", "subscription", true, false,
			[]string{"keep", "subscription", "api_key", "skip"}, "Keep the current sign-in: signed in as abu", "keep"},
		{claude, "API key, key saved", "api_key", true, true,
			[]string{"keep", "subscription", "api_key", "skip"}, "Keep the saved API key", "keep"},
		{codex, "API key, no key saved", "api_key", false, false,
			[]string{"subscription", "api_key", "skip"}, "Sign in with ChatGPT (recommended)", "api_key"},
		{claude, "signed out", "subscription", false, true,
			[]string{"subscription", "api_key", "skip"}, "Sign in with my Claude subscription (recommended)", "subscription"},
		{codex, "never set up", "", false, false,
			[]string{"subscription", "api_key", "skip"}, "Sign in with ChatGPT (recommended)", "subscription"},
	} {
		opts, value := signInChoices(c.name, c.auth, c.signedIn, c.saved, "signed in as abu")
		var keys []string
		for _, o := range opts {
			keys = append(keys, o.Value)
		}
		if !slices.Equal(keys, c.keys) || value != c.want || opts[0].Key != c.first {
			t.Errorf("%s: options %q (first %q), picked %q; want %q (first %q), %q", c.desc, keys, opts[0].Key, value, c.keys, c.first, c.want)
		}
		if last := opts[len(opts)-1].Key; last != "Not now: leave "+map[string]string{claude: "Claude Code", codex: "Codex"}[c.name]+" off" {
			t.Errorf("%s: last option %q", c.desc, last)
		}
	}
}
