package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// MinAntigravityVersion is the oldest agy checked with SubsRelay: headless
// stream-json input and output, and custom agents with no tools.
const MinAntigravityVersion = "1.5.30"

// antigravityAgent is the custom agent every run uses: it has no tools, so
// the model reads and changes nothing on the Owner's machine.
const antigravityAgent = "subsrelay"

// Antigravity runs turns on Google's Antigravity CLI (`agy`) in headless
// mode. Runs never get agy's own tools: SubsRelay's own agent has none, and
// runs start in a folder of SubsRelay's, so nothing in a run folder (its
// files, or the agents and rules a folder can carry) reaches the model. A
// request with client tools gets them through the same MCP bridge as
// Claude Code (see StartTools).
//
// agy keeps its sign-in in the system keyring under a fixed name, so a
// sign-in of its own for SubsRelay needs a home folder of its own: runs and
// `agid login antigravity` set HOME (and the Windows profile folders) to
// the settings folder, ask agy to keep the sign-in in a file there, and
// leave out the variables that reach a desktop keyring or a display. macOS
// is not offered yet: there, a moved home folder makes macOS ask the user
// about a missing login keychain, and a browser agy starts inherits it.
type Antigravity struct {
	Binary    string
	ExtraArgs []string
	// SettingsDir is the home folder agy runs with, which holds its
	// settings and its sign-in for SubsRelay.
	SettingsDir string
	// GOOS is the operating system; empty means this one. Tests set it.
	GOOS string
}

func (a *Antigravity) goos() string {
	if a.GOOS != "" {
		return a.GOOS
	}
	return runtime.GOOS
}

// AntigravityOnMac is why Antigravity is not offered on macOS.
const AntigravityOnMac = "not available on macOS yet"

// AntigravityEnv is the environment agy runs and signs in with, for the
// home folder dir on the operating system goos. It is SafeEnv without the
// Owner's home, profile and XDG folders, the session bus or a display, plus
// dir as the home folder and agy's switches for a token file and no
// self-update.
func AntigravityEnv(dir, goos string) []string {
	drop := map[string]bool{
		"HOME": true, "USERPROFILE": true, "HOMEDRIVE": true, "HOMEPATH": true, "APPDATA": true, "LOCALAPPDATA": true,
		"XDG_CONFIG_HOME": true, "XDG_DATA_HOME": true, "XDG_CACHE_HOME": true, "XDG_STATE_HOME": true,
		"XDG_RUNTIME_DIR":         true, // the desktop keyring's session bus lives there
		"CLAUDE_CODE_OAUTH_TOKEN": true, "CLAUDE_CODE_GIT_BASH_PATH": true,
	}
	var env []string
	for _, kv := range SafeEnv(nil) {
		if k, _, _ := strings.Cut(kv, "="); !drop[k] {
			env = append(env, kv)
		}
	}
	env = append(env, "HOME="+dir,
		// agy's own switches (found in its program, not in its docs):
		// keep the sign-in in a file in the home folder, never in the
		// keyring, and leave updating agy to the Owner.
		"AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1", "AGY_CLI_DISABLE_AUTO_UPDATE=1")
	if goos == "windows" {
		env = append(env, "USERPROFILE="+dir,
			"APPDATA="+filepath.Join(dir, "AppData", "Roaming"), "LOCALAPPDATA="+filepath.Join(dir, "AppData", "Local"))
	}
	return env
}

