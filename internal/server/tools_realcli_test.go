package server

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/provider"
	"github.com/lab47x/agenticid/internal/provider/fakemodel"
)

// These tests drive the real Claude Code and Codex CLIs through the API,
// against a fake model. They skip when the CLI is not installed, unless
// AGID_REAL_CLI=1.

func realCLI(t *testing.T, name string) string {
	t.Helper()
	if testing.Short() {
		t.Skip("real CLI test in -short mode")
	}
	p, err := exec.LookPath(name)
	if err != nil {
		if os.Getenv("AGID_REAL_CLI") == "1" {
			t.Fatalf("%s not installed", name)
		}
		t.Skipf("%s not installed", name)
	}
	return p
}

// weatherModel calls the weather tool for Paris, answers with the tool's
// result, and says goodbye when thanked, quoting the earlier results it
// still sees.
func weatherModel(r fakemodel.Request) fakemodel.Reply {
	if strings.Contains(r.User, "Thanks") {
		return fakemodel.Reply{Text: "You're welcome. Earlier results: " + strings.Join(r.Results, " / ")}
	}
	if len(r.Results) > 0 {
		return fakemodel.Reply{Text: "The tool said: " + strings.Join(r.Results, " / ")}
	}
	for _, t := range r.Tools {
		if strings.HasSuffix(t, "get_weather") {
			return fakemodel.Reply{Text: "Let me check.", Calls: []fakemodel.Call{{Name: t, Args: `{"city":"Paris"}`}}}
		}
	}
	return fakemodel.Reply{Text: "no weather tool"}
}

// toolConversation runs a client's whole tool loop through the API and a
// following user turn, and returns the final replies.
func toolConversation(t *testing.T, e *env, model string) (reply, thanks string) {
	t.Helper()
	user := map[string]any{"role": "user", "content": "Weather in Paris?"}
	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": model, "tools": weatherTools, "messages": []any{user}}, nil)
	sid := r.Header.Get("X-Agid-Session")
	m := decode(t, r)
	if r.StatusCode != 200 {
		t.Fatalf("first request: %d %v", r.StatusCode, m)
	}
	finish, msg, calls := toolCallsOf(t, m)
	if finish != "tool_calls" || len(calls) != 1 {
		t.Fatalf("first response: %v", m)
	}
	call := calls[0].(map[string]any)
	fn := call["function"].(map[string]any)
	if fn["name"] != "get_weather" || !strings.Contains(fn["arguments"].(string), "Paris") {
		t.Fatalf("call %v", call)
	}
	content, _ := msg["content"].(string)
	convo := []map[string]any{user,
		{"role": "assistant", "content": content, "tool_calls": []any{call}},
		{"role": "tool", "tool_call_id": call["id"], "content": "sunny in Paris"}}
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": model, "tools": weatherTools, "messages": convo}, nil)
	m = decode(t, r)
	if r.StatusCode != 200 || r.Header.Get("X-Agid-Session") != sid {
		t.Fatalf("second request: %d session %q, want %q: %v", r.StatusCode, r.Header.Get("X-Agid-Session"), sid, m)
	}
	finish, msg, _ = toolCallsOf(t, m)
	reply, _ = msg["content"].(string)
	if finish != "stop" {
		t.Fatalf("second response: %v", m)
	}
	convo = append(convo, map[string]any{"role": "assistant", "content": reply},
		map[string]any{"role": "user", "content": "Thanks"})
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": model, "tools": weatherTools, "messages": convo}, nil)
	m = decode(t, r)
	if r.StatusCode != 200 || r.Header.Get("X-Agid-Session") != sid {
		t.Fatalf("third request: %d session %q, want %q: %v", r.StatusCode, r.Header.Get("X-Agid-Session"), sid, m)
	}
	_, msg, _ = toolCallsOf(t, m)
	thanks, _ = msg["content"].(string)
	return reply, thanks
}

func TestRealClaudeClientToolsOverAPI(t *testing.T) {
	bin := realCLI(t, "claude")
	t.Setenv("HOME", t.TempDir())
	fake := fakemodel.New(weatherModel)
	defer fake.Close()
	e := newEnv(t, nil)
	e.srv.Providers.Use(provider.NameClaude, &provider.Claude{Binary: bin, SettingsDir: filepath.Join(e.dir, "settings"),
		ExtraEnv: map[string]string{"ANTHROPIC_API_KEY": "sk-ant-fake", "ANTHROPIC_BASE_URL": fake.URL,
			"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1", "DISABLE_AUTOUPDATER": "1"}})
	reply, thanks := toolConversation(t, e, "claude-code")
	if reply != "The tool said: sunny in Paris" {
		t.Errorf("reply %q", reply)
	}
	// Claude Code resumed its own session, which holds the tool call.
	if !strings.Contains(thanks, "sunny in Paris") {
		t.Errorf("third turn did not resume the session: %q", thanks)
	}
}

func TestRealCodexClientToolsOverAPI(t *testing.T) {
	bin := realCLI(t, "codex")
	fake := fakemodel.New(weatherModel)
	defer fake.Close()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home folder")
	}
	settings, err := os.MkdirTemp(home, ".agid-test-") // Codex refuses settings under /tmp
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { os.RemoveAll(settings) })
	cfg := fmt.Sprintf("model = \"gpt-fake\"\nmodel_provider = \"fake\"\n\n[model_providers.fake]\nname = \"fake\"\nbase_url = %q\nwire_api = \"responses\"\nenv_key = \"FAKE_API_KEY\"\n", fake.URL+"/v1")
	if err := os.WriteFile(filepath.Join(settings, "config.toml"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	e := newEnv(t, func(c *config.Config) { c.Codex.Enabled = true })
	e.srv.Providers.Use(provider.NameCodex, &provider.Codex{Binary: bin, SettingsDir: settings,
		ExtraEnv: map[string]string{"FAKE_API_KEY": "fake"}})
	reply, thanks := toolConversation(t, e, "codex")
	if reply != "The tool said: sunny in Paris" {
		t.Errorf("reply %q", reply)
	}
	// Codex starts a new thread for each turn with client tools, with the
	// whole conversation folded in, so the result is still there.
	if !strings.Contains(thanks, "You're welcome") {
		t.Errorf("third turn: %q", thanks)
	}
	var sawFolded bool
	for _, r := range fake.Requests() {
		if strings.Contains(r.User, "Thanks") && strings.Contains(r.User, "sunny in Paris") {
			sawFolded = true
		}
	}
	if !sawFolded {
		t.Errorf("the third turn's prompt did not carry the earlier tool result")
	}
}
