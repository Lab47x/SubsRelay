package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
)

// mockModel stands in for the Anthropic Messages API and the OpenAI Responses
// API, so the CLIs can be driven without a real sign-in. It answers the first
// request of a run with a call to the client tool, and any request that
// carries the tool's result with a short text answer that quotes it.
type mockModel struct {
	mu   sync.Mutex
	seen []modelRequest
}

type modelRequest struct {
	API   string   `json:"api"`
	Path  string   `json:"path"`
	Tools []string `json:"tools"`
	// HasToolResult is true when the request carried a tool result.
	HasToolResult bool   `json:"has_tool_result"`
	ToolResult    string `json:"tool_result,omitempty"`
}

func (m *mockModel) requests() []modelRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]modelRequest(nil), m.seen...)
}

func (m *mockModel) record(r modelRequest) {
	m.mu.Lock()
	m.seen = append(m.seen, r)
	m.mu.Unlock()
}

func (m *mockModel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	switch {
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/messages"):
		m.anthropic(w, body)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/responses"):
		m.responses(w, body)
	default:
		m.record(modelRequest{API: "other", Path: r.Method + " " + r.URL.Path})
		http.NotFound(w, r)
	}
}

// pickTool returns the advertised tool whose name ends in the client tool's
// name, so the mock calls it by whatever name the CLI gave it.
func pickTool(names []string) string {
	for _, n := range names {
		if strings.HasSuffix(n, clientToolName) {
			return n
		}
	}
	return ""
}

// ---- Anthropic Messages API ----

