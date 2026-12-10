package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Codex runs turns on the local `codex` CLI with `codex exec --json`.
// The CLI keeps its own ChatGPT sign-in; AgenticID never reads it.
type Codex struct {
	Binary    string
	ExtraArgs []string
	ExtraEnv  map[string]string // e.g. CODEX_API_KEY when the user chose API-key auth
	// DenyRead lists files and folders that sandboxed commands may not read,
	// such as AgenticID's secrets. Codex's sandboxes limit writes but can read
	// the whole disk, so these are denied through a permissions profile. Deny
	// files rather than the data folder itself: a denied folder that holds the
	// run's folder stops Codex's read-only runs from starting.
	DenyRead []string

	mu        sync.Mutex
	versionOK bool
}

// MinCodexVersion is the first Codex release whose permission profiles can
// extend the built-in sandboxes, which DenyRead relies on.
const MinCodexVersion = "0.133.0"

func (c *Codex) Name() string { return "codex" }

// Args builds the command line. schemaFile is a path or "".
//
// For the read-only and workspace-write sandboxes, AgenticID passes a
// permissions profile, "agid", that extends Codex's built-in :read-only or
// :workspace profile and denies DenyRead. Command-line -c settings win over
// the user's config.toml, including its sandbox_mode.
func (c *Codex) Args(req Request, schemaFile string) []string {
	sandbox := req.Permissions.CodexSandbox
	if sandbox == "" {
		sandbox = "read-only"
	}
	args := []string{"exec", "--json", "--skip-git-repo-check"}
	base := map[string]string{"read-only": ":read-only", "workspace-write": ":workspace"}[sandbox]
	if base != "" && len(c.DenyRead) > 0 {
		var fs []string
		for _, d := range c.DenyRead {
			fs = append(fs, tomlString(d)+"="+tomlString("deny"))
		}
		args = append(args,
			"-c", `default_permissions="agid"`,
			"-c", "permissions.agid={extends="+tomlString(base)+", filesystem={"+strings.Join(fs, ", ")+"}}")
	} else {
		args = append(args, "--sandbox", sandbox)
	}
	if req.Cwd != "" {
		args = append(args, "-C", req.Cwd)
	}
	if req.Model != "" {
		args = append(args, "-m", req.Model)
	}
	if schemaFile != "" {
		args = append(args, "--output-schema", schemaFile)
	}
	args = append(args, c.ExtraArgs...)
	if req.ResumeID != "" {
		args = append(args, "resume", req.ResumeID)
	}
	return append(args, "-") // prompt from stdin
}

// tomlString quotes s as a TOML basic string.
func tomlString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, "\\u%04x", r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// checkVersion refuses Codex releases older than MinCodexVersion, which would
// ignore the permissions profile and fall back to the user's own sandbox
// settings. A version it cannot read is allowed.
func (c *Codex) checkVersion(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.versionOK {
		return nil
	}
	bin, err := exec.LookPath(c.Binary)
	if err != nil {
		return &Error{Type: "not_installed", Message: fmt.Sprintf("%s not found; run `agid setup`", c.Binary)}
	}
	if err := CheckLauncher(bin, runtime.GOOS); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--version")
	cmd.Env = SafeEnv(c.ExtraEnv)
	out, err := cmd.Output()
	if err != nil {
		return nil // the run itself will report what is wrong
	}
	v := codexVersion(string(out))
	if v != "" && versionLess(v, MinCodexVersion) {
		return &Error{Type: "not_installed", Message: fmt.Sprintf(
			"Codex %s is too old: AgenticID needs %s or later for its sandbox settings; run `codex update`", v, MinCodexVersion)}
	}
	c.versionOK = true
	return nil
}

// codexVersion reads "codex-cli 0.175.0" and returns "0.175.0".
func codexVersion(out string) string {
	for _, f := range strings.Fields(out) {
		if f != "" && f[0] >= '0' && f[0] <= '9' && strings.Count(f, ".") >= 1 {
			return f
		}
	}
	return ""
}

// versionLess compares dotted numeric versions; a pre-release suffix such as
// "-alpha.1" is ignored.
func versionLess(a, b string) bool {
	pa, pb := versionParts(a), versionParts(b)
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			return pa[i] < pb[i]
		}
	}
	return false
}

