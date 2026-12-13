package provider

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"

	"github.com/lab47x/agenticid/internal/keys"
)

// mcpHub is the MCP server inside AgenticID that offers a Run's client tools
// to Claude Code (ADR 0007). It listens on 127.0.0.1 only. Each Run has its
// own path and its own secret, which Claude Code sends from a config file
// only this user can read; any request without that Run's secret gets 401,
// and a Run's path stops answering when the Run ends.
//
// It speaks Streamable HTTP with plain JSON answers: a tools/call stays open
// until the client program sends the tool's result.
type mcpHub struct {
	once sync.Once
	base string // http://127.0.0.1:<port>/mcp/
	err  error

	mu   sync.Mutex
	runs map[string]*mcpRun
}

// mcpRun is one Run's tools and how to answer a call.
type mcpRun struct {
	secret string
	tools  []map[string]any
	// call blocks until the tool's result is known. meta is the request's
	// _meta, which may name Claude Code's tool_use id.
	call func(ctx context.Context, name string, args, meta json.RawMessage) (string, error)
}

var hub = &mcpHub{runs: map[string]*mcpRun{}}

func (h *mcpHub) start() error {
	h.once.Do(func() {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			h.err = err
			return
		}
		h.base = "http://" + ln.Addr().String() + "/mcp/"
		go http.Serve(ln, h)
	})
	return h.err
}

// add registers a Run and returns its URL and secret.
func (h *mcpHub) add(r *mcpRun) (id, url string, err error) {
	if err := h.start(); err != nil {
		return "", "", err
	}
	id = keys.RandomToken(20)
	r.secret = keys.RandomToken(40)
	h.mu.Lock()
	h.runs[id] = r
	h.mu.Unlock()
	return id, h.base + id, nil
}

func (h *mcpHub) remove(id string) {
	h.mu.Lock()
	delete(h.runs, id)
	h.mu.Unlock()
}

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc,omitempty"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   any             `json:"error,omitempty"`
}

func (h *mcpHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id, ok := strings.CutPrefix(r.URL.Path, "/mcp/")
	h.mu.Lock()
	run := h.runs[id]
	h.mu.Unlock()
	if !ok || run == nil || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+run.secret)) != 1 {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch r.Method {
	case http.MethodPost:
	case http.MethodDelete:
		w.WriteHeader(http.StatusOK)
		return
	default: // no server-to-client stream, which the spec allows
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 32<<20))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var msg rpcMessage
	if err := json.Unmarshal(body, &msg); err != nil {
		http.Error(w, "batches are not supported", http.StatusBadRequest)
		return
	}
	if len(msg.ID) == 0 { // a notification
		w.WriteHeader(http.StatusAccepted)
		return
	}
	resp := rpcMessage{JSONRPC: "2.0", ID: msg.ID}
	switch msg.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(msg.Params, &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = "2025-06-18"
		}
		resp.Result = map[string]any{
			"protocolVersion": p.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "agid", "version": "1"},
		}
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{"tools": run.tools}
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
			Meta      json.RawMessage `json:"_meta"`
		}
		_ = json.Unmarshal(msg.Params, &p)
		text, err := run.call(r.Context(), p.Name, p.Arguments, p.Meta)
		if err != nil {
			resp.Result = map[string]any{"content": []any{map[string]any{"type": "text", "text": err.Error()}}, "isError": true}
		} else {
			resp.Result = map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}, "isError": false}
		}
	default:
		resp.Error = map[string]any{"code": -32601, "message": "method not found: " + msg.Method}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}
