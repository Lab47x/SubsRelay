package provider

import (
	"context"
	"encoding/json"
	"maps"
	"strings"
)

// Claude runs turns on the local `claude` CLI with `-p` and stream-json output.
// It never touches Claude's credentials: the CLI uses its own sign-in.
type Claude struct {
	Binary    string
	ExtraArgs []string
	ExtraEnv  map[string]string // e.g. ANTHROPIC_API_KEY when the user chose API-key auth
	// SettingsDir is the settings folder runs use (CLAUDE_CONFIG_DIR),
	// which holds the sign-in AgenticID's runs use. Empty leaves Claude
	// Code's default.
	SettingsDir string
	// Managed is the folder of SubsRelay's own CLI copies when runs use its
	// copy of Claude Code instead of Binary or the user's install.
	Managed string
}

// Args builds the command line for a request. Exported for tests.
//
// Every run uses Claude Code's restricted mode: built-in file tools stay in
// the run folder, the folder's settings, hooks and MCP servers are not
// loaded, and WebFetch and command tools are removed unless --tools names
// them. --tools then limits the run to the grant's tools, and --allowedTools
// pre-approves them for dontAsk. Needs Claude Code v2.1.259 or later (for
// --permission-prompts; --restricted needs v2.1.248).
//
// Claude Code has no deny list: the grant's DenyRead stays out of reach
// because the run folder never contains the data folder. The run policy
// warns about profiles that add command tools, which give that up.
func (c *Claude) Args(req Request) []string {
	args := []string{"-p", "--output-format", "stream-json", "--verbose", "--include-partial-messages",
		"--restricted", "--strict-mcp-config"}
	mode := req.Grant.ClaudePermissionMode
	if mode == "" {
		mode = "dontAsk"
	}
	args = append(args, "--permission-mode", mode, "--permission-prompts", "none")
	if tools := strings.Join(req.Grant.ClaudeTools, ","); tools != "" {
		args = append(args, "--tools", tools, "--allowedTools", tools)
	} else {
		args = append(args, "--tools", "") // no built-in tools at all
	}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	if req.ResumeID != "" {
		args = append(args, "--resume", req.ResumeID)
	}
	if req.System != "" {
		args = append(args, "--append-system-prompt", req.System)
	}
	if req.JSONSchema != "" {
		args = append(args, "--json-schema", req.JSONSchema)
	}
	return append(args, c.ExtraArgs...)
}

type claudeLine struct {
	Type            string          `json:"type"`
	Subtype         string          `json:"subtype"`
	SessionID       string          `json:"session_id"`
	ParentToolUseID *string         `json:"parent_tool_use_id"`
	Error           string          `json:"error"`
	Event           *claudeStream   `json:"event"`
	Message         *claudeMessage  `json:"message"`
	Result          string          `json:"result"`
	IsError         bool            `json:"is_error"`
	TotalCostUSD    float64         `json:"total_cost_usd"`
	Usage           *claudeUsage    `json:"usage"`
	Structured      json.RawMessage `json:"structured_output"`
}

