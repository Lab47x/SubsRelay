package provider

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/chatgpt"
	"github.com/lab47x/agenticid/internal/config"
)

// fakeGPT stands in for OpenAI: the token endpoint, the model list and the
// Responses API, which answers with the events a test scripts.
type fakeGPT struct {
	t   *testing.T
	srv *httptest.Server

	mu        sync.Mutex
	access    string // the access token the API accepts
	refreshes int
	refuse    int // refuse this many more requests with 401 before checking the token
	requests  []map[string]any
	modelHits int
	// answer writes the Responses answer for one request.
	answer func(w http.ResponseWriter)
}

func newFakeGPT(t *testing.T) *fakeGPT {
	f := &fakeGPT{t: t, access: "at-1"}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeGPT) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Path == "/token" {
		r.ParseForm()
		if r.Form.Get("grant_type") != "refresh_token" || r.Form.Get("client_id") != "oaiapp_test" || r.Form.Get("resource") != chatgpt.Resource {
			http.Error(w, `{"error":"invalid_request"}`, 400)
			return
		}
		f.refreshes++
		f.access = fmt.Sprintf("at-%d", f.refreshes+1)
		json.NewEncoder(w).Encode(map[string]any{"access_token": f.access, "refresh_token": fmt.Sprintf("rt-%d", f.refreshes+1), "expires_in": 3600, "token_type": "Bearer"})
		return
	}
	if f.refuse > 0 || r.Header.Get("Authorization") != "Bearer "+f.access {
		if f.refuse > 0 {
			f.refuse--
		}
		w.WriteHeader(401)
		io.WriteString(w, `{"error":{"code":"invalid_api_key","message":"token expired"}}`)
		return
	}
	switch r.URL.Path {
	case "/v1/models":
		f.modelHits++
		io.WriteString(w, `{"models":[{"slug":"gpt-5.5","visibility":"list"},{"slug":"gpt-5.5-mini","visibility":"list"},{"slug":"internal-x","visibility":"hide"}]}`)
	case "/v1/responses":
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			f.t.Errorf("request body: %v", err)
		}
		f.requests = append(f.requests, body)
		f.answer(w)
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeGPT) lastRequest() map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		f.t.Fatal("no Responses request was sent")
	}
	return f.requests[len(f.requests)-1]
}

// events writes a Responses event stream.
func events(evs ...string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, e := range evs {
			var v struct {
				Type string `json:"type"`
			}
			json.Unmarshal([]byte(e), &v)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", v.Type, e)
		}
	}
}

// signedIn saves a sign-in in a temporary data folder and returns a
// ChatGPT provider that uses it against f.
func (f *fakeGPT) provider(t *testing.T) *ChatGPT {
	store := &chatgpt.Store{Dir: t.TempDir()}
	err := store.Save(&chatgpt.Credential{Email: "owner@example.com", Subject: "user-1", ClientID: "oaiapp_test", HostID: "urn:uuid:test",
		AccessToken: "at-1", RefreshToken: "rt-1", ExpiresIn: 3600, SavedAt: time.Now().UTC(), Scopes: strings.Fields(chatgpt.Scopes)})
	if err != nil {
		t.Fatal(err)
	}
	sess := &chatgpt.Session{Store: store, Endpoints: chatgpt.Endpoints{Token: f.srv.URL + "/token"}}
	return &ChatGPT{Session: sess, BaseURL: f.srv.URL + "/v1"}
}

func forward(t *testing.T, c *ChatGPT, body string) (ForwardResult, *httptest.ResponseRecorder) {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	res := c.Forward(context.Background(), rec, m, "gpt-5.5")
	return res, rec
}

// sseChunks reads a streamed chat completion.
func sseChunks(t *testing.T, body string) (chunks []map[string]any, done bool) {
	t.Helper()
	sc := bufio.NewScanner(strings.NewReader(body))
	for sc.Scan() {
		data, ok := strings.CutPrefix(sc.Text(), "data: ")
		if !ok {
			continue
		}
		if data == "[DONE]" {
			done = true
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(data), &m); err != nil {
			t.Fatalf("bad chunk %q: %v", data, err)
		}
		chunks = append(chunks, m)
	}
	return chunks, done
}

