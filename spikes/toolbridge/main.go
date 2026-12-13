// Command toolbridge is a throwaway spike for ADR 0007: can agid switch off
// an agent CLI's own tools, offer a client program's tools instead, pause the
// CLI at each tool call while the client runs it, and resume with the result?
//
// It drives Claude Code (through an MCP server inside the spike) and Codex
// (through app-server dynamic tools). In mock mode a fake model server stands
// in for Anthropic and OpenAI, so no sign-in is needed. In live mode the CLIs
// use real sign-ins kept in their own settings folders (ADR 0008).
//
//	go run ./spikes/toolbridge                       # mock mode, both CLIs
//	go run ./spikes/toolbridge -mode live -delay 2m  # real models, signed in
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type options struct {
	mode           string
	clis           string
	delay          time.Duration
	timeout        time.Duration
	configRoot     string
	claudeBin      string
	claudeModel    string
	codexBin       string
	codexModel     string
	codexDisable   []string
	codexConfig    []string
	mcpToolTimeout string
	report         string
}

type harness struct {
	baseURL string
	model   *mockModel
	client  *fakeClient
	mcp     *mcpServer
}

type check struct {
	Name   string `json:"name"`
	Pass   bool   `json:"pass"`
	Detail string `json:"detail,omitempty"`
}

type cliReport struct {
	CLI          string     `json:"cli"`
	Mode         string     `json:"mode"`
	Binary       string     `json:"binary,omitempty"`
	Version      string     `json:"version,omitempty"`
	ConfigDir    string     `json:"config_dir,omitempty"`
	AuthMethod   string     `json:"auth_method,omitempty"` // live mode: how the CLI is signed in
	SessionID    string     `json:"session_id,omitempty"`
	ToolsAtStart []string   `json:"tools_at_start,omitempty"`
	ToolCalls    []toolCall `json:"tool_calls,omitempty"`
	FinalText    string     `json:"final_text,omitempty"`
	Duration     string     `json:"duration,omitempty"`
	Checks       []check    `json:"checks"`
	Events       []string   `json:"events,omitempty"`
	Notes        []string   `json:"notes,omitempty"`
	Err          string     `json:"error,omitempty"`
	StderrTail   string     `json:"stderr_tail,omitempty"`
}

func (r *cliReport) check(name string, pass bool, detail string) {
	r.Checks = append(r.Checks, check{Name: name, Pass: pass, Detail: detail})
}

type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, ",") }
func (l *listFlag) Set(v string) error { *l = append(*l, v); return nil }

