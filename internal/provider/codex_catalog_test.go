package provider

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/config"
)

func TestCodexAccount(t *testing.T) {
	for _, tc := range []struct {
		name, reply string
		rpcErr      error
		account     string
		want        error
	}{
		{"subscription", `{"account":{"type":"chatgpt","email":"private"}}`, nil, "chatgpt", nil},
		{"api key", `{"account":{"type":"apiKey"}}`, nil, "apiKey", nil},
		{"signed out", `{"account":null}`, nil, "", ErrCodexSignIn},
		{"expired", "", errors.New("invalid_grant: private"), "", ErrCodexSignIn},
		{"reused", "", errors.New("Please log out and sign in again. private"), "", ErrCodexSignIn},
		{"timeout", "", context.DeadlineExceeded, "", ErrCodexUnavailable},
		{"transport", "", errors.New("private network failure"), "", ErrCodexUnavailable},
		{"malformed", "!", nil, "", ErrCodexUnavailable},
		{"missing", "{}", nil, "", ErrCodexUnavailable},
		{"unknown", `{"account":{"type":"new"}}`, nil, "", ErrCodexUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := codexAccount(t.Context(), func(_ context.Context, method string, args any) (json.RawMessage, error) {
				p := args.(map[string]bool)
				if v, ok := p["refreshToken"]; method != "account/read" || !ok || v {
					t.Fatalf("unexpected call %s %v", method, args)
				}
				return json.RawMessage(tc.reply), tc.rpcErr
			})
			if got != tc.account || err != tc.want {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}

func TestCodexCatalogFailedPage(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want error
	}{
		{"auth", errors.New("refresh_token_reused private"), ErrCodexSignIn},
		{"interrupted", context.DeadlineExceeded, ErrCodexCatalog},
		{"repeated cursor", nil, ErrCodexCatalog},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := 0
			got, err := codexCatalog(t.Context(), func(_ context.Context, method string, args any) (json.RawMessage, error) {
				n++
				if n > 2 {
					t.Fatal("repeated cursor")
				}
				if n == 2 && tc.err != nil {
					return nil, tc.err
				}
				return json.RawMessage(`{"data":[{"id":"first"}],"nextCursor":"next"}`), nil
			})
			if got != nil || err != tc.want || n != 2 {
				t.Fatalf("got %v, %v after %d calls", got, err, n)
			}
		})
	}
}

