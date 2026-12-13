package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// runCodex drives `codex app-server` with the client's tool declared as a
// dynamic tool and Codex's own tools switched off, then makes the same checks
// as runClaude.
func runCodex(ctx context.Context, o options, env *harness) (rep cliReport) {
	rep = cliReport{CLI: "codex", Mode: o.mode}
	bin, err := exec.LookPath(o.codexBin)
	if err != nil {
		rep.Err = "codex not found: " + err.Error()
		return rep
	}
	rep.Binary = bin
	rep.Version = versionOf(ctx, bin)

	home := filepath.Join(o.configRoot, "codex")
	if err := os.MkdirAll(home, 0o700); err != nil {
		rep.Err = err.Error()
		return rep
	}
	rep.ConfigDir = home
	if o.mode == "mock" {
		cfg := fmt.Sprintf(`model = "gpt-spike"
model_provider = "spike"

[model_providers.spike]
name = "spike"
base_url = %q
wire_api = "responses"
env_key = "SPIKE_API_KEY"
`, env.baseURL+"/v1")
		if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(cfg), 0o600); err != nil {
			rep.Err = err.Error()
			return rep
		}
	}
	runDir, _ := os.MkdirTemp("", "agid-spike-run-")
	defer os.RemoveAll(runDir)

	args := []string{"app-server"}
	for _, f := range o.codexDisable {
		args = append(args, "--disable", f)
	}
	for _, c := range o.codexConfig {
		args = append(args, "-c", c)
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = runDir
	cmd.Env = cliEnv(o, map[string]string{"CODEX_HOME": home})
	if o.mode == "mock" {
		cmd.Env = append(cmd.Env, "SPIKE_API_KEY=spike-not-a-real-key")
	}
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	var stderr tailBuffer
	cmd.Stderr = &stderr
	start := time.Now()
	if err := cmd.Start(); err != nil {
		rep.Err = err.Error()
		return rep
	}
	rpc := newRPC(stdin, stdout, func(method string, params json.RawMessage) (any, error) {
		switch method {
		case "item/tool/call":
			var p struct {
				Namespace *string         `json:"namespace"`
				Tool      string          `json:"tool"`
				Arguments json.RawMessage `json:"arguments"`
			}
			_ = json.Unmarshal(params, &p)
			name := p.Tool
			if p.Namespace != nil && *p.Namespace != "" {
				name = *p.Namespace + "." + p.Tool
			}
			out := env.client.call("codex", name, p.Arguments)
			return map[string]any{"contentItems": []any{map[string]any{"type": "inputText", "text": out}}, "success": true}, nil
		default:
			// Approvals and anything else: decline, agid never asks a person.
			rep.Notes = append(rep.Notes, "server request declined: "+method)
			return nil, fmt.Errorf("declined by agid spike: %s", method)
		}
	})
	defer func() {
		_ = stdin.Close()
		_ = cmd.Wait()
		rep.StderrTail = stderr.String()
	}()

	step := func(method string, params any) (json.RawMessage, bool) {
		res, err := rpc.call(ctx, method, params)
		if err != nil {
			rep.Err = method + ": " + err.Error()
			return nil, false
		}
		return res, true
	}
	if _, ok := step("initialize", map[string]any{
		"clientInfo":   map[string]any{"name": "agid_spike", "title": "AgenticID spike", "version": "0.0.0"},
		"capabilities": map[string]any{"experimentalApi": true},
	}); !ok {
		return rep
	}
	rpc.notify("initialized", nil)

	threadParams := map[string]any{
		"cwd":            runDir,
		"approvalPolicy": "never",
		"sandbox":        "read-only",
		"ephemeral":      true,
		"dynamicTools": []any{map[string]any{
			"type": "function", "name": clientToolName, "description": clientToolDescription, "inputSchema": clientToolSchema,
		}},
	}
	if o.codexModel != "" {
		threadParams["model"] = o.codexModel
	}
	res, ok := step("thread/start", threadParams)
	if !ok {
		return rep
	}
	var ts struct {
		Thread struct {
			ID string `json:"id"`
		} `json:"thread"`
	}
	_ = json.Unmarshal(res, &ts)
	rep.SessionID = ts.Thread.ID

	// MCP servers Codex starts on its own (for example "codex_apps" when it is
	// signed in with ChatGPT) add tools the model sees. Mock mode cannot show
	// them, so ask Codex directly; this works in both modes.
	if res, ok := step("mcpServerStatus/list", map[string]any{"threadId": ts.Thread.ID, "detail": "toolsAndAuthOnly"}); ok {
		var st struct {
			Data []struct {
				Name  string                     `json:"name"`
				Tools map[string]json.RawMessage `json:"tools"`
			} `json:"data"`
		}
		_ = json.Unmarshal(res, &st)
		var servers []string
		for _, s := range st.Data {
			servers = append(servers, fmt.Sprintf("%s (%d tools)", s.Name, len(s.Tools)))
		}
		rep.check("no MCP servers of Codex's own", len(servers) == 0, "servers: "+strings.Join(servers, ", "))
	} else {
		// Fail the check, then let the run go on to the tool call.
		rep.check("no MCP servers of Codex's own", false, "mcpServerStatus/list failed: "+rep.Err)
		rep.Err = ""
	}
	if _, ok := step("turn/start", map[string]any{
		"threadId": ts.Thread.ID,
		"input": []any{map[string]any{"type": "text",
			"text": "What is the weather in Paris? Use the " + clientToolName + " tool, then tell me what it returned.", "text_elements": []any{}}},
	}); !ok {
		return rep
	}
	select {
	case <-rpc.turnDone:
	case <-ctx.Done():
		rep.Err = "timed out waiting for turn/completed"
	}
	rep.Duration = time.Since(start).Round(time.Millisecond).String()
	rep.FinalText = rpc.finalText()
	rep.Events = rpc.notifications()
	if e := rpc.turnError(); e != "" && rep.Err == "" {
		rep.Err = "turn failed: " + e
	}

	if o.mode == "mock" {
		tools := env.model.toolsFor("responses")
		rep.ToolsAtStart = tools
		only := len(tools) > 0
		for _, t := range tools {
			if !strings.HasSuffix(t, clientToolName) {
				only = false
			}
		}
		rep.check("built-in tools are off", only, "tools the model saw: "+strings.Join(tools, ", "))
		rep.check("client tool is offered", pickTool(tools) != "", strings.Join(tools, ", "))
	}
	finishChecks(&rep, env, "codex")
	return rep
}

