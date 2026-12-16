package provider

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestAntigravityArgs(t *testing.T) {
	a := &Antigravity{ExtraArgs: []string{"--effort", "high"}}
	got := strings.Join(a.Args(Request{Model: "gemini-4-hydrogen-high", ResumeID: "conv-1", JSONSchema: `{"type":"object"}`,
		Prompt: "secret prompt", System: "Be brief."}), " ")
	want := `-p  --input-format stream-json --output-format stream-json --agent subsrelay --model=gemini-4-hydrogen-high --conversation=conv-1 --json-schema={"type":"object"} --effort high`
	if got != want {
		t.Fatalf("args\n got %s\nwant %s", got, want)
	}
	// A value from the request that looks like a flag stays inside its own
	// flag's argument, so it cannot pick another agent.
	args := a.Args(Request{Model: "--agent=x", ResumeID: "--agent", JSONSchema: "--agent=y"})
	for _, arg := range args {
		if strings.HasPrefix(arg, "--agent") && arg != "--agent" {
			t.Errorf("request value became an argument of its own: %q in %q", arg, args)
		}
	}
	for _, want := range []string{"--model=--agent=x", "--conversation=--agent", "--json-schema=--agent=y"} {
		if !slices.Contains(args, want) {
			t.Errorf("args %q lack %q", args, want)
		}
	}
	if n := strings.Count(strings.Join(args, " "), " subsrelay"); n != 1 || args[slices.Index(args, "--agent")+1] != "subsrelay" {
		t.Errorf("agent args %q", args)
	}
	if strings.Contains(got, "secret prompt") || strings.Contains(got, "Be brief") {
		t.Fatal("the prompt must go on stdin, not the command line")
	}
	var in struct {
		Event   string `json:"event"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	line := antigravityInput(Request{Prompt: "hi", System: "Be brief."})
	if err := json.Unmarshal([]byte(line), &in); err != nil || !strings.HasSuffix(line, "\n") {
		t.Fatalf("%q %v", line, err)
	}
	if in.Event != "user" || !strings.HasPrefix(in.Message.Content, "Instructions from the calling application:\nBe brief.") ||
		!strings.HasSuffix(in.Message.Content, "\n\nhi") {
		t.Fatalf("input %+v", in)
	}
}

func TestAntigravityEnv(t *testing.T) {
	t.Setenv("HOME", "/home/owner")
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")
	t.Setenv("XDG_CONFIG_HOME", "/home/owner/.config")
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "tok")
	t.Setenv("DISPLAY", ":0")
	t.Setenv("PATH", "/usr/bin")
	env := strings.Join(AntigravityEnv("/data/settings/antigravity", "linux"), "\n") + "\n"
	for _, want := range []string{"HOME=/data/settings/antigravity\n", "AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1\n",
		"AGY_CLI_DISABLE_AUTO_UPDATE=1\n", "PATH=/usr/bin\n"} {
		if !strings.Contains(env, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, bad := range []string{"HOME=/home/owner", "XDG_RUNTIME_DIR=", "XDG_CONFIG_HOME=", "CLAUDE_CODE_OAUTH_TOKEN=", "DISPLAY="} {
		if strings.Contains(env, bad) {
			t.Errorf("env keeps %q", bad)
		}
	}
	win := strings.Join(AntigravityEnv(`C:\data\settings\antigravity`, "windows"), "\n")
	if !strings.Contains(win, `USERPROFILE=C:\data\settings\antigravity`) || !strings.Contains(win, "LOCALAPPDATA=") {
		t.Errorf("windows env %s", win)
	}
}

func TestAntigravityParser(t *testing.T) {
	var events []Event
	p := &AntigravityParser{Emit: func(e Event) { events = append(events, e) }}
	for _, l := range []string{
		`{"event":"init","init":{"cwd":"/w","tools":[],"permission_mode":"request-review"}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-1","step_index":0,"state":"DONE","step_type":"user_input"}}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-1","step_index":1,"state":"ACTIVE","step_type":"agent_response","text_delta":"Hel"}}`,
		`{"event":"step_update","step_update":{"conversation_id":"sub-9","step_index":0,"state":"ACTIVE","step_type":"agent_response","text_delta":"subagent text"}}`,
		`{"event":"step_update","conversation_id":"conv-1","step_index":2,"state":"DONE","step_type":"user_input"}`,
		`{"event":"step_update","step_update":{"conversation_id":"conv-1","step_index":3,"state":"ACTIVE","step_type":"agent_response","text_delta":"lo"}}`,
		`{"event":"result","result":{"conversation_id":"conv-1","status":"SUCCESS","response":"Hello","num_turns":1,` +
			`"usage":{"input_tokens":120,"output_tokens":5,"thinking_tokens":7,"cache_read_tokens":100,"total_tokens":132}}}`,
	} {
		p.Line([]byte(l))
	}
	res, err := p.Finish("", nil)
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for _, e := range events {
		if e.Type != EventDelta {
			t.Errorf("event %+v", e)
		}
		text.WriteString(e.Text)
	}
	if text.String() != "Hello" {
		t.Fatalf("streamed %q", text.String())
	}
	if res.Text != "Hello" || res.NativeID != "conv-1" || res.ToolCalls != 0 ||
		res.Usage.InputTokens != 120 || res.Usage.OutputTokens != 12 || res.Usage.CachedTokens != 100 || res.Usage.CostUSD != 0 {
		t.Fatalf("result %+v", res)
	}
}

// TestAntigravityParserRefusesTools checks that a tool step, in the main
// conversation or a subagent's, ends the run with an error and no result,
// even when a result follows.
func TestAntigravityParserRefusesTools(t *testing.T) {
	for name, step := range map[string]string{
		"main":     `{"event":"step_update","step_update":{"conversation_id":"conv-1","step_index":2,"state":"ACTIVE","step_type":"tool","tool_name":"run_command"}}`,
		"flat":     `{"event":"step_update","conversation_id":"conv-1","step_index":2,"state":"DONE","step_type":"tool","tool_info":{"name":"run_command"}}`,
		"subagent": `{"event":"step_update","step_update":{"conversation_id":"sub-9","step_index":0,"state":"ACTIVE","step_type":"tool","tool_name":"run_command"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			p := &AntigravityParser{Emit: func(Event) {}}
			p.Line([]byte(`{"event":"step_update","step_update":{"conversation_id":"conv-1","step_index":1,"state":"ACTIVE","step_type":"agent_response","text_delta":"Hi"}}`))
			if err := p.Line([]byte(step)); err == nil {
				t.Fatal("tool step accepted")
			}
			p.Line([]byte(`{"event":"result","result":{"conversation_id":"conv-1","status":"SUCCESS","response":"Hi"}}`))
			res, err := p.Finish("", nil)
			pe, ok := err.(*Error)
			if res != nil || !ok || pe.Type != "provider_error" || !strings.Contains(pe.Message, "offered the model a tool (run_command)") {
				t.Fatalf("result %+v, err %v", res, err)
			}
		})
	}
}

