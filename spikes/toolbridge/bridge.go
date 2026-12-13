package main

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"
)

// The client tool every scenario offers, in the shape an OpenAI-style client
// program sends it.
const clientToolName = "get_weather"

var clientToolSchema = map[string]any{
	"type":       "object",
	"properties": map[string]any{"city": map[string]any{"type": "string"}},
	"required":   []string{"city"},
}

const clientToolDescription = "Get the current weather for a city."

// toolCall is one call the CLI made to the client tool. agid would return it
// to the client program as tool_calls and wait for the client's next request.
type toolCall struct {
	CLI   string          `json:"cli"`
	Tool  string          `json:"tool"`
	Args  json.RawMessage `json:"arguments"`
	At    time.Time       `json:"at"`
	reply chan string
}

// fakeClient plays the client program: it takes each tool call, waits the
// configured delay (the time a real client spends running its tool), and
// answers. It records every call for the report.
type fakeClient struct {
	delay time.Duration
	calls chan *toolCall

	mu   sync.Mutex
	seen []toolCall
}

func newFakeClient(delay time.Duration) *fakeClient {
	c := &fakeClient{delay: delay, calls: make(chan *toolCall)}
	go func() {
		for call := range c.calls {
			c.mu.Lock()
			c.seen = append(c.seen, *call)
			c.mu.Unlock()
			go func(call *toolCall) {
				time.Sleep(c.delay)
				call.reply <- `{"city":"Paris","temp_c":18,"sky":"clear"}`
			}(call)
		}
	}()
	return c
}

// call hands a tool call to the client and blocks until it answers: this is
// the "pause" the tool bridge needs.
func (c *fakeClient) call(cli, tool string, args json.RawMessage) string {
	tc := &toolCall{CLI: cli, Tool: tool, Args: args, At: time.Now(), reply: make(chan string, 1)}
	c.calls <- tc
	return <-tc.reply
}

func (c *fakeClient) seenCalls() []toolCall {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]toolCall(nil), c.seen...)
}

// mcpServer is a minimal MCP server over Streamable HTTP, answering with
// plain JSON (no SSE stream). It offers the client's tools to Claude Code.
// It answers only requests that carry the secret made for the current Run
// (ADR 0007), and refuses everything while no Run is waiting.
type mcpServer struct {
	client   *fakeClient
	mu       sync.Mutex
	methods  []string
	secret   string
	rejected int
}

// newRunSecret makes a secret for one Run's MCP server.
func newRunSecret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// setSecret starts answering requests that carry secret; "" refuses all.
func (s *mcpServer) setSecret(secret string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.secret = secret
}

func (s *mcpServer) rejectedCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rejected
}

// authorized reports whether r carries the current Run's secret.
func (s *mcpServer) authorized(r *http.Request) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	ok := s.secret != "" && subtle.ConstantTimeCompare(
		[]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.secret)) == 1
	if !ok {
		s.rejected++
	}
	return ok
}

// probeMCP sends an initialize request to the MCP server with the given
// Authorization header ("" sends none) and returns the HTTP status.
func probeMCP(url, authorization string) int {
	req, _ := http.NewRequest(http.MethodPost, url, bytes.NewReader([]byte(
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

func (s *mcpServer) seenMethods() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.methods...)
}

type rpcMsg struct {
	JSONRPC string          `json:"jsonrpc,omitempty"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   any             `json:"error,omitempty"`
}

func (s *mcpServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.authorized(r) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch r.Method {
	case http.MethodGet:
		// No server-to-client stream: allowed by the spec.
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	case http.MethodDelete:
		w.WriteHeader(http.StatusOK)
		return
	case http.MethodPost:
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	body, _ := io.ReadAll(r.Body)
	var msg rpcMsg
	if err := json.Unmarshal(body, &msg); err != nil {
		http.Error(w, "batches are not supported in the spike", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	s.methods = append(s.methods, msg.Method)
	s.mu.Unlock()
	if len(msg.ID) == 0 { // notification
		w.WriteHeader(http.StatusAccepted)
		return
	}
	resp := rpcMsg{JSONRPC: "2.0", ID: msg.ID}
	switch msg.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(msg.Params, &p)
		resp.Result = map[string]any{
			"protocolVersion": p.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "agid", "version": "spike"},
		}
		w.Header().Set("Mcp-Session-Id", "spike-session")
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{"tools": []any{map[string]any{
			"name": clientToolName, "description": clientToolDescription, "inputSchema": clientToolSchema,
		}}}
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		_ = json.Unmarshal(msg.Params, &p)
		out := s.client.call("claude", p.Name, p.Arguments)
		resp.Result = map[string]any{"content": []any{map[string]any{"type": "text", "text": out}}, "isError": false}
	default:
		resp.Error = map[string]any{"code": -32601, "message": "method not found: " + msg.Method}
	}
	writeJSON(w, resp)
}
