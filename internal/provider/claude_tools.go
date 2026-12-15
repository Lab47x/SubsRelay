package provider

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lab47x/agenticid/internal/proc"
)

// MinClaudeToolsVersion is the oldest Claude Code that client tools were
// checked with (the spike's live run on macOS).
const MinClaudeToolsVersion = "2.1.322"

// claudeToolPrefix is how Claude Code names the tools of AgenticID's MCP
// server; the model sees the client's tools under it.
const claudeToolPrefix = "mcp__agid__"

// claudeMaxToolName keeps Claude Code's prefixed names within the 64
// characters model APIs allow.
const claudeMaxToolName = 64 - len(claudeToolPrefix)

// claudeToolUse is a client tool call seen in Claude Code's output.
type claudeToolUse struct {
	nativeID string // Claude's tool_use id
	call     ToolCall
	handed   bool // given to the client at a pause
	claimed  bool // Claude Code's MCP call for it arrived
	result   *string
}

// claudeToolRun is a Claude Code Run offering client tools through
// AgenticID's MCP server.
type claudeToolRun struct {
	cancel  context.CancelFunc
	ctx     context.Context
	names   toolNames
	hubID   string
	tmpDir  string
	lines   chan []byte
	done    chan struct{} // closed when the process has exited
	waitErr error
	stderr  limitedBuffer
	parser  *ClaudeParser

	mu      sync.Mutex
	uses    []*claudeToolUse
	waiting chan struct{} // signalled when an MCP call waits for a result
	changed chan struct{} // closed and replaced when uses or results change
	stopped bool
	once    sync.Once
}

// StartTools starts Claude Code with its own tools off and the client's
// tools offered through AgenticID's MCP server.
func (c *Claude) StartTools(req Request, tools []Tool) (ToolRun, error) {
	bin, why := c.program()
	if bin == "" {
		return nil, &Error{Type: "not_installed", Message: "claude: " + why + "; run `agid setup`"}
	}
	env, err := c.env()
	if err != nil {
		return nil, err
	}
	if err := checkToolsVersion(bin, env, "Claude Code", MinClaudeToolsVersion, "claude update"); err != nil {
		return nil, err
	}
	r := &claudeToolRun{names: newToolNames(tools, claudeMaxToolName), lines: make(chan []byte, 4096),
		done: make(chan struct{}), waiting: make(chan struct{}, 64), changed: make(chan struct{})}
	r.ctx, r.cancel = withTimeout(context.Background(), req.Grant.Timeout)
	ok := false
	defer func() {
		if !ok {
			r.Stop()
		}
	}()

	var allowed []string
	var mcpTools []map[string]any
	for _, t := range tools {
		name := r.names.toCLI[t.Name]
		allowed = append(allowed, claudeToolPrefix+name)
		var schema any
		_ = json.Unmarshal(t.schema(), &schema)
		mcpTools = append(mcpTools, map[string]any{"name": name, "description": t.Description, "inputSchema": schema})
	}
	args := []string{"-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages",
		"--restricted", "--tools", ""}
	if len(tools) > 0 {
		id, url, err := hub.add(&mcpRun{tools: mcpTools, call: r.mcpCall})
		if err != nil {
			return nil, &Error{Type: "provider_error", Message: "cannot start SubsRelay's MCP server: " + err.Error()}
		}
		r.hubID = id
		// The config holds the Run's secret, so it goes in a file only this
		// user can read, not on the command line, which others can see.
		if r.tmpDir, err = os.MkdirTemp("", "agid-run-"); err != nil {
			return nil, err
		}
		cfg, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{"agid": map[string]any{
			"type": "http", "url": url,
			"headers": map[string]string{"Authorization": "Bearer " + hub.secret(id)},
			// Lifts Claude Code's limit on a tool call that sends nothing
			// while the client runs its tool.
			"timeout": mcpTimeoutMS(req.Grant.Timeout),
		}}})
		file := filepath.Join(r.tmpDir, "mcp.json")
		if err := os.WriteFile(file, cfg, 0o600); err != nil {
			return nil, err
		}
		args = append(args, "--strict-mcp-config", "--mcp-config", file, "--allowedTools", strings.Join(allowed, ","))
	} else {
		args = append(args, "--strict-mcp-config")
	}
	args = append(args, "--permission-mode", "dontAsk", "--permission-prompts", "none")
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	if req.ResumeID != "" {
		args = append(args, "--resume", req.ResumeID)
	}
	if req.System != "" {
		args = append(args, "--append-system-prompt", req.System)
	}
	args = append(args, c.ExtraArgs...)
	env = append(env,
		// Without this, Claude Code adds a tool-search placeholder next to
		// MCP tools.
		"ENABLE_TOOL_SEARCH=false",
		// Claude Code gives up on an MCP call after 60 s by default.
		"MCP_TOOL_TIMEOUT="+strconv.Itoa(mcpTimeoutMS(req.Grant.Timeout)),
		// Keep every tool call in the foreground.
		"CLAUDE_CODE_DISABLE_BACKGROUND_TASKS=1",
	)

	cmd := proc.Prepare(exec.CommandContext(r.ctx, bin, args...))
	cmd.Dir, cmd.Env = req.Grant.Folder, env
	cmd.Stdin = strings.NewReader(req.Prompt)
	cmd.Stderr = &r.stderr
	cmd.Cancel = func() error {
		if runtime.GOOS == "windows" {
			return cmd.Process.Kill()
		}
		return cmd.Process.Signal(os.Interrupt)
	}
	cmd.WaitDelay = 10 * time.Second
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, &Error{Type: "not_installed", Message: fmt.Sprintf("cannot start %s: %v", bin, err)}
	}
	go func() {
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 64*1024), 32*1024*1024)
		for sc.Scan() {
			if line := sc.Bytes(); len(line) > 0 && line[0] == '{' {
				r.lines <- append([]byte(nil), line...)
			}
		}
		close(r.lines)
		r.waitErr = cmd.Wait()
		close(r.done)
	}()
	r.parser = &ClaudeParser{Emit: func(Event) {}, OnToolUse: r.onToolUse, OnToolResult: r.onToolResult}
	ok = true
	return r, nil
}