// TestAntigravityRunStopsAtToolStep checks that agy is stopped as soon as
// it reports a tool step, and that the run fails.
func TestAntigravityRunStopsAtToolStep(t *testing.T) {
	dir := t.TempDir()
	step := `{"event":"step_update","step_update":{"conversation_id":"conv-1","step_index":1,"state":"ACTIVE","step_type":"tool","tool_name":"run_command"}}`
	body := `if [ "$1" = login ]; then echo "Signed in as owner@example.test"; exit 0; fi
cat > /dev/null
echo '` + step + `'
exec sleep 30`
	a := &Antigravity{Binary: fakeCLI(t, "agy", "agy 1.5.30", body), SettingsDir: filepath.Join(dir, "home"), GOOS: "linux"}
	start := time.Now()
	res, err := a.Run(context.Background(), Request{Prompt: "hi"}, func(Event) {})
	if res != nil || err == nil || !strings.Contains(err.Error(), "offered the model a tool (run_command)") {
		t.Fatalf("result %+v, err %v", res, err)
	}
	if d := time.Since(start); d > 8*time.Second {
		t.Fatalf("agy kept running for %v after the tool step", d)
	}
}

// TestAntigravityRunNeedsVersion checks that an agy older than
// MinAntigravityVersion, or one whose version cannot be read, is refused
// before the sign-in check and before any turn.
func TestAntigravityRunNeedsVersion(t *testing.T) {
	for name, version := range map[string]string{"old": "agy 1.5.2", "unreadable": "unknown"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			ran := filepath.Join(dir, "ran")
			body := `echo "$*" >> '` + ran + `'; echo "Signed in as owner@example.test"`
			a := &Antigravity{Binary: fakeCLI(t, "agy", version, body), SettingsDir: filepath.Join(dir, "home"), GOOS: "linux"}
			_, err := a.Run(context.Background(), Request{Prompt: "hi"}, func(Event) {})
			pe, ok := err.(*Error)
			if !ok || pe.Type != "not_installed" || !strings.Contains(pe.Message, MinAntigravityVersion) {
				t.Fatalf("err %v", err)
			}
			if st := a.Check(context.Background()); st.Ready || st.SignedIn || !st.TooOld || st.Detail != pe.Message {
				t.Fatalf("readiness %+v disagrees with run error %v", st, err)
			}
			if b, err := os.ReadFile(ran); err == nil {
				t.Fatalf("agy ran with %q", b)
			}
		})
	}
}

