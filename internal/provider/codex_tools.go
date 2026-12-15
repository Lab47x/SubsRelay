package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/lab47x/agenticid/internal/policy"
	"github.com/lab47x/agenticid/internal/proc"
)

// MinCodexToolsVersion is the oldest Codex that client tools were checked
// with (the spike's live run on macOS).
const MinCodexToolsVersion = "0.167.0"

// codexToolArgs start the app-server with every tool of Codex's own
// switched off, so the model sees only the client's tools. A new Codex can
// add tools; the real-CLI test checks what the model is offered.
var codexToolArgs = []string{"app-server",
	"--disable", "shell_tool", "--disable", "goals", "--disable", "multi_agent", "--disable", "view_image",
	"--disable", "image_generation",
	// Codex signed in with ChatGPT otherwise starts a "codex_apps" MCP
	// server with ChatGPT's own tools.
	"--disable", "apps",
	"-c", `web_search="disabled"`, "-c", "tools.experimental_request_user_input.enabled=false",
}

// codexToolCommand is the app-server's command line for a grant. Codex's
// own tools are off, but a newer Codex could add one that reads files, so
// the grant's deny list applies here too, as in Agent mode.
func codexToolCommand(g policy.Grant) []string {
	return append(slices.Clone(codexToolArgs), codexPermissions("read-only", g)...)
}

// codexEvent is something the app-server sent that Wait acts on.
type codexEvent struct {
	delta string     // text for the reply
	item  string     // the agent message the delta belongs to
	call  *codexCall // a client tool call, waiting for its result
	done  bool       // the turn ended
	fail  string     // why the turn failed
}

type codexCall struct {
	call  ToolCall
	reply chan string
}

// codexToolRun is a Codex Run offering client tools as app-server dynamic
// tools on a fresh thread.
type codexToolRun struct {
	ctx    context.Context
	cancel context.CancelFunc
	names  toolNames
	rpc    *appServer
	stdin  interface{ Close() error }
	done   chan struct{}
	stderr limitedBuffer
	events chan codexEvent

	mu       sync.Mutex
	usage    Usage
	waiting  []*codexCall // handed to the client, not yet answered
	threadID string
	text     strings.Builder
	lastItem string
	calls    int
	once     sync.Once
}

