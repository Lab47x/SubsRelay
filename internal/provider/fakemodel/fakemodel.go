// Package fakemodel is a scripted stand-in for the Anthropic Messages API and
// the OpenAI Responses API, so tests can drive the real Claude Code and Codex
// CLIs without a sign-in. A test decides each answer with a Script.
package fakemodel

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
)

// Request is what the fake model saw in one call.
type Request struct {
	API   string   // "anthropic" or "responses"
	Tools []string // tool names offered to the model, "ns.fn" for namespaced ones
	// Results are the tool results in the request, oldest first.
	Results []string
	// System is the system prompt, or the instructions plus any developer
	// and system messages.
	System string
	// User is the text of the latest user message.
	User string
}

// Call is a tool call the fake model makes.
type Call struct {
	ID   string // empty: one is made up
	Name string // as the CLI offered it, e.g. "mcp__agid__get_weather"
	Args string // JSON
}

// Reply is the fake model's answer: text, tool calls, or both.
type Reply struct {
	Text  string
	Calls []Call
}

// Script decides the answer to each request.
type Script func(Request) Reply

// Server is the fake model. Point Claude Code at URL (ANTHROPIC_BASE_URL)
// and Codex at URL+"/v1" (a model provider with wire_api = "responses").
type Server struct {
	URL    string
	script Script
	srv    *httptest.Server

	mu   sync.Mutex
	seen []Request
	n    int
}

// New starts a fake model that answers with script.
func New(script Script) *Server {
	s := &Server{script: script}
	s.srv = httptest.NewServer(s)
	s.URL = s.srv.URL
	return s
}

// Close stops the server.
func (s *Server) Close() { s.srv.Close() }

// Requests returns every request seen so far.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.seen...)
}

func (s *Server) record(r Request) Reply {
	s.mu.Lock()
	s.seen = append(s.seen, r)
	s.mu.Unlock()
	return s.script(r)
}

func (s *Server) nextID(prefix string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.n++
	return fmt.Sprintf("%s%d", prefix, s.n)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	switch {
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/messages/count_tokens"):
		writeJSON(w, map[string]any{"input_tokens": 10})
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/messages"):
		s.anthropic(w, body)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/responses"):
		s.responses(w, body)
	default:
		http.NotFound(w, r)
	}
}

// ---- Anthropic Messages API ----

