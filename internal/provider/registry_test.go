package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/lab47x/agenticid/internal/config"
)

func ids(ms []Model) string {
	var out []string
	for _, m := range ms {
		out = append(out, m.ID)
	}
	return strings.Join(out, ",")
}

// TestRegistryModels checks which model ids the registry exposes and
// resolves for each combination of enabled providers.
func TestRegistryModels(t *testing.T) {
	cfg := config.Default()
	cfg.Claude.Enabled, cfg.Claude.Models = true, []string{"opus"}
	cfg.Codex.Enabled, cfg.Codex.Models = false, []string{"o3"}
	cfg.OpenRouter.Enabled, cfg.OpenRouter.Models = true, []string{"google/gemini-2.5-pro"}

	r := NewRegistry(cfg, &config.Secrets{})
	if got := ids(r.Models()); got != "claude-code,claude-code/opus" {
		t.Fatalf("without an OpenRouter key: %s", got)
	}
	r = NewRegistry(cfg, &config.Secrets{OpenRouterKey: "k"})
	if got := ids(r.Models()); got != "claude-code,claude-code/opus,openrouter/google/gemini-2.5-pro" {
		t.Fatalf("models: %s", got)
	}
	for id, want := range map[string]Model{
		"claude-code":                      {"claude-code", NameClaude, ""},
		"claude-code/sonnet":               {"claude-code/sonnet", NameClaude, "sonnet"}, // not listed, still accepted
		"openrouter/google/gemini-2.5-pro": {"openrouter/google/gemini-2.5-pro", NameOpenRouter, "google/gemini-2.5-pro"},
	} {
		if got, ok := r.Resolve(id); !ok || got != want {
			t.Errorf("Resolve(%q) = %+v, %v", id, got, ok)
		}
	}
	for _, id := range []string{"codex", "codex/o3", "claude-code/", "openrouter/other/model", "gpt-4", "antigravity", "antigravity/x"} {
		if m, ok := r.Resolve(id); ok {
			t.Errorf("Resolve(%q) = %+v, want unknown", id, m)
		}
	}

	cfg.Antigravity.Enabled, cfg.Antigravity.Models = true, []string{"gemini-4-hydrogen-high"}
	r = NewRegistry(cfg, &config.Secrets{})
	if got := ids(r.Models()); got != "claude-code,claude-code/opus,antigravity,antigravity/gemini-4-hydrogen-high" {
		t.Fatalf("with Antigravity: %s", got)
	}
	for id, want := range map[string]Model{
		"antigravity":                       {"antigravity", NameAntigravity, ""},
		"antigravity/gemini-4-hydrogen-low": {"antigravity/gemini-4-hydrogen-low", NameAntigravity, "gemini-4-hydrogen-low"},
	} {
		if got, ok := r.Resolve(id); !ok || got != want {
			t.Errorf("Resolve(%q) = %+v, %v", id, got, ok)
		}
	}
	if a, ok := r.Agent(NameAntigravity).(*Antigravity); !ok || a.SettingsDir != cfg.AntigravitySettingsDir() {
		t.Errorf("antigravity adapter %+v", r.Agent(NameAntigravity))
	}
	if r.Agent(NameCodex) != nil || r.Agent(NameClaude) == nil {
		t.Fatal("Agent should return only enabled CLI providers")
	}
}

// TestRegistryWiring checks that API-key sign-in reaches the CLI's
// environment and that Use swaps an adapter.
func TestRegistryWiring(t *testing.T) {
	cfg := config.Default()
	cfg.Claude.Enabled, cfg.Claude.Auth = true, "api_key"
	cfg.Codex.Enabled, cfg.Codex.Auth, cfg.Codex.Binary = true, "subscription", "/opt/codex"
	r := NewRegistry(cfg, &config.Secrets{AnthropicAPIKey: "sk-ant", CodexAPIKey: "unused"})
	c := r.Agent(NameClaude).(*Claude)
	if c.ExtraEnv["ANTHROPIC_API_KEY"] != "sk-ant" || c.Binary != "" {
		t.Fatalf("claude adapter = %+v", c)
	}
	x := r.Agent(NameCodex).(*Codex)
	if len(x.ExtraEnv) != 0 || x.Binary != "/opt/codex" {
		t.Fatalf("codex adapter = %+v", x)
	}
	fake := &Claude{Binary: "fake"}
	r.Use(NameClaude, fake)
	if r.Agent(NameClaude) != Agent(fake) {
		t.Fatal("Use did not replace the adapter")
	}
}

// TestForwardReturnsErrors checks that an OpenRouter failure is returned for
// the caller to report, with nothing written to the client.
func TestForwardReturnsErrors(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(402)
		w.Write([]byte(`{"error":{"message":"no credits"}}`))
	}))
	defer up.Close()
	rec := httptest.NewRecorder()
	res := (&OpenRouter{BaseURL: up.URL, Key: "k"}).Forward(context.Background(), rec, map[string]any{"messages": []any{}}, "m")
	if res.Status != 402 || res.ErrType != "insufficient_credits" || !strings.Contains(res.ErrMsg, "no credits") {
		t.Fatalf("result = %+v", res)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("Forward wrote %q", rec.Body.String())
	}
}
