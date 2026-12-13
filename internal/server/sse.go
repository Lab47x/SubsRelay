package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/lab47x/agenticid/internal/provider"
)

// sseWriter streams chat.completion.chunk events and keepalives.
type sseWriter struct {
	mu      sync.Mutex
	w       http.ResponseWriter
	fl      http.Flusher
	id      string
	model   string
	created int64
	events  bool
	done    chan struct{}
	closed  bool
}

func newSSE(w http.ResponseWriter, id, model string, events bool) *sseWriter {
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	fl, _ := w.(http.Flusher)
	s := &sseWriter{w: w, fl: fl, id: id, model: model, created: time.Now().Unix(), events: events, done: make(chan struct{})}
	s.send(chunk{Choices: []chunkChoice{{Delta: map[string]any{"role": "assistant", "content": ""}}}})
	go s.keepalive()
	return s
}

func (s *sseWriter) keepalive() {
	t := time.NewTicker(keepaliveEvery)
	defer t.Stop()
	for {
		select {
		case <-s.done:
			return
		case <-t.C:
			s.mu.Lock()
			if !s.closed {
				fmt.Fprint(s.w, ": keepalive\n\n")
				s.flush()
			}
			s.mu.Unlock()
		}
	}
}

func (s *sseWriter) flush() {
	if s.fl != nil {
		s.fl.Flush()
	}
}

func (s *sseWriter) send(c chunk) {
	c.ID, c.Object, c.Created, c.Model = s.id, "chat.completion.chunk", s.created, s.model
	b, _ := json.Marshal(c)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	fmt.Fprintf(s.w, "data: %s\n\n", b)
	s.flush()
}

func (s *sseWriter) event(e provider.Event) {
	switch e.Type {
	case provider.EventDelta:
		if e.Text != "" {
			s.send(chunk{Choices: []chunkChoice{{Delta: map[string]any{"content": e.Text}}}})
		}
	case provider.EventTool:
		if s.events {
			s.send(chunk{Choices: []chunkChoice{{Delta: map[string]any{"reasoning_content": "[tool] " + e.Text + "\n"}}}})
		}
	}
}

func (s *sseWriter) finish(u *openAIUsage, sessionID string) {
	s.finishWith("stop", u, sessionID)
}

// finishWith ends the stream with the given finish_reason.
func (s *sseWriter) finishWith(reason string, u *openAIUsage, sessionID string) {
	s.send(chunk{Choices: []chunkChoice{{Delta: map[string]any{}, FinishReason: &reason}}, Usage: u,
		AgID: map[string]any{"session_id": sessionID}})
	s.end()
}

// toolCalls streams calls to client tools, one chunk per call, each whole.
func (s *sseWriter) toolCalls(calls []map[string]any) {
	for i, c := range calls {
		call := map[string]any{"index": i}
		for k, v := range c {
			call[k] = v
		}
		s.send(chunk{Choices: []chunkChoice{{Delta: map[string]any{"tool_calls": []any{call}}}}})
	}
}

func (s *sseWriter) fail(typ, msg string) {
	b, _ := json.Marshal(map[string]any{"error": map[string]any{"message": msg, "type": typ, "code": typ}})
	s.mu.Lock()
	if !s.closed {
		fmt.Fprintf(s.w, "data: %s\n\n", b)
	}
	s.mu.Unlock()
	s.end()
}

func (s *sseWriter) end() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	fmt.Fprint(s.w, "data: [DONE]\n\n")
	s.flush()
	s.closed = true
}

func (s *sseWriter) stop() {
	s.end()
	select {
	case <-s.done:
	default:
		close(s.done)
	}
}
