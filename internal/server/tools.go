package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/lab47x/agenticid/internal/keys"
	"github.com/lab47x/agenticid/internal/provider"
)

// Client tools (ADR 0007). A request to an Agent CLI that carries `tools`
// starts a Run with the CLI's own tools off and the client's offered. When
// the model calls a client tool, the Run pauses: the response returns the
// calls with finish_reason "tool_calls", and the CLI waits. The client's
// next request, ending in the tools' results, resumes the paused Run, but
// only with the Key that started it. A Run left paused longer than
// maxPause, or past its time limit, is stopped.

// maxPause is the longest a Run waits for a client's tool results.
var maxPause = 30 * time.Minute

// toolRun is a Run with client tools, from its first request to its last.
type toolRun struct {
	keyID    string
	provider string
	run      provider.ToolRun
	turn     *turn
	release  func() // the Run's place in the key's limits
	deadline time.Time
	timer    *time.Timer
	once     sync.Once
}

// end stops the Run and lets the session and the key's limits go.
func (p *toolRun) end() {
	p.once.Do(func() {
		p.run.Stop()
		p.turn.unpark()
		p.turn.end()
		p.release()
	})
}

// pausedRuns are the Runs waiting for tool results, by tool call id.
type pausedRuns struct {
	mu     sync.Mutex
	byCall map[string]*toolRun
}

func newPausedRuns() *pausedRuns { return &pausedRuns{byCall: map[string]*toolRun{}} }

// errForeignRun: the tool calls belong to another key's Run.
var errForeignRun = errors.New("foreign run")

// otherProvider: the tool calls belong to a Run of another provider.
type otherProvider struct{ name string }

func (e *otherProvider) Error() string { return "these tool results belong to a " + e.name + " run" }

// pause records that p waits for calls, until claimed or expired.
func (pr *pausedRuns) pause(p *toolRun, calls []provider.ToolCall) {
	wait := maxPause
	if !p.deadline.IsZero() {
		wait = min(wait, time.Until(p.deadline)+time.Second)
	}
	pr.mu.Lock()
	for _, c := range calls {
		pr.byCall[c.ID] = p
	}
	p.timer = time.AfterFunc(wait, func() {
		if pr.take(p) {
			p.end()
		}
	})
	pr.mu.Unlock()
	p.turn.park(p.keyID, func() {
		if pr.take(p) {
			p.end()
		}
	})
}

// claim takes the paused Run that any of callIDs belongs to, for keyID and
// provider prov. It returns nil when none is paused. A Run of another key
// (errForeignRun) or provider (*otherProvider) stays paused.
func (pr *pausedRuns) claim(keyID, prov string, callIDs []string) (*toolRun, error) {
	pr.mu.Lock()
	var p *toolRun
	for _, id := range callIDs {
		if p = pr.byCall[id]; p != nil {
			break
		}
	}
	switch {
	case p == nil:
		pr.mu.Unlock()
		return nil, nil
	case p.keyID != keyID:
		pr.mu.Unlock()
		return nil, errForeignRun
	case p.provider != prov:
		pr.mu.Unlock()
		return nil, &otherProvider{name: p.provider}
	}
	pr.mu.Unlock()
	if !pr.take(p) {
		return nil, nil
	}
	p.turn.unpark()
	return p, nil
}

// paused reports how many Runs wait for tool results.
func (pr *pausedRuns) paused() int {
	pr.mu.Lock()
	defer pr.mu.Unlock()
	seen := map[*toolRun]bool{}
	for _, p := range pr.byCall {
		seen[p] = true
	}
	return len(seen)
}

// take removes p from the paused Runs; false if it was not there.
func (pr *pausedRuns) take(p *toolRun) bool {
	pr.mu.Lock()
	defer pr.mu.Unlock()
	found := false
	for id, q := range pr.byCall {
		if q == p {
			delete(pr.byCall, id)
			found = true
		}
	}
	if found && p.timer != nil {
		p.timer.Stop()
	}
	return found
}

// parseTools reads a request's OpenAI-style tools. tool_choice "none"
// offers none, though the CLI's own tools stay off. Other tool_choice
// values are treated as "auto": the CLIs cannot force a call.
func parseTools(req ChatRequest) ([]provider.Tool, error) {
	if !hasTools(req) {
		return nil, nil
	}
	var raw []struct {
		Type     string `json:"type"`
		Function struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			Parameters  json.RawMessage `json:"parameters"`
		} `json:"function"`
	}
	if err := json.Unmarshal(req.Tools, &raw); err != nil {
		return nil, fmt.Errorf("tools must be an array of tools: %v", err)
	}
	var out []provider.Tool
	for _, t := range raw {
		if t.Type != "function" {
			return nil, fmt.Errorf("tools of type %q are not supported; use function tools", t.Type)
		}
		out = append(out, provider.Tool{Name: t.Function.Name, Description: t.Function.Description, Parameters: t.Function.Parameters})
	}
	if err := provider.CheckTools(out); err != nil {
		return nil, err
	}
	var choice string
	if json.Unmarshal(req.ToolChoice, &choice) == nil && choice == "none" {
		return nil, nil
	}
	return out, nil
}

