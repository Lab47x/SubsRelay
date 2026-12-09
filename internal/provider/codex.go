package provider

import (
	"context"
	"encoding/json"
	"os"
	"strings"
)

// Codex runs turns on the local `codex` CLI with `codex exec --json`.
// The CLI keeps its own ChatGPT sign-in; AgenticID never reads it.
type Codex struct {
	Binary    string
	ExtraArgs []string
	ExtraEnv  map[string]string // e.g. CODEX_API_KEY when the user chose API-key auth
}

func (c *Codex) Name() string { return "codex" }

// Args builds the command line. schemaFile is a path or "".
func (c *Codex) Args(req Request, schemaFile string) []string {
	sandbox := req.Permissions.CodexSandbox
	if sandbox == "" {
		sandbox = "read-only"
	}
	args := []string{"exec", "--json", "--skip-git-repo-check", "--sandbox", sandbox}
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