func TestChatGPTRequestFollowsPlanRules(t *testing.T) {
	f := newFakeGPT(t)
	f.answer = events(`{"type":"response.output_text.delta","delta":"ok"}`, `{"type":"response.completed","response":{"status":"completed"}}`)
	c := f.provider(t)
	res, _ := forward(t, c, `{
		"model": "chatgpt/gpt-5.5",
		"messages": [
			{"role": "system", "content": "Be brief."},
			{"role": "developer", "content": [{"type": "text", "text": "Use tools."}]},
			{"role": "user", "content": [{"type": "text", "text": "Weather?"}, {"type": "image_url", "image_url": {"url": "data:image/png;base64,AAAA"}}]},
			{"role": "assistant", "content": null, "tool_calls": [{"id": "call_1", "type": "function", "function": {"name": "weather", "arguments": "{\"city\":\"Oslo\"}"}}]},
			{"role": "tool", "tool_call_id": "call_1", "content": "3 C"}
		],
		"tools": [{"type": "function", "function": {"name": "weather", "description": "Get weather", "parameters": {"type": "object"}}}],
		"tool_choice": "auto",
		"temperature": 0.2, "top_p": 0.9, "max_tokens": 100, "max_completion_tokens": 100, "user": "u1", "metadata": {"a": "b"},
		"reasoning_effort": "low",
		"response_format": {"type": "json_object"}
	}`)
	if res.ErrType != "" {
		t.Fatalf("forward failed: %+v", res)
	}
	req := f.lastRequest()
	if req["model"] != "gpt-5.5" || req["store"] != false || req["stream"] != true {
		t.Errorf("model/store/stream = %v %v %v", req["model"], req["store"], req["stream"])
	}
	for _, k := range []string{"temperature", "top_p", "max_tokens", "max_completion_tokens", "max_output_tokens", "user", "metadata", "messages", "previous_response_id"} {
		if _, ok := req[k]; ok {
			t.Errorf("request carries %q, which a ChatGPT plan refuses or does not know", k)
		}
	}
	if req["instructions"] != "Be brief.\n\nUse tools." {
		t.Errorf("instructions = %q", req["instructions"])
	}
	input, _ := json.Marshal(req["input"])
	for _, want := range []string{
		`{"content":[{"text":"Weather?","type":"input_text"},{"image_url":"data:image/png;base64,AAAA","type":"input_image"}],"role":"user","type":"message"}`,
		`{"arguments":"{\"city\":\"Oslo\"}","call_id":"call_1","name":"weather","namespace":"client","type":"function_call"}`,
		`{"call_id":"call_1","output":"3 C","type":"function_call_output"}`,
	} {
		if !strings.Contains(string(input), want) {
			t.Errorf("input lacks %s\ninput: %s", want, input)
		}
	}
	if strings.Contains(string(input), `"system"`) {
		t.Errorf("input has a system item: %s", input)
	}
	tools, _ := json.Marshal(req["tools"])
	if want := `[{"description":"Tools of the application that sent this request.","name":"client","tools":[{"description":"Get weather","name":"weather","parameters":{"type":"object"},"type":"function"}],"type":"namespace"}]`; string(tools) != want {
		t.Errorf("tools = %s", tools)
	}
	if req["tool_choice"] != "auto" {
		t.Errorf("tool_choice = %v", req["tool_choice"])
	}
	if r, _ := json.Marshal(req["reasoning"]); string(r) != `{"effort":"low"}` {
		t.Errorf("reasoning = %s", r)
	}
	if tx, _ := json.Marshal(req["text"]); string(tx) != `{"format":{"type":"json_object"}}` {
		t.Errorf("text = %s", tx)
	}
}

