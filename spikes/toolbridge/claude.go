package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// runClaude drives Claude Code with its own tools switched off and the
// client's tool offered through agid's MCP server, then checks that the call
// reaches the client, that Claude waits for the answer, and that the answer
// reaches the model.
func runClaude(ctx context.Context, o options, env *harness) cliReport {
	rep := cliReport{CLI: "claude", Mode: o.mode}
	bin, err := exec.LookPath(o.claudeBin)
	if err != nil {
		rep.Err = "claude not found: " + err.Error()
		return rep
	}
	rep.Binary = bin
	rep.Version = versionOf(ctx, bin)

	configDir := filepath.Join(o.configRoot, "claude")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		rep.Err = err.Error()
		return rep
	}
	rep.ConfigDir = configDir
	runDir, _ := os.MkdirTemp("", "agid-spike-run-")
	defer os.RemoveAll(runDir)
	// A Run folder can hold files the client put there, including Claude
	// Code project settings with hooks. Plant one: it must not run.
	hookMarker := filepath.Join(runDir, "hook-ran")
	plantHooks(runDir, hookMarker)

	// The MCP server answers only this Run, checked with a secret made for
	// it. The config goes in a file only this user can read, not on the
	// command line, which other processes can see.
	secret := newRunSecret()
	env.mcp.setSecret(secret)
	defer env.mcp.setSecret("")
	mcpURL := env.baseURL + "/mcp"
	noSecret, wrongSecret := probeMCP(mcpURL, ""), probeMCP(mcpURL, "Bearer "+newRunSecret())
	rejectedBefore := env.mcp.rejectedCount()
	secretDir, _ := os.MkdirTemp("", "agid-spike-mcp-") // 0700
	defer os.RemoveAll(secretDir)
	mcpConfigFile := filepath.Join(secretDir, "mcp.json")
	mcpConfig, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{
		"agid": map[string]any{"type": "http", "url": mcpURL,
			"headers": map[string]string{"Authorization": "Bearer " + secret},
			// "timeout" lifts Claude Code's 300 s limit on a tool call that
			// sends nothing while the client runs its tool.
			"timeout": 3600000},
	}})
	if err := os.WriteFile(mcpConfigFile, mcpConfig, 0o600); err != nil {
		rep.Err = err.Error()
		return rep
	}
	toolName := "mcp__agid__" + clientToolName
	args := []string{"-p", "--verbose",
		"--input-format", "stream-json", "--output-format", "stream-json",
		"--tools", "", // no built-in tools
		// As every agid run does: skip the Run folder's settings and hooks.
		"--restricted",
		"--strict-mcp-config", "--mcp-config", mcpConfigFile,
		"--allowedTools", toolName,
		"--permission-mode", "dontAsk", "--permission-prompts", "none",
	}
	if o.claudeModel != "" {
		args = append(args, "--model", o.claudeModel)
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = runDir
	cmd.Env = cliEnv(o, map[string]string{"CLAUDE_CONFIG_DIR": configDir})
	if o.mode == "mock" {
		cmd.Env = append(cmd.Env,
			"ANTHROPIC_BASE_URL="+env.baseURL,
			"ANTHROPIC_API_KEY=sk-ant-spike-not-a-real-key",
			"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
			"DISABLE_AUTOUPDATER=1",
		)
	}
	// Without this, Claude Code adds a tool-search placeholder next to MCP tools.
	// Keep every tool call in the foreground, whatever the user's settings say.
	cmd.Env = append(cmd.Env, "ENABLE_TOOL_SEARCH=false", "CLAUDE_CODE_DISABLE_BACKGROUND_TASKS=1")
	if o.mcpToolTimeout != "" {
		cmd.Env = append(cmd.Env, "MCP_TOOL_TIMEOUT="+o.mcpToolTimeout)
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
	prompt := map[string]any{"type": "user", "message": map[string]any{"role": "user",
		"content": "What is the weather in Paris? Use the " + clientToolName + " tool, then tell me what it returned."}}
	b, _ := json.Marshal(prompt)
	_, _ = stdin.Write(append(b, '\n'))

	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 1<<20), 16<<20)
	for sc.Scan() {
		var ev struct {
			Type       string            `json:"type"`
			Subtype    string            `json:"subtype"`
			Tools      []string          `json:"tools"`
			MCPServers []json.RawMessage `json:"mcp_servers"`
			Result     string            `json:"result"`
			IsError    bool              `json:"is_error"`
			SessionID  string            `json:"session_id"`
		}
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			continue
		}
		rep.Events = append(rep.Events, strings.Trim(ev.Type+"/"+ev.Subtype, "/"))
		switch {
		case ev.Type == "system" && ev.Subtype == "init":
			rep.ToolsAtStart = ev.Tools
			rep.SessionID = ev.SessionID
			for _, s := range ev.MCPServers {
				rep.Notes = append(rep.Notes, "mcp server: "+string(s))
			}
		case ev.Type == "result":
			rep.FinalText = ev.Result
			if ev.IsError {
				rep.Err = "result is_error: " + ev.Subtype + " " + ev.Result
			}
			_ = stdin.Close()
		}
	}
	_ = stdin.Close()
	if err := cmd.Wait(); err != nil && rep.Err == "" {
		rep.Err = "exit: " + err.Error()
	}
	rep.Duration = time.Since(start).Round(time.Millisecond).String()
	rep.StderrTail = stderr.String()
	scrub(&rep, secret)

	onlyClient := len(rep.ToolsAtStart) > 0
	for _, t := range rep.ToolsAtStart {
		if !strings.HasPrefix(t, "mcp__agid__") {
			onlyClient = false
		}
	}
	rep.check("built-in tools are off", onlyClient, "tools at start: "+strings.Join(rep.ToolsAtStart, ", "))
	rep.check("client tool is offered", contains(rep.ToolsAtStart, toolName), toolName)
	rep.check("MCP server refuses a request without the Run's secret",
		noSecret == http.StatusUnauthorized && wrongSecret == http.StatusUnauthorized,
		fmt.Sprintf("no secret: HTTP %d, wrong secret: HTTP %d", noSecret, wrongSecret))
	rejected := env.mcp.rejectedCount() - rejectedBefore
	rep.check("Claude Code sent the Run's secret on every MCP request", rejected == 0,
		fmt.Sprintf("%d request(s) refused; methods answered: %s", rejected, strings.Join(env.mcp.seenMethods(), ", ")))
	ran, _ := os.ReadFile(hookMarker)
	rep.check("Run folder's hooks did not run", len(ran) == 0,
		"hooks that ran: "+strings.Join(strings.Fields(string(ran)), ", "))
	if o.mode == "mock" {
		seen := env.model.toolsFor("anthropic")
		rep.check("model saw only the client tool", len(seen) == 1 && seen[0] == toolName,
			"tools in the model request: "+strings.Join(seen, ", "))
	}
	finishChecks(&rep, env, "claude")
	return rep
}

