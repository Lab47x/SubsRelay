package server

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/keys"
	"github.com/lab47x/agenticid/internal/provider"
	"github.com/lab47x/agenticid/internal/store"
)

// fakeToolAgent is a fake Agent CLI with client tools. Each Run asks for
// the first tool once, saying "Let me check." first, then replies with the
// result it got.
type fakeToolAgent struct {
	fakeAgent
	mu    sync.Mutex
	runs  []*fakeToolRun
	tools [][]provider.Tool
	reqs  []provider.Request
}

func (f *fakeToolAgent) StartTools(req provider.Request, tools []provider.Tool) (provider.ToolRun, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	run := &fakeToolRun{tool: "none", stopped: make(chan struct{})}
	if len(tools) > 0 {
		run.tool = tools[0].Name
	}
	f.runs = append(f.runs, run)
	f.tools = append(f.tools, tools)
	f.reqs = append(f.reqs, req)
	return run, nil
}

func (f *fakeToolAgent) run(i int) *fakeToolRun {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.runs[i]
}

func (f *fakeToolAgent) started() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.runs)
}

type fakeToolRun struct {
	mu      sync.Mutex
	tool    string
	step    int
	callID  string
	results []provider.ToolResult
	once    sync.Once
	stopped chan struct{}
}

func (r *fakeToolRun) Wait(ctx context.Context, emit func(provider.Event)) (provider.Step, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.step++
	if r.step == 1 && r.tool != "none" {
		emit(provider.Event{Type: provider.EventDelta, Text: "Let me check."})
		r.callID = "call_" + strings.Repeat("x", 8) + time.Now().Format("150405.000000000")
		return provider.Step{Calls: []provider.ToolCall{{ID: r.callID, Name: r.tool, Arguments: `{"city":"Paris"}`}}}, nil
	}
	text := "No tools."
	if len(r.results) > 0 {
		text = "It is " + r.results[0].Content + "."
	}
	emit(provider.Event{Type: provider.EventDelta, Text: text})
	return provider.Step{Result: &provider.Result{Text: text, NativeID: "native-t", ToolCalls: 1,
		Usage: provider.Usage{InputTokens: 5, OutputTokens: 3}}}, nil
}

func (r *fakeToolRun) Answer(results []provider.ToolResult) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.results = results
	return nil
}

func (r *fakeToolRun) Stop() { r.once.Do(func() { close(r.stopped) }) }

func (r *fakeToolRun) isStopped() bool {
	select {
	case <-r.stopped:
		return true
	default:
		return false
	}
}

var weatherTools = []any{map[string]any{"type": "function", "function": map[string]any{
	"name": "get_weather", "description": "Weather for a city",
	"parameters": map[string]any{"type": "object", "properties": map[string]any{"city": map[string]any{"type": "string"}}},
}}}

func newToolEnv(t *testing.T, mutate func(*config.Config)) (*env, *fakeToolAgent) {
	e := newEnv(t, mutate)
	fa := &fakeToolAgent{}
	e.srv.Providers.Use(provider.NameClaude, fa)
	return e, fa
}

// toolCallsOf returns the tool calls of a non-streamed response.
func toolCallsOf(t *testing.T, m map[string]any) (finish string, msg map[string]any, calls []any) {
	t.Helper()
	ch := m["choices"].([]any)[0].(map[string]any)
	msg = ch["message"].(map[string]any)
	calls, _ = msg["tool_calls"].([]any)
	return ch["finish_reason"].(string), msg, calls
}

// withResult is the conversation after the tool call: the assistant's call
// and the client's result.
func withResult(callID string, first ...map[string]any) []map[string]any {
	call := map[string]any{"id": callID, "type": "function",
		"function": map[string]any{"name": "get_weather", "arguments": `{"city":"Paris"}`}}
	return append(first,
		map[string]any{"role": "assistant", "content": "Let me check.", "tool_calls": []any{call}},
		map[string]any{"role": "tool", "tool_call_id": callID, "content": "sunny"})
}