func TestAntigravityParserFailures(t *testing.T) {
	for _, c := range []struct {
		name, line, stderr, want, typ string
	}{
		{"error result", `{"event":"result","conversation_id":"c","status":"ERROR","error":"quota exceeded for this week"}`, "", "quota", "rate_limit"},
		{"cancelled", `{"event":"result","status":"CANCELED"}`, "", "status CANCELED", "provider_error"},
		{"no result", ``, "Error: authentication required", "authentication required", "auth_error"},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := &AntigravityParser{Emit: func(Event) {}}
			p.Line([]byte(c.line))
			_, err := p.Finish(c.stderr, nil)
			pe, ok := err.(*Error)
			if !ok || pe.Type != c.typ || !strings.Contains(pe.Message, c.want) {
				t.Fatalf("err = %v", err)
			}
		})
	}
	// Without streamed text, the response is sent once at the end.
	var got []string
	p := &AntigravityParser{Emit: func(e Event) { got = append(got, e.Text) }}
	p.Line([]byte(`{"event":"result","status":"SUCCESS","response":"{}","structured_output":{"ok":true}}`))
	res, err := p.Finish("", nil)
	if err != nil || res.Text != `{"ok":true}` || strings.Join(got, "") != `{"ok":true}` {
		t.Fatalf("%+v %v %v", res, err, got)
	}
}

// fakeAgy writes a shell script standing in for agy. It answers --version
// and `login --status` (signed in while the file signedIn exists), records
// each other run's arguments, environment and stdin, and answers a run
// with out.
func fakeAgy(t *testing.T, dir, out string) (bin, signedIn, record string) {
	t.Helper()
	signedIn, record = filepath.Join(dir, "signed-in"), filepath.Join(dir, "record")
	body := `if [ "$1" = login ] && [ "$2" = --status ]; then
  if [ -f ` + signedIn + ` ]; then echo "Signed in as owner@example.test (Antigravity Starter Quota)"; exit 0; fi
  echo "Not signed in. Run agy login."; exit 1
fi
{ echo "ARGS $*"; echo "PWD $(pwd)"; env | sed 's/^/ENV /'; echo "STDIN"; cat; } > ` + record + `
cat <<'EOF'
` + out + `
EOF`
	return fakeCLI(t, "agy", "agy 1.5.30", body), signedIn, record
}

