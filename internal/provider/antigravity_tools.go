package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Client tools on Antigravity (ADR 0007). The Run keeps SubsRelay's agent
// with no tools of its own, and offers the client's tools through the same
// MCP server as Claude Code. The server goes in a workspace MCP config in a
// folder of the Run's own, which only this user can read, because it holds
// the Run's secret. Each tool is marked eager, so the model sees it by name
// (mcp_subsrelay_<tool>) rather than through agy's call_mcp_tool. agy asks
// before each MCP call unless a permission rule allows it, and in headless
// mode a call nobody allows is refused without a word, so the Run allows
// SubsRelay's server, and nothing else, on the command line.

// antigravityMCPServer is the name of SubsRelay's MCP server in agy.
const antigravityMCPServer = "subsrelay"

// antigravityToolPrefix is how agy names an eager MCP tool to the model.
const antigravityToolPrefix = "mcp_" + antigravityMCPServer + "_"

// antigravityMaxToolName keeps the prefixed names within the 64 characters
// Gemini allows for a function name.
const antigravityMaxToolName = 64 - len(antigravityToolPrefix)

// antigravityToolSettings allows the calls to SubsRelay's MCP server.
const antigravityToolSettings = `{"permissions":{"allow":["mcp(` + antigravityMCPServer + `/*)"]}}`

// antigravityRunsDir holds the Runs' own folders, under the settings folder.
const antigravityRunsDir = "runs"

// agyToolCall is a client tool call agy made through the MCP server.
type agyToolCall struct {
	call   ToolCall
	handed bool // given to the client at a pause
	result *string
}

// agyToolRun is an Antigravity Run offering client tools.
type agyToolRun struct {
	ctx    context.Context
	cancel context.CancelFunc
	names  toolNames
	hubID  string
	dir    string // the Run's own folder, removed when the Run ends
	lines  chan []byte
	done   chan struct{} // closed when the process has exited
	stderr string
	runErr error
	parser *AntigravityParser
	// started is set once the process goroutine runs, which closes done.
	started bool

	mu      sync.Mutex
	calls   []*agyToolCall
	waiting chan struct{} // signalled when an MCP call waits for a result
	changed chan struct{} // closed and replaced when calls or results change
	stopped bool
	once    sync.Once
}

// StartTools starts agy with SubsRelay's agent, which has no tools of its
// own, and the client's tools offered through SubsRelay's MCP server.
func (a *Antigravity) StartTools(req Request, tools []Tool) (ToolRun, error) {
	if a.goos() == "darwin" {
		return nil, &Error{Type: "not_installed", Message: "Antigravity is " + AntigravityOnMac}
	}
	bin, why := a.program()
	if bin == "" {
		return nil, &Error{Type: "not_installed", Message: "agy: " + why}
	}
	env, err := a.prepare()
	if err != nil {
		return nil, err
	}
	r := &agyToolRun{names: newToolNames(tools, antigravityMaxToolName), lines: make(chan []byte, 4096),
		done: make(chan struct{}), waiting: make(chan struct{}, 64), changed: make(chan struct{})}
	r.ctx, r.cancel = withTimeout(context.Background(), req.Grant.Timeout)
	ok := false
	defer func() {
		if !ok {
			r.Stop()
		}
	}()
	if err := antigravityVersionOK(r.ctx, bin, env); err != nil {
		return nil, err
	}
	// A signed-out agy opens a Google sign-in page in a browser by itself.
	if signedIn, detail := antigravitySignedIn(r.ctx, bin, env); !signedIn {
		return nil, &Error{Type: "auth_error", Message: "Antigravity is not signed in for SubsRelay (" + detail + "); run `agid login antigravity`"}
	}

	runs := filepath.Join(a.SettingsDir, antigravityRunsDir)
	if err := os.MkdirAll(runs, 0o700); err != nil {
		return nil, &Error{Type: "provider_error", Message: fmt.Sprintf("cannot create %s: %v", runs, err)}
	}
	removeOldRuns(runs, 24*time.Hour)
	if r.dir, err = os.MkdirTemp(runs, "run-"); err != nil {
		return nil, &Error{Type: "provider_error", Message: fmt.Sprintf("cannot create a folder in %s: %v", runs, err)}
	}
	if len(tools) > 0 {
		if err := r.offer(tools, req.Grant.Timeout); err != nil {
			return nil, err
		}
	}

	args := append(a.Args(req), "--settings", antigravityToolSettings)
	r.parser = &AntigravityParser{Emit: func(Event) {}, ClientTool: r.clientTool}
	r.started = true
	go func() {
		r.stderr, r.runErr = runJSONL(r.ctx, bin, args, r.dir, env, antigravityInput(req), func(line []byte) error {
			r.lines <- append([]byte(nil), line...)
			return nil
		})
		close(r.lines)
		close(r.done)
	}()
	ok = true
	return r, nil
}