func TestClientToolsRoundTrip(t *testing.T) {
	e, fa := newToolEnv(t, nil)
	user := map[string]any{"role": "user", "content": "Weather in Paris?"}
	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "tools": weatherTools, "messages": []any{user}}, nil)
	sid := r.Header.Get("X-Agid-Session")
	m := decode(t, r)
	if r.StatusCode != 200 {
		t.Fatalf("first request: %d %v", r.StatusCode, m)
	}
	finish, msg, calls := toolCallsOf(t, m)
	if finish != "tool_calls" || len(calls) != 1 || msg["content"] != "Let me check." {
		t.Fatalf("first response: %v", m)
	}
	call := calls[0].(map[string]any)
	fn := call["function"].(map[string]any)
	callID := call["id"].(string)
	if call["type"] != "function" || fn["name"] != "get_weather" || fn["arguments"] != `{"city":"Paris"}` || callID != fa.run(0).callID {
		t.Fatalf("tool call: %v", call)
	}
	if got := fa.tools[0]; len(got) != 1 || got[0].Name != "get_weather" || !strings.Contains(string(got[0].Parameters), `"city"`) {
		t.Fatalf("tools offered: %+v", got)
	}
	if fa.reqs[0].Prompt != "Weather in Paris?" {
		t.Fatalf("prompt %q", fa.reqs[0].Prompt)
	}

	convo := withResult(callID, user)
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "tools": weatherTools, "messages": convo}, nil)
	m = decode(t, r)
	if r.StatusCode != 200 || r.Header.Get("X-Agid-Session") != sid {
		t.Fatalf("second request: %d session %q (want %q) %v", r.StatusCode, r.Header.Get("X-Agid-Session"), sid, m)
	}
	finish, msg, _ = toolCallsOf(t, m)
	if finish != "stop" || msg["content"] != "It is sunny." {
		t.Fatalf("second response: %v", m)
	}
	if fa.started() != 1 {
		t.Fatalf("started %d Runs, want the paused one resumed", fa.started())
	}
	run := fa.run(0)
	if len(run.results) != 1 || run.results[0].CallID != callID || run.results[0].Content != "sunny" || !run.isStopped() {
		t.Fatalf("run results %+v stopped %v", run.results, run.isStopped())
	}

	// The next user turn finds the session from the history and resumes
	// the CLI's own session with only the new message.
	convo = append(convo, map[string]any{"role": "assistant", "content": "It is sunny."},
		map[string]any{"role": "user", "content": "Thanks"})
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "tools": weatherTools, "messages": convo}, nil)
	decode(t, r)
	if r.Header.Get("X-Agid-Session") != sid || fa.reqs[1].ResumeID != "native-t" || fa.reqs[1].Prompt != "Thanks" {
		t.Fatalf("third turn: session %q, request %+v", r.Header.Get("X-Agid-Session"), fa.reqs[1])
	}

	rows, _ := e.store.Logs(store.LogFilter{Limit: 10})
	if len(rows) != 3 || rows[2].ToolCalls != 1 || rows[2].SessionID != sid || rows[1].Status != 200 {
		t.Fatalf("logged %+v", rows)
	}
}

// readStream reads an SSE response: the text, the tool calls and the
// finish reason.
func readStream(t *testing.T, r *http.Response) (text string, calls []map[string]any, finish string) {
	t.Helper()
	defer r.Body.Close()
	var b strings.Builder
	done := false
	sc := bufio.NewScanner(r.Body)
	for sc.Scan() {
		data, ok := strings.CutPrefix(sc.Text(), "data: ")
		if !ok {
			continue
		}
		if data == "[DONE]" {
			done = true
			continue
		}
		var c chunk
		if err := json.Unmarshal([]byte(data), &c); err != nil {
			t.Fatalf("bad chunk %q", data)
		}
		d := c.Choices[0].Delta
		if s, _ := d["content"].(string); s != "" {
			b.WriteString(s)
		}
		if tc, ok := d["tool_calls"].([]any); ok {
			for _, x := range tc {
				calls = append(calls, x.(map[string]any))
			}
		}
		if c.Choices[0].FinishReason != nil {
			finish = *c.Choices[0].FinishReason
		}
	}
	if !done {
		t.Fatal("stream did not end with [DONE]")
	}
	return b.String(), calls, finish
}