// StartTools starts `codex app-server` with Codex's own tools off, opens a
// thread offering the client's tools, and starts the turn.
//
// The thread is ephemeral: dynamic tools are fixed when a thread starts, and
// a client can send other tools on its next turn, so every turn starts a new
// thread with the conversation so far in its prompt.
func (c *Codex) StartTools(req Request, tools []Tool) (ToolRun, error) {
	bin, why := c.program()
	if bin == "" {
		return nil, &Error{Type: "not_installed", Message: "codex: " + why + "; run `agid setup`"}
	}
	env, err := c.env()
	if err != nil {
		return nil, err
	}
	if err := checkToolsVersion(bin, env, "Codex", MinCodexToolsVersion, "codex update"); err != nil {
		return nil, err
	}
	r := &codexToolRun{names: newToolNames(tools, 64), done: make(chan struct{}), events: make(chan codexEvent, 4096)}
	r.ctx, r.cancel = withTimeout(context.Background(), req.Grant.Timeout)
	ok := false
	defer func() {
		if !ok {
			r.Stop()
		}
	}()

	perms := codexPermissions("read-only", req.Grant)
	cmd := proc.Prepare(exec.CommandContext(r.ctx, bin, codexToolCommand(req.Grant)...))
	cmd.Dir, cmd.Env = req.Grant.Folder, env
	cmd.Stderr = &r.stderr
	cmd.Cancel = func() error {
		if runtime.GOOS == "windows" {
			return cmd.Process.Kill()
		}
		return cmd.Process.Signal(os.Interrupt)
	}
	cmd.WaitDelay = 10 * time.Second
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, &Error{Type: "not_installed", Message: fmt.Sprintf("cannot start %s: %v", bin, err)}
	}
	r.stdin = stdin
	r.rpc = newAppServer(stdin, stdout, r.onNotify, r.onRequest)
	go func() {
		<-r.rpc.dead
		_ = cmd.Wait()
		close(r.done)
	}()

	ctx, cancel := context.WithTimeout(r.ctx, time.Minute)
	defer cancel()
	if _, err := r.rpc.call(ctx, "initialize", map[string]any{
		"clientInfo":   map[string]any{"name": "agid", "title": "SubsRelay", "version": "1"},
		"capabilities": map[string]any{"experimentalApi": true},
	}); err != nil {
		return nil, r.startErr(err)
	}
	r.rpc.notify("initialized", nil)
	var dyn []any
	for _, t := range tools {
		var schema any
		_ = json.Unmarshal(t.schema(), &schema)
		dyn = append(dyn, map[string]any{"type": "function", "name": r.names.toCLI[t.Name], "description": t.Description, "inputSchema": schema})
	}
	params := map[string]any{"cwd": req.Grant.Folder, "approvalPolicy": "never", "ephemeral": true, "dynamicTools": dyn}
	if perms == nil {
		// With the profile, the sandbox comes from it; a sandbox here
		// would replace it.
		params["sandbox"] = "read-only"
	}
	if req.Model != "" {
		params["model"] = req.Model
	}
	if req.System != "" {
		params["developerInstructions"] = req.System
	}
	res, err := r.rpc.call(ctx, "thread/start", params)
	if err != nil {
		return nil, r.startErr(err)
	}
	var ts struct {
		Thread struct {
			ID string `json:"id"`
		} `json:"thread"`
	}
	_ = json.Unmarshal(res, &ts)
	r.threadID = ts.Thread.ID
	// MCP servers Codex starts by itself would add their tools.
	res, err = r.rpc.call(ctx, "mcpServerStatus/list", map[string]any{"threadId": r.threadID, "detail": "toolsAndAuthOnly"})
	if err != nil {
		return nil, r.startErr(err)
	}
	var st struct {
		Data []struct {
			Name string `json:"name"`
		} `json:"data"`
	}
	_ = json.Unmarshal(res, &st)
	if len(st.Data) > 0 {
		var names []string
		for _, s := range st.Data {
			names = append(names, s.Name)
		}
		return nil, &Error{Type: "provider_error", Message: fmt.Sprintf(
			"Codex started MCP servers of its own (%s), whose tools the client did not send; remove them from %s", strings.Join(names, ", "), c.SettingsDir)}
	}
	if _, err := r.rpc.call(ctx, "turn/start", map[string]any{"threadId": r.threadID,
		"input": []any{map[string]any{"type": "text", "text": req.Prompt, "text_elements": []any{}}}}); err != nil {
		return nil, r.startErr(err)
	}
	ok = true
	return r, nil
}

func (r *codexToolRun) startErr(err error) error {
	msg := err.Error()
	if tail := r.stderr.String(); tail != "" {
		msg += ": " + tail
	}
	return &Error{Type: classify(msg), Message: msg}
}

func (r *codexToolRun) push(e codexEvent) {
	select {
	case r.events <- e:
	case <-r.ctx.Done():
	}
}

func (r *codexToolRun) onNotify(method string, params json.RawMessage) {
	switch method {
	case "item/agentMessage/delta":
		var p struct {
			Delta  string `json:"delta"`
			ItemID string `json:"itemId"`
		}
		_ = json.Unmarshal(params, &p)
		r.push(codexEvent{delta: p.Delta, item: p.ItemID})
	case "thread/tokenUsage/updated":
		var p struct {
			TokenUsage struct {
				Total struct {
					InputTokens       int64 `json:"inputTokens"`
					CachedInputTokens int64 `json:"cachedInputTokens"`
					OutputTokens      int64 `json:"outputTokens"`
				} `json:"total"`
			} `json:"tokenUsage"`
		}
		if json.Unmarshal(params, &p) == nil {
			r.mu.Lock()
			t := p.TokenUsage.Total
			r.usage = Usage{InputTokens: t.InputTokens, CachedTokens: t.CachedInputTokens, OutputTokens: t.OutputTokens}
			r.mu.Unlock()
		}
	case "error":
		var p struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
			WillRetry bool `json:"willRetry"`
		}
		if json.Unmarshal(params, &p) == nil && !p.WillRetry && p.Error.Message != "" {
			r.push(codexEvent{fail: p.Error.Message})
		}
	case "turn/completed":
		var p struct {
			Turn struct {
				Status string `json:"status"`
				Error  *struct {
					Message string `json:"message"`
				} `json:"error"`
			} `json:"turn"`
		}
		_ = json.Unmarshal(params, &p)
		e := codexEvent{done: true}
		if p.Turn.Status != "completed" {
			e.fail = "the turn ended as " + p.Turn.Status
			if p.Turn.Error != nil && p.Turn.Error.Message != "" {
				e.fail = p.Turn.Error.Message
			}
		}
		r.push(e)
	}
}

