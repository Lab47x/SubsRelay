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
	"github.com/lab47x/agenticid/internal/provider"
	"github.com/lab47x/agenticid/internal/store"
)

// fakeAgent records requests and replies with canned text.
type fakeAgent struct {
	name  string
	mu    sync.Mutex
	reqs  []provider.Request
	block chan struct{}
	// deltas and text, when set, replace the canned streamed text and the
	// final result text.
	deltas []string
	text   string
}

func (f *fakeAgent) Name() string { return f.name }

func (f *fakeAgent) Run(ctx context.Context, req provider.Request, emit func(provider.Event)) (*provider.Result, error) {
	f.mu.Lock()
	f.reqs = append(f.reqs, req)
	n := len(f.reqs)
	f.mu.Unlock()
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

func (f *fakeAgent) last() provider.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reqs[len(f.reqs)-1]
}

type env struct {
	t        *testing.T
	srv      *Server
	ts       *httptest.Server
	claude   *fakeAgent
	key      string
	store    *store.Store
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
	s := New(cfg, st, secret, &config.Secrets{OpenRouterKey: "or-key"}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	fa := &fakeAgent{name: "claude-code"}
	s.Claude = fa
	s.loginDelay = 0
	// The Host check uses the listen address, so listen first.
	ts := httptest.NewUnstartedServer(nil)
	cfg.Listen = ts.Listener.Addr().String()
	ts.Config.Handler = s.Handler()
	ts.Start()
	t.Cleanup(ts.Close)
	full, _, err := CreateKey(st, secret, "n8n", "readonly", 0)
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, srv: s, ts: ts, claude: fa, key: full, store: st, upstream: upstream}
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
	id := strings.Split(strings.TrimPrefix(e.key, "agid_sk_"), "_")[0]
	e.store.RevokeKey(id)
	if r := e.do("GET", "/v1/models", e.key, nil, nil); r.StatusCode != 401 {
		t.Fatalf("revoked key: %d", r.StatusCode)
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

func TestChatNonStreamAndSessionReuse(t *testing.T) {
	e := newEnv(t, nil)
	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code/opus", "messages": msgs("system", "Be brief.", "user", "hi")}, nil)
	if r.StatusCode != 200 {
		t.Fatalf("status %d", r.StatusCode)
	}
	sid := r.Header.Get("X-Agid-Session")
	m := decode(t, r)
	content := m["choices"].([]any)[0].(map[string]any)["message"].(map[string]any)["content"]
	if content != "Hello world" || sid == "" {
		t.Fatalf("content=%v session=%q", content, sid)
	}
	first := e.claude.last()
	if first.Model != "opus" || first.System != "Be brief." || first.ResumeID != "" || first.Prompt != "hi" {
		t.Fatalf("first request = %+v", first)
	}

	// The client resends the full history: AgenticID should resume the same
	// native session and send only the new message.
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code/opus", "messages": msgs("system", "Be brief.", "user", "hi", "assistant", "Hello world", "user", "and again")}, nil)
	if r.StatusCode != 200 || r.Header.Get("X-Agid-Session") != sid {
		t.Fatalf("status %d session %q want %q", r.StatusCode, r.Header.Get("X-Agid-Session"), sid)
	}
	second := e.claude.last()
	if second.ResumeID != "native-1" || second.Prompt != "and again" {
		t.Fatalf("second request = %+v", second)
	}

	// An unknown history starts a new session with the history folded in.
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code/opus", "messages": msgs("user", "x", "assistant", "y", "user", "z")}, nil)
	third := e.claude.last()
	if r.Header.Get("X-Agid-Session") == sid || third.ResumeID != "" || !strings.Contains(third.Prompt, "<Assistant>\ny\n</Assistant>") {
		t.Fatalf("third request = %+v", third)
	}

	// Explicit session header resumes.
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": "claude-code/opus", "messages": msgs("user", "explicit")},
		map[string]string{"X-Agid-Session": sid})
	if e.claude.last().ResumeID != "native-1" || r.Header.Get("X-Agid-Session") != sid {
		t.Fatal("explicit session not resumed")
	}

	// Costs are logged as per-turn deltas of Claude's cumulative total.
	rows, _ := e.store.Logs(store.LogFilter{Limit: 10})
	if len(rows) != 4 {
		t.Fatalf("logged %d rows", len(rows))
	}
	if rows[3].CostUSD != 0.1 || rows[2].CostUSD < 0.0999 || rows[2].CostUSD > 0.1001 {
		t.Fatalf("costs = %v, %v", rows[3].CostUSD, rows[2].CostUSD)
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

func TestConcurrencyLimit(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		p := c.Profiles["readonly"]
		p.MaxConcurrent = 1
		c.Profiles["readonly"] = p
	})
	e.claude.block = make(chan struct{})
	done := make(chan int)
	go func() {
		r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": "claude-code", "messages": msgs("user", "one")},
			map[string]string{"X-Agid-New-Session": "true"})
		done <- r.StatusCode
	}()
	for i := 0; i < 100; i++ {
		e.claude.mu.Lock()
		n := len(e.claude.reqs)
		e.claude.mu.Unlock()
		if n == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": "claude-code", "messages": msgs("user", "two")},
		map[string]string{"X-Agid-New-Session": "true"})
	if r.StatusCode != 429 {
		t.Fatalf("second concurrent request: %d", r.StatusCode)
	}
	close(e.claude.block)
	if code := <-done; code != 200 {
		t.Fatalf("first request: %d", code)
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

func TestCwdInsideWorkspace(t *testing.T) {
	e := newEnv(t, nil)
	sub := filepath.Join(e.srv.Cfg.Workspace, "proj")
	os.MkdirAll(sub, 0o700)
	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": "claude-code", "messages": msgs("user", "hi")},
		map[string]string{"X-Agid-Cwd": sub})
	if r.StatusCode != 200 {
		t.Fatalf("status %d", r.StatusCode)
	}
	if got, _ := filepath.EvalSymlinks(sub); e.claude.last().Cwd != got {
		t.Fatalf("cwd = %q want %q", e.claude.last().Cwd, got)
	}
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": "claude-code", "messages": msgs("user", "hi")},
		map[string]string{"X-Agid-Cwd": filepath.Join(e.srv.Cfg.Workspace, "..")})
	if r.StatusCode != 400 {
		t.Fatalf("escape: %d", r.StatusCode)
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
	if !strings.Contains(string(b), "AgenticID") {
		t.Fatal("dashboard page not served")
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
	h, err := HashPassword(pw)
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

func TestResumedSessionRechecksFolder(t *testing.T) {
	e := newEnv(t, nil)
	hdr := map[string]string{"X-Agid-Session": "ses-folder"}
	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": "claude-code", "messages": msgs("user", "hi")}, hdr)
	if r.StatusCode != 200 {
		t.Fatalf("first turn: %d", r.StatusCode)
	}
	other := t.TempDir()
	p := e.srv.Cfg.Profiles["readonly"]
	p.Folders = []string{other}
	e.srv.Cfg.Profiles["readonly"] = p
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": "claude-code", "messages": msgs("user", "again")}, hdr)
	m := decode(t, r)
	if r.StatusCode != 403 {
		t.Fatalf("resume outside the profile's folders: %d %v, want 403", r.StatusCode, m)
	}
}

// TestHourlyLimitIgnoresRejections checks that calls the hourly limit turned
// away do not count toward it, so a retrying client recovers.
func TestHourlyLimitIgnoresRejections(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		p := c.Profiles["readonly"]
		p.RunsPerHour = 2
		c.Profiles["readonly"] = p
	})
	body := map[string]any{"model": "claude-code", "messages": msgs("user", "hi")}
	for i, want := range []int{200, 200, 429, 429, 429} {
		r := e.do("POST", "/v1/chat/completions", e.key, body, map[string]string{"X-Agid-New-Session": "true"})
		r.Body.Close()
		if r.StatusCode != want {
			t.Fatalf("request %d: %d, want %d", i+1, r.StatusCode, want)
		}
	}
	keys, err := e.store.ListKeys()
	if err != nil || len(keys) != 1 {
		t.Fatalf("keys: %v %v", keys, err)
	}
	if n, err := e.store.CountRecent(keys[0].ID, time.Now().Add(-time.Hour)); err != nil || n != 2 {
		t.Fatalf("CountRecent = %d, %v; want 2", n, err)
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

// TestCwdContainingDataFolder checks that a run folder that contains the data
// folder is refused, with and without X-Agid-Cwd, while the default
// workspace inside the data folder still works.
func TestCwdContainingDataFolder(t *testing.T) {
	parent := t.TempDir()
	data := filepath.Join(parent, ".agenticid")
	os.MkdirAll(data, 0o700)
	e := newEnv(t, func(c *config.Config) {
		p := c.Profiles["readonly"]
		p.Folders = []string{parent}
		c.Profiles["readonly"] = p
	})
	e.srv.dataDir = realPath(data)
	body := map[string]any{"model": "claude-code", "messages": msgs("user", "hi")}
	for _, hdr := range []map[string]string{nil, {"X-Agid-Cwd": parent}} {
		r := e.do("POST", "/v1/chat/completions", e.key, body, hdr)
		m := decode(t, r)
		if r.StatusCode != 400 {
			t.Fatalf("folder containing the data folder (%v): %d %v, want 400", hdr, r.StatusCode, m)
		}
	}
	// The default workspace inside the data folder is allowed.
	p := e.srv.Cfg.Profiles["readonly"]
	p.Folders = nil
	e.srv.Cfg.Profiles["readonly"] = p
	e.srv.Cfg.Workspace = filepath.Join(data, "workspace")
	r := e.do("POST", "/v1/chat/completions", e.key, body, map[string]string{"X-Agid-New-Session": "true"})
	r.Body.Close()
	if r.StatusCode != 200 {
		t.Fatalf("default workspace inside the data folder: %d, want 200", r.StatusCode)
	}
}

// TestCodexDeniesPrivateFilesOnly checks that Codex is denied AgenticID's
// private files rather than the whole data folder, so the default workspace
// inside the data folder stays usable (a deny on the folder stops Codex's
// read-only runs from starting there).
func TestCodexDeniesPrivateFilesOnly(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AGID_HOME", home)
	cfg := config.Default()
	cfg.Codex.Enabled = true
	s := New(cfg, nil, nil, &config.Secrets{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	deny := s.Codex.(*provider.Codex).DenyRead
	want := map[string]bool{}
	for _, n := range []string{"config.toml", "secret", "secrets.json", "config.toml.tmp", "secret.tmp", "secrets.json.tmp",
		"state.db", "state.db-wal", "state.db-shm", "state.db-journal", "logs"} {
		want[filepath.Join(realPath(home), n)] = true
	}
	if len(deny) != len(want) {
		t.Fatalf("DenyRead = %v", deny)
	}
	for _, d := range deny {
		if !want[d] {
			t.Errorf("unexpected deny entry %s", d)
		}
		if within(realPath(cfg.Workspace), d) {
			t.Errorf("deny entry %s covers the default workspace %s", d, cfg.Workspace)
		}
	}
}