func TestClientToolsStream(t *testing.T) {
	e, _ := newToolEnv(t, nil)
	user := map[string]any{"role": "user", "content": "Weather in Paris?"}
	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "stream": true, "tools": weatherTools, "messages": []any{user}}, nil)
	text, calls, finish := readStream(t, r)
	if text != "Let me check." || finish != "tool_calls" || len(calls) != 1 {
		t.Fatalf("text %q finish %q calls %v", text, finish, calls)
	}
	c := calls[0]
	if c["index"] != float64(0) || c["type"] != "function" || c["function"].(map[string]any)["name"] != "get_weather" {
		t.Fatalf("call chunk %v", c)
	}
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "stream": true, "tools": weatherTools, "messages": withResult(c["id"].(string), user)}, nil)
	text, calls, finish = readStream(t, r)
	if text != "It is sunny." || finish != "stop" || len(calls) != 0 {
		t.Fatalf("text %q finish %q calls %v", text, finish, calls)
	}
}

// TestClientToolsClientCallIDs checks that a client that sends the tool
// results under call ids of its own, as Factory's Droid does, still resumes
// the paused Run, which gets the results under its own call ids.
func TestClientToolsClientCallIDs(t *testing.T) {
	e, fa := newToolEnv(t, nil)
	user := map[string]any{"role": "user", "content": "Weather in Paris?"}
	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "tools": weatherTools, "messages": []any{user}}, nil)
	sid := r.Header.Get("X-Agid-Session")
	_, _, calls := toolCallsOf(t, decode(t, r))
	ours := calls[0].(map[string]any)["id"].(string)

	// The client writes the arguments again with other spacing, too.
	convo := []map[string]any{user,
		{"role": "assistant", "content": "Let me check.", "tool_calls": []any{map[string]any{"id": "call_droid_0", "type": "function",
			"function": map[string]any{"name": "get_weather", "arguments": `{ "city": "Paris" }`}}}},
		{"role": "tool", "tool_call_id": "call_droid_0", "content": "sunny"}}
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "tools": weatherTools, "messages": convo}, nil)
	m := decode(t, r)
	if r.StatusCode != 200 || r.Header.Get("X-Agid-Session") != sid {
		t.Fatalf("results: %d session %q (want %q) %v", r.StatusCode, r.Header.Get("X-Agid-Session"), sid, m)
	}
	if _, msg, _ := toolCallsOf(t, m); msg["content"] != "It is sunny." {
		t.Fatalf("reply %v", msg)
	}
	run := fa.run(0)
	if fa.started() != 1 || len(run.results) != 1 || run.results[0].CallID != ours {
		t.Fatalf("started %d Runs, results %+v; want the paused Run to get call %s", fa.started(), run.results, ours)
	}
}

