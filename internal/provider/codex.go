package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/lab47x/agenticid/internal/policy"
)

// Codex runs turns on the local `codex` CLI with `codex exec --json`.
// The CLI keeps its own ChatGPT sign-in; AgenticID never reads it.
type Codex struct {
	Binary    string
	ExtraArgs []string
	ExtraEnv  map[string]string // e.g. CODEX_API_KEY when the user chose API-key auth
	// SettingsDir is the settings folder runs use (CODEX_HOME), which holds
	// the sign-in AgenticID's runs use. Empty leaves Codex's default.
	SettingsDir string
	// Managed is the folder of SubsRelay's own CLI copies when runs use its
	// copy of Codex instead of Binary or the user's install.
	Managed string

	mu        sync.Mutex
	versionOK bool
	probeOnce sync.Once
	probeSlot chan struct{} // bound concurrent app-servers for this profile
	probeMu   sync.Mutex
	lastProbe *codexProbe // the last answer, reused briefly
}

// Args builds the command line. schemaFile is a path or "".
//
// Codex's sandboxes limit writes but let commands read the whole disk, so for
// the read-only and workspace-write sandboxes AgenticID passes a permissions
// profile, "agid", that extends Codex's built-in :read-only or :workspace
// profile and denies the grant's DenyRead. Command-line -c settings win over
// the user's config.toml, including its sandbox_mode. danger-full-access
// cannot be extended, so it runs without the deny list; the run policy warns
// about profiles that use it.
func (c *Codex) Args(req Request, schemaFile string) []string {
	sandbox := req.Grant.CodexSandbox
	if sandbox == "" {
		sandbox = "read-only"
	}
	// Shell snapshots would write the run's environment, keys included, into
	// the settings folder; runs do without them.
	args := []string{"exec", "--json", "--skip-git-repo-check", "-c", "features.shell_snapshot=false"}
	if perms := codexPermissions(sandbox, req.Grant); perms != nil {
		args = append(args, perms...)
	} else {
		args = append(args, "--sandbox", sandbox)
	}
	if req.Grant.Folder != "" {
		args = append(args, "-C", req.Grant.Folder)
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

// codexPermissions are the arguments that make the grant's deny list a
// Codex permissions profile ("agid") on top of sandbox mode sandbox, or nil
// when there is nothing to deny (or a sandbox mode without a profile, such
// as danger-full-access).
func codexPermissions(sandbox string, g policy.Grant) []string {
	base := map[string]string{"read-only": ":read-only", "workspace-write": ":workspace"}[sandbox]
	if base == "" || len(g.DenyRead) == 0 {
		return nil
	}
	var fs []string
	for _, d := range g.DenyRead {
		fs = append(fs, tomlString(d)+"="+tomlString("deny"))
	}
	// More specific entries win, so these reopen folders inside a denied
	// one.
	for _, d := range g.AllowRead {
		fs = append(fs, tomlString(d)+"="+tomlString("read"))
	}
	return []string{
		"-c", `default_permissions="agid"`,
		"-c", "permissions.agid={extends=" + tomlString(base) + ", filesystem={" + strings.Join(fs, ", ") + "}}",
	}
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
// settings. A version it cannot read is allowed. It returns the program to
// run.
func (c *Codex) checkVersion(ctx context.Context) (string, error) {
	path, why := c.program()
	if path == "" {
		return "", &Error{Type: "not_installed", Message: "codex: " + why + "; run `agid setup`"}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.versionOK {
		return path, nil
	}
	r := Readiness{Path: path}
	env, err := c.env()
	if err != nil {
		return "", err
	}
	if !gate(ctx, &r, env, "Codex", MinCodexVersion, "codex update") {
		return "", &Error{Type: "not_installed", Message: r.Detail}
	}
	c.versionOK = true
	return path, nil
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
	ctx, cancel := withTimeout(ctx, req.Grant.Timeout)
	defer cancel()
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
	bin, err := c.checkVersion(ctx)
	if err != nil {
		return nil, err
	}
	env, err := c.env()
	if err != nil {
		return nil, err
	}
	p := &CodexParser{Emit: emit}
	stderr, err := runJSONL(ctx, bin, c.Args(req, schemaFile), req.Grant.Folder, env, prompt, p.Line)
	return p.Finish(stderr, err)
}

// env is the environment Codex runs and checks get, with its settings
// folder, which is created if missing.
func (c *Codex) env() ([]string, error) {
	return cliEnv(c.ExtraEnv, "CODEX_HOME", c.SettingsDir)
}

// program is the Codex to run, or "" and why there is none.
func (c *Codex) program() (string, string) { return resolveCLI(c.Binary, "codex", c.Managed) }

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