func versionParts(v string) [3]int {
	var out [3]int
	v, _, _ = strings.Cut(v, "-")
	for i, p := range strings.SplitN(v, ".", 3) {
		n, _ := strconv.Atoi(p)
		out[i] = n
	}
	return out
}

type codexLine struct {
	Type     string     `json:"type"`
	ThreadID string     `json:"thread_id"`
	Item     *codexItem `json:"item"`
	Usage    *struct {
		InputTokens       int64 `json:"input_tokens"`
		CachedInputTokens int64 `json:"cached_input_tokens"`
		OutputTokens      int64 `json:"output_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
	Message string `json:"message"`
}

type codexItem struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Text    string `json:"text"`
	Command string `json:"command"`
	Server  string `json:"server"`
	Tool    string `json:"tool"`
	Query   string `json:"query"`
}

func (c *Codex) Run(ctx context.Context, req Request, emit func(Event)) (*Result, error) {
	if req.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, req.Timeout)
		defer cancel()
	}
	schemaFile := ""
	if req.JSONSchema != "" {
		f, err := os.CreateTemp("", "agid-schema-*.json")
		if err != nil {
			return nil, err
		}
		f.WriteString(req.JSONSchema)
		f.Close()
		defer os.Remove(f.Name())
		schemaFile = f.Name()
	}
	prompt := req.Prompt
	if req.System != "" {
		prompt = "Instructions from the calling application:\n" + req.System + "\n\n---\n\n" + req.Prompt
	}
	if err := c.checkVersion(ctx); err != nil {
		return nil, err
	}
	p := &CodexParser{Emit: emit}
	stderr, err := runJSONL(ctx, c.Binary, c.Args(req, schemaFile), req.Cwd, SafeEnv(c.ExtraEnv), prompt, p.Line)
	return p.Finish(stderr, err)
}

// CodexParser turns `codex exec --json` lines into events and a result.
type CodexParser struct {
	Emit      func(Event)
	res       Result
	messages  []string
	failure   string
	completed bool
}

func (p *CodexParser) Line(b []byte) error {
	var l codexLine
	if json.Unmarshal(b, &l) != nil {
		return nil
	}
	switch l.Type {
	case "thread.started":
		p.res.NativeID = l.ThreadID
	case "item.started":
		if l.Item != nil {
			switch l.Item.Type {
			case "command_execution":
				p.res.ToolCalls++
				p.Emit(Event{Type: EventTool, Text: "shell: " + l.Item.Command})
			case "mcp_tool_call":
				p.res.ToolCalls++
				p.Emit(Event{Type: EventTool, Text: "mcp: " + l.Item.Server + "/" + l.Item.Tool})
			case "web_search":
				p.res.ToolCalls++
				p.Emit(Event{Type: EventTool, Text: "web search: " + l.Item.Query})
			}
		}
	case "item.completed":
		if l.Item == nil {
			break
		}
		switch l.Item.Type {
		case "agent_message":
			text := l.Item.Text
			if len(p.messages) > 0 {
				text = "\n\n" + text
			}
			p.messages = append(p.messages, l.Item.Text)
			p.Emit(Event{Type: EventDelta, Text: text})
		case "file_change":
			p.res.ToolCalls++
			p.Emit(Event{Type: EventTool, Text: "file change"})
		}
	case "turn.completed":
		p.completed = true
		if l.Usage != nil {
			p.res.Usage.InputTokens += l.Usage.InputTokens
			p.res.Usage.CachedTokens += l.Usage.CachedInputTokens
			p.res.Usage.OutputTokens += l.Usage.OutputTokens
		}
	case "turn.failed":
		if l.Error != nil {
			p.failure = l.Error.Message
		} else {
			p.failure = "turn failed"
		}
	case "error":
		if l.Message != "" {
			p.failure = l.Message
		}
	}
	return nil
}

func (p *CodexParser) Finish(stderr string, runErr error) (*Result, error) {
	if p.failure != "" {
		return nil, &Error{Type: classify(p.failure), Message: p.failure}
	}
	if !p.completed {
		if pe, ok := runErr.(*Error); ok {
			return nil, pe
		}
		msg := strings.TrimSpace(stderr)
		if msg == "" && runErr != nil {
			msg = runErr.Error()
		}
		if msg == "" {
			msg = "codex exited without finishing the turn"
		}
		return nil, &Error{Type: classify(msg), Message: msg}
	}
	p.res.Text = strings.Join(p.messages, "\n\n")
	return &p.res, nil
}