func main() {
	var o options
	var disable, cfg listFlag
	flag.StringVar(&o.mode, "mode", "mock", "mock (fake model server, no sign-in), login (sign each CLI in to its own settings folder) or live (real models)")
	flag.StringVar(&o.clis, "cli", "claude,codex", "which CLIs to try, comma-separated")
	flag.DurationVar(&o.delay, "delay", 5*time.Second, "how long the fake client takes to run its tool")
	flag.DurationVar(&o.timeout, "timeout", 0, "per-CLI time limit (default: delay + 3m)")
	flag.StringVar(&o.configRoot, "config-root", "", "folder for the CLIs' own settings folders (default: a temp folder in mock mode, ~/.agenticid-spike in login and live modes)")
	flag.StringVar(&o.claudeBin, "claude", "claude", "Claude Code binary")
	flag.StringVar(&o.claudeModel, "claude-model", "", "Claude model alias, e.g. haiku (live mode)")
	flag.StringVar(&o.codexBin, "codex", "codex", "Codex binary")
	flag.StringVar(&o.codexModel, "codex-model", "", "Codex model (live mode)")
	flag.Var(&disable, "codex-disable", "Codex feature to disable (repeatable; replaces the default list)")
	flag.Var(&cfg, "codex-config", "Codex -c key=value override (repeatable; replaces the default list)")
	flag.StringVar(&o.mcpToolTimeout, "mcp-tool-timeout", "3600000", "MCP_TOOL_TIMEOUT for Claude Code, in ms (empty: Claude Code default, 60 s)")
	flag.StringVar(&o.report, "report", "toolbridge-report.json", "where to write the JSON report")
	flag.Parse()
	o.codexDisable, o.codexConfig = disable, cfg
	// Everything Codex 0.177 offers the model besides dynamic tools, found by
	// reading the tool list in mock mode, plus "apps", whose codex_apps MCP
	// server adds over 100 tools when Codex is signed in with ChatGPT.
	if o.codexDisable == nil {
		o.codexDisable = []string{"shell_tool", "goals", "multi_agent", "view_image", "image_generation", "apps"}
	}
	if o.codexConfig == nil {
		o.codexConfig = []string{`web_search="disabled"`, "tools.experimental_request_user_input.enabled=false"}
	}
	if o.timeout == 0 {
		o.timeout = o.delay + 3*time.Minute
	}
	if o.configRoot == "" {
		if o.mode == "live" || o.mode == "login" {
			home, _ := os.UserHomeDir()
			o.configRoot = filepath.Join(home, ".agenticid-spike")
		} else {
			// Not under the system temp folder: Codex refuses to set up its
			// helper binaries there.
			base, _ := os.UserCacheDir()
			if err := os.MkdirAll(base, 0o700); err != nil {
				fatal(err)
			}
			d, err := os.MkdirTemp(base, "agid-spike-config-")
			if err != nil {
				fatal(err)
			}
			defer os.RemoveAll(d)
			o.configRoot = d
		}
	}
	switch o.mode {
	case "mock", "live":
	case "login":
		login(o)
		return
	default:
		fatal(fmt.Errorf("-mode must be mock, live or login"))
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fatal(err)
	}
	env := &harness{baseURL: "http://" + ln.Addr().String(), model: &mockModel{}, client: newFakeClient(o.delay)}
	env.mcp = &mcpServer{client: env.client}
	mux := http.NewServeMux()
	mux.Handle("/mcp", env.mcp)
	mux.Handle("/", env.model)
	go func() { _ = http.Serve(ln, mux) }()

	fmt.Printf("toolbridge spike: mode=%s delay=%s config=%s\n", o.mode, o.delay, o.configRoot)
	var reports []cliReport
	for _, cli := range strings.Split(o.clis, ",") {
		cli = strings.TrimSpace(cli)
		ctx, cancel := context.WithTimeout(context.Background(), o.timeout)
		var auth string
		if o.mode == "live" && (cli == "claude" || cli == "codex") {
			ok, detail := signedIn(ctx, o, cli)
			if !ok {
				reports = append(reports, cliReport{CLI: cli, Mode: o.mode, Err: "not signed in to " +
					filepath.Join(o.configRoot, cli) + " (" + detail + "); run with -mode login first"})
				cancel()
				continue
			}
			auth = detail
		}
		var rep cliReport
		switch cli {
		case "claude":
			rep = runClaude(ctx, o, env)
		case "codex":
			rep = runCodex(ctx, o, env)
		default:
			fmt.Fprintf(os.Stderr, "unknown CLI %q (antigravity is not in the spike yet)\n", cli)
			cancel()
			continue
		}
		rep.AuthMethod = auth
		reports = append(reports, rep)
		cancel()
	}

	allPass := true
	for _, r := range reports {
		fmt.Printf("\n== %s (%s) %s\n", r.CLI, r.Version, r.Duration)
		if r.AuthMethod != "" {
			fmt.Printf("  signed in: %s\n", r.AuthMethod)
		}
		for _, c := range r.Checks {
			mark := "PASS"
			if !c.Pass {
				mark, allPass = "FAIL", false
			}
			fmt.Printf("  %s  %s", mark, c.Name)
			if c.Detail != "" {
				fmt.Printf("  (%s)", c.Detail)
			}
			fmt.Println()
		}
		if r.Err != "" {
			allPass = false
			fmt.Printf("  error: %s\n", r.Err)
		}
	}
	out := map[string]any{"mode": o.mode, "delay": o.delay.String(), "reports": reports, "model_requests": env.model.requests()}
	b, _ := json.MarshalIndent(out, "", "  ")
	if err := os.WriteFile(o.report, b, 0o644); err != nil {
		fatal(err)
	}
	fmt.Printf("\nreport written to %s\n", o.report)
	if !allPass {
		os.Exit(1)
	}
}

// finishChecks adds the checks every CLI shares: the call reached the client,
// the CLI waited for the answer, and the answer reached the model.
func finishChecks(rep *cliReport, env *harness, cli string) {
	for _, c := range env.client.seenCalls() {
		if c.CLI == cli {
			rep.ToolCalls = append(rep.ToolCalls, c)
		}
	}
	gotCall := len(rep.ToolCalls) == 1 && strings.Contains(string(rep.ToolCalls[0].Args), "Paris")
	detail := fmt.Sprintf("%d call(s)", len(rep.ToolCalls))
	if len(rep.ToolCalls) > 0 {
		detail += ": " + rep.ToolCalls[0].Tool + " " + string(rep.ToolCalls[0].Args)
	}
	rep.check("tool call reached the client", gotCall, detail)
	rep.check("CLI waited for the client's answer", strings.Contains(rep.FinalText, "18"),
		fmt.Sprintf("waited %s; final text: %q", env.client.delay, rep.FinalText))
	if rep.Mode == "mock" {
		api := map[string]string{"claude": "anthropic", "codex": "responses"}[cli]
		var seen bool
		for _, r := range env.model.requests() {
			if r.API == api && r.HasToolResult && strings.Contains(r.ToolResult, "temp_c") {
				seen = true
			}
		}
		rep.check("tool result reached the model", seen, "")
	}
}

// toolsFor returns the tools of the first request the model got on an API.
func (m *mockModel) toolsFor(api string) []string {
	for _, r := range m.requests() {
		if r.API == api {
			return r.Tools
		}
	}
	return nil
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "toolbridge:", err)
	os.Exit(2)
}
