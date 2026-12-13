package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/chatgpt"
	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/keys"
	"github.com/lab47x/agenticid/internal/provider"
	"github.com/lab47x/agenticid/internal/store"
)

// chatgptEnv is a test server whose ChatGPT plan provider talks to a fake
// Responses API that answers every request with a tool call.
func chatgptEnv(t *testing.T) (*env, *[]map[string]any) {
	t.Setenv("AGID_HOME", t.TempDir())
	var mu sync.Mutex
	var got []map[string]any
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer at-1" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/v1/models":
			io.WriteString(w, `{"models":[{"slug":"gpt-5.5","visibility":"list"}]}`)
		case "/v1/responses":
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			got = append(got, body)
			mu.Unlock()
			w.Header().Set("Content-Type", "text/event-stream")
			for _, e := range []string{
				`{"type":"response.output_item.done","item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"get_weather","namespace":"client","arguments":"{\"city\":\"Paris\"}"}}`,
				`{"type":"response.completed","response":{"usage":{"input_tokens":20,"output_tokens":7}}}`,
			} {
				io.WriteString(w, "data: "+e+"\n\n")
			}
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(api.Close)
	e := newEnv(t, func(c *config.Config) { c.ChatGPT.Enabled = true })
	st := &chatgpt.Store{Dir: t.TempDir()}
	if err := st.Save(&chatgpt.Credential{Email: "owner@example.com", ClientID: "oaiapp_test", HostID: "urn:uuid:test",
		AccessToken: "at-1", RefreshToken: "rt-1", ExpiresIn: 3600, SavedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	e.srv.Providers.UseChatGPT(&provider.ChatGPT{Session: &chatgpt.Session{Store: st}, BaseURL: api.URL + "/v1"})
	return e, &got
}

func TestChatGPTModelChat(t *testing.T) {
	e, got := chatgptEnv(t)
	m := decode(t, e.do("GET", "/v1/models", e.key, nil, nil))
	listed := false
	for _, d := range m["data"].([]any) {
		listed = listed || d.(map[string]any)["id"] == "chatgpt/gpt-5.5"
	}
	if !listed {
		t.Errorf("models %v miss chatgpt/gpt-5.5", m)
	}

	tools := []any{map[string]any{"type": "function", "function": map[string]any{"name": "get_weather", "parameters": map[string]any{"type": "object"}}}}
	for _, key := range []string{e.key, mustIssue(t, e, "chat-only")} {
		r := e.do("POST", "/v1/chat/completions", key, map[string]any{
			"model": "chatgpt/gpt-5.5", "messages": msgs("user", "Weather?"), "tools": tools, "temperature": 0.2}, nil)
		m := decode(t, r)
		if r.StatusCode != 200 {
			t.Fatalf("chat: %d %v", r.StatusCode, m)
		}
		ch := m["choices"].([]any)[0].(map[string]any)
		call := ch["message"].(map[string]any)["tool_calls"].([]any)[0].(map[string]any)
		if ch["finish_reason"] != "tool_calls" || call["id"] != "call_1" || call["function"].(map[string]any)["name"] != "get_weather" {
			t.Fatalf("answer %v", m)
		}
	}
	body := (*got)[0]
	if body["model"] != "gpt-5.5" || body["temperature"] != nil || body["store"] != false || body["metadata"] != nil {
		t.Errorf("OpenAI got %v", body)
	}
	if !strings.Contains(toJSON(body["tools"]), `"type":"namespace"`) {
		t.Errorf("tools not in a namespace: %v", body["tools"])
	}
	rows, _ := e.store.Logs(store.LogFilter{Limit: 1})
	if rows[0].Provider != "chatgpt" || rows[0].Model != "chatgpt/gpt-5.5" || rows[0].InputTokens != 20 || rows[0].OutputTokens != 7 || rows[0].CostUSD != 0 {
		t.Fatalf("logged %+v", rows[0])
	}
}

func mustIssue(t *testing.T, e *env, profile string) string {
	t.Helper()
	full, _, err := e.srv.Keys.Issue(profile+"-key", profile, 0, keys.Local)
	if err != nil {
		t.Fatal(err)
	}
	return full
}

func toJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
