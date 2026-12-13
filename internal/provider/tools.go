package provider

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"

	"github.com/lab47x/agenticid/internal/keys"
)

// Client tools (ADR 0007). When a request carries tools, the Agent CLI's
// own tools are switched off and the client's are offered instead: Claude
// Code reaches them through an MCP server inside AgenticID, Codex through
// its app-server's dynamic tools. At each call the CLI waits while the
// client runs the tool, and resumes with the client's result.

// Tool is a client tool, as the client program defined it.
type Tool struct {
	Name        string
	Description string
	// Parameters is the tool's JSON Schema for its arguments.
	Parameters json.RawMessage
}

// ToolCall is a call the model made to a client tool.
type ToolCall struct {
	// ID is AgenticID's own id for the call, which the client sends back
	// with the result. It is unique across Runs.
	ID        string
	Name      string // the client's tool name
	Arguments string // JSON
}

// ToolResult answers a ToolCall.
type ToolResult struct {
	CallID  string
	Content string
}

// Step is where a client-tool Run stopped: paused for tool calls, or done.
type Step struct {
	// Calls are the tool calls the Run waits on; Answer resumes it.
	Calls []ToolCall
	// Result is set when the Run finished.
	Result *Result
}

// ToolRun is a Run that offers client tools and pauses at each call.
type ToolRun interface {
	// Wait streams the Run's events to emit until it pauses for tool
	// calls or finishes. If ctx ends first, Wait returns its error and the
	// Run goes on; call Stop to end it.
	Wait(ctx context.Context, emit func(Event)) (Step, error)
	// Answer hands the client's results for the last pause to the CLI. A
	// call the client did not answer gets an error result.
	Answer(results []ToolResult) error
	// Stop ends the Run and its process. It is safe to call twice.
	Stop()
}

// ToolAgent is an Agent that can offer client tools.
type ToolAgent interface {
	// StartTools starts a Run that offers tools instead of the CLI's own.
	// The Run lives until it finishes, its time limit (req.Grant.Timeout)
	// passes, or Stop.
	StartTools(req Request, tools []Tool) (ToolRun, error)
}

// toolNames maps client tool names to names the CLI accepts and back.
// Names that are too long or use other characters get a short alias.
type toolNames struct {
	toCLI    map[string]string
	toClient map[string]string
}

var safeToolName = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// newToolNames builds the map for tools, allowing names of at most max
// characters.
func newToolNames(tools []Tool, max int) toolNames {
	n := toolNames{toCLI: map[string]string{}, toClient: map[string]string{}}
	for _, t := range tools {
		name := t.Name
		if !safeToolName.MatchString(name) || len(name) > max {
			sum := sha256.Sum256([]byte(t.Name))
			clean := regexp.MustCompile(`[^a-zA-Z0-9_-]+`).ReplaceAllString(t.Name, "_")
			tag := "_" + hex.EncodeToString(sum[:4])
			if len(clean)+len(tag) > max {
				clean = clean[:max-len(tag)]
			}
			name = clean + tag
		}
		n.toCLI[t.Name] = name
		n.toClient[name] = t.Name
	}
	return n
}

// client returns the client's name for a CLI tool name, or "".
func (n toolNames) client(cli string) string { return n.toClient[cli] }

// schema returns a tool's parameters, or an empty object schema.
func (t Tool) schema() json.RawMessage {
	if len(t.Parameters) == 0 || string(t.Parameters) == "null" {
		return json.RawMessage(`{"type":"object","properties":{}}`)
	}
	return t.Parameters
}

// newCallID makes AgenticID's id for a tool call.
func newCallID() string { return "call_" + keys.RandomToken(24) }

// resultFor finds the result for a call, or an error text when the client
// sent none.
func resultFor(results []ToolResult, callID string) (string, bool) {
	for _, r := range results {
		if r.CallID == callID {
			return r.Content, true
		}
	}
	return "The client program returned no result for this tool call.", false
}

// checkTools refuses tool lists the CLIs cannot offer.
func CheckTools(tools []Tool) error {
	seen := map[string]bool{}
	for _, t := range tools {
		if strings.TrimSpace(t.Name) == "" {
			return fmt.Errorf("every tool needs a name")
		}
		if seen[t.Name] {
			return fmt.Errorf("tool %q is defined twice", t.Name)
		}
		seen[t.Name] = true
		if len(t.Parameters) > 0 && string(t.Parameters) != "null" {
			var obj map[string]any
			if json.Unmarshal(t.Parameters, &obj) != nil {
				return fmt.Errorf("tool %q: parameters must be a JSON Schema object", t.Name)
			}
		}
	}
	return nil
}

// toolsVersionOK remembers the CLI programs already found new enough for
// client tools, so each Run does not ask for the version again.
var toolsVersionOK sync.Map // program path + "\x00" + minimum -> true

// checkToolsVersion refuses a CLI older than min for client tools. A
// version it cannot read is allowed.
func checkToolsVersion(bin string, env []string, product, min, update string) error {
	key := bin + "\x00" + min
	if _, ok := toolsVersionOK.Load(key); ok {
		return nil
	}
	v := cliVersion(context.Background(), bin, env)
	if v != "" && versionLess(v, min) {
		return &Error{Type: "not_installed", Message: fmt.Sprintf(
			"%s %s is too old for client tools: AgenticID needs %s or later; run `%s`", product, v, min, update)}
	}
	toolsVersionOK.Store(key, true)
	return nil
}
