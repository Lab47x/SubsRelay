package server

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/dashboard"
	"github.com/lab47x/agenticid/internal/keys"
	"github.com/lab47x/agenticid/internal/policy"
	"github.com/lab47x/agenticid/internal/provider"
	"github.com/lab47x/agenticid/internal/store"
)

// fakeAgent is the test adapter at the provider seam: it records requests
// and replies with canned text.
type fakeAgent struct {
	mu      sync.Mutex
	reqs    []provider.Request
	block   chan struct{} // when set, runs wait for it to close
	started chan struct{} // when set, gets a value as each run starts
	// deltas and text, when set, replace the canned streamed text and the
	// final result text.
	deltas []string
	text   string
	checks int // Check calls, under mu
}

func (f *fakeAgent) Run(ctx context.Context, req provider.Request, emit func(provider.Event)) (*provider.Result, error) {
	f.mu.Lock()
	f.reqs = append(f.reqs, req)
	n := len(f.reqs)
	f.mu.Unlock()
	if f.started != nil {
		f.started <- struct{}{}
	}
	if f.block != nil {
		select {
		case <-f.block:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if strings.Contains(req.Prompt, "fail") {
		return nil, &provider.Error{Type: "auth_error", Message: "Not logged in"}
	}
	deltas, text := []string{"Hello ", "world"}, "Hello world"
	if f.deltas != nil {
		deltas, text = f.deltas, f.text
	}
	emit(provider.Event{Type: provider.EventTool, Text: "Read"})
	for _, d := range deltas {
		emit(provider.Event{Type: provider.EventDelta, Text: d})
	}
	return &provider.Result{Text: text, NativeID: "native-1", ToolCalls: 1,
		Usage: provider.Usage{InputTokens: 10, OutputTokens: 2, CostUSD: 0.1 * float64(n), Cumulative: true}}, nil
}

func (f *fakeAgent) Check(context.Context) provider.Readiness {
	f.mu.Lock()
	f.checks++
	f.mu.Unlock()
	return provider.Readiness{Version: "test", SignedIn: true, Ready: true}
}

// checked is how many times Check ran.
func (f *fakeAgent) checked() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.checks
}

func (f *fakeAgent) last() provider.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reqs[len(f.reqs)-1]
}

type env struct {
	t        *testing.T
	dir      string // temp folder holding the data folder and the workspace
	srv      *Server
	ts       *httptest.Server
	claude   *fakeAgent
	key      string
	store    *store.Store
	secret   []byte
	upstream *httptest.Server
}

func newEnv(t *testing.T, mutate func(*config.Config)) *env {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })

	upstream := httptest.NewServer(http.HandlerFunc(fakeOpenRouter))
	t.Cleanup(upstream.Close)

	cfg := config.Default()
	cfg.Workspace = filepath.Join(dir, "ws")
	cfg.Claude.Enabled = true
	cfg.OpenRouter.Enabled = true
	cfg.OpenRouter.BaseURL = upstream.URL
	cfg.OpenRouter.Models = []string{"google/gemini-2.5-pro"}
	if mutate != nil {
		mutate(cfg)
	}
	secret := []byte("0123456789abcdef0123456789abcdef")
	reg := provider.NewRegistry(cfg, &config.Secrets{OpenRouterKey: "or-key"})
	fa := &fakeAgent{}
	reg.Use(provider.NameClaude, fa)
	s := New(Options{Config: cfg, Store: st, Secret: secret, Policy: policy.New(cfg, filepath.Join(dir, ".agenticid")),
		Providers: reg, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	s.loginDelay = 0
	// The Host check uses the listen address, so listen first.
	ts := httptest.NewUnstartedServer(nil)
	cfg.Listen = ts.Listener.Addr().String()
	ts.Config.Handler = s.Handler()
	ts.Start()
	t.Cleanup(ts.Close)
	full, _, err := s.Keys.Issue("n8n", "readonly", 0, keys.Local)
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, dir: dir, srv: s, ts: ts, claude: fa, key: full, store: st, secret: secret, upstream: upstream}
}