// prepare creates the home folder with SubsRelay's agent and the empty
// workspace runs start in, and returns the environment.
func (a *Antigravity) prepare() ([]string, error) {
	dir := a.SettingsDir
	if dir == "" {
		return nil, &Error{Type: "provider_error", Message: "no settings folder for Antigravity"}
	}
	agentDir := filepath.Join(dir, ".gemini", "config", "agents", antigravityAgent)
	for _, d := range []string{dir, agentDir, a.workspace()} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, &Error{Type: "provider_error", Message: fmt.Sprintf("cannot create %s: %v", d, err)}
		}
	}
	agent := "---\nname: " + antigravityAgent + "\n" +
		"description: Answers requests that programs send through SubsRelay, with none of agy's own tools.\n" +
		"tools: []\n---\n" +
		"Answer the request. You may call only tools whose names start with " + antigravityToolPrefix + ". " +
		"Never call any other tool, including list_resources, read_resource and manage_task. " +
		"If you have no " + antigravityToolPrefix + " tools, answer from the conversation alone.\n"
	path := filepath.Join(agentDir, "agent.md")
	if b, err := os.ReadFile(path); err != nil || string(b) != agent {
		if err := os.WriteFile(path, []byte(agent), 0o600); err != nil {
			return nil, &Error{Type: "provider_error", Message: fmt.Sprintf("cannot write %s: %v", path, err)}
		}
	}
	return AntigravityEnv(dir, a.goos()), nil
}

// workspace is the empty folder runs start in.
func (a *Antigravity) workspace() string { return filepath.Join(a.SettingsDir, "workspace") }

// program is the agy to run, or "" and why there is none.
func (a *Antigravity) program() (string, string) { return resolveCLI(a.Binary, "agy", "") }

// Args builds the command line for a request. The prompt goes on stdin as a
// stream-json user event, not on the command line, which other users of
// the machine can read. Values from the request are joined to their flag
// (--model=<name>), so a value that starts with "--" cannot become a flag of
// its own, such as a second --agent. Exported for tests.
func (a *Antigravity) Args(req Request) []string {
	args := []string{"-p", "", "--input-format", "stream-json", "--output-format", "stream-json",
		"--agent", antigravityAgent}
	if req.Model != "" {
		args = append(args, "--model="+req.Model)
	}
	if req.ResumeID != "" {
		args = append(args, "--conversation="+req.ResumeID)
	}
	if req.JSONSchema != "" {
		args = append(args, "--json-schema="+req.JSONSchema)
	}
	return append(args, a.ExtraArgs...)
}

// antigravityInput is the stdin of a run: one user event.
func antigravityInput(req Request) string {
	prompt := req.Prompt
	if req.System != "" {
		prompt = "Instructions from the calling application:\n" + req.System + "\n\n---\n\n" + req.Prompt
	}
	b, _ := json.Marshal(map[string]any{"event": "user", "message": map[string]any{"content": prompt}})
	return string(b) + "\n"
}

func (a *Antigravity) Run(ctx context.Context, req Request, emit func(Event)) (*Result, error) {
	ctx, cancel := withTimeout(ctx, req.Grant.Timeout)
	defer cancel()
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
	if err := antigravityVersionOK(ctx, bin, env); err != nil {
		return nil, err
	}
	// A signed-out agy opens a Google sign-in page in a browser by itself,
	// so a run never starts without a sign-in.
	if ok, detail := antigravitySignedIn(ctx, bin, env); !ok {
		return nil, &Error{Type: "auth_error", Message: "Antigravity is not signed in for SubsRelay (" + detail + "); run `agid login antigravity`"}
	}
	p := &AntigravityParser{Emit: emit}
	return p.run(ctx, bin, a.Args(req), a.workspace(), env, antigravityInput(req))
}

// run runs agy and parses its output. A line the parser refuses, such as a
// tool step, stops agy at once.
func (p *AntigravityParser) run(ctx context.Context, bin string, args []string, dir string, env []string, stdin string) (*Result, error) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	stderr, err := runJSONL(ctx, bin, args, dir, env, stdin, func(line []byte) error {
		if err := p.Line(line); err != nil {
			stop()
			return err
		}
		return nil
	})
	return p.Finish(stderr, err)
}

// antigravityChecked remembers the agy programs already found new enough.
var antigravityChecked sync.Map