// hasTools reports whether a request carries client tools.
func hasTools(req ChatRequest) bool {
	t := strings.TrimSpace(string(req.Tools))
	return t != "" && t != "null" && t != "[]"
}

// usesClientTools reports whether a request is served as a client-tool Run:
// it offers tools, or it sends the results of tool calls.
func usesClientTools(req ChatRequest) bool {
	if hasTools(req) {
		return true
	}
	_, convo := splitMessages(req.Messages)
	return len(convo) > 0 && isToolResult(convo[len(convo)-1])
}

// isToolResult reports whether m carries a client tool's result.
func isToolResult(m ChatMessage) bool { return m.Role == "tool" || m.Role == "function" }

// trailingResults are the tool messages at the end of a conversation.
func trailingResults(convo []ChatMessage) []provider.ToolResult {
	var out []provider.ToolResult
	for i := len(convo) - 1; i >= 0 && isToolResult(convo[i]); i-- {
		out = append([]provider.ToolResult{{CallID: convo[i].ToolCallID, Content: convo[i].Text()}}, out...)
	}
	return out
}

// chatTools serves a request with client tools: it resumes the paused Run
// the request's tool results belong to, or starts a new one.
func (s *Server) chatTools(w http.ResponseWriter, r *http.Request, cl *callLog, a *authed, model provider.Model, req ChatRequest) {
	tools, err := parseTools(req)
	if err != nil {
		s.fail(w, cl, 400, "invalid_request_error", err.Error())
		return
	}
	agent, ok := s.Providers.Agent(model.Provider).(provider.ToolAgent)
	if !ok {
		s.fail(w, cl, 400, "unsupported_parameter", fmt.Sprintf("Client tools are not supported for %s models yet. Remove `tools`.", model.Provider))
		return
	}
	system, convo := splitMessages(req.Messages)
	if len(convo) == 0 {
		s.fail(w, cl, 400, "invalid_request_error", "messages must have a user message")
		return
	}
	last := convo[len(convo)-1]
	forceNew := strings.EqualFold(r.Header.Get("X-Agid-New-Session"), "true")
	if isToolResult(last) {
		results := trailingResults(convo)
		ids := make([]string, len(results))
		for i, res := range results {
			ids[i] = res.CallID
		}
		p, err := s.toolRuns.claim(a.Key.ID, model.Provider, ids)
		var op *otherProvider
		switch {
		case errors.Is(err, errForeignRun):
			s.fail(w, cl, 404, "invalid_request_error", "session not found")
			return
		case errors.As(err, &op):
			s.fail(w, cl, 400, "invalid_request_error", fmt.Sprintf("%s, not %s", op.Error(), model.Provider))
			return
		}
		if p != nil {
			if err := p.run.Answer(results); err != nil {
				p.end()
				s.fail(w, cl, 502, "provider_error", err.Error())
				return
			}
			s.toolSegment(w, r, cl, model, req, p, convo)
			return
		}
		// Nothing is paused for these results (the Run expired, or
		// AgenticID restarted): a new session gets the whole conversation.
		forceNew = true
	} else if last.Role != "user" {
		s.fail(w, cl, 400, "invalid_request_error", "the last message must be a user message or tool results")
		return
	}

	t, err := s.sessions.begin(r.Context(), turnAsk{
		KeyID: a.Key.ID, Profile: a.Profile, Provider: model.Provider, Model: model.ID, Convo: convo,
		SessionID: requestedSession(r, req), ForceNew: forceNew, Folder: r.Header.Get("X-Agid-Cwd"),
	})
	if err != nil {
		s.reject(w, cl, err)
		return
	}
	release, ok := s.startRun(w, cl, a)
	if !ok {
		t.end()
		return
	}
	preq := provider.Request{Model: model.Sub, Prompt: t.Prompt, System: system, ResumeID: t.ResumeID, Grant: t.Grant}
	if model.Provider == provider.NameCodex || model.Provider == provider.NameAntigravity {
		// Each Codex turn with client tools starts a new thread (see
		// Codex.StartTools), so it gets the whole conversation, and leaves
		// no thread for a later turn to resume. Antigravity's tool turns
		// run in a folder of their own, which may not find a conversation
		// started elsewhere, so they do the same.
		preq.ResumeID, preq.Prompt = "", foldHistory(convo)
		t.dropNative = true
	}
	run, err := agent.StartTools(preq, tools)
	if err != nil {
		t.end()
		release()
		s.runFailed(w, cl, nil, err)
		return
	}
	p := &toolRun{keyID: a.Key.ID, provider: model.Provider, run: run, turn: t, release: release}
	if t.Grant.Timeout > 0 {
		p.deadline = time.Now().Add(t.Grant.Timeout)
	}
	s.toolSegment(w, r, cl, model, req, p, convo)
}