// TestClientToolsClientCallIDsTwoRuns checks that when two paused Runs of a
// key made the same calls, results under the client's own call ids go to
// the Run whose conversation the request continues.
func TestClientToolsClientCallIDsTwoRuns(t *testing.T) {
	e, fa := newToolEnv(t, nil)
	first := map[string]any{"role": "user", "content": "Weather in Paris?"}
	second := map[string]any{"role": "user", "content": "Is it raining in Paris?"}
	for _, u := range []map[string]any{first, second} {
		r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{
			"model": "claude-code", "tools": weatherTools, "messages": []any{u}}, nil)
		if decode(t, r); r.StatusCode != 200 {
			t.Fatalf("start: %d", r.StatusCode)
		}
	}
	convo := []map[string]any{second,
		{"role": "assistant", "content": "Let me check.", "tool_calls": []any{map[string]any{"id": "call_droid_0", "type": "function",
			"function": map[string]any{"name": "get_weather", "arguments": `{"city":"Paris"}`}}}},
		{"role": "tool", "tool_call_id": "call_droid_0", "content": "rainy"}}
	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "tools": weatherTools, "messages": convo}, nil)
	if _, msg, _ := toolCallsOf(t, decode(t, r)); msg["content"] != "It is rainy." {
		t.Fatalf("reply %v", msg)
	}
	if fa.started() != 2 || len(fa.run(1).results) != 1 || fa.run(1).results[0].CallID != fa.run(1).callID || len(fa.run(0).results) != 0 {
		t.Fatalf("started %d; results %+v and %+v", fa.started(), fa.run(0).results, fa.run(1).results)
	}
}

// TestClientToolsClientCallIDsOtherConversation checks that results under
// the client's own call ids don't resume a paused Run from another
// conversation on the same key, even when the calls are the same, and that
// the Run's own conversation still resumes it.
func TestClientToolsClientCallIDsOtherConversation(t *testing.T) {
	e, fa := newToolEnv(t, nil)
	user := map[string]any{"role": "user", "content": "Weather in Paris?"}
	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "tools": weatherTools, "messages": []any{user}}, nil)
	sid := r.Header.Get("X-Agid-Session")
	decode(t, r)
	withClientID := func(first map[string]any, result string) []map[string]any {
		return []map[string]any{first,
			{"role": "assistant", "content": "Let me check.", "tool_calls": []any{map[string]any{"id": "call_droid_0", "type": "function",
				"function": map[string]any{"name": "get_weather", "arguments": `{"city":"Paris"}`}}}},
			{"role": "tool", "tool_call_id": "call_droid_0", "content": result}}
	}

	other := map[string]any{"role": "user", "content": "Something else entirely"}
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "tools": weatherTools, "messages": withClientID(other, "injected")}, nil)
	decode(t, r)
	if r.Header.Get("X-Agid-Session") == sid || len(fa.run(0).results) != 0 || fa.started() != 2 {
		t.Fatalf("another conversation took the paused Run: session %q, results %+v, started %d",
			r.Header.Get("X-Agid-Session"), fa.run(0).results, fa.started())
	}

	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "tools": weatherTools, "messages": withClientID(user, "sunny")}, nil)
	_, msg, _ := toolCallsOf(t, decode(t, r))
	if r.Header.Get("X-Agid-Session") != sid || msg["content"] != "It is sunny." || fa.run(0).results[0].CallID != fa.run(0).callID {
		t.Fatalf("own conversation: session %q (want %q), reply %v, results %+v", r.Header.Get("X-Agid-Session"), sid, msg, fa.run(0).results)
	}
}

// TestClientToolsOtherKey checks that only the key that started a Run can
// send its tool results.
func TestClientToolsOtherKey(t *testing.T) {
	e, fa := newToolEnv(t, nil)
	other, _, err := e.srv.Keys.Issue("other", "readonly", 0, keys.Local)
	if err != nil {
		t.Fatal(err)
	}
	user := map[string]any{"role": "user", "content": "Weather?"}
	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "tools": weatherTools, "messages": []any{user}}, nil)
	_, _, calls := toolCallsOf(t, decode(t, r))
	callID := calls[0].(map[string]any)["id"].(string)

	r = e.do("POST", "/v1/chat/completions", other, map[string]any{
		"model": "claude-code", "tools": weatherTools, "messages": withResult(callID, user)}, nil)
	if m := decode(t, r); r.StatusCode != 404 {
		t.Fatalf("other key: %d %v", r.StatusCode, m)
	}
	if fa.run(0).isStopped() || fa.started() != 1 {
		t.Fatal("the other key's request touched the Run")
	}
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "tools": weatherTools, "messages": withResult(callID, user)}, nil)
	if _, msg, _ := toolCallsOf(t, decode(t, r)); msg["content"] != "It is sunny." {
		t.Fatalf("owner after other key: %v", msg)
	}
}