// antigravityVersionOK refuses an agy older than MinAntigravityVersion, the
// oldest known to honour SubsRelay's agent with no tools, and an agy whose
// version cannot be read.
func antigravityVersionOK(ctx context.Context, bin string, env []string) error {
	if _, ok := antigravityChecked.Load(bin); ok {
		return nil
	}
	if err := checkAntigravityVersion(bin, cliVersion(ctx, bin, env)); err != nil {
		return err
	}
	antigravityChecked.Store(bin, true)
	return nil
}

func checkAntigravityVersion(bin, v string) *Error {
	switch {
	case v == "":
		return &Error{Type: "not_installed", Message: fmt.Sprintf("cannot read the version of %s; SubsRelay needs Antigravity %s or later", bin, MinAntigravityVersion)}
	case versionLess(v, MinAntigravityVersion):
		return &Error{Type: "not_installed", Message: fmt.Sprintf("Antigravity %s is too old: SubsRelay needs %s or later; update Antigravity", v, MinAntigravityVersion)}
	}
	return nil
}

// Check finds agy, checks its version and its sign-in for SubsRelay, under
// the environment runs get.
func (a *Antigravity) Check(ctx context.Context) Readiness {
	r := Readiness{Name: NameAntigravity, Settings: a.SettingsDir}
	if a.goos() == "darwin" {
		r.Detail = AntigravityOnMac
		return r
	}
	if r.Path, r.Detail = a.program(); r.Path == "" {
		return r
	}
	env, err := a.prepare()
	if err != nil {
		r.Detail = err.(*Error).Message
		return r
	}
	r.Version = cliVersion(ctx, r.Path, env)
	if err := checkAntigravityVersion(r.Path, r.Version); err != nil {
		r.TooOld = true
		r.Detail = err.Message
		return r
	}
	r.SignedIn, r.Detail = antigravitySignedIn(ctx, r.Path, env)
	r.Ready = r.SignedIn
	return r
}

// antigravitySignedIn asks `agy login --status`, which never opens a
// browser.
func antigravitySignedIn(ctx context.Context, bin string, env []string) (bool, string) {
	out, code := runCLI(ctx, bin, env, "login", "--status")
	detail := firstLine(out)
	low := strings.ToLower(out)
	signedIn := code == 0 && !strings.Contains(low, "not signed in") && !strings.Contains(low, "not logged in") &&
		!strings.Contains(low, "signed out") && !strings.Contains(low, "authentication required")
	if detail == "" {
		detail = map[bool]string{true: "signed in", false: "not signed in"}[signedIn]
	}
	if !signedIn && !strings.Contains(low, "not") {
		detail = "not signed in: " + detail
	}
	return signedIn, detail
}

// ---- stream-json output ----

// agyStep is a step_update payload.
type agyStep struct {
	ConversationID string `json:"conversation_id"`
	StepIndex      int    `json:"step_index"`
	State          string `json:"state"`
	StepType       string `json:"step_type"`
	TextDelta      string `json:"text_delta"`
	ToolName       string `json:"tool_name"`
	ToolInfo       *struct {
		Name string `json:"name"`
	} `json:"tool_info"`
}

// agyResult is a result payload, the same as `--output-format json`.
type agyResult struct {
	ConversationID string          `json:"conversation_id"`
	Status         string          `json:"status"`
	Response       string          `json:"response"`
	Error          string          `json:"error"`
	Structured     json.RawMessage `json:"structured_output"`
	Usage          *struct {
		InputTokens     int64 `json:"input_tokens"`
		OutputTokens    int64 `json:"output_tokens"`
		ThinkingTokens  int64 `json:"thinking_tokens"`
		CacheReadTokens int64 `json:"cache_read_tokens"`
	} `json:"usage"`
}

// AntigravityParser turns agy's stream-json lines into events and a result.
// Each line names its kind in "event"; the payload is under a key of the
// same name, or, read the same way, at the top level.
//
// Runs never give the model agy's own tools, so a tool step means agy did
// not keep to SubsRelay's agent: Line refuses it, in the main conversation
// or a subagent's, and the run stops with that error. The one exception is a
// call to one of the client's tools in the main conversation.
type AntigravityParser struct {
	Emit func(Event)
	// ClientTool, if set, gives the client's name for the tool a step
	// calls, or "" when it is not one of the client's tools.
	ClientTool func(string) string
	res        Result
	streamed   strings.Builder
	tools      map[int]bool // client tool steps already reported
	final      *agyResult
	refused    *Error
}