// onRequest answers the app-server's requests: client tool calls wait for
// the client's result; anything else, such as an approval, is declined,
// because nobody is there to answer.
func (r *codexToolRun) onRequest(method string, params json.RawMessage) (any, error) {
	if method != "item/tool/call" {
		return nil, fmt.Errorf("declined by SubsRelay: %s", method)
	}
	var p struct {
		Tool      string          `json:"tool"`
		Namespace *string         `json:"namespace"`
		Arguments json.RawMessage `json:"arguments"`
	}
	_ = json.Unmarshal(params, &p)
	name := r.names.client(p.Tool)
	if name == "" || (p.Namespace != nil && *p.Namespace != "") {
		return map[string]any{"success": false, "errorMessage": "unknown tool " + p.Tool}, nil
	}
	args := string(p.Arguments)
	if args == "" || args == "null" {
		args = "{}"
	}
	call := &codexCall{call: ToolCall{ID: newCallID(), Name: name, Arguments: args}, reply: make(chan string, 1)}
	r.push(codexEvent{call: call})
	select {
	case text := <-call.reply:
		return map[string]any{"contentItems": []any{map[string]any{"type": "inputText", "text": text}}, "success": true}, nil
	case <-r.ctx.Done():
		return nil, errors.New("the run ended")
	}
}

func (r *codexToolRun) Wait(ctx context.Context, emit func(Event)) (Step, error) {
	var calls []*codexCall
	var gather <-chan time.Time // open while more calls of the same response may come
	for {
		select {
		case e := <-r.events:
			switch {
			case e.call != nil:
				calls = append(calls, e.call)
				if gather == nil {
					gather = time.After(150 * time.Millisecond)
				}
			case e.fail != "":
				return Step{}, &Error{Type: classify(e.fail), Message: e.fail}
			case e.done:
				r.mu.Lock()
				res := &Result{Text: r.text.String(), Usage: r.usage, ToolCalls: r.calls}
				r.mu.Unlock()
				return Step{Result: res}, nil
			case e.delta != "":
				r.mu.Lock()
				text := e.delta
				if e.item != r.lastItem && r.text.Len() > 0 {
					text = "\n\n" + text
				}
				r.lastItem = e.item
				r.text.WriteString(text)
				r.mu.Unlock()
				emit(Event{Type: EventDelta, Text: text})
			}
		case <-gather:
			r.mu.Lock()
			r.waiting = calls
			r.calls += len(calls)
			// The final reply is what the model writes after the last
			// pause, as with Claude Code; earlier text went out with
			// its tool calls.
			r.text.Reset()
			r.lastItem = ""
			r.mu.Unlock()
			out := make([]ToolCall, len(calls))
			for i, c := range calls {
				out[i] = c.call
				emit(Event{Type: EventTool, Text: c.call.Name})
			}
			return Step{Calls: out}, nil
		case <-r.done:
			if len(r.events) > 0 {
				continue // what the app-server sent before it exited comes first
			}
			if errors.Is(r.ctx.Err(), context.DeadlineExceeded) {
				return Step{}, &Error{Type: "timeout", Message: "the run took longer than its time limit"}
			}
			msg := r.stderr.String()
			if msg == "" {
				msg = "codex exited before the turn finished"
			}
			return Step{}, &Error{Type: classify(msg), Message: msg}
		case <-ctx.Done():
			return Step{}, ctx.Err()
		}
	}
}

func (r *codexToolRun) Answer(results []ToolResult) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.waiting {
		text, _ := resultFor(results, c.call.ID)
		c.reply <- text
	}
	r.waiting = nil
	return nil
}

func (r *codexToolRun) Stop() {
	r.once.Do(func() {
		r.cancel()
		if r.stdin != nil {
			_ = r.stdin.Close()
		}
	})
}