func fakeOpenRouter(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer or-key" {
		w.WriteHeader(401)
		io.WriteString(w, `{"error":{"message":"bad key"}}`)
		return
	}
	var body map[string]any
	json.NewDecoder(r.Body).Decode(&body)
	if body["model"] != "google/gemini-2.5-pro" {
		w.WriteHeader(400)
		io.WriteString(w, `{"error":{"message":"wrong model"}}`)
		return
	}
	if body["stream"] == true {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, ": OPENROUTER PROCESSING\n\n")
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"Hi"}}]}`+"\n\n")
		io.WriteString(w, `data: {"choices":[{"delta":{}}],"usage":{"prompt_tokens":3,"completion_tokens":1,"cost":0.002}}`+"\n\n")
		io.WriteString(w, "data: [DONE]\n\n")
		return
	}
	io.WriteString(w, `{"id":"x","choices":[{"message":{"role":"assistant","content":"Hi"}}],"usage":{"prompt_tokens":3,"completion_tokens":1,"cost":0.002}}`)
}

func (e *env) do(method, path, key string, body any, hdr map[string]string) *http.Response {
	e.t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = strings.NewReader(string(b))
	}
	req, _ := http.NewRequest(method, e.ts.URL+path, r)
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	return resp
}

func decode(t *testing.T, resp *http.Response) map[string]any {
	t.Helper()
	defer resp.Body.Close()
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

func msgs(pairs ...string) []map[string]string {
	var out []map[string]string
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, map[string]string{"role": pairs[i], "content": pairs[i+1]})
	}
	return out
}

func TestAuth(t *testing.T) {
	e := newEnv(t, nil)
	if r := e.do("GET", "/v1/models", "", nil, nil); r.StatusCode != 401 {
		t.Fatalf("no key: %d", r.StatusCode)
	}
	if r := e.do("GET", "/v1/models", "agid_sk_AAAAAAAA_"+strings.Repeat("x", 43), nil, nil); r.StatusCode != 401 {
		t.Fatalf("unknown key: %d", r.StatusCode)
	}
	req, _ := http.NewRequest("GET", e.ts.URL+"/v1/models", nil)
	req.Header.Set("X-Api-Key", e.key)
	if r, _ := http.DefaultClient.Do(req); r.StatusCode != 200 {
		t.Fatalf("x-api-key: %d", r.StatusCode)
	}
	// A key whose profile was removed from config.toml is refused with 403.
	p := e.srv.Cfg.Profiles["readonly"]
	delete(e.srv.Cfg.Profiles, "readonly")
	if r := e.do("GET", "/v1/models", e.key, nil, nil); r.StatusCode != 403 {
		t.Fatalf("profile removed: %d", r.StatusCode)
	}
	e.srv.Cfg.Profiles["readonly"] = p
	id := strings.Split(strings.TrimPrefix(e.key, "agid_sk_"), "_")[0]
	e.srv.Keys.Revoke(id)
	if r := e.do("GET", "/v1/models", e.key, nil, nil); r.StatusCode != 401 {
		t.Fatalf("revoked key: %d", r.StatusCode)
	}
}

// TestDashboardKeys checks the dashboard's key routes and how they report
// the keyring's refusals. The key rules are tested in the keys package.
func TestDashboardKeys(t *testing.T) {
	e := newEnv(t, nil)
	e.store.AddLoginToken("tok", time.Minute)
	client := &http.Client{Jar: &cookieJar{m: map[string][]*http.Cookie{}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if r, err := client.Get(e.ts.URL + "/dashboard/login?token=tok"); err != nil || r.StatusCode != 302 {
		t.Fatalf("login: %v %v", err, r)
	}
	post := func(path, body string) (int, map[string]any) {
		req, _ := http.NewRequest("POST", e.ts.URL+"/dashboard/api/"+path, strings.NewReader(body))
		req.Header.Set("X-Agid-Dashboard", "1")
		r, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return r.StatusCode, decode(t, r)
	}
	if code, m := post("keys", `{"name":" ","profile":"readonly"}`); code != 400 || !strings.Contains(fmt.Sprint(m["error"]), "name") {
		t.Fatalf("blank name: %d %v", code, m)
	}
	if code, m := post("keys", `{"name":"x","profile":"admin"}`); code != 400 || !strings.Contains(fmt.Sprint(m["error"]), "unknown profile") {
		t.Fatalf("unknown profile: %d %v", code, m)
	}

	id := strings.Split(strings.TrimPrefix(e.key, "agid_sk_"), "_")[0]
	code, m := post("keys/"+id+"/rotate", "")
	newKey, _ := m["key"].(string)
	if code != 200 || !strings.HasPrefix(newKey, "agid_sk_") {
		t.Fatalf("rotate: %d %v", code, m)
	}
	if r := e.do("GET", "/v1/models", e.key, nil, nil); r.StatusCode != 401 {
		t.Fatalf("old key after rotate: %d", r.StatusCode)
	}
	if r := e.do("GET", "/v1/models", newKey, nil, nil); r.StatusCode != 200 {
		t.Fatalf("new key after rotate: %d", r.StatusCode)
	}
	if code, _ := post("keys/"+id+"/rotate", ""); code != 400 {
		t.Fatalf("rotate a revoked key: %d, want 400", code)
	}
	for _, path := range []string{"keys/nope/rotate", "keys/nope/revoke"} {
		if code, _ := post(path, ""); code != 404 {
			t.Fatalf("%s: %d, want 404", path, code)
		}
	}
}

func TestPickerPrefersNamedModels(t *testing.T) {
	for _, tc := range []struct {
		name           string
		allowed, codex []string
		want           string
	}{
		{"all providers", []string{"*"}, []string{"one", "two"}, "claude-code/sonnet,codex/one,codex/two,antigravity/example,openrouter/google/gemini-2.5-pro"},
		{"one named model", []string{"codex", "codex/two"}, []string{"one", "two"}, "codex/two"},
		{"legacy key", []string{"codex", "claude-code/*"}, []string{"one"}, "claude-code/sonnet,codex"},
		{"empty catalog", []string{"codex", "codex/*"}, nil, "codex"},
		{"no permitted fallback", []string{"codex/*"}, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, func(c *config.Config) {
				c.Claude.Models = []string{"sonnet"}
				c.Codex.Enabled, c.Codex.Models = true, tc.codex
				c.Antigravity.Enabled, c.Antigravity.Models = true, []string{"example"}
				p := c.Profiles["readonly"]
				p.Models = tc.allowed
				c.Profiles["readonly"] = p
			})
			codex := &fakeAgent{}
			e.srv.Providers.Use(provider.NameCodex, codex)
			e.srv.Providers.Use(provider.NameAntigravity, &fakeAgent{})
			res := decode(t, e.do("GET", "/v1/models", e.key, nil, nil))
			var ids []string
			for _, d := range res["data"].([]any) {
				ids = append(ids, d.(map[string]any)["id"].(string))
			}
			if got := strings.Join(ids, ","); got != tc.want {
				t.Fatalf("picker = %q, want %q", got, tc.want)
			}
			if tc.name == "all providers" {
				r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": "codex", "messages": msgs("user", "hi")}, nil)
				defer r.Body.Close()
				if r.StatusCode != 200 || codex.last().Model != "" {
					t.Fatal("direct codex requests must still select the CLI default")
				}
			}
		})
	}
}

func TestModelsFilteredByProfile(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		p := c.Profiles["readonly"]
		p.Models = []string{"openrouter/*", "claude-code/sonnet"}
		c.Profiles["readonly"] = p
	})
	m := decode(t, e.do("GET", "/v1/models", e.key, nil, nil))
	var ids []string
	for _, d := range m["data"].([]any) {
		ids = append(ids, d.(map[string]any)["id"].(string))
	}
	got := strings.Join(ids, ",")
	if got != "claude-code/sonnet,openrouter/google/gemini-2.5-pro" {
		t.Fatalf("models = %s", got)
	}
	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": "claude-code", "messages": msgs("user", "hi")}, nil)
	if r.StatusCode != 403 {
		t.Fatalf("disallowed model: %d", r.StatusCode)
	}
}

// TestChatSession checks how the HTTP layer drives a session turn: which
// session the client asked for, what reaches the agent, and what is
// returned and logged. The session rules themselves are tested through the
// session turn module in sessions_test.go.
func TestChatSession(t *testing.T) {
	e := newEnv(t, nil)
	post := func(body map[string]any, hdr map[string]string) (*http.Response, map[string]any) {
		r := e.do("POST", "/v1/chat/completions", e.key, body, hdr)
		return r, decode(t, r)
	}
	r, m := post(map[string]any{"model": "claude-code/opus", "messages": msgs("system", "Be brief.", "user", "hi")}, nil)
	sid := r.Header.Get("X-Agid-Session")
	content := m["choices"].([]any)[0].(map[string]any)["message"].(map[string]any)["content"]
	if r.StatusCode != 200 || content != "Hello world" || sid == "" || m["agid"].(map[string]any)["session_id"] != sid {
		t.Fatalf("status %d content %v session %q body %v", r.StatusCode, content, sid, m)
	}
	if first := e.claude.last(); first.Model != "opus" || first.System != "Be brief." || first.ResumeID != "" || first.Prompt != "hi" {
		t.Fatalf("first request = %+v", first)
	}

	// The client resends the full history: only the new message reaches the
	// agent, which resumes its own session.
	r, _ = post(map[string]any{"model": "claude-code/opus",
		"messages": msgs("system", "Be brief.", "user", "hi", "assistant", "Hello world", "user", "and again")}, nil)
	if second := e.claude.last(); r.Header.Get("X-Agid-Session") != sid || second.ResumeID != "native-1" || second.Prompt != "and again" {
		t.Fatalf("resent history: session %q request %+v", r.Header.Get("X-Agid-Session"), second)
	}

	// The client names the session in a header or in metadata, or asks for
	// a new one.
	for _, c := range []struct {
		body map[string]any
		hdr  map[string]string
		same bool
	}{
		{map[string]any{"messages": msgs("user", "x")}, map[string]string{"X-Agid-Session": sid}, true},
		{map[string]any{"messages": msgs("user", "x"), "metadata": map[string]any{"session_id": sid}}, nil, true},
		{map[string]any{"messages": msgs("user", "x")}, map[string]string{"X-Agid-Session": sid, "X-Agid-New-Session": "true"}, false},
	} {
		c.body["model"] = "claude-code/opus"
		r, _ = post(c.body, c.hdr)
		if got := r.Header.Get("X-Agid-Session") == sid; got != c.same {
			t.Errorf("%v %v: same session = %v", c.body, c.hdr, got)
		}
	}

	// The log holds each turn's own cost, not Claude's running total.
	rows, _ := e.store.Logs(store.LogFilter{Limit: 10})
	if len(rows) != 5 || rows[4].SessionID != sid || rows[4].CostUSD != 0.1 || rows[3].CostUSD < 0.0999 || rows[3].CostUSD > 0.1001 {
		t.Fatalf("logged %d rows: %+v", len(rows), rows)
	}
}

func TestChatStream(t *testing.T) {
	e := newEnv(t, nil)
	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "stream": true, "messages": msgs("user", "hi")}, map[string]string{"X-Agid-Events": "summary"})
	if ct := r.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content-type %q", ct)
	}
	defer r.Body.Close()
	var content, reasoning strings.Builder
	var sawDone, sawUsage bool
	sc := bufio.NewScanner(r.Body)
	for sc.Scan() {
		data, ok := strings.CutPrefix(sc.Text(), "data: ")
		if !ok {
			continue
		}
		if data == "[DONE]" {
			sawDone = true
			continue
		}
		var c chunk
		if err := json.Unmarshal([]byte(data), &c); err != nil {
			t.Fatalf("bad chunk %q", data)
		}
		if c.Object != "chat.completion.chunk" {
			t.Fatalf("object %q", c.Object)
		}
		if c.Usage != nil {
			sawUsage = true
		}
		if s, _ := c.Choices[0].Delta["content"].(string); s != "" {
			content.WriteString(s)
		}
		if s, _ := c.Choices[0].Delta["reasoning_content"].(string); s != "" {
			reasoning.WriteString(s)
		}
	}
	if content.String() != "Hello world" || !sawDone || !sawUsage || !strings.Contains(reasoning.String(), "Read") {
		t.Fatalf("content=%q done=%v usage=%v reasoning=%q", content.String(), sawDone, sawUsage, reasoning.String())
	}
}

func TestChatErrors(t *testing.T) {
	e := newEnv(t, nil)
	cases := []struct {
		body any
		hdr  map[string]string
		code int
	}{
		{map[string]any{"model": "nope", "messages": msgs("user", "hi")}, nil, 404},
		{map[string]any{"model": "claude-code", "messages": []any{}}, nil, 400},
		{map[string]any{"model": "claude-code", "messages": msgs("user", "hi"), "tools": []any{map[string]any{"type": "function"}}}, nil, 400},
		{map[string]any{"model": "claude-code", "messages": msgs("user", "please fail")}, nil, 503},
		{map[string]any{"model": "claude-code", "messages": msgs("user", "hi")}, map[string]string{"X-Agid-Cwd": os.TempDir()}, 400},
	}
	for i, c := range cases {
		r := e.do("POST", "/v1/chat/completions", e.key, c.body, c.hdr)
		m := decode(t, r)
		if r.StatusCode != c.code || m["error"] == nil {
			t.Errorf("case %d: status %d body %v, want %d", i, r.StatusCode, m, c.code)
		}
	}
	rows, _ := e.store.Logs(store.LogFilter{ErrorsOnly: true})
	if len(rows) != len(cases) {
		t.Fatalf("logged %d errors, want %d", len(rows), len(cases))
	}
}

// TestConcurrencyLimit checks that a running agent run holds the key's
// slot for every provider, and frees it when it ends. The counting rules are
// tested in the limits package.
func TestConcurrencyLimit(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		p := c.Profiles["readonly"]
		p.MaxConcurrent = 1
		c.Profiles["readonly"] = p
	})
	e.claude.block, e.claude.started = make(chan struct{}), make(chan struct{}, 1)
	done := make(chan int)
	go func() {
		r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": "claude-code", "messages": msgs("user", "one")}, nil)
		r.Body.Close()
		done <- r.StatusCode
	}()
	<-e.claude.started
	for _, model := range []string{"claude-code", "openrouter/google/gemini-2.5-pro"} {
		r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": model, "messages": msgs("user", "two")},
			map[string]string{"X-Agid-New-Session": "true"})
		if m := decode(t, r); r.StatusCode != 429 || m["error"].(map[string]any)["type"] != "rate_limit_exceeded" {
			t.Fatalf("%s while a run is going: %d %v", model, r.StatusCode, m)
		}
	}
	close(e.claude.block)
	if code := <-done; code != 200 {
		t.Fatalf("first request: %d", code)
	}
	e.claude.started = nil
	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": "claude-code", "messages": msgs("user", "three")}, nil)
	if r.Body.Close(); r.StatusCode != 200 {
		t.Fatalf("after the run ended: %d", r.StatusCode)
	}
}

func TestOpenRouterForward(t *testing.T) {
	e := newEnv(t, nil)
	model := "openrouter/google/gemini-2.5-pro"
	m := decode(t, e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": model, "messages": msgs("user", "hi"),
		"tools": []any{map[string]any{"type": "function", "function": map[string]any{"name": "f"}}}}, nil))
	if m["choices"].([]any)[0].(map[string]any)["message"].(map[string]any)["content"] != "Hi" {
		t.Fatalf("non-stream: %v", m)
	}
	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": model, "stream": true, "messages": msgs("user", "hi")}, nil)
	b, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if !strings.Contains(string(b), `"content":"Hi"`) || !strings.Contains(string(b), "[DONE]") {
		t.Fatalf("stream body: %s", b)
	}
	rows, _ := e.store.Logs(store.LogFilter{Limit: 5})
	if len(rows) != 2 || rows[0].Provider != "openrouter" || rows[0].InputTokens != 3 || rows[0].CostUSD != 0.002 || rows[0].TTFTMS < 0 {
		t.Fatalf("log rows: %+v", rows)
	}
}

// TestRunFolder checks that the run policy's folder reaches the agent and
// that its refusals map to HTTP statuses. The rules themselves are tested in
// the policy package.
func TestRunFolder(t *testing.T) {
	e := newEnv(t, nil)
	sub := filepath.Join(e.srv.Cfg.Workspace, "proj")
	os.MkdirAll(sub, 0o700)
	chat := func(hdr map[string]string) (int, map[string]any) {
		r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": "claude-code", "messages": msgs("user", "hi")}, hdr)
		return r.StatusCode, decode(t, r)
	}
	if code, m := chat(map[string]string{"X-Agid-Cwd": sub, "X-Agid-Session": "ses-a"}); code != 200 {
		t.Fatalf("folder inside the workspace: %d %v", code, m)
	}
	if got, _ := filepath.EvalSymlinks(sub); e.claude.last().Grant.Folder != got {
		t.Fatalf("folder = %q want %q", e.claude.last().Grant.Folder, got)
	}
	if code, _ := chat(map[string]string{"X-Agid-Cwd": filepath.Join(e.srv.Cfg.Workspace, "..")}); code != 400 {
		t.Fatalf("escape: %d, want 400", code)
	}
	if code, _ := chat(map[string]string{"X-Agid-Cwd": e.srv.Cfg.Workspace, "X-Agid-Session": "ses-a"}); code != 400 {
		t.Fatalf("resumed session asked for another folder: %d, want 400", code)
	}
	// A folder holding the data folder is refused.
	p := e.srv.Cfg.Profiles["readonly"]
	p.Folders = []string{e.dir}
	e.srv.Cfg.Profiles["readonly"] = p
	if code, m := chat(map[string]string{"X-Agid-New-Session": "true"}); code != 400 || !strings.Contains(fmt.Sprint(m), "data folder") {
		t.Fatalf("folder holding the data folder: %d %v, want 400", code, m)
	}
	// A resumed session whose folder the profile no longer allows is a 403.
	p.Folders = []string{t.TempDir()}
	e.srv.Cfg.Profiles["readonly"] = p
	if code, _ := chat(map[string]string{"X-Agid-Session": "ses-a"}); code != 403 {
		t.Fatalf("resume outside the profile's folders: %d, want 403", code)
	}
}

func TestDashboardAuth(t *testing.T) {
	e := newEnv(t, nil)
	// API keys cannot reach the dashboard API.
	if r := e.do("GET", "/dashboard/api/overview", e.key, nil, nil); r.StatusCode != 401 {
		t.Fatalf("api key on dashboard: %d", r.StatusCode)
	}
	e.store.AddLoginToken("tok123", time.Minute)
	jar := &cookieJar{m: map[string][]*http.Cookie{}}
	client := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := client.Get(e.ts.URL + "/dashboard/login?token=tok123")
	if err != nil || r.StatusCode != 302 {
		t.Fatalf("token login: %v %v", err, r.StatusCode)
	}
	// The token works once.
	if r, _ := http.Get(e.ts.URL + "/dashboard/login?token=tok123"); r.StatusCode != 401 {
		t.Fatalf("token reuse: %d", r.StatusCode)
	}
	e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": "claude-code", "messages": msgs("user", "hi")}, nil)
	r, _ = client.Get(e.ts.URL + "/dashboard/api/overview?days=7")
	m := decode(t, r)
	if m["summary"].(map[string]any)["requests"].(float64) != 1 {
		t.Fatalf("overview: %v", m)
	}
	// Writes need the custom header.
	req, _ := http.NewRequest("POST", e.ts.URL+"/dashboard/api/keys", strings.NewReader(`{"name":"x","profile":"readonly"}`))
	if r, _ := client.Do(req); r.StatusCode != 403 {
		t.Fatalf("write without header: %d", r.StatusCode)
	}
	req, _ = http.NewRequest("POST", e.ts.URL+"/dashboard/api/keys", strings.NewReader(`{"name":"x","profile":"readonly"}`))
	req.Header.Set("X-Agid-Dashboard", "1")
	r, _ = client.Do(req)
	k := decode(t, r)
	if !strings.HasPrefix(k["key"].(string), "agid_sk_") {
		t.Fatalf("create key: %v", k)
	}
	r, _ = client.Get(e.ts.URL + "/dashboard/")
	b, _ := io.ReadAll(r.Body)
	if !strings.Contains(string(b), "SubsRelay") {
		t.Fatal("dashboard page not served")
	}
}

// The dashboard loads the shared brand files from /dashboard/brand/, which needs no sign-in.
func TestDashboardBrandFiles(t *testing.T) {
	e := newEnv(t, nil)
	for path, want := range map[string]string{
		"/dashboard/brand/tokens.css":                                 "text/css",
		"/dashboard/brand/fonts.css":                                  "text/css",
		"/dashboard/brand/mark.svg":                                   "image/svg+xml",
		"/dashboard/brand/fonts/dm-sans-latin-standard-normal.woff2":  "font/woff2",
		"/dashboard/brand/fonts/ibm-plex-mono-latin-400-normal.woff2": "font/woff2",
		"/dashboard/brand/fonts/LICENSES.txt":                         "text/plain",
	} {
		r, err := http.Get(e.ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != 200 || !strings.HasPrefix(r.Header.Get("Content-Type"), want) {
			t.Errorf("%s: %d %q, want 200 %s", path, r.StatusCode, r.Header.Get("Content-Type"), want)
		}
	}
	// Folders are not listed.
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, path := range []string{"/dashboard/brand/", "/dashboard/brand/fonts/", "/dashboard/brand/fonts"} {
		r, err := client.Get(e.ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if r.StatusCode == 200 || strings.Contains(string(b), "woff2") {
			t.Errorf("%s: %d, folder listing served", path, r.StatusCode)
		}
	}
}

type cookieJar struct {
	mu sync.Mutex
	m  map[string][]*http.Cookie
}

func (j *cookieJar) SetCookies(u *url.URL, cs []*http.Cookie) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.m[u.Host] = append(j.m[u.Host], cs...)
}

func (j *cookieJar) Cookies(u *url.URL) []*http.Cookie {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.m[u.Host]
}

func TestHostGuard(t *testing.T) {
	e := newEnv(t, nil)
	port := e.ts.Listener.Addr().(*net.TCPAddr).Port
	for _, path := range []string{"/healthz", "/dashboard/api/login"} {
		method := "GET"
		if path == "/dashboard/api/login" {
			method = "POST"
		}
		req, _ := http.NewRequest(method, e.ts.URL+path, strings.NewReader(`{"password":"x"}`))
		req.Host = fmt.Sprintf("evil.example:%d", port)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if r.StatusCode != http.StatusMisdirectedRequest {
			t.Fatalf("%s with a foreign Host: %d, want 421", path, r.StatusCode)
		}
	}
	for _, host := range []string{fmt.Sprintf("localhost:%d", port), fmt.Sprintf("127.0.0.1:%d", port), fmt.Sprintf("LOCALHOST:%d", port)} {
		req, _ := http.NewRequest("GET", e.ts.URL+"/healthz", nil)
		req.Host = host
		if r, err := http.DefaultClient.Do(req); err != nil || r.StatusCode != 200 {
			t.Fatalf("Host %s: %v %v", host, err, r)
		}
	}
	// The right name on the wrong port is refused too.
	req, _ := http.NewRequest("GET", e.ts.URL+"/healthz", nil)
	req.Host = fmt.Sprintf("localhost:%d", port+1)
	if r, _ := http.DefaultClient.Do(req); r.StatusCode != http.StatusMisdirectedRequest {
		t.Fatalf("wrong port: %d", r.StatusCode)
	}
}

func TestHostGuardOnlyOnLoopback(t *testing.T) {
	h := hostGuard("0.0.0.0:8787", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	req := httptest.NewRequest("GET", "/healthz", nil)
	req.Host = "agenticid:8787"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 204 {
		t.Fatalf("non-loopback listener: %d, want the request passed through", rec.Code)
	}
}

func setPassword(t *testing.T, e *env, pw string) {
	t.Helper()
	h, err := dashboard.HashPassword(pw)
	if err != nil {
		t.Fatal(err)
	}
	e.srv.Cfg.Dashboard.PasswordHash = h
}

func login(e *env, pw string) int {
	r := e.do("POST", "/dashboard/api/login", "", map[string]string{"password": pw}, nil)
	r.Body.Close()
	return r.StatusCode
}

func TestPasswordLoginLockout(t *testing.T) {
	e := newEnv(t, nil)
	setPassword(t, e, "right-password")
	now := time.Now()
	e.srv.logins.now = func() time.Time { return now }
	for i := 0; i < 5; i++ {
		if c := login(e, "wrong"); c != 401 {
			t.Fatalf("wrong password %d: %d, want 401", i+1, c)
		}
	}
	if c := login(e, "right-password"); c != 429 {
		t.Fatalf("right password after 5 failures: %d, want 429", c)
	}
	// The one-time link still works during a lockout.
	e.store.AddLoginToken("tok-lock", time.Minute)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if r, err := client.Get(e.ts.URL + "/dashboard/login?token=tok-lock"); err != nil || r.StatusCode != 302 {
		t.Fatalf("token login during lockout: %v %v", err, r)
	}
	now = now.Add(16 * time.Minute)
	if c := login(e, "right-password"); c != 200 {
		t.Fatalf("after the window: %d, want 200", c)
	}
}

func TestPasswordLoginOK(t *testing.T) {
	e := newEnv(t, nil)
	setPassword(t, e, "right-password")
	if c := login(e, "right-password"); c != 200 {
		t.Fatalf("right password: %d, want 200", c)
	}
}

func TestPasswordLoginLimitedWithoutPassword(t *testing.T) {
	e := newEnv(t, nil)
	for i := 0; i < 5; i++ {
		login(e, "x")
	}
	if c := login(e, "x"); c != 429 {
		t.Fatalf("no password set: %d, want 429 after 5 attempts", c)
	}
}

// TestHourlyLimit checks that only requests that ran count toward the
// hourly limit, that a refusal says when to retry, and that the count
// survives a restart.
func TestHourlyLimit(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		p := c.Profiles["readonly"]
		p.RunsPerHour = 2
		c.Profiles["readonly"] = p
	})
	post := func(srv http.Handler, body map[string]any, hdr map[string]string) *http.Response {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(string(b)))
		req.Host = e.srv.Cfg.Listen
		req.Header.Set("Authorization", "Bearer "+e.key)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec.Result()
	}
	h := e.srv.Handler()
	ok := map[string]any{"model": "claude-code", "messages": msgs("user", "hi")}
	// Requests refused before they ran: unknown model, run folder outside
	// the profile, client tools, no messages.
	for i, c := range []struct {
		body map[string]any
		hdr  map[string]string
	}{
		{map[string]any{"model": "claude-cod", "messages": msgs("user", "hi")}, nil},
		{ok, map[string]string{"X-Agid-Cwd": os.TempDir()}},
		{map[string]any{"model": "claude-code", "messages": msgs("user", "hi"), "tools": []any{map[string]any{"type": "function"}}}, nil},
		{map[string]any{"model": "openrouter/google/gemini-2.5-pro", "messages": []any{}}, nil},
		{ok, map[string]string{"X-Agid-Cwd": os.TempDir()}},
	} {
		if r := post(h, c.body, c.hdr); r.StatusCode == 200 || r.StatusCode == 429 {
			t.Fatalf("bad request %d: %d", i+1, r.StatusCode)
		}
	}
	for i, want := range []int{200, 200, 429, 429} {
		r := post(h, ok, map[string]string{"X-Agid-New-Session": "true"})
		if r.StatusCode != want {
			t.Fatalf("run %d: %d, want %d", i+1, r.StatusCode, want)
		}
		if want == 429 && r.Header.Get("Retry-After") == "" {
			t.Fatalf("run %d: no Retry-After", i+1)
		}
	}
	// A new server reads the two runs back from the request log.
	o := Options{Config: e.srv.Cfg, Store: e.store, Secret: e.secret, Policy: e.srv.Policy,
		Providers: e.srv.Providers, Log: e.srv.Log}
	if r := post(New(o).Handler(), ok, map[string]string{"X-Agid-New-Session": "true"}); r.StatusCode != 429 {
		t.Fatalf("after a restart: %d, want 429", r.StatusCode)
	}
}

// TestStreamedReplyResumesSession checks that a client which resends the
// streamed text (including text written before a tool call) resumes the
// same agent session.
func TestStreamedReplyResumesSession(t *testing.T) {
	e := newEnv(t, nil)
	e.claude.deltas, e.claude.text = []string{"Checking. ", "Done."}, "Done."
	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "stream": true, "messages": msgs("user", "hi")}, nil)
	io.ReadAll(r.Body)
	r.Body.Close()
	if r.StatusCode != 200 {
		t.Fatalf("first turn: %d", r.StatusCode)
	}
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "stream": true, "messages": msgs("user", "hi", "assistant", "Checking. Done.", "user", "next")}, nil)
	io.ReadAll(r.Body)
	r.Body.Close()
	if got := e.claude.last().ResumeID; got != "native-1" {
		t.Fatalf("second turn ResumeID = %q, want native-1", got)
	}
	if got := e.claude.last().Prompt; got != "next" {
		t.Fatalf("second turn prompt = %q, want only the new message", got)
	}
}

// A browser that opens the address SubsRelay prints, or its root, lands on the
// dashboard. A program there gets a JSON 404 that says where to go.
func TestRootOpensTheDashboard(t *testing.T) {
	e := newEnv(t, nil)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(path, accept string) *http.Response {
		req, _ := http.NewRequest("GET", e.ts.URL+path, nil)
		req.Header.Set("Accept", accept)
		r, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	browser := "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"
	for _, path := range []string{"/", "/v1", "/v1/"} {
		r := get(path, browser)
		r.Body.Close()
		if r.StatusCode != 302 || r.Header.Get("Location") != "/dashboard/" {
			t.Errorf("browser %s: %d to %q, want 302 to /dashboard/", path, r.StatusCode, r.Header.Get("Location"))
		}
		r = get(path, "application/json")
		m := decode(t, r)
		if r.StatusCode != 404 || !strings.Contains(fmt.Sprint(m["error"]), "/dashboard/") {
			t.Errorf("program %s: %d %v, want 404 naming the dashboard", path, r.StatusCode, m)
		}
	}
	// Other paths are still plain 404s.
	if r := get("/nope", browser); r.StatusCode != 404 {
		t.Errorf("/nope: %d, want 404", r.StatusCode)
	}
}

// TestHealthzInstance checks that /healthz names the process that answers,
// so a restart can tell the new SubsRelay from the one it replaces.
func TestHealthzInstance(t *testing.T) {
	instance := func(e *env) string {
		t.Helper()
		r, err := http.Get(e.ts.URL + "/healthz")
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		var body struct{ Status, Instance string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Status != "ok" {
			t.Fatalf("healthz: %+v, %v", body, err)
		}
		return body.Instance
	}
	a, b := newEnv(t, nil), newEnv(t, nil)
	first := instance(a)
	if first == "" || instance(a) != first {
		t.Fatalf("instance %q is not steady", first)
	}
	if instance(b) == first {
		t.Fatal("two servers report the same instance")
	}
}