// TestClientToolsPausedRunHoldsSlot checks that a paused Run counts against
// the key's concurrency limit until it ends.
func TestClientToolsPausedRunHoldsSlot(t *testing.T) {
	e, _ := newToolEnv(t, func(c *config.Config) {
		p := c.Profiles["readonly"]
		p.MaxConcurrent = 1
		c.Profiles["readonly"] = p
	})
	user := map[string]any{"role": "user", "content": "Weather?"}
	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "tools": weatherTools, "messages": []any{user}}, nil)
	_, _, calls := toolCallsOf(t, decode(t, r))
	callID := calls[0].(map[string]any)["id"].(string)

	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "messages": msgs("user", "something else")}, map[string]string{"X-Agid-New-Session": "true"})
	if decode(t, r); r.StatusCode != 429 {
		t.Fatalf("while paused: %d, want 429", r.StatusCode)
	}
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "tools": weatherTools, "messages": withResult(callID, user)}, nil)
	if decode(t, r); r.StatusCode != 200 {
		t.Fatalf("resume: %d", r.StatusCode)
	}
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "messages": msgs("user", "something else")}, map[string]string{"X-Agid-New-Session": "true"})
	if decode(t, r); r.StatusCode != 200 {
		t.Fatalf("after the Run ended: %d", r.StatusCode)
	}
}

// TestClientToolsExpire checks that a Run left paused is stopped, and that
// late results start a new session with the whole conversation.
func TestClientToolsExpire(t *testing.T) {
	old := maxPause
	maxPause = 50 * time.Millisecond
	t.Cleanup(func() { maxPause = old })
	e, fa := newToolEnv(t, nil)
	user := map[string]any{"role": "user", "content": "Weather?"}
	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "tools": weatherTools, "messages": []any{user}}, nil)
	sid := r.Header.Get("X-Agid-Session")
	_, _, calls := toolCallsOf(t, decode(t, r))
	callID := calls[0].(map[string]any)["id"].(string)
	select {
	case <-fa.run(0).stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("the paused Run was not stopped")
	}
	if n := e.srv.toolRuns.paused(); n != 0 {
		t.Fatalf("%d Runs still paused", n)
	}

	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "tools": weatherTools, "messages": withResult(callID, user)}, nil)
	m := decode(t, r)
	if r.StatusCode != 200 || r.Header.Get("X-Agid-Session") == sid || fa.started() != 2 {
		t.Fatalf("late results: %d session %q runs %d %v", r.StatusCode, r.Header.Get("X-Agid-Session"), fa.started(), m)
	}
	p := fa.reqs[1].Prompt
	if !strings.Contains(p, "[called the tool get_weather with {\"city\":\"Paris\"}]") || !strings.Contains(p, "sunny") ||
		!strings.HasSuffix(p, "Continue from the tool results above.") || fa.reqs[1].ResumeID != "" {
		t.Fatalf("late results prompt %q resume %q", p, fa.reqs[1].ResumeID)
	}
}

// TestClientToolsAbandoned checks that a new turn in the session stops a
// Run still waiting for tool results.
func TestClientToolsAbandoned(t *testing.T) {
	e, fa := newToolEnv(t, nil)
	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "tools": weatherTools, "messages": msgs("user", "Weather?")}, nil)
	sid := r.Header.Get("X-Agid-Session")
	decode(t, r)
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": "claude-code", "messages": msgs("user", "Never mind")}, map[string]string{"X-Agid-Session": sid})
	m := decode(t, r)
	if r.StatusCode != 200 || !fa.run(0).isStopped() || e.srv.toolRuns.paused() != 0 {
		t.Fatalf("new turn: %d %v stopped %v", r.StatusCode, m, fa.run(0).isStopped())
	}
}