// mcpTimeoutMS is how long Claude Code may wait on one tool call: the Run's
// time limit, or an hour without one.
func mcpTimeoutMS(limit time.Duration) int {
	if limit <= 0 {
		limit = time.Hour
	}
	return int(limit / time.Millisecond)
}

func (h *mcpHub) secret(id string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if r := h.runs[id]; r != nil {
		return r.secret
	}
	return ""
}

// notify wakes everything waiting on a change. Callers hold r.mu.
func (r *claudeToolRun) notify() {
	close(r.changed)
	r.changed = make(chan struct{})
}

// onToolUse records a client tool call from Claude Code's output.
func (r *claudeToolRun) onToolUse(id, name string, input json.RawMessage) {
	client := r.names.client(strings.TrimPrefix(name, claudeToolPrefix))
	if !strings.HasPrefix(name, claudeToolPrefix) || client == "" {
		return // not a client tool; Claude Code answers it itself
	}
	args := string(input)
	if args == "" || args == "null" {
		args = "{}"
	}
	r.mu.Lock()
	r.uses = append(r.uses, &claudeToolUse{nativeID: id, call: ToolCall{ID: newCallID(), Name: client, Arguments: args}})
	r.notify()
	r.mu.Unlock()
}

// onToolResult notes that the model has a call's result. For a call Claude
// Code refused itself, such as one with arguments its schema rejects, no MCP
// call comes, so the client is never asked to run it.
func (r *claudeToolRun) onToolResult(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, u := range r.uses {
		if u.nativeID == id && u.result == nil && !u.handed {
			done := ""
			u.result = &done
		}
	}
}