func (m *mockModel) anthropic(w http.ResponseWriter, body []byte) {
	var req struct {
		Model  string `json:"model"`
		Stream bool   `json:"stream"`
		Tools  []struct {
			Name string `json:"name"`
		} `json:"tools"`
		Messages []struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(body, &req)
	rec := modelRequest{API: "anthropic", Path: "/v1/messages"}
	for _, t := range req.Tools {
		rec.Tools = append(rec.Tools, t.Name)
	}
	if n := len(req.Messages); n > 0 {
		var blocks []struct {
			Type    string          `json:"type"`
			Content json.RawMessage `json:"content"`
		}
		if json.Unmarshal(req.Messages[n-1].Content, &blocks) == nil {
			for _, b := range blocks {
				if b.Type == "tool_result" {
					rec.HasToolResult = true
					rec.ToolResult = flattenContent(b.Content)
				}
			}
		}
	}
	m.record(rec)

	tool := pickTool(rec.Tools)
	var block map[string]any
	var delta map[string]any
	stop := "end_turn"
	switch {
	case rec.HasToolResult:
		text := "The tool said: " + rec.ToolResult
		block = map[string]any{"type": "text", "text": ""}
		delta = map[string]any{"type": "text_delta", "text": text}
	case tool != "":
		block = map[string]any{"type": "tool_use", "id": "toolu_spike1", "name": tool, "input": map[string]any{}}
		delta = map[string]any{"type": "input_json_delta", "partial_json": `{"city":"Paris"}`}
		stop = "tool_use"
	default:
		block = map[string]any{"type": "text", "text": ""}
		delta = map[string]any{"type": "text_delta", "text": "No client tool was offered."}
	}
	model := req.Model
	if model == "" {
		model = "claude-mock"
	}
	if !req.Stream {
		content := map[string]any{"type": "text", "text": delta["text"]}
		if stop == "tool_use" {
			content = map[string]any{"type": "tool_use", "id": "toolu_spike1", "name": tool, "input": map[string]any{"city": "Paris"}}
		}
		writeJSON(w, map[string]any{
			"id": "msg_spike", "type": "message", "role": "assistant", "model": model,
			"content": []any{content}, "stop_reason": stop, "stop_sequence": nil,
			"usage": map[string]any{"input_tokens": 10, "output_tokens": 5},
		})
		return
	}
	sse := newSSE(w)
	sse.event("message_start", map[string]any{"type": "message_start", "message": map[string]any{
		"id": "msg_spike", "type": "message", "role": "assistant", "model": model, "content": []any{},
		"stop_reason": nil, "stop_sequence": nil, "usage": map[string]any{"input_tokens": 10, "output_tokens": 1}}})
	sse.event("content_block_start", map[string]any{"type": "content_block_start", "index": 0, "content_block": block})
	sse.event("content_block_delta", map[string]any{"type": "content_block_delta", "index": 0, "delta": delta})
	sse.event("content_block_stop", map[string]any{"type": "content_block_stop", "index": 0})
	sse.event("message_delta", map[string]any{"type": "message_delta",
		"delta": map[string]any{"stop_reason": stop, "stop_sequence": nil}, "usage": map[string]any{"output_tokens": 5}})
	sse.event("message_stop", map[string]any{"type": "message_stop"})
}

// ---- OpenAI Responses API ----

func (m *mockModel) responses(w http.ResponseWriter, body []byte) {
	var req struct {
		Tools []map[string]any `json:"tools"`
		Input []map[string]any `json:"input"`
	}
	_ = json.Unmarshal(body, &req)
	rec := modelRequest{API: "responses", Path: "/v1/responses"}
	for _, t := range req.Tools {
		rec.Tools = append(rec.Tools, describeResponsesTool(t)...)
	}
	for _, it := range req.Input {
		if it["type"] == "function_call_output" {
			rec.HasToolResult = true
			rec.ToolResult = flattenAny(it["output"])
		}
	}
	m.record(rec)

	var item map[string]any
	switch tool := pickTool(rec.Tools); {
	case rec.HasToolResult:
		item = map[string]any{"type": "message", "role": "assistant", "id": "msg_spike", "status": "completed",
			"content": []any{map[string]any{"type": "output_text", "text": "The tool said: " + rec.ToolResult, "annotations": []any{}}}}
	case tool != "":
		ns, name := "", tool
		if i := strings.LastIndex(tool, "."); i >= 0 {
			ns, name = tool[:i], tool[i+1:]
		}
		item = map[string]any{"type": "function_call", "id": "fc_spike", "call_id": "call_spike1",
			"name": name, "arguments": `{"city":"Paris"}`, "status": "completed"}
		if ns != "" {
			item["namespace"] = ns
		}
	default:
		item = map[string]any{"type": "message", "role": "assistant", "id": "msg_spike", "status": "completed",
			"content": []any{map[string]any{"type": "output_text", "text": "No client tool was offered.", "annotations": []any{}}}}
	}
	resp := map[string]any{"id": "resp_spike", "object": "response", "status": "in_progress", "output": []any{}}
	sse := newSSE(w)
	sse.event("response.created", map[string]any{"type": "response.created", "response": resp})
	sse.event("response.output_item.added", map[string]any{"type": "response.output_item.added", "output_index": 0, "item": item})
	sse.event("response.output_item.done", map[string]any{"type": "response.output_item.done", "output_index": 0, "item": item})
	done := map[string]any{"id": "resp_spike", "object": "response", "status": "completed", "output": []any{item},
		"usage": map[string]any{"input_tokens": 10, "output_tokens": 5, "total_tokens": 15,
			"input_tokens_details": map[string]any{"cached_tokens": 0}, "output_tokens_details": map[string]any{"reasoning_tokens": 0}}}
	sse.event("response.completed", map[string]any{"type": "response.completed", "response": done})
}

// describeResponsesTool names a Responses API tool for the report:
// functions by name, namespaces as "ns.fn", hosted tools by type.
func describeResponsesTool(t map[string]any) []string {
	typ, _ := t["type"].(string)
	name, _ := t["name"].(string)
	switch typ {
	case "function", "custom":
		return []string{name}
	case "namespace":
		var out []string
		if inner, ok := t["tools"].([]any); ok {
			for _, x := range inner {
				if m, ok := x.(map[string]any); ok {
					n, _ := m["name"].(string)
					out = append(out, name+"."+n)
				}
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

func flattenContent(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) == nil {
		var b strings.Builder
		for _, p := range parts {
			b.WriteString(p.Text)
		}
		return b.String()
	}
	return string(raw)
}

func flattenAny(v any) string {
	b, _ := json.Marshal(v)
	return flattenContent(b)
}