func writeCodexCache(t *testing.T, dir string, fetched time.Time, version, identity string) {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"fetched_at": fetched, "client_version": version, "identity": identity,
		"models": codexModels{{"alpha", "list"}, {"beta", "list"}, {"private", "hide"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "models_cache.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestCodexCatalogEvidence(t *testing.T) {
	now := time.Now().UTC()
	dir := t.TempDir()
	version := parseVersion("warning: PATH 1.2.3\ncodex-cli 0.178.0-alpha.5\n")
	ids := []string{"beta", "alpha"}
	if corroboratedCatalog(dir, version, ids, now) {
		t.Fatal("missing snapshot accepted")
	}
	for _, tc := range []struct {
		name, client, identity string
		age                    time.Duration
		ids                    []string
		want                   bool
	}{
		{"fresh", "0.178.0", "opaque", time.Minute, ids, true},
		{"expired", "0.178.0", "opaque", 5 * time.Minute, ids, false},
		{"future", "0.178.0", "opaque", -time.Minute, ids, false},
		{"wrong version", "0.177.0", "opaque", 0, ids, false},
		{"unknown identity", "0.178.0", "", 0, ids, false},
		{"partial", "0.178.0", "opaque", 0, ids[:1], false},
		{"duplicate", "0.178.0", "opaque", 0, []string{"alpha", "alpha", "beta"}, false},
		{"hidden", "0.178.0", "opaque", 0, []string{"beta", "private"}, false},
		{"different list", "0.178.0", "opaque", 0, []string{"beta", "fallback"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeCodexCache(t, dir, now.Add(-tc.age), tc.client, tc.identity)
			if got := corroboratedCatalog(dir, version, tc.ids, now); got != tc.want {
				t.Fatalf("corroborated = %v", got)
			}
		})
	}
}

func TestCodexBundledComparison(t *testing.T) {
	const same = `[{"slug":"alpha","visibility":"list"},{"slug":"beta","visibility":"list"},{"slug":"hidden","visibility":"hide"}]`
	for _, raw := range []string{same, `{"models":` + same + "}"} {
		if distinctFromBundle([]byte(raw), []string{"beta", "alpha"}) {
			t.Fatal("reordered bundle accepted")
		}
		for _, ids := range [][]string{{"alpha"}, {"alpha", "new"}, {"alpha", "beta", "new"}} {
			if !distinctFromBundle([]byte(raw), ids) {
				t.Fatalf("did not distinguish %v", ids)
			}
		}
	}
	for _, raw := range []string{"", "{}", "[]", "invalid"} {
		if distinctFromBundle([]byte(raw), []string{"alpha"}) {
			t.Fatal("invalid bundle accepted")
		}
	}
}

func TestCodexPickerAPIKey(t *testing.T) {
	c := &Codex{ExtraEnv: map[string]string{"CODEX_API_KEY": "test"}}
	for _, models := range [][]string{nil, {"manual"}} {
		got, err := c.picker(t.Context(), models)
		if err != nil || !slices.Equal(got, models) {
			t.Fatal(got, err)
		}
	}
	c.ExtraEnv["CODEX_API_KEY"] = ""
	if got, err := c.picker(t.Context(), []string{"manual"}); got != nil || err != ErrCodexKey {
		t.Fatal(got, err)
	}
}

func TestCodexPickerDoesNotReuseAccount(t *testing.T) {
	cfg := config.Default()
	dir := t.TempDir()
	cfg.Codex.Enabled, cfg.Codex.SettingsDir = true, dir
	writeCodexCache(t, dir, time.Now(), "0.175.0", "opaque")
	script := `if [ "$1" = debug ]; then
  echo '[{"slug":"bundled","visibility":"list"}]'
  exit 0
fi
` + strings.TrimSuffix(fakeCodexAccount(`{"type":"chatgpt"}`), "read -r done") + `read -r models
echo '{"id":3,"result":{"data":[{"model":"alpha"},{"model":"beta"}]}}'
read -r done`
	cfg.Codex.Binary = fakeCLI(t, "codex", "codex-cli 0.175.0", script)
	r := NewRegistry(cfg, nil)
	if got, err := r.Catalog(t.Context()); err != nil || ids(got) != "codex,codex/alpha,codex/beta" {
		t.Fatal(got, err)
	}
	cfg.Codex.Models = []string{"manual"}
	if got, err := r.Catalog(t.Context()); err != nil || ids(got) != "codex,codex/manual" {
		t.Fatal(got, err)
	}
	c := r.Agent(NameCodex).(*Codex)
	c.Binary = fakeCLI(t, "codex", "codex-cli 0.175.0", fakeCodexAccount("null"))
	for _, models := range [][]string{{"manual"}, nil} {
		cfg.Codex.Models = models
		if got, err := r.Catalog(t.Context()); err != ErrCodexSignIn || len(got) != 0 {
			t.Fatal(got, err)
		}
	}
	if m, ok := r.Resolve("codex/alpha"); !ok || m.Sub != "alpha" {
		t.Fatal("discovery changed routing")
	}
}

// TestCodexProbeReused checks that pickers asking often share one recent
// probe, that a new sign-in or a changed CLI is probed again at once, and
// that an unconfirmed list still offers the default shortcut.
func TestCodexProbeReused(t *testing.T) {
	cfg := config.Default()
	dir := t.TempDir()
	cfg.Codex.Enabled, cfg.Codex.SettingsDir = true, dir
	count := filepath.Join(t.TempDir(), "starts")
	script := `if [ "$1" = debug ]; then
  echo '[{"slug":"bundled","visibility":"list"}]'
  exit 0
fi
echo x >> '` + count + `'
` + strings.TrimSuffix(fakeCodexAccount(`{"type":"chatgpt"}`), "read -r done") + `read -r models
echo '{"id":3,"result":{"data":[{"model":"alpha"},{"model":"beta"}]}}'
read -r done`
	cfg.Codex.Binary = fakeCLI(t, "codex", "codex-cli 0.175.0", script)
	starts := func() int {
		b, _ := os.ReadFile(count)
		return strings.Count(string(b), "x")
	}
	writeCodexCache(t, dir, time.Now(), "0.175.0", "opaque")
	r := NewRegistry(cfg, nil)
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if got, err := r.Catalog(t.Context()); err != nil || ids(got) != "codex,codex/alpha,codex/beta" {
				t.Error(got, err)
			}
		})
	}
	wg.Wait()
	if st := r.Check(t.Context(), NameCodex); !st.Ready || starts() != 1 {
		t.Fatalf("%d app-servers for 5 lists and a check, ready %v", starts(), st.Ready)
	}

	// Signing in again rewrites auth.json: probe again, never reuse.
	if err := os.WriteFile(filepath.Join(dir, "auth.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(dir, "models_cache.json"))
	got, err := r.Catalog(t.Context())
	if err != ErrCodexCatalog || ids(got) != "codex" || starts() != 2 {
		t.Fatalf("after a new sign-in: %v %v, %d app-servers", got, err, starts())
	}
	if st := r.Check(t.Context(), NameCodex); !st.Ready || !st.SignedIn || starts() != 2 {
		t.Fatalf("an unconfirmed list is not a failed sign-in: %+v", st)
	}

	// A different CLI is probed again too.
	c := r.Agent(NameCodex).(*Codex)
	c.Binary = fakeCLI(t, "codex", "codex-cli 0.175.0", fakeCodexAccount("null"))
	if got, err := r.Catalog(t.Context()); err != ErrCodexSignIn || len(got) != 0 {
		t.Fatal(got, err)
	}
}