// mcpCall answers Claude Code's MCP call for a client tool: it finds the
// tool call it belongs to, and waits until the client has sent the result.
func (r *claudeToolRun) mcpCall(ctx context.Context, name string, args, meta json.RawMessage) (string, error) {
	var m struct {
		ToolUseID string `json:"claudecode/toolUseId"`
	}
	_ = json.Unmarshal(meta, &m)
	deadline := time.Now().Add(5 * time.Second)
	r.mu.Lock()
	var use *claudeToolUse
	for {
		if r.stopped {
			r.mu.Unlock()
			return "", errors.New("the run ended")
		}
		if use = r.match(name, args, m.ToolUseID); use != nil || time.Now().After(deadline) {
			break
		}
		// The call can arrive before its line of output is read.
		ch := r.changed
		r.mu.Unlock()
		select {
		case <-ch:
		case <-time.After(100 * time.Millisecond):
		case <-ctx.Done():
			return "", ctx.Err()
		}
		r.mu.Lock()
	}
	if use == nil {
		client := r.names.client(name)
		if client == "" {
			r.mu.Unlock()
			return "", fmt.Errorf("unknown tool %q", name)
		}
		a := string(args)
		if a == "" || a == "null" {
			a = "{}"
		}
		use = &claudeToolUse{nativeID: m.ToolUseID, call: ToolCall{ID: newCallID(), Name: client, Arguments: a}}
		r.uses = append(r.uses, use)
	}
	use.claimed = true
	if use.result == nil {
		select {
		case r.waiting <- struct{}{}:
		default:
		}
	}
	for use.result == nil {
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
	res := *use.result
	r.mu.Unlock()
	return res, nil
}

// match finds the unclaimed tool call an MCP call belongs to: by Claude's
// tool_use id when Claude Code sends it, otherwise the first with the same
// tool and arguments, otherwise the first with the same tool. Callers hold
// r.mu.
func (r *claudeToolRun) match(name string, args json.RawMessage, nativeID string) *claudeToolUse {
	client := r.names.client(name)
	var sameName *claudeToolUse
	for _, u := range r.uses {
		if u.claimed {
			continue
		}
		if nativeID != "" && u.nativeID == nativeID {
			return u
		}
		if u.call.Name != client {
			continue
		}
		if jsonEqual(u.call.Arguments, string(args)) {
			return u
		}
		if sameName == nil {
			sameName = u
		}
	}
	if nativeID != "" {
		return nil
	}
	return sameName
}

func jsonEqual(a, b string) bool {
	var x, y any
	if json.Unmarshal([]byte(a), &x) != nil || json.Unmarshal([]byte(b), &y) != nil {
		return a == b
	}
	xa, _ := json.Marshal(x)
	ya, _ := json.Marshal(y)
	return string(xa) == string(ya)
}

func (r *claudeToolRun) Wait(ctx context.Context, emit func(Event)) (Step, error) {
	r.parser.Emit = emit
	defer func() { r.parser.Emit = func(Event) {} }()
	for {
		select {
		case line, ok := <-r.lines:
			if !ok {
				<-r.done
				return r.finish()
			}
			if err := r.parser.Line(line); err != nil {
				return Step{}, err
			}
		case <-r.waiting:
			// Claude Code is running a client tool, so the model's message
			// is complete. Read what is already written, then pause.
			r.drain(50 * time.Millisecond)
			if calls := r.hand(); len(calls) > 0 {
				return Step{Calls: calls}, nil
			}
		case <-ctx.Done():
			return Step{}, ctx.Err()
		}
	}
}

// drain parses the output lines that arrive within d.
func (r *claudeToolRun) drain(d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	for {
		select {
		case line, ok := <-r.lines:
			if !ok {
				return
			}
			_ = r.parser.Line(line)
		case <-t.C:
			return
		}
	}
}

// hand returns the calls the client has not been given yet and still has to
// answer.
func (r *claudeToolRun) hand() []ToolCall {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []ToolCall
	for _, u := range r.uses {
		if !u.handed && u.result == nil {
			u.handed = true
			out = append(out, u.call)
		}
	}
	return out
}

func (r *claudeToolRun) Answer(results []ToolResult) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return &Error{Type: "provider_error", Message: "the run has ended"}
	}
	for _, u := range r.uses {
		if u.handed && u.result == nil {
			text, _ := resultFor(results, u.call.ID)
			u.result = &text
		}
	}
	r.notify()
	return nil
}

func (r *claudeToolRun) finish() (Step, error) {
	var err error = r.waitErr
	if r.ctx.Err() != nil {
		if errors.Is(r.ctx.Err(), context.DeadlineExceeded) {
			err = &Error{Type: "timeout", Message: "the run took longer than its time limit"}
		} else {
			err = &Error{Type: "provider_error", Message: "the run was stopped"}
		}
	}
	res, err := r.parser.Finish(r.stderr.String(), err)
	if err != nil {
		return Step{}, err
	}
	return Step{Result: res}, nil
}

func (r *claudeToolRun) Stop() {
	r.once.Do(func() {
		r.mu.Lock()
		r.stopped = true
		r.notify()
		r.mu.Unlock()
		r.cancel()
		if r.hubID != "" {
			hub.remove(r.hubID)
		}
		if r.tmpDir != "" {
			os.RemoveAll(r.tmpDir)
		}
	})
}
