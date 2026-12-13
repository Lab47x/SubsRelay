package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
)

// TestMain lets the test program stand in for agy in client-tool runs: a
// fake agy script runs it again with AGID_FAKE_AGY_RECORD set.
func TestMain(m *testing.M) {
	if record := os.Getenv("AGID_FAKE_AGY_RECORD"); record != "" {
		if err := fakeAgyToolRun(record); err != nil {
			fmt.Fprintln(os.Stderr, "fake agy:", err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// fakeAgyToolRun acts like agy in a client-tool run: it reads the
// workspace MCP config, calls the first eager tool over MCP with
// {"city":"Paris"}, and answers with the tool's result. It records what it
// saw in the file record.
func fakeAgyToolRun(record string) error {
	stdin, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	pwd, _ := os.Getwd()
	path := filepath.Join(".agents", "mcp_config.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	info, _ := os.Stat(path)
	var cfg struct {
		MCPServers map[string]struct {
			ServerURL string                     `json:"serverUrl"`
			Headers   map[string]string          `json:"headers"`
			Tools     map[string]json.RawMessage `json:"tools"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	srv := cfg.MCPServers["subsrelay"]
	var eager []string
	for name := range srv.Tools {
		eager = append(eager, name)
	}
	sort.Strings(eager)
	rec, _ := json.Marshal(map[string]any{"args": os.Args[1:], "pwd": pwd, "stdin": stdin,
		"config": json.RawMessage(raw), "mode": fmt.Sprintf("%o", info.Mode().Perm())})
	if err := os.WriteFile(record, rec, 0o600); err != nil {
		return err
	}
	if len(eager) == 0 {
		return fmt.Errorf("no eager tools")
	}

	step := func(i int, kind, field, value string) {
		b, _ := json.Marshal(map[string]any{"event": "step_update", "step_update": map[string]any{
			"conversation_id": "conv-9", "step_index": i, "state": "ACTIVE", "step_type": kind, field: value}})
		fmt.Println(string(b))
	}
	call := func(method string, params any) (json.RawMessage, error) {
		body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
		req, _ := http.NewRequest("POST", srv.ServerURL, bytes.NewReader(body))
		for k, v := range srv.Headers {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 {
			return nil, fmt.Errorf("%s: %d", method, resp.StatusCode)
		}
		var m struct {
			Result json.RawMessage `json:"result"`
		}
		return m.Result, json.Unmarshal(b, &m)
	}
	fmt.Println(`{"event":"init","init":{"cwd":"x","tools":[]}}`)
	if _, err := call("initialize", map[string]any{"protocolVersion": "2025-06-18"}); err != nil {
		return err
	}
	step(1, "agent_response", "text_delta", "Let me check. ")
	step(2, "tool", "tool_name", "mcp_subsrelay_"+eager[0])
	res, err := call("tools/call", map[string]any{"name": eager[0], "arguments": map[string]any{"city": "Paris"}})
	if err != nil {
		return err
	}
	var out struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(res, &out); err != nil || len(out.Content) == 0 {
		return fmt.Errorf("tool result %s: %v", res, err)
	}
	answer := "It is " + out.Content[0].Text + "."
	step(3, "agent_response", "text_delta", answer)
	b, _ := json.Marshal(map[string]any{"event": "result", "result": map[string]any{"conversation_id": "conv-9",
		"status": "SUCCESS", "response": "Let me check. " + answer, "usage": map[string]any{"input_tokens": 9, "output_tokens": 4}}})
	fmt.Println(string(b))
	return nil
}

func TestAntigravityClientTools(t *testing.T) {
	dir := t.TempDir()
	record, signedIn := filepath.Join(dir, "record.json"), filepath.Join(dir, "signed-in")
	body := `if [ "$1" = login ] && [ "$2" = --status ]; then
  if [ -f '` + signedIn + `' ]; then echo "Signed in as owner@example.test"; exit 0; fi
  echo "Not signed in. Run agy login."; exit 1
fi
AGID_FAKE_AGY_RECORD='` + record + `' exec '` + os.Args[0] + `' "$@"`
	bin := fakeCLI(t, "agy", "agy 1.5.30", body)
	home := filepath.Join(dir, "settings", "antigravity")
	a := &Antigravity{Binary: bin, SettingsDir: home, GOOS: "linux"}
	tools := []Tool{{Name: "get_weather", Description: "Weather for a city",
		Parameters: json.RawMessage(`{"type":"object","properties":{"city":{"type":"string"}}}`)}}
	ctx := context.Background()

	// Signed out: no run starts and no run folder is left.
	if _, err := a.StartTools(Request{Prompt: "hi"}, tools); err == nil || err.(*Error).Type != "auth_error" {
		t.Fatalf("signed out: %v", err)
	}
	if entries, _ := os.ReadDir(filepath.Join(home, antigravityRunsDir)); len(entries) != 0 {
		t.Fatalf("run folders left: %v", entries)
	}
	if _, err := (&Antigravity{Binary: bin, SettingsDir: home, GOOS: "darwin"}).StartTools(Request{Prompt: "hi"}, tools); err == nil || !strings.Contains(err.Error(), AntigravityOnMac) {
		t.Fatalf("macOS: %v", err)
	}

	os.WriteFile(signedIn, nil, 0o600)
	run, err := a.StartTools(Request{Prompt: "Weather in Paris?", Model: "gemini-4-hydrogen-low"}, tools)
	if err != nil {
		t.Fatal(err)
	}
	defer run.Stop()
	var text strings.Builder
	var toolEvents []string
	emit := func(e Event) {
		switch e.Type {
		case EventDelta:
			text.WriteString(e.Text)
		case EventTool:
			toolEvents = append(toolEvents, e.Text)
		}
	}
	wctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	step, err := run.Wait(wctx, emit)
	if err != nil {
		t.Fatal(err)
	}
	if len(step.Calls) != 1 || step.Calls[0].Name != "get_weather" || step.Calls[0].Arguments != `{"city":"Paris"}` {
		t.Fatalf("step %+v", step)
	}
	if text.String() != "Let me check. " || len(toolEvents) != 1 || toolEvents[0] != "get_weather" {
		t.Fatalf("before the pause: text %q, tools %v", text.String(), toolEvents)
	}
	if err := run.Answer([]ToolResult{{CallID: step.Calls[0].ID, Content: "sunny"}}); err != nil {
		t.Fatal(err)
	}
	step, err = run.Wait(wctx, emit)
	if err != nil {
		t.Fatal(err)
	}
	if step.Result == nil || step.Result.Text != "Let me check. It is sunny." || step.Result.NativeID != "conv-9" || step.Result.ToolCalls != 1 {
		t.Fatalf("result %+v", step.Result)
	}

	var rec struct {
		Args   []string
		Pwd    string
		Stdin  string
		Mode   string
		Config struct {
			MCPServers map[string]struct {
				ServerURL      string `json:"serverUrl"`
				Headers        map[string]string
				TimeoutSeconds int `json:"timeoutSeconds"`
				Tools          map[string]struct{ Eager bool }
			} `json:"mcpServers"`
		}
	}
	b, err := os.ReadFile(record)
	if err != nil || json.Unmarshal(b, &rec) != nil {
		t.Fatalf("record %s: %v", b, err)
	}
	args := strings.Join(rec.Args, " ")
	if !strings.Contains(args, "--agent subsrelay --model=gemini-4-hydrogen-low") ||
		!strings.HasSuffix(args, `--settings {"permissions":{"allow":["mcp(subsrelay/*)"]}}`) {
		t.Errorf("args %q", args)
	}
	// Compare with symlinks resolved (/private/var on macOS).
	runs, _ := filepath.EvalSymlinks(filepath.Join(home, antigravityRunsDir))
	if pwd, _ := filepath.EvalSymlinks(rec.Pwd); filepath.Dir(pwd) != runs || !strings.HasPrefix(filepath.Base(rec.Pwd), "run-") {
		t.Errorf("run folder %q, want one in %q", rec.Pwd, runs)
	}
	if !strings.Contains(rec.Stdin, `"content":"Weather in Paris?"`) {
		t.Errorf("stdin %q", rec.Stdin)
	}
	if len(rec.Config.MCPServers) != 1 {
		t.Fatalf("servers %+v", rec.Config.MCPServers)
	}
	srv := rec.Config.MCPServers["subsrelay"]
	if !strings.HasPrefix(srv.ServerURL, "http://127.0.0.1:") || len(srv.Headers["Authorization"]) < len("Bearer ")+20 ||
		srv.TimeoutSeconds != 3600 || len(srv.Tools) != 1 || !srv.Tools["get_weather"].Eager || rec.Mode != "600" {
		t.Errorf("MCP config %+v, mode %s", srv, rec.Mode)
	}

	// Once the run ends, its folder (which holds the secret) goes, and its
	// MCP path stops answering.
	run.Stop()
	deadline := time.Now().Add(15 * time.Second)
	for {
		if entries, _ := os.ReadDir(filepath.Join(home, antigravityRunsDir)); len(entries) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("run folder still there after Stop")
		}
		time.Sleep(50 * time.Millisecond)
	}
	req, _ := http.NewRequest("POST", srv.ServerURL, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Header.Set("Authorization", srv.Headers["Authorization"])
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != 401 {
		t.Errorf("MCP path after Stop: %v %v", resp, err)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(filepath.Join(home, antigravityRunsDir)); fi.Mode().Perm() != 0o700 {
			t.Errorf("runs folder mode %v", fi.Mode())
		}
	}
}

// TestAntigravityToolNames checks that long or odd client tool names fit
// Gemini's 64 characters once agy adds its prefix.
func TestAntigravityToolNames(t *testing.T) {
	long := strings.Repeat("a", 80)
	n := newToolNames([]Tool{{Name: long}, {Name: "files.read"}}, antigravityMaxToolName)
	for _, name := range []string{long, "files.read"} {
		cli := n.toCLI[name]
		if len(antigravityToolPrefix+cli) > 64 || !safeToolName.MatchString(cli) || n.client(cli) != name {
			t.Errorf("%q -> %q", name, cli)
		}
	}
	r := &agyToolRun{names: n}
	if got := r.clientTool("mcp_subsrelay_" + n.toCLI["files.read"]); got != "files.read" {
		t.Errorf("clientTool %q", got)
	}
	for _, other := range []string{"view_file", "mcp_other_" + n.toCLI["files.read"], "mcp_subsrelay_nope"} {
		if got := r.clientTool(other); got != "" {
			t.Errorf("clientTool(%q) = %q", other, got)
		}
	}
}

// TestAntigravityToolRunRefusesOwnTools checks that a client-tool run takes
// tool steps for the client's tools in the main conversation only: a step
// with one of agy's own tools, or a subagent's call, stops the run.
func TestAntigravityToolRunRefusesOwnTools(t *testing.T) {
	n := newToolNames([]Tool{{Name: "get_weather"}}, antigravityMaxToolName)
	r := &agyToolRun{names: n}
	main := `{"event":"step_update","step_update":{"conversation_id":"conv-1","step_index":1,"state":"ACTIVE","step_type":"agent_response","text_delta":"Hi"}}`
	for name, c := range map[string]struct {
		step string
		ok   bool
	}{
		"client tool": {`{"event":"step_update","step_update":{"conversation_id":"conv-1","step_index":2,"state":"ACTIVE","step_type":"tool","tool_name":"mcp_subsrelay_get_weather"}}`, true},
		"own tool":    {`{"event":"step_update","step_update":{"conversation_id":"conv-1","step_index":2,"state":"ACTIVE","step_type":"tool","tool_name":"run_command"}}`, false},
		"subagent":    {`{"event":"step_update","step_update":{"conversation_id":"sub-2","step_index":0,"state":"ACTIVE","step_type":"tool","tool_name":"mcp_subsrelay_get_weather"}}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			var tools []string
			p := &AntigravityParser{ClientTool: r.clientTool, Emit: func(e Event) {
				if e.Type == EventTool {
					tools = append(tools, e.Text)
				}
			}}
			p.Line([]byte(main))
			err := p.Line([]byte(c.step))
			if c.ok != (err == nil) {
				t.Fatalf("step error %v", err)
			}
			if c.ok && (len(tools) != 1 || tools[0] != "get_weather") {
				t.Fatalf("tool events %v", tools)
			}
		})
	}

	// A real run: agy reports one of its own tools, so the run fails and
	// agy is stopped at once.
	dir := t.TempDir()
	step := `{"event":"step_update","step_update":{"conversation_id":"conv-1","step_index":1,"state":"ACTIVE","step_type":"tool","tool_name":"run_command"}}`
	body := `if [ "$1" = login ]; then echo "Signed in as owner@example.test"; exit 0; fi
cat > /dev/null
echo '` + step + `'
exec sleep 30`
	home := filepath.Join(dir, "home")
	a := &Antigravity{Binary: fakeCLI(t, "agy", "agy 1.5.30", body), SettingsDir: home, GOOS: "linux"}
	run, err := a.StartTools(Request{Prompt: "hi"}, []Tool{{Name: "get_weather"}})
	if err != nil {
		t.Fatal(err)
	}
	defer run.Stop()
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	step2, err := run.Wait(ctx, func(Event) {})
	if err == nil || !strings.Contains(err.Error(), "offered the model a tool (run_command)") || step2.Result != nil {
		t.Fatalf("step %+v, err %v", step2, err)
	}
	r2 := run.(*agyToolRun)
	select {
	case <-r2.done:
	case <-time.After(8 * time.Second):
		t.Fatalf("agy still running %v after the tool step", time.Since(start))
	}
}
