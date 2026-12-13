package main

import (
	"strings"
	"testing"
)

// An API key in the shell would win over the sign-in in the CLI's own
// settings folder, so it must not reach the CLI in any mode.
func TestCliEnvDropsAPIKeysInEveryMode(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "shell-key")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "shell-token")
	t.Setenv("OPENAI_API_KEY", "shell-key")
	t.Setenv("ANTHROPIC_BASE_URL", "https://example.invalid")
	for _, mode := range []string{"mock", "login", "live"} {
		env := strings.Join(cliEnv(options{mode: mode}, map[string]string{"CODEX_HOME": "/x"}), "\n")
		for _, k := range []string{"ANTHROPIC_API_KEY=", "ANTHROPIC_AUTH_TOKEN=", "OPENAI_API_KEY="} {
			if strings.Contains(env, k) {
				t.Errorf("mode %s: %s reached the CLI", mode, k)
			}
		}
		if !strings.Contains(env, "CODEX_HOME=/x") {
			t.Errorf("mode %s: extra value missing", mode)
		}
		// Other ANTHROPIC_ settings are dropped only in mock mode.
		if got := strings.Contains(env, "ANTHROPIC_BASE_URL="); got != (mode != "mock") {
			t.Errorf("mode %s: ANTHROPIC_BASE_URL kept = %v", mode, got)
		}
	}
}