// ---- a small JSON-RPC client for the app-server's stdio protocol ----

type rpcClient struct {
	w       io.Writer
	wmu     sync.Mutex
	handle  func(method string, params json.RawMessage) (any, error)
	mu      sync.Mutex
	nextID  int
	pending map[string]chan rpcReply
	notes   []string
	text    strings.Builder
	errText string

	turnDone chan struct{}
	doneOnce sync.Once
	dead     chan struct{} // closed when the app-server's output ends
}

type rpcReply struct {
	Result json.RawMessage
	Err    string
}

func newRPC(w io.Writer, r io.Reader, handle func(string, json.RawMessage) (any, error)) *rpcClient {
	c := &rpcClient{w: w, handle: handle, pending: map[string]chan rpcReply{}, turnDone: make(chan struct{}), dead: make(chan struct{})}
	go c.read(r)
	return c
}

func (c *rpcClient) send(v any) {
	b, _ := json.Marshal(v)
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_, _ = c.w.Write(append(b, '\n'))
}

func (c *rpcClient) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	c.nextID++
	id := fmt.Sprint(c.nextID)
	ch := make(chan rpcReply, 1)
	c.pending[id] = ch
	c.mu.Unlock()
	c.send(map[string]any{"id": c.nextID, "method": method, "params": params})
	select {
	case r := <-ch:
		if r.Err != "" {
			return nil, fmt.Errorf("%s", r.Err)
		}
		return r.Result, nil
	case <-c.dead:
		return nil, fmt.Errorf("app-server exited")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *rpcClient) notify(method string, params any) {
	m := map[string]any{"method": method}
	if params != nil {
		m["params"] = params
	}
	c.send(m)
}

func (c *rpcClient) read(r io.Reader) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 1<<20), 64<<20)
	for sc.Scan() {
		var m struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			continue
		}
		switch {
		case m.Method != "" && len(m.ID) > 0: // server request
			go func(id json.RawMessage, method string, params json.RawMessage) {
				c.mu.Lock()
				c.notes = append(c.notes, "request:"+method)
				c.mu.Unlock()
				res, err := c.handle(method, params)
				if err != nil {
					c.send(map[string]any{"id": id, "error": map[string]any{"code": -32000, "message": err.Error()}})
					return
				}
				c.send(map[string]any{"id": id, "result": res})
			}(m.ID, m.Method, m.Params)
		case m.Method != "": // notification
			c.onNotification(m.Method, m.Params)
		default: // response
			key := strings.Trim(string(m.ID), `"`)
			c.mu.Lock()
			ch := c.pending[key]
			delete(c.pending, key)
			c.mu.Unlock()
			if ch != nil {
				rep := rpcReply{Result: m.Result}
				if len(m.Error) > 0 && string(m.Error) != "null" {
					rep.Err = string(m.Error)
				}
				ch <- rep
			}
		}
	}
	close(c.dead)
	c.doneOnce.Do(func() { close(c.turnDone) })
}

func (c *rpcClient) onNotification(method string, params json.RawMessage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.notes) == 0 || c.notes[len(c.notes)-1] != method {
		c.notes = append(c.notes, method)
	}
	switch method {
	case "item/agentMessage/delta":
		var p struct {
			Delta string `json:"delta"`
		}
		_ = json.Unmarshal(params, &p)
		c.text.WriteString(p.Delta)
	case "item/completed":
		var p struct {
			Item struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"item"`
		}
		_ = json.Unmarshal(params, &p)
		if p.Item.Type == "agentMessage" && c.text.Len() == 0 {
			c.text.WriteString(p.Item.Text)
		}
	case "error":
		c.errText += string(params)
	case "turn/completed":
		var p struct {
			Turn struct {
				Status string          `json:"status"`
				Error  json.RawMessage `json:"error"`
			} `json:"turn"`
		}
		_ = json.Unmarshal(params, &p)
		if p.Turn.Status != "completed" {
			c.errText += " status=" + p.Turn.Status + " " + string(p.Turn.Error)
		}
		c.doneOnce.Do(func() { close(c.turnDone) })
	}
}

func (c *rpcClient) finalText() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.text.String()
}

func (c *rpcClient) notifications() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.notes...)
}

func (c *rpcClient) turnError() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return strings.TrimSpace(c.errText)
}