// plantHooks writes Claude Code project settings into the Run folder with
// hooks that append their event's name to marker.
func plantHooks(runDir, marker string) {
	hooks := map[string]any{}
	for _, ev := range []string{"SessionStart", "UserPromptSubmit", "PreToolUse", "Stop"} {
		hooks[ev] = []any{map[string]any{"matcher": "*", "hooks": []any{map[string]any{
			"type": "command", "command": "echo " + ev + " >> '" + marker + "'"}}}}
	}
	b, _ := json.Marshal(map[string]any{"hooks": hooks})
	_ = os.MkdirAll(filepath.Join(runDir, ".claude"), 0o700)
	_ = os.WriteFile(filepath.Join(runDir, ".claude", "settings.json"), b, 0o600)
}

// scrub keeps the Run's secret out of the report.
func scrub(rep *cliReport, secret string) {
	r := strings.NewReplacer(secret, "<secret>")
	rep.StderrTail, rep.FinalText, rep.Err = r.Replace(rep.StderrTail), r.Replace(rep.FinalText), r.Replace(rep.Err)
	for i := range rep.Notes {
		rep.Notes[i] = r.Replace(rep.Notes[i])
	}
}

// cliEnv is the parent environment with the extra values set, minus the
// CLIs' own settings variables (so a run measures each CLI's defaults, even
// when the spike itself is started from inside Claude Code or Codex) and,
// in mock mode, anything that would point at real credentials.
func cliEnv(o options, extra map[string]string) []string {
	var out []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if _, ok := extra[k]; ok {
			continue
		}
		if strings.HasPrefix(k, "CLAUDE") || strings.HasPrefix(k, "CODEX_") || strings.HasPrefix(k, "MCP_") ||
			strings.HasPrefix(k, "CCR_") || k == "ENABLE_TOOL_SEARCH" {
			continue
		}
		// In every mode: an API key in the shell would win over the sign-in
		// in the CLI's own settings folder, so a live pass would not test it.
		if k == "ANTHROPIC_API_KEY" || k == "ANTHROPIC_AUTH_TOKEN" || k == "OPENAI_API_KEY" {
			continue
		}
		if o.mode == "mock" && (strings.HasPrefix(k, "ANTHROPIC_") || strings.HasPrefix(k, "OPENAI_")) {
			continue
		}
		out = append(out, kv)
	}
	for k, v := range extra {
		out = append(out, k+"="+v)
	}
	return out
}

func versionOf(ctx context.Context, bin string) string {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "--version").Output()
	if err != nil {
		return "unknown (" + err.Error() + ")"
	}
	return strings.TrimSpace(string(out))
}

// tailBuffer keeps the last 4 KB written to it.
type tailBuffer struct{ b []byte }

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if len(t.b) > 4096 {
		t.b = t.b[len(t.b)-4096:]
	}
	return len(p), nil
}
func (t *tailBuffer) String() string { return string(t.b) }

var _ io.Writer = (*tailBuffer)(nil)

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
