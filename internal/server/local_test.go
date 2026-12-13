package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/keys"
	"github.com/lab47x/agenticid/internal/provider"
	"github.com/lab47x/agenticid/internal/store"
)

// fakeLocalServer is an OpenAI-compatible model server, like Ollama's
// /v1 API, that records the chat requests it gets.
type fakeLocalServer struct {
	*httptest.Server
	mu    sync.Mutex
	got   []map[string]any
	auths []string
}

func newFakeLocal(t *testing.T, models ...string) *fakeLocalServer {
	f := &fakeLocalServer{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			var data []map[string]any
			for _, m := range models {
				data = append(data, map[string]any{"id": m, "object": "model"})
			}
			json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": data})
		case "/v1/chat/completions":
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body)
			f.mu.Lock()
			f.got = append(f.got, body)
			f.auths = append(f.auths, r.Header.Get("Authorization"))
			f.mu.Unlock()
			if body["model"] == "missing" {
				w.WriteHeader(404)
				io.WriteString(w, `{"error":{"message":"model \"missing\" not found, try pulling it first"}}`)
				return
			}
			if body["stream"] == true {
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, `data: {"id":"c","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"Hi "}}]}`+"\n\n")
				io.WriteString(w, `data: {"id":"c","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":"there"},"finish_reason":"stop"}]}`+"\n\n")
				io.WriteString(w, "data: [DONE]\n\n")
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"id": "c", "object": "chat.completion",
				"choices": []any{map[string]any{"index": 0, "finish_reason": "tool_calls", "message": map[string]any{"role": "assistant", "content": nil,
					"tool_calls": []any{map[string]any{"id": "call_1", "type": "function", "function": map[string]any{"name": "get_weather", "arguments": `{"city":"Paris"}`}}}}}},
				"usage": map[string]any{"prompt_tokens": 12, "completion_tokens": 5}})
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeLocalServer) last() (map[string]any, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.got[len(f.got)-1], f.auths[len(f.auths)-1]
}

// localEnv is a test server with two Local model sources: ollama, which
// offers whatever it lists, and lab, limited to one model and needing a key.
func localEnv(t *testing.T) (*env, *fakeLocalServer, *fakeLocalServer) {
	ollama := newFakeLocal(t, "qwen3:8b", "llama3.2")
	lab := newFakeLocal(t, "big", "small")
	e := newEnv(t, func(c *config.Config) {
		c.Local = []config.LocalSource{
			{Name: "ollama", BaseURL: ollama.URL + "/v1"},
			{Name: "lab", BaseURL: lab.URL + "/v1", Models: []string{"small"}},
		}
	})
	e.srv.Providers = provider.NewRegistry(e.srv.Cfg, &config.Secrets{OpenRouterKey: "or-key", SourceKeys: map[string]string{"lab": "lab-key"}})
	return e, ollama, lab
}

func TestLocalModelsListed(t *testing.T) {
	e, _, _ := localEnv(t)
	m := decode(t, e.do("GET", "/v1/models", e.key, nil, nil))
	var ids []string
	for _, d := range m["data"].([]any) {
		ids = append(ids, d.(map[string]any)["id"].(string))
	}
	got := strings.Join(ids, " ")
	for _, want := range []string{"ollama/llama3.2", "ollama/qwen3:8b", "lab/small"} {
		if !strings.Contains(got, want) {
			t.Errorf("models %q miss %s", got, want)
		}
	}
	if strings.Contains(got, "lab/big") {
		t.Errorf("models %q list a model the config leaves out", got)
	}
}

func TestLocalModelChat(t *testing.T) {
	e, ollama, lab := localEnv(t)
	tools := []any{map[string]any{"type": "function", "function": map[string]any{"name": "get_weather", "parameters": map[string]any{"type": "object"}}}}
	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "ollama/qwen3:8b", "messages": msgs("user", "Weather?"), "tools": tools, "temperature": 0.2,
		"metadata": map[string]any{"session_id": "x"}}, nil)
	m := decode(t, r)
	if r.StatusCode != 200 {
		t.Fatalf("chat: %d %v", r.StatusCode, m)
	}
	call := m["choices"].([]any)[0].(map[string]any)["message"].(map[string]any)["tool_calls"].([]any)[0].(map[string]any)
	if call["function"].(map[string]any)["name"] != "get_weather" {
		t.Fatalf("tool call not passed back: %v", m)
	}
	body, auth := ollama.last()
	if body["model"] != "qwen3:8b" || body["temperature"] != 0.2 || body["tools"] == nil || body["metadata"] != nil || body["usage"] != nil || auth != "" {
		t.Fatalf("ollama got %v with auth %q", body, auth)
	}
	rows, _ := e.store.Logs(store.LogFilter{Limit: 1})
	if rows[0].Provider != "ollama" || rows[0].Model != "ollama/qwen3:8b" || rows[0].InputTokens != 12 || rows[0].OutputTokens != 5 || rows[0].CostUSD != 0 {
		t.Fatalf("logged %+v", rows[0])
	}

	// Streaming passes through.
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": "lab/small", "stream": true, "messages": msgs("user", "hi")}, nil)
	defer r.Body.Close()
	raw, _ := io.ReadAll(r.Body)
	if r.StatusCode != 200 || !strings.Contains(string(raw), `"content":"Hi "`) || !strings.HasSuffix(string(raw), "data: [DONE]\n\n") {
		t.Fatalf("stream: %d %q", r.StatusCode, raw)
	}
	if _, auth := lab.last(); auth != "Bearer lab-key" {
		t.Fatalf("lab got auth %q", auth)
	}

	for _, c := range []struct {
		model string
		code  int
	}{
		{"lab/big", 404},        // left out by the config
		{"ollama/missing", 404}, // the server does not have it
	} {
		r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": c.model, "messages": msgs("user", "hi")}, nil)
		if m := decode(t, r); r.StatusCode != c.code {
			t.Errorf("%s: %d %v, want %d", c.model, r.StatusCode, m, c.code)
		}
	}

	ollama.Close()
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": "ollama/qwen3:8b", "messages": msgs("user", "hi")}, nil)
	if m := decode(t, r); r.StatusCode != 502 || !strings.Contains(m["error"].(map[string]any)["message"].(string), "ollama") {
		t.Fatalf("source down: %d %v", r.StatusCode, m)
	}
}

func TestLocalModelsNeedProfile(t *testing.T) {
	e, _, _ := localEnv(t)
	chatOnly, _, err := e.srv.Keys.Issue("bot", "chat-only", 0, keys.Local)
	if err != nil {
		t.Fatal(err)
	}
	r := e.do("POST", "/v1/chat/completions", chatOnly, map[string]any{"model": "ollama/qwen3:8b", "messages": msgs("user", "hi")}, nil)
	if decode(t, r); r.StatusCode != 403 {
		t.Fatalf("chat-only key on a local model: %d, want 403", r.StatusCode)
	}
}