// offer registers the Run's tools with SubsRelay's MCP server and writes
// the workspace MCP config that points agy at it.
func (r *agyToolRun) offer(tools []Tool, limit time.Duration) error {
	var mcpTools []map[string]any
	eager := map[string]any{}
	for _, t := range tools {
		name := r.names.toCLI[t.Name]
		var schema any
		_ = json.Unmarshal(t.schema(), &schema)
		mcpTools = append(mcpTools, map[string]any{"name": name, "description": t.Description, "inputSchema": schema})
		eager[name] = map[string]any{"eager": true}
	}
	id, url, err := hub.add(&mcpRun{tools: mcpTools, call: r.mcpCall})
	if err != nil {
		return &Error{Type: "provider_error", Message: "cannot start SubsRelay's MCP server: " + err.Error()}
	}
	r.hubID = id
	cfg, _ := json.MarshalIndent(map[string]any{"mcpServers": map[string]any{antigravityMCPServer: map[string]any{
		"serverUrl": url,
		"headers":   map[string]string{"Authorization": "Bearer " + hub.secret(id)},
		// agy cuts a tool call off after 180 s by default; the client may
		// take as long as the Run may.
		"timeoutSeconds": mcpTimeoutMS(limit) / 1000,
		"tools":          eager,
	}}}, "", "  ")
	agents := filepath.Join(r.dir, ".agents")
	if err := os.Mkdir(agents, 0o700); err != nil {
		return &Error{Type: "provider_error", Message: fmt.Sprintf("cannot create %s: %v", agents, err)}
	}
	if err := os.WriteFile(filepath.Join(agents, "mcp_config.json"), cfg, 0o600); err != nil {
		return &Error{Type: "provider_error", Message: fmt.Sprintf("cannot write the MCP config: %v", err)}
	}
	return nil
}

// removeOldRuns removes Run folders older than age, which a crash left.
func removeOldRuns(dir string, age time.Duration) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && e.IsDir() && strings.HasPrefix(e.Name(), "run-") && time.Since(info.ModTime()) > age {
			os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
}

// clientTool gives the client's name for the tool a step calls, or "" when
// it is not one of the client's tools.
func (r *agyToolRun) clientTool(name string) string {
	cli, ok := strings.CutPrefix(name, antigravityToolPrefix)
	if !ok {
		return ""
	}
	return r.names.client(cli)
}

// notify wakes everything waiting on a change. Callers hold r.mu.
func (r *agyToolRun) notify() {
	close(r.changed)
	r.changed = make(chan struct{})
}

// mcpCall answers agy's MCP call for a client tool: it records the call for
// the next pause and waits until the client has sent the result.
func (r *agyToolRun) mcpCall(ctx context.Context, name string, args, _ json.RawMessage) (string, error) {
	client := r.names.client(name)
	if client == "" {
		return "", fmt.Errorf("unknown tool %q", name)
	}
	a := string(args)
	if a == "" || a == "null" {
		a = "{}"
	}
	r.mu.Lock()
	if r.stopped {
		r.mu.Unlock()
		return "", errors.New("the run ended")
	}
	c := &agyToolCall{call: ToolCall{ID: newCallID(), Name: client, Arguments: a}}
	r.calls = append(r.calls, c)
	r.notify()
	select {
	case r.waiting <- struct{}{}:
	default:
	}
	for c.result == nil {
		if r.stopped {
			r.mu.Unlock()
			return "", errors.New("the run ended")
		}
		ch := r.changed
		r.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			return "", ctx.Err()
		}
		r.mu.Lock()
	}
	res := *c.result
	r.mu.Unlock()
	return res, nil
}

func (r *agyToolRun) Wait(ctx context.Context, emit func(Event)) (Step, error) {
	r.parser.Emit = emit
	defer func() { r.parser.Emit = func(Event) {} }()
	for {
		select {
		case line, ok := <-r.lines:
			if !ok {
				<-r.done
				return r.finish()
			}
			if err := r.line(line); err != nil {
				return Step{}, err
			}
		case <-r.waiting:
			// agy is running a client tool. Read what is already written,
			// and give calls made at the same time a moment to arrive, then
			// pause.
			if err := r.drain(200 * time.Millisecond); err != nil {
				return Step{}, err
			}
			if calls := r.hand(); len(calls) > 0 {
				return Step{Calls: calls}, nil
			}
		case <-ctx.Done():
			return Step{}, ctx.Err()
		}
	}
}

// line parses one line of output. A line the parser refuses, such as a
// step with one of agy's own tools, stops agy and the Run.
func (r *agyToolRun) line(b []byte) error {
	if err := r.parser.Line(b); err != nil {
		r.Stop()
		return err
	}
	return nil
}

// drain parses the output lines that arrive within d.
func (r *agyToolRun) drain(d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	for {
		select {
		case line, ok := <-r.lines:
			if !ok {
				return nil
			}
			if err := r.line(line); err != nil {
				return err
			}
		case <-t.C:
			return nil
		}
	}
}

// hand returns the calls the client has not been given yet.
func (r *agyToolRun) hand() []ToolCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []ToolCall
	for _, c := range r.calls {
		if !c.handed && c.result == nil {
			c.handed = true
			out = append(out, c.call)
		}
	}
	return out
}

func (r *agyToolRun) Answer(results []ToolResult) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return &Error{Type: "provider_error", Message: "the run has ended"}
	}
	for _, c := range r.calls {
		if c.handed && c.result == nil {
			text, _ := resultFor(results, c.call.ID)
			c.result = &text
		}
	}
	r.notify()
	return nil
}

func (r *agyToolRun) finish() (Step, error) {
	err := r.runErr
	if r.ctx.Err() != nil && !errors.Is(r.ctx.Err(), context.DeadlineExceeded) {
		err = &Error{Type: "provider_error", Message: "the run was stopped"}
	}
	res, err := r.parser.Finish(r.stderr, err)
	if err != nil {
		return Step{}, err
	}
	return Step{Result: res}, nil
}

func (r *agyToolRun) Stop() {
	r.once.Do(func() {
		r.mu.Lock()
		r.stopped = true
		r.notify()
		r.mu.Unlock()
		r.cancel()
		if r.hubID != "" {
			hub.remove(r.hubID)
		}
		switch {
		case r.dir == "":
		case r.started:
			// Wait for agy to exit (it is stopped above) before removing
			// its folder, which holds the Run's secret.
			go func() {
				<-r.done
				os.RemoveAll(r.dir)
			}()
		default:
			os.RemoveAll(r.dir)
		}
	})
}