func (s *Server) anthropic(w http.ResponseWriter, body []byte) {
	var req struct {
		Model  string          `json:"model"`
		Stream bool            `json:"stream"`
		System json.RawMessage `json:"system"`
		Tools  []struct {
			Name string `json:"name"`
		} `json:"tools"`
		Messages []struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(body, &req)
	in := Request{API: "anthropic", System: Flatten(req.System)}
	for _, t := range req.Tools {
		in.Tools = append(in.Tools, t.Name)
	}
	for _, m := range req.Messages {
		var blocks []struct {
			Type    string          `json:"type"`
			Text    string          `json:"text"`
			Content json.RawMessage `json:"content"`
		}
		if json.Unmarshal(m.Content, &blocks) != nil {
			if m.Role == "user" {
				in.User = Flatten(m.Content)
			}
			continue
		}
		var text []string
		for _, b := range blocks {
			switch b.Type {
			case "tool_result":
				in.Results = append(in.Results, Flatten(b.Content))
			case "text":
				text = append(text, b.Text)
			}
		}
		if m.Role == "user" && len(text) > 0 {
			in.User = strings.Join(text, "\n")
		}
	}
	out := s.record(in)

	model := req.Model
	if model == "" {
		model = "claude-fake"
	}
	var blocks []map[string]any
	if out.Text != "" {
		blocks = append(blocks, map[string]any{"type": "text", "text": out.Text})
	}
	for _, c := range out.Calls {
		id := c.ID
		if id == "" {
			id = s.nextID("toolu_fake")
		}
		var input any = map[string]any{}
		if c.Args != "" {
			_ = json.Unmarshal([]byte(c.Args), &input)
		}
		blocks = append(blocks, map[string]any{"type": "tool_use", "id": id, "name": c.Name, "input": input})
	}
	stop := "end_turn"
	if len(out.Calls) > 0 {
		stop = "tool_use"
	}
	usage := map[string]any{"input_tokens": 10, "output_tokens": 5}
	if !req.Stream {
		writeJSON(w, map[string]any{"id": s.nextID("msg_fake"), "type": "message", "role": "assistant", "model": model,
			"content": blocks, "stop_reason": stop, "stop_sequence": nil, "usage": usage})
		return
	}
	sse := newSSE(w)
	sse.event("message_start", map[string]any{"type": "message_start", "message": map[string]any{
		"id": s.nextID("msg_fake"), "type": "message", "role": "assistant", "model": model, "content": []any{},
		"stop_reason": nil, "stop_sequence": nil, "usage": map[string]any{"input_tokens": 10, "output_tokens": 1}}})
	for i, b := range blocks {
		start, delta := map[string]any{}, map[string]any{}
		switch b["type"] {
		case "text":
			start = map[string]any{"type": "text", "text": ""}
			delta = map[string]any{"type": "text_delta", "text": b["text"]}
		case "tool_use":
			start = map[string]any{"type": "tool_use", "id": b["id"], "name": b["name"], "input": map[string]any{}}
			args, _ := json.Marshal(b["input"])
			delta = map[string]any{"type": "input_json_delta", "partial_json": string(args)}
		}
		sse.event("content_block_start", map[string]any{"type": "content_block_start", "index": i, "content_block": start})
		sse.event("content_block_delta", map[string]any{"type": "content_block_delta", "index": i, "delta": delta})
		sse.event("content_block_stop", map[string]any{"type": "content_block_stop", "index": i})
	}
	sse.event("message_delta", map[string]any{"type": "message_delta",
		"delta": map[string]any{"stop_reason": stop, "stop_sequence": nil}, "usage": map[string]any{"output_tokens": 5}})
	sse.event("message_stop", map[string]any{"type": "message_stop"})
}

// ---- OpenAI Responses API ----

func (s *Server) responses(w http.ResponseWriter, body []byte) {
	var req struct {
		Instructions string           `json:"instructions"`
		Tools        []map[string]any `json:"tools"`
		Input        []map[string]any `json:"input"`
	}
	_ = json.Unmarshal(body, &req)
	in := Request{API: "responses", System: req.Instructions}
	for _, t := range req.Tools {
		in.Tools = append(in.Tools, toolNames(t)...)
	}
	for _, it := range req.Input {
		switch it["type"] {
		case "function_call_output", "custom_tool_call_output":
			in.Results = append(in.Results, flattenAny(it["output"]))
		case "message", nil:
			switch it["role"] {
			case "user":
				in.User = flattenAny(it["content"])
			case "developer", "system":
				in.System = strings.TrimSpace(in.System + "\n" + flattenAny(it["content"]))
			}
		}
	}
	out := s.record(in)

	var items []map[string]any
	if out.Text != "" {
		items = append(items, map[string]any{"type": "message", "role": "assistant", "id": s.nextID("msg_fake"), "status": "completed",
			"content": []any{map[string]any{"type": "output_text", "text": out.Text, "annotations": []any{}}}})
	}
	for _, c := range out.Calls {
		id := c.ID
		if id == "" {
			id = s.nextID("call_fake")
		}
		ns, name := "", c.Name
		if i := strings.LastIndex(c.Name, "."); i >= 0 {
			ns, name = c.Name[:i], c.Name[i+1:]
		}
		item := map[string]any{"type": "function_call", "id": s.nextID("fc_fake"), "call_id": id,
			"name": name, "arguments": c.Args, "status": "completed"}
		if ns != "" {
			item["namespace"] = ns
		}
		items = append(items, item)
	}
	respID := s.nextID("resp_fake")
	sse := newSSE(w)
	sse.event("response.created", map[string]any{"type": "response.created",
		"response": map[string]any{"id": respID, "object": "response", "status": "in_progress", "output": []any{}}})
	for i, it := range items {
		sse.event("response.output_item.added", map[string]any{"type": "response.output_item.added", "output_index": i, "item": it})
		if it["type"] == "message" {
			sse.event("response.output_text.delta", map[string]any{"type": "response.output_text.delta",
				"output_index": i, "content_index": 0, "item_id": it["id"], "delta": out.Text})
		}
		sse.event("response.output_item.done", map[string]any{"type": "response.output_item.done", "output_index": i, "item": it})
	}
	sse.event("response.completed", map[string]any{"type": "response.completed", "response": map[string]any{
		"id": respID, "object": "response", "status": "completed", "output": items,
		"usage": map[string]any{"input_tokens": 10, "output_tokens": 5, "total_tokens": 15,
			"input_tokens_details": map[string]any{"cached_tokens": 0}, "output_tokens_details": map[string]any{"reasoning_tokens": 0}}}})
}

// toolNames names a Responses API tool: functions by name, namespaces as
// "ns.fn", hosted tools by type.
func toolNames(t map[string]any) []string {
	typ, _ := t["type"].(string)
	name, _ := t["name"].(string)
	switch typ {
	case "function", "custom":
		return []string{name}
	case "namespace":
		var out []string
		inner, _ := t["tools"].([]any)
		for _, x := range inner {
			if m, ok := x.(map[string]any); ok {
				n, _ := m["name"].(string)
				out = append(out, name+"."+n)
			}
		}
		return out
	default:
		if name != "" {
			return []string{typ + ":" + name}
		}
		return []string{typ}
	}
}

// ---- helpers ----

type sseWriter struct {
	w http.ResponseWriter
	f http.Flusher
}

func newSSE(w http.ResponseWriter) *sseWriter {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	f, _ := w.(http.Flusher)
	return &sseWriter{w: w, f: f}
}

func (s *sseWriter) event(name string, data any) {
	b, _ := json.Marshal(data)
	fmt.Fprintf(s.w, "event: %s\ndata: %s\n\n", name, b)
	if s.f != nil {
		s.f.Flush()
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// Flatten turns message content (a string, or an array of parts with text)
// into plain text.
func Flatten(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) == nil {
		var b []string
		for _, p := range parts {
			if p.Text != "" {
				b = append(b, p.Text)
			}
		}
		return strings.Join(b, "\n")
	}
	return string(raw)
}

func flattenAny(v any) string {
	b, _ := json.Marshal(v)
	return Flatten(b)
}