func TestChatGPTRefusesWhatAPlanCannotTake(t *testing.T) {
	f := newFakeGPT(t)
	c := f.provider(t)
	for name, body := range map[string]string{
		"hosted tool": `{"messages":[{"role":"user","content":"hi"}],"tools":[{"type":"web_search"}]}`,
		"audio part":  `{"messages":[{"role":"user","content":[{"type":"input_audio","input_audio":{"data":"AA","format":"wav"}}]}]}`,
		"odd role":    `{"messages":[{"role":"function","content":"hi"}]}`,
	} {
		res, _ := forward(t, c, body)
		if res.Status != 400 || res.ErrType != "invalid_request_error" {
			t.Errorf("%s: got %d %s %q, want a 400", name, res.Status, res.ErrType, res.ErrMsg)
		}
	}
	if len(f.requests) != 0 {
		t.Errorf("%d requests reached OpenAI", len(f.requests))
	}
}

func TestChatGPTText(t *testing.T) {
	f := newFakeGPT(t)
	f.answer = events(
		`{"type":"response.created","response":{"status":"in_progress"}}`,
		`{"type":"response.output_item.added","item":{"type":"message","id":"msg_1"}}`,
		`{"type":"response.output_text.delta","item_id":"msg_1","delta":"Hello"}`,
		`{"type":"response.output_text.delta","item_id":"msg_1","delta":", Owner"}`,
		`{"type":"response.completed","response":{"status":"completed","usage":{"input_tokens":12,"output_tokens":3,"total_tokens":15,"input_tokens_details":{"cached_tokens":4}}}}`,
	)
	c := f.provider(t)

	t.Run("whole answer", func(t *testing.T) {
		res, rec := forward(t, c, `{"model":"chatgpt/gpt-5.5","messages":[{"role":"user","content":"hi"}]}`)
		if res.Status != 200 || res.Response != "Hello, Owner" {
			t.Fatalf("result = %+v", res)
		}
		if res.Usage.InputTokens != 12 || res.Usage.OutputTokens != 3 || res.Usage.CachedTokens != 4 || res.Usage.CostUSD != 0 {
			t.Errorf("usage = %+v", res.Usage)
		}
		var out struct {
			Object  string `json:"object"`
			Model   string `json:"model"`
			Choices []struct {
				Message struct {
					Role    string `json:"role"`
					Content string `json:"content"`
				} `json:"message"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Usage struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
				TotalTokens      int `json:"total_tokens"`
			} `json:"usage"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("%v: %s", err, rec.Body)
		}
		if out.Object != "chat.completion" || out.Model != "chatgpt/gpt-5.5" || len(out.Choices) != 1 ||
			out.Choices[0].Message.Content != "Hello, Owner" || out.Choices[0].FinishReason != "stop" {
			t.Errorf("answer = %s", rec.Body)
		}
		if out.Usage.PromptTokens != 12 || out.Usage.CompletionTokens != 3 || out.Usage.TotalTokens != 15 {
			t.Errorf("usage = %+v", out.Usage)
		}
	})

	t.Run("streamed", func(t *testing.T) {
		res, rec := forward(t, c, `{"model":"chatgpt/gpt-5.5","stream":true,"stream_options":{"include_usage":true},"messages":[{"role":"user","content":"hi"}]}`)
		// Windows' clock can read a zero first-token time for this fast fake.
		if res.Status != 200 || res.Response != "Hello, Owner" || (runtime.GOOS != "windows" && res.TTFT == 0) {
			t.Fatalf("result = %+v", res)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "text/event-stream" {
			t.Errorf("content type %q", ct)
		}
		chunks, done := sseChunks(t, rec.Body.String())
		if !done {
			t.Error("no [DONE]")
		}
		var text strings.Builder
		var finish any
		var usage map[string]any
		for _, ch := range chunks {
			if ch["object"] != "chat.completion.chunk" || ch["model"] != "chatgpt/gpt-5.5" {
				t.Errorf("chunk %v", ch)
			}
			if u, ok := ch["usage"].(map[string]any); ok {
				usage = u
			}
			for _, c := range ch["choices"].([]any) {
				c := c.(map[string]any)
				if s, ok := c["delta"].(map[string]any)["content"].(string); ok {
					text.WriteString(s)
				}
				if c["finish_reason"] != nil {
					finish = c["finish_reason"]
				}
			}
		}
		if text.String() != "Hello, Owner" || finish != "stop" {
			t.Errorf("streamed %q, finish %v", text.String(), finish)
		}
		if usage == nil || usage["prompt_tokens"] != float64(12) {
			t.Errorf("usage chunk = %v", usage)
		}
	})
}

func TestChatGPTToolCalls(t *testing.T) {
	f := newFakeGPT(t)
	f.answer = events(
		`{"type":"response.output_item.added","item":{"type":"function_call","id":"fc_1","call_id":"call_a","name":"weather","namespace":"client","arguments":""}}`,
		`{"type":"response.function_call_arguments.delta","item_id":"fc_1","delta":"{\"city\":"}`,
		`{"type":"response.function_call_arguments.delta","item_id":"fc_1","delta":"\"Oslo\"}"}`,
		`{"type":"response.output_item.done","item":{"type":"function_call","id":"fc_1","call_id":"call_a","name":"weather","namespace":"client","arguments":"{\"city\":\"Oslo\"}"}}`,
		// A second call whose arguments come whole, its name spelled with the namespace.
		`{"type":"response.output_item.done","item":{"type":"function_call","id":"fc_2","call_id":"call_b","name":"client.time","arguments":"{}"}}`,
		`{"type":"response.completed","response":{"status":"completed"}}`,
	)
	c := f.provider(t)
	body := `{"model":"chatgpt/gpt-5.5","messages":[{"role":"user","content":"weather and time?"}],"tools":[{"type":"function","function":{"name":"weather"}},{"type":"function","function":{"name":"time"}}]}`

	t.Run("whole answer", func(t *testing.T) {
		res, rec := forward(t, c, body)
		if res.Status != 200 {
			t.Fatalf("result = %+v", res)
		}
		var out struct {
			Choices []struct {
				Message struct {
					Content   *string `json:"content"`
					ToolCalls []struct {
						ID       string `json:"id"`
						Type     string `json:"type"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"message"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		ch := out.Choices[0]
		if ch.FinishReason != "tool_calls" || ch.Message.Content != nil || len(ch.Message.ToolCalls) != 2 {
			t.Fatalf("answer = %s", rec.Body)
		}
		a, b := ch.Message.ToolCalls[0], ch.Message.ToolCalls[1]
		if a.ID != "call_a" || a.Type != "function" || a.Function.Name != "weather" || a.Function.Arguments != `{"city":"Oslo"}` {
			t.Errorf("first call = %+v", a)
		}
		if b.ID != "call_b" || b.Function.Name != "time" || b.Function.Arguments != "{}" {
			t.Errorf("second call = %+v", b)
		}
	})

	t.Run("streamed", func(t *testing.T) {
		res, rec := forward(t, c, strings.Replace(body, `"messages"`, `"stream":true,"messages"`, 1))
		if res.Status != 200 {
			t.Fatalf("result = %+v", res)
		}
		chunks, _ := sseChunks(t, rec.Body.String())
		args := map[float64]string{}
		names := map[float64]string{}
		ids := map[float64]string{}
		var finish any
		for _, ch := range chunks {
			for _, c := range ch["choices"].([]any) {
				c := c.(map[string]any)
				if c["finish_reason"] != nil {
					finish = c["finish_reason"]
				}
				calls, _ := c["delta"].(map[string]any)["tool_calls"].([]any)
				for _, tc := range calls {
					tc := tc.(map[string]any)
					i := tc["index"].(float64)
					if id, ok := tc["id"].(string); ok {
						ids[i] = id
					}
					fn := tc["function"].(map[string]any)
					if n, ok := fn["name"].(string); ok {
						names[i] = n
					}
					args[i] += fn["arguments"].(string)
				}
			}
		}
		if ids[0] != "call_a" || names[0] != "weather" || args[0] != `{"city":"Oslo"}` {
			t.Errorf("call 0: %s %s %s", ids[0], names[0], args[0])
		}
		if ids[1] != "call_b" || names[1] != "time" || args[1] != "{}" {
			t.Errorf("call 1: %s %s %s", ids[1], names[1], args[1])
		}
		if finish != "tool_calls" {
			t.Errorf("finish = %v", finish)
		}
	})
}

func TestChatGPTFailures(t *testing.T) {
	cases := []struct {
		name       string
		status     int
		body       string
		wantStatus int
		wantType   string
		wantMsg    string
	}{
		{"usage limit", 429, `{"error":{"code":"subscription_sharing_usage_limit_exceeded","message":"limit"}}`, 429, "rate_limit", "usage limit"},
		{"not eligible", 403, `{"error":{"code":"subscription_sharing_user_not_eligible","message":"no"}}`, 403, "permission_denied", "Plus or Pro"},
		{"unsupported", 400, `{"error":{"code":"subscription_sharing_unsupported_capability","message":"Not here","param":"tools[0]"}}`, 400, "invalid_request_error", "tools[0]"},
		{"admission", 503, `{"detail":"busy"}`, 503, "provider_error", "busy"},
		{"unknown model", 404, `{"error":{"code":"model_not_found","message":"no such model"}}`, 404, "model_not_found", "no such model"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeGPT(t)
			f.answer = func(w http.ResponseWriter) {
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}
			res, rec := forward(t, f.provider(t), `{"stream":true,"messages":[{"role":"user","content":"hi"}]}`)
			if res.Status != tc.wantStatus || res.ErrType != tc.wantType || !strings.Contains(res.ErrMsg, tc.wantMsg) {
				t.Errorf("got %d %s %q", res.Status, res.ErrType, res.ErrMsg)
			}
			if rec.Body.Len() != 0 {
				t.Errorf("a failure before the answer wrote %q", rec.Body)
			}
		})
	}

	t.Run("failed before any output", func(t *testing.T) {
		f := newFakeGPT(t)
		f.answer = events(`{"type":"response.failed","response":{"status":"failed","error":{"code":"server_error","message":"boom"}}}`)
		res, rec := forward(t, f.provider(t), `{"stream":true,"messages":[{"role":"user","content":"hi"}]}`)
		if res.Status != 502 || !strings.Contains(res.ErrMsg, "boom") || rec.Body.Len() != 0 {
			t.Errorf("got %+v, body %q", res, rec.Body)
		}
	})

	t.Run("failed after output", func(t *testing.T) {
		f := newFakeGPT(t)
		f.answer = events(`{"type":"response.output_text.delta","delta":"Hel"}`, `{"type":"error","code":"subscription_sharing_usage_limit_exceeded","message":"limit"}`)
		res, rec := forward(t, f.provider(t), `{"stream":true,"messages":[{"role":"user","content":"hi"}]}`)
		if res.Status != 429 || res.ErrType != "" || res.Response != "Hel" {
			t.Errorf("result = %+v", res)
		}
		chunks, done := sseChunks(t, rec.Body.String())
		last := chunks[len(chunks)-1]
		if e, ok := last["error"].(map[string]any); !ok || e["type"] != "rate_limit" || !done {
			t.Errorf("stream did not end with the error: %s", rec.Body)
		}
	})

	t.Run("stream cut off", func(t *testing.T) {
		f := newFakeGPT(t)
		f.answer = events(`{"type":"response.output_text.delta","delta":"Hel"}`)
		res, _ := forward(t, f.provider(t), `{"messages":[{"role":"user","content":"hi"}]}`)
		if res.Status != 502 || !strings.Contains(res.ErrMsg, "ended early") {
			t.Errorf("result = %+v", res)
		}
	})

	t.Run("cut short", func(t *testing.T) {
		f := newFakeGPT(t)
		f.answer = events(`{"type":"response.output_text.delta","delta":"Hel"}`, `{"type":"response.incomplete","response":{"status":"incomplete","incomplete_details":{"reason":"max_output_tokens"}}}`)
		_, rec := forward(t, f.provider(t), `{"messages":[{"role":"user","content":"hi"}]}`)
		if !strings.Contains(rec.Body.String(), `"finish_reason":"length"`) {
			t.Errorf("answer = %s", rec.Body)
		}
	})
}

func TestChatGPTRefreshesARefusedToken(t *testing.T) {
	f := newFakeGPT(t)
	f.answer = events(`{"type":"response.output_text.delta","delta":"ok"}`, `{"type":"response.completed","response":{}}`)
	c := f.provider(t)
	f.access = "at-revoked" // OpenAI no longer takes at-1
	res, _ := forward(t, c, `{"messages":[{"role":"user","content":"hi"}]}`)
	if res.Status != 200 || res.Response != "ok" || f.refreshes != 1 {
		t.Fatalf("result %+v after %d refreshes", res, f.refreshes)
	}
	cred, _ := c.Session.Credential()
	if cred.AccessToken != "at-2" || cred.RefreshToken != "rt-2" {
		t.Errorf("saved tokens %s %s", cred.AccessToken, cred.RefreshToken)
	}

	// Refused again right after a refresh: no second refresh in one request.
	f.refuse = 2
	res, _ = forward(t, c, `{"messages":[{"role":"user","content":"hi"}]}`)
	if res.Status != 401 || res.ErrType != "auth_error" || f.refreshes != 2 {
		t.Errorf("result %+v after %d refreshes", res, f.refreshes)
	}
}

func TestChatGPTSignedOut(t *testing.T) {
	f := newFakeGPT(t)
	c := &ChatGPT{Session: &chatgpt.Session{Store: &chatgpt.Store{Dir: t.TempDir()}}, BaseURL: f.srv.URL + "/v1"}
	res, _ := forward(t, c, `{"messages":[{"role":"user","content":"hi"}]}`)
	if res.Status != 401 || !strings.Contains(res.ErrMsg, "agid login chatgpt") {
		t.Errorf("result = %+v", res)
	}
	if st := c.Check(context.Background()); st.Ready || st.SignedIn || !strings.Contains(st.Detail, "agid login chatgpt") {
		t.Errorf("check = %+v", st)
	}
}

func TestChatGPTModels(t *testing.T) {
	f := newFakeGPT(t)
	c := f.provider(t)
	got := c.Offered(context.Background())
	if strings.Join(got, ",") != "gpt-5.5,gpt-5.5-mini" {
		t.Errorf("offered %v", got)
	}
	st := c.Check(context.Background())
	if !st.Ready || st.Detail != "signed in as owner@example.com, 2 models" {
		t.Errorf("check = %+v", st)
	}
	if f.modelHits != 1 {
		t.Errorf("the model list was asked %d times, want once (cached)", f.modelHits)
	}
	c.Models = []string{"gpt-5.5"}
	if got := c.Offered(context.Background()); strings.Join(got, ",") != "gpt-5.5" {
		t.Errorf("configured list: offered %v", got)
	}
}

func TestRegistryChatGPT(t *testing.T) {
	f := newFakeGPT(t)
	t.Setenv("AGID_HOME", t.TempDir())
	cfg := config.Default()
	cfg.ChatGPT.Enabled = true
	reg := NewRegistry(cfg, nil)
	if reg.ChatGPT() == nil {
		t.Fatal("ChatGPT is on but the registry has no provider")
	}
	reg.UseChatGPT(f.provider(t))
	m, ok := reg.Resolve("chatgpt/gpt-5.5")
	if !ok || m.Provider != NameChatGPT || m.Sub != "gpt-5.5" {
		t.Errorf("resolve = %+v %v", m, ok)
	}
	if _, ok := reg.Resolve("chatgpt/"); ok {
		t.Error("chatgpt/ resolved")
	}
	ids := []string{}
	for _, m := range reg.Models() {
		if m.Provider == NameChatGPT {
			ids = append(ids, m.ID)
		}
	}
	if strings.Join(ids, ",") != "chatgpt/gpt-5.5,chatgpt/gpt-5.5-mini" {
		t.Errorf("models %v", ids)
	}
	reg.ChatGPT().Models = []string{"gpt-5.5"}
	if _, ok := reg.Resolve("chatgpt/gpt-5.5-mini"); ok {
		t.Error("a model outside the configured list resolved")
	}

	cfg.ChatGPT.Enabled = false
	off := NewRegistry(cfg, nil)
	if _, ok := off.Resolve("chatgpt/gpt-5.5"); ok {
		t.Error("chatgpt model resolved while ChatGPT is off")
	}
	for _, st := range off.Status(context.Background()) {
		if st.Name == NameChatGPT && (st.Enabled || !strings.Contains(st.Detail, "agid login chatgpt")) {
			t.Errorf("status while off = %+v", st)
		}
	}
}
