package server

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/provider"
)

const codexWarning = "X-SubsRelay-Codex-Warning"

func TestModelsMissingCodex(t *testing.T) {
	for _, tc := range []struct {
		name    string
		allowed []string
		wantIDs string
		warn    bool
	}{
		{"all", []string{"*"}, "claude-code/sonnet,openrouter/google/gemini-2.5-pro", true},
		{"mixed", []string{"codex/*", "claude-code/sonnet"}, "claude-code/sonnet", true},
		{"other provider", []string{"claude-code/*"}, "claude-code/sonnet", false},
		{"no access", []string{"codex-other/*"}, "", false},
		{"shortcut only", []string{"codex"}, "", true},
		{"prefix only", []string{"codex/*"}, "", true},
		{"exact only", []string{"codex/example"}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			e := newEnv(t, func(c *config.Config) {
				c.Codex.Enabled = true
				c.Codex.Binary = filepath.Join(dir, "missing")
				c.Codex.SettingsDir = dir
				c.Claude.Models = []string{"sonnet"}
				p := c.Profiles["readonly"]
				p.Models = tc.allowed
				c.Profiles["readonly"] = p
			})
			r := e.do("GET", "/v1/models", e.key, nil, nil)
			if tc.warn && tc.wantIDs == "" {
				checkCodexUnavailable(t, r, provider.ErrCodexUnavailable)
				return
			}
			body := decode(t, r)
			if r.StatusCode != http.StatusOK || body["object"] != "list" {
				t.Fatalf("GET /v1/models: %d %v", r.StatusCode, body)
			}
			wantWarning := ""
			if tc.warn {
				wantWarning = provider.ErrCodexUnavailable.Error()
			}
			if got := r.Header.Get(codexWarning); got != wantWarning {
				t.Errorf("warning = %q, want %q", got, wantWarning)
			}
			var ids []string
			for _, item := range body["data"].([]any) {
				ids = append(ids, item.(map[string]any)["id"].(string))
			}
			if got := strings.Join(ids, ","); got != tc.wantIDs {
				t.Errorf("models = %q, want %q", got, tc.wantIDs)
			}
		})
	}
}

// A successful model/list alone can come from the bundled catalog. Neither
// that list nor private account errors should reach a Codex-only client.
// A confirmed sign-in still offers the default shortcut.
func TestModelsUnverifiedCodex(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fake")
	}
	for _, tc := range []struct {
		name, reply string
		want        error
	}{
		{"no account cache", `{"id":2,"result":{"account":{"type":"chatgpt"}}}`, provider.ErrCodexCatalog},
		{"expired session", `{"id":2,"error":{"message":"invalid_grant: private account details"}}`, provider.ErrCodexSignIn},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "codex")
			script := `#!/bin/sh
if [ "$1" = --version ]; then echo "codex-cli 0.175.0"; exit 0; fi
read -r init
echo '{"id":1,"result":{}}'
read -r initialized
read -r account
echo '` + tc.reply + `'
read -r models
echo '{"id":3,"result":{"data":[{"model":"bundled"}]}}'
read -r done
`
			if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			e := newEnv(t, func(c *config.Config) {
				c.Codex.Enabled, c.Codex.Binary, c.Codex.SettingsDir = true, bin, dir
				c.Claude.Enabled, c.OpenRouter.Enabled = false, false
			})
			r := e.do("GET", "/v1/models", e.key, nil, nil)
			if tc.want == provider.ErrCodexSignIn {
				checkCodexUnavailable(t, r, tc.want)
				return
			}
			body := decode(t, r)
			data, _ := body["data"].([]any)
			if r.StatusCode != http.StatusOK || len(data) != 1 || data[0].(map[string]any)["id"] != "codex" {
				t.Fatalf("GET /v1/models: %d %v, want only the codex shortcut", r.StatusCode, body)
			}
			if got := r.Header.Get(codexWarning); got != tc.want.Error() {
				t.Errorf("warning = %q, want %q", got, tc.want.Error())
			}
		})
	}
}

func checkCodexUnavailable(t *testing.T, r *http.Response, want error) {
	t.Helper()
	body := decode(t, r)
	err, _ := body["error"].(map[string]any)
	if r.StatusCode != http.StatusServiceUnavailable || err["type"] != "provider_unavailable" ||
		err["code"] != "provider_unavailable" || err["message"] != want.Error() || body["data"] != nil {
		t.Fatalf("GET /v1/models: %d %v, want sanitized 503 for %v", r.StatusCode, body, want)
	}
}