func (p *AntigravityParser) Line(b []byte) error {
	var head struct {
		Event string `json:"event"`
	}
	if json.Unmarshal(b, &head) != nil {
		return nil
	}
	payload := b
	var nested map[string]json.RawMessage
	if json.Unmarshal(b, &nested) == nil {
		if inner, ok := nested[head.Event]; ok && len(inner) > 0 && inner[0] == '{' {
			payload = inner
		}
	}
	switch head.Event {
	case "step_update":
		var s agyStep
		if json.Unmarshal(payload, &s) != nil {
			return nil
		}
		if p.res.NativeID == "" {
			p.res.NativeID = s.ConversationID
		}
		sub := s.ConversationID != "" && s.ConversationID != p.res.NativeID
		if s.StepType == "tool" {
			return p.toolStep(s, sub)
		}
		if sub {
			return nil // a subagent's step
		}
		if s.StepType == "agent_response" && s.TextDelta != "" {
			p.streamed.WriteString(s.TextDelta)
			p.Emit(Event{Type: EventDelta, Text: s.TextDelta})
		}
	case "result":
		var r agyResult
		if json.Unmarshal(payload, &r) == nil {
			p.final = &r
		}
	}
	return nil
}

// toolStep reports a step that calls one of the client's tools, in the
// main conversation, once, and refuses every other tool step.
func (p *AntigravityParser) toolStep(s agyStep, sub bool) error {
	name := s.ToolName
	if name == "" && s.ToolInfo != nil {
		name = s.ToolInfo.Name
	}
	client := ""
	if p.ClientTool != nil && !sub {
		client = p.ClientTool(name)
	}
	if client == "" {
		p.refused = &Error{Type: "provider_error", Message: fmt.Sprintf(
			"Antigravity offered the model a tool (%s), but SubsRelay runs it with none of its own, so the run was stopped", name)}
		return p.refused
	}
	if p.tools == nil {
		p.tools = map[int]bool{}
	}
	if !p.tools[s.StepIndex] {
		p.tools[s.StepIndex] = true
		p.res.ToolCalls++
		p.Emit(Event{Type: EventTool, Text: client})
	}
	return nil
}

func (p *AntigravityParser) Finish(stderr string, runErr error) (*Result, error) {
	if p.refused != nil {
		return nil, p.refused
	}
	f := p.final
	if f == nil {
		if pe, ok := runErr.(*Error); ok {
			return nil, pe
		}
		msg := stderr
		if msg == "" && runErr != nil {
			msg = runErr.Error()
		}
		if msg == "" {
			return nil, &Error{Type: "provider_error", Message: "agy exited without a result"}
		}
		return nil, &Error{Type: classify(msg), Message: msg}
	}
	if f.ConversationID != "" {
		p.res.NativeID = f.ConversationID
	}
	if f.Status != "SUCCESS" {
		msg := f.Error
		if msg == "" {
			msg = "agy ended the run with status " + f.Status
		}
		return nil, &Error{Type: classify(msg), Message: msg}
	}
	text := f.Response
	if len(f.Structured) > 0 && string(f.Structured) != "null" {
		text = string(f.Structured)
	}
	p.res.Text = text
	if p.streamed.Len() == 0 && text != "" {
		p.Emit(Event{Type: EventDelta, Text: text})
	}
	if u := f.Usage; u != nil {
		p.res.Usage.InputTokens = u.InputTokens
		p.res.Usage.OutputTokens = u.OutputTokens + u.ThinkingTokens
		p.res.Usage.CachedTokens = u.CacheReadTokens
	}
	return &p.res, nil
}