type claudeStream struct {
	Type  string `json:"type"`
	Delta *struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"delta"`
}

type claudeMessage struct {
	Content []struct {
		Type      string          `json:"type"`
		ID        string          `json:"id"`
		Name      string          `json:"name"`
		Input     json.RawMessage `json:"input"`
		ToolUseID string          `json:"tool_use_id"`
	} `json:"content"`
}

type claudeUsage struct {
	InputTokens              int64 `json:"input_tokens"`
	OutputTokens             int64 `json:"output_tokens"`
	CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
}

func (c *Claude) Run(ctx context.Context, req Request, emit func(Event)) (*Result, error) {
	ctx, cancel := withTimeout(ctx, req.Grant.Timeout)
	defer cancel()
	bin, why := c.program()
	if bin == "" {
		return nil, &Error{Type: "not_installed", Message: "claude: " + why + "; run `agid setup`"}
	}
	env, err := c.env()
	if err != nil {
		return nil, err
	}
	p := &ClaudeParser{Emit: emit}
	stderr, err := runJSONL(ctx, bin, c.Args(req), req.Grant.Folder, env, req.Prompt, p.Line)
	return p.Finish(stderr, err)
}

// env is the environment Claude Code runs and checks get, with its settings
// folder, which is created if missing.
func (c *Claude) env() ([]string, error) {
	extra := c.ExtraEnv
	if c.Managed != "" {
		// SubsRelay updates its own copy; Claude Code's updater would
		// install into the user's ~/.local instead.
		extra = maps.Clone(extra)
		if extra == nil {
			extra = map[string]string{}
		}
		extra["DISABLE_AUTOUPDATER"], extra["DISABLE_UPDATES"] = "1", "1"
	}
	return cliEnv(extra, "CLAUDE_CONFIG_DIR", c.SettingsDir)
}

// program is the Claude Code to run, or "" and why there is none.
func (c *Claude) program() (string, string) { return resolveCLI(c.Binary, "claude", c.Managed) }

// ClaudeParser turns stream-json lines into events and a result.
type ClaudeParser struct {
	Emit func(Event)
	// OnToolUse, if set, gets each tool call of the main conversation as
	// soon as its message is written.
	OnToolUse func(id, name string, input json.RawMessage)
	// OnToolResult, if set, gets the id of each tool call of the main
	// conversation whose result Claude Code has given the model.
	OnToolResult func(id string)
	res          Result
	streamed     strings.Builder
	final        *claudeLine
	apiError     string
}

func (p *ClaudeParser) Line(b []byte) error {
	var l claudeLine
	if json.Unmarshal(b, &l) != nil {
		return nil
	}
	if l.SessionID != "" {
		p.res.NativeID = l.SessionID
	}
	switch l.Type {
	case "stream_event":
		// Only the main conversation's text goes to the client.
		if l.ParentToolUseID == nil && l.Event != nil && l.Event.Delta != nil && l.Event.Delta.Type == "text_delta" {
			p.streamed.WriteString(l.Event.Delta.Text)
			p.Emit(Event{Type: EventDelta, Text: l.Event.Delta.Text})
		}
	case "assistant":
		if l.Error != "" {
			p.apiError = l.Error
		}
		if l.Message != nil && l.ParentToolUseID == nil {
			for _, part := range l.Message.Content {
				if part.Type == "tool_use" {
					p.res.ToolCalls++
					p.Emit(Event{Type: EventTool, Text: part.Name})
					if p.OnToolUse != nil {
						p.OnToolUse(part.ID, part.Name, part.Input)
					}
				}
			}
		}
	case "user":
		if p.OnToolResult != nil && l.Message != nil && l.ParentToolUseID == nil {
			for _, part := range l.Message.Content {
				if part.Type == "tool_result" {
					p.OnToolResult(part.ToolUseID)
				}
			}
		}
	case "result":
		cp := l
		p.final = &cp
	}
	return nil
}

func (p *ClaudeParser) Finish(stderr string, runErr error) (*Result, error) {
	if p.final == nil {
		if runErr != nil {
			if pe, ok := runErr.(*Error); ok {
				return nil, pe
			}
			msg := stderr
			if msg == "" {
				msg = runErr.Error()
			}
			return nil, &Error{Type: classify(msg), Message: msg}
		}
		return nil, &Error{Type: "provider_error", Message: "claude exited without a result"}
	}
	f := p.final
	if f.IsError {
		t := "provider_error"
		switch p.apiError {
		case "authentication_failed", "oauth_org_not_allowed", "account_on_hold":
			t = "auth_error"
		case "rate_limit", "overloaded":
			t = "rate_limit"
		default:
			t = classify(f.Result)
		}
		return nil, &Error{Type: t, Message: f.Result}
	}
	text := f.Result
	if len(f.Structured) > 0 && string(f.Structured) != "null" {
		text = string(f.Structured)
	}
	p.res.Text = text
	// If nothing streamed (older CLI, or structured output), send the result now.
	if p.streamed.Len() == 0 && text != "" {
		p.Emit(Event{Type: EventDelta, Text: text})
	}
	if f.Usage != nil {
		p.res.Usage.InputTokens = f.Usage.InputTokens + f.Usage.CacheCreationInputTokens + f.Usage.CacheReadInputTokens
		p.res.Usage.OutputTokens = f.Usage.OutputTokens
		p.res.Usage.CachedTokens = f.Usage.CacheReadInputTokens
	}
	p.res.Usage.CostUSD = f.TotalCostUSD
	p.res.Usage.Cumulative = true
	return &p.res, nil
}