func TestClientToolsRefused(t *testing.T) {
	e := newEnv(t, nil) // its Claude Code fake offers no client tools
	cases := []struct {
		body map[string]any
		code int
		typ  string
	}{
		{map[string]any{"model": "claude-code", "tools": weatherTools, "messages": msgs("user", "hi")}, 400, "unsupported_parameter"},
		{map[string]any{"model": "claude-code", "tools": []any{map[string]any{"type": "web_search"}}, "messages": msgs("user", "hi")}, 400, "invalid_request_error"},
		{map[string]any{"model": "claude-code", "tools": "nope", "messages": msgs("user", "hi")}, 400, "invalid_request_error"},
	}
	for i, c := range cases {
		r := e.do("POST", "/v1/chat/completions", e.key, c.body, nil)
		m := decode(t, r)
		typ, _ := m["error"].(map[string]any)["type"].(string)
		if r.StatusCode != c.code || typ != c.typ {
			t.Errorf("case %d: %d %v", i, r.StatusCode, m)
		}
	}
}

// TestClientToolsForgetThread checks that a Codex or Antigravity turn with
// client tools gets the whole conversation, and that the next turn does not
// resume a thread from before it.
func TestClientToolsForgetThread(t *testing.T) {
	for _, c := range []struct{ name, model string }{
		{provider.NameCodex, "codex"}, {provider.NameAntigravity, "antigravity"},
	} {
		t.Run(c.name, func(t *testing.T) { testClientToolsForgetThread(t, c.name, c.model) })
	}
}

func testClientToolsForgetThread(t *testing.T, name, model string) {
	e := newEnv(t, func(c *config.Config) { c.Codex.Enabled, c.Antigravity.Enabled = true, true })
	codex := &fakeToolAgent{}
	e.srv.Providers.Use(name, codex)
	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": model, "messages": msgs("user", "hi")}, nil)
	decode(t, r)
	if got := codex.fakeAgent.last().ResumeID; got != "" {
		t.Fatalf("first turn resumed %q", got)
	}
	convo := msgs("user", "hi", "assistant", "Hello world", "user", "Weather?")
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": model, "tools": []any{}, "tool_choice": "none", "messages": convo}, nil)
	decode(t, r)
	// tools [] is no tools: agent mode, resuming the thread.
	if got := codex.fakeAgent.last().ResumeID; got != "native-1" {
		t.Fatalf("agent turn resumed %q, want native-1", got)
	}
	convo = append(convo, map[string]string{"role": "assistant", "content": "Hello world"}, map[string]string{"role": "user", "content": "And Rome?"})
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": model, "tools": weatherTools, "messages": convo}, nil)
	_, _, calls := toolCallsOf(t, decode(t, r))
	if len(codex.reqs) != 1 || codex.reqs[0].ResumeID != "" || !strings.Contains(codex.reqs[0].Prompt, "Weather?") {
		t.Fatalf("tool turn request %+v", codex.reqs)
	}
	callID := calls[0].(map[string]any)["id"].(string)
	full := []map[string]any{}
	for _, m := range convo {
		full = append(full, map[string]any{"role": m["role"], "content": m["content"]})
	}
	full = withResult(callID, full...)
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": model, "tools": weatherTools, "messages": full}, nil)
	decode(t, r)
	full = append(full, map[string]any{"role": "assistant", "content": "It is sunny."}, map[string]any{"role": "user", "content": "Bye"})
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{
		"model": model, "messages": full}, nil)
	io.Copy(io.Discard, r.Body)
	r.Body.Close()
	last := codex.fakeAgent.last()
	if last.ResumeID != "" || !strings.Contains(last.Prompt, "Weather?") || !strings.Contains(last.Prompt, "Bye") {
		t.Fatalf("turn after tools resumed %q with prompt %q", last.ResumeID, last.Prompt)
	}
}