// toolSegment streams a Run until it pauses for tool calls, which it
// returns to the client, or finishes.
func (s *Server) toolSegment(w http.ResponseWriter, r *http.Request, cl *callLog, model provider.Model, req ChatRequest, p *toolRun, convo []ChatMessage) {
	cl.rec.SessionID = p.turn.ID()
	w.Header().Set("X-Agid-Session", p.turn.ID())
	id := "chatcmpl-" + keys.RandomToken(24)
	var sw *sseWriter
	if req.Stream {
		sw = newSSE(w, id, model.ID, r.Header.Get("X-Agid-Events") == "summary")
		defer sw.stop()
	}
	var streamed strings.Builder
	emit := func(e provider.Event) {
		if e.Type == provider.EventDelta {
			if cl.ttft == 0 {
				cl.ttft = time.Since(cl.start)
			}
			streamed.WriteString(e.Text)
		}
		if sw != nil {
			sw.event(e)
		}
	}
	step, err := p.run.Wait(r.Context(), emit)
	if err != nil {
		p.end()
		s.runFailed(w, cl, sw, err)
		return
	}
	if step.Result == nil {
		s.toolRuns.pause(p, step.Calls)
		cl.rec.Status, cl.rec.ToolCalls = 200, len(step.Calls)
		calls := make([]map[string]any, len(step.Calls))
		for i, c := range step.Calls {
			calls[i] = map[string]any{"id": c.ID, "type": "function",
				"function": map[string]any{"name": c.Name, "arguments": c.Arguments}}
		}
		if sw != nil {
			sw.toolCalls(calls)
			sw.finishWith("tool_calls", newUsage(0, 0, 0), p.turn.ID())
			return
		}
		var content any
		if streamed.Len() > 0 {
			content = streamed.String()
		}
		writeJSON(w, 200, map[string]any{
			"id": id, "object": "chat.completion", "created": time.Now().Unix(), "model": model.ID,
			"choices": []map[string]any{{"index": 0, "finish_reason": "tool_calls",
				"message": map[string]any{"role": "assistant", "content": content, "tool_calls": calls}}},
			"usage": newUsage(0, 0, 0),
			"agid":  map[string]any{"session_id": p.turn.ID()},
		})
		return
	}

	res := step.Result
	reply := res.Text
	if req.Stream && streamed.Len() > 0 {
		reply = streamed.String()
	}
	p.turn.setConvo(convo)
	cost, err := p.turn.commit(res, reply)
	if err != nil {
		s.Log.Warn("record session turn", "session", p.turn.ID(), "err", err)
	}
	p.end()
	cl.rec.Status = 200
	cl.rec.InputTokens, cl.rec.OutputTokens, cl.rec.CachedTokens = res.Usage.InputTokens, res.Usage.OutputTokens, res.Usage.CachedTokens
	cl.rec.CostUSD = cost
	if s.Cfg.LogContent {
		cl.rec.Prompt, cl.rec.Response = convo[len(convo)-1].Text(), res.Text
	}
	usage := newUsage(res.Usage.InputTokens, res.Usage.OutputTokens, res.Usage.CachedTokens)
	if sw != nil {
		sw.finish(usage, p.turn.ID())
		return
	}
	writeJSON(w, 200, map[string]any{
		"id": id, "object": "chat.completion", "created": time.Now().Unix(), "model": model.ID,
		"choices": []map[string]any{{"index": 0, "finish_reason": "stop",
			"message": map[string]any{"role": "assistant", "content": res.Text}}},
		"usage": usage,
		"agid":  map[string]any{"session_id": p.turn.ID()},
	})
}

// runFailed reports a Run that failed, on the stream if one is open.
func (s *Server) runFailed(w http.ResponseWriter, cl *callLog, sw *sseWriter, err error) {
	var pe *provider.Error
	typ, msg := "provider_error", err.Error()
	if errors.As(err, &pe) {
		typ, msg = pe.Type, pe.Message
	}
	if errors.Is(err, context.Canceled) {
		typ, msg = "client_closed", "the client disconnected"
	}
	code := statusFor(typ)
	cl.rec.Status, cl.rec.ErrorType, cl.rec.ErrorMessage = code, typ, msg
	if sw != nil {
		sw.fail(typ, msg)
	} else {
		writeError(w, code, typ, msg)
	}
}