func TestAntigravityRunWithFakeCLI(t *testing.T) {
	dir := t.TempDir()
	out := `{"event":"init","init":{"cwd":"x","tools":[]}}
{"event":"step_update","step_update":{"conversation_id":"conv-7","step_index":1,"state":"ACTIVE","step_type":"agent_response","text_delta":"Hi there"}}
{"event":"result","result":{"conversation_id":"conv-7","status":"SUCCESS","response":"Hi there","usage":{"input_tokens":3,"output_tokens":2}}}`
	bin, signedIn, record := fakeAgy(t, dir, out)
	home := filepath.Join(dir, "settings", "antigravity")
	a := &Antigravity{Binary: bin, SettingsDir: home, GOOS: "linux"}
	ctx := context.Background()

	// Signed out: the check says so and no turn starts.
	if st := a.Check(ctx); st.Ready || st.SignedIn || st.Version != "1.5.30" || !strings.Contains(st.Detail, "Not signed in") {
		t.Fatalf("signed-out check %+v", st)
	}
	_, err := a.Run(ctx, Request{Prompt: "hi"}, func(Event) {})
	if pe, ok := err.(*Error); !ok || pe.Type != "auth_error" || !strings.Contains(pe.Message, "agid login antigravity") {
		t.Fatalf("signed-out run: %v", err)
	}
	if _, err := os.Stat(record); !os.IsNotExist(err) {
		t.Fatal("a turn started without a sign-in")
	}

	os.WriteFile(signedIn, nil, 0o600)
	if st := a.Check(ctx); !st.Ready || !strings.Contains(st.Detail, "Signed in as") {
		t.Fatalf("check %+v", st)
	}
	var streamed strings.Builder
	res, err := a.Run(ctx, Request{Prompt: "the prompt", Model: "gemini-4-hydrogen-low"}, func(e Event) { streamed.WriteString(e.Text) })
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "Hi there" || res.NativeID != "conv-7" || streamed.String() != "Hi there" || res.Usage.OutputTokens != 2 {
		t.Fatalf("result %+v, streamed %q", res, streamed.String())
	}
	b, _ := os.ReadFile(record)
	rec := string(b)
	// The shell prints the folder with symlinks resolved (/private/var on
	// macOS).
	workspace, _ := filepath.EvalSymlinks(filepath.Join(home, "workspace"))
	for _, want := range []string{
		"ARGS -p  --input-format stream-json --output-format stream-json --agent subsrelay --model=gemini-4-hydrogen-low\n",
		"PWD " + workspace + "\n",
		"ENV HOME=" + home + "\n",
		"ENV AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1\n",
		`"content":"the prompt"`,
	} {
		if !strings.Contains(rec, want) {
			t.Errorf("run record lacks %q:\n%s", want, rec)
		}
	}
	agent, err := os.ReadFile(filepath.Join(home, ".gemini", "config", "agents", "subsrelay", "agent.md"))
	if err != nil || !strings.Contains(string(agent), "\ntools: []\n") || !strings.HasPrefix(string(agent), "---\nname: subsrelay\n") ||
		!strings.Contains(string(agent), "only tools whose names start with mcp_subsrelay_") || !strings.Contains(string(agent), "manage_task") {
		t.Fatalf("agent file %q %v", agent, err)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(home); fi.Mode().Perm() != 0o700 {
			t.Errorf("home folder mode %v", fi.Mode())
		}
	}
	if entries, _ := os.ReadDir(filepath.Join(home, "workspace")); len(entries) != 0 {
		t.Errorf("workspace not empty: %v", entries)
	}
}

func TestAntigravityNotOnMac(t *testing.T) {
	a := &Antigravity{Binary: "/nonexistent/agy", SettingsDir: t.TempDir(), GOOS: "darwin"}
	if st := a.Check(context.Background()); st.Ready || st.Detail != AntigravityOnMac {
		t.Fatalf("check %+v", st)
	}
	_, err := a.Run(context.Background(), Request{Prompt: "hi"}, func(Event) {})
	if pe, ok := err.(*Error); !ok || pe.Type != "not_installed" || !strings.Contains(pe.Message, "macOS") {
		t.Fatalf("run: %v", err)
	}
}
