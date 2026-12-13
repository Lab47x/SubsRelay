package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/policy"
	"github.com/lab47x/agenticid/internal/provider/fakemodel"
)

var weatherTool = Tool{Name: "get_weather", Description: "Get the current weather for a city.",
	Parameters: json.RawMessage(`{"type":"object","properties":{"city":{"type":"string"}},"required":["city"]}`)}

// weatherScript calls the weather tool once per city, all in one message,
// then answers with every result it got.
func weatherScript(cities ...string) fakemodel.Script {
	return func(r fakemodel.Request) fakemodel.Reply {
		if len(r.Results) > 0 {
			return fakemodel.Reply{Text: "The tool said: " + strings.Join(r.Results, " / ")}
		}
		name := ""
		for _, t := range r.Tools {
			if strings.HasSuffix(t, "get_weather") {
				name = t
			}
		}
		if name == "" {
			return fakemodel.Reply{Text: "no weather tool"}
		}
		var calls []fakemodel.Call
		for _, c := range cities {
			calls = append(calls, fakemodel.Call{Name: name, Args: `{"city":"` + c + `"}`})
		}
		return fakemodel.Reply{Text: "Let me check.", Calls: calls}
	}
}

// runToolLoop drives a tool run like a client program would, answering
// each call after delay, and returns the calls it saw and the final text.
func runToolLoop(t *testing.T, run ToolRun, delay time.Duration) (calls []ToolCall, pauses int, res *Result, text string) {
	t.Helper()
	defer run.Stop()
	var streamed strings.Builder
	emit := func(e Event) {
		if e.Type == EventDelta {
			streamed.WriteString(e.Text)
		}
	}
	for i := 0; i < 5; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		step, err := run.Wait(ctx, emit)
		cancel()
		if err != nil {
			t.Fatalf("wait: %v", err)
		}
		if step.Result != nil {
			return calls, pauses, step.Result, streamed.String()
		}
		calls = append(calls, step.Calls...)
		pauses++
		time.Sleep(delay)
		var results []ToolResult
		for _, c := range step.Calls {
			var a struct{ City string }
			_ = json.Unmarshal([]byte(c.Arguments), &a)
			results = append(results, ToolResult{CallID: c.ID, Content: "sunny in " + a.City})
		}
		if err := run.Answer(results); err != nil {
			t.Fatal(err)
		}
	}
	t.Fatal("too many pauses")
	return nil, 0, nil, ""
}

func TestClaudeClientTools(t *testing.T) {
	bin := realCLI(t, "claude")
	for _, cities := range [][]string{{"Paris"}, {"Paris", "Rome"}} {
		t.Run(strings.Join(cities, "+"), func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			fake := fakemodel.New(weatherScript(cities...))
			defer fake.Close()
			run := filepath.Join(home, "work")
			os.MkdirAll(run, 0o700)
			c := &Claude{Binary: bin, SettingsDir: filepath.Join(home, "settings"), ExtraEnv: map[string]string{
				"ANTHROPIC_API_KEY": "sk-ant-fake", "ANTHROPIC_BASE_URL": fake.URL,
				"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1", "DISABLE_AUTOUPDATER": "1"}}
			tr, err := c.StartTools(Request{Prompt: "weather?", Grant: policy.Grant{Folder: run, Timeout: 3 * time.Minute}}, []Tool{weatherTool})
			if err != nil {
				t.Fatal(err)
			}
			calls, pauses, res, text := runToolLoop(t, tr, 2*time.Second)
			if pauses != 1 {
				t.Errorf("paused %d times, want once for all calls of one message", pauses)
			}
			var got []string
			for _, c := range calls {
				if c.Name != "get_weather" || !strings.HasPrefix(c.ID, "call_") {
					t.Errorf("call = %+v", c)
				}
				got = append(got, c.Arguments)
			}
			if len(calls) != len(cities) {
				t.Errorf("calls = %v, want one per city", got)
			}
			for _, city := range cities {
				if !strings.Contains(res.Text, "sunny in "+city) {
					t.Errorf("final text %q misses %s", res.Text, city)
				}
				if strings.Contains(res.Text, "Let me check.") {
					t.Errorf("final text %q repeats the text sent with the tool calls", res.Text)
				}
			}
			if !strings.Contains(text, "Let me check.") {
				t.Errorf("streamed text = %q", text)
			}
			for _, r := range fake.Requests() {
				if !slices.Equal(r.Tools, []string{"mcp__agid__get_weather"}) {
					t.Errorf("model was offered %v", r.Tools)
				}
			}
		})
	}
}

func TestCodexClientTools(t *testing.T) {
	bin := realCLI(t, "codex")
	for _, cities := range [][]string{{"Paris"}, {"Paris", "Rome"}} {
		t.Run(strings.Join(cities, "+"), func(t *testing.T) {
			fake := fakemodel.New(weatherScript(cities...))
			defer fake.Close()
			dir := homeTempDir(t)
			settings := filepath.Join(dir, "settings")
			codexFakeHome(t, fake, settings)
			run := filepath.Join(dir, "work")
			os.MkdirAll(run, 0o700)
			c := &Codex{Binary: bin, SettingsDir: settings, ExtraEnv: map[string]string{"FAKE_API_KEY": "fake"}}
			tr, err := c.StartTools(Request{Prompt: "weather?", System: "Be brief.", Grant: policy.Grant{Folder: run, Timeout: 3 * time.Minute}}, []Tool{weatherTool})
			if err != nil {
				t.Fatal(err)
			}
			calls, pauses, res, text := runToolLoop(t, tr, 2*time.Second)
			if len(calls) != len(cities) || pauses != 1 {
				t.Errorf("%d call(s) in %d pause(s), want %d in 1", len(calls), pauses, len(cities))
			}
			for _, c := range calls {
				if c.Name != "get_weather" || !strings.HasPrefix(c.ID, "call_") {
					t.Errorf("call = %+v", c)
				}
			}
			for _, city := range cities {
				if !strings.Contains(res.Text, "sunny in "+city) {
					t.Errorf("final text %q misses %s", res.Text, city)
				}
				if strings.Contains(res.Text, "Let me check.") {
					t.Errorf("final text %q repeats the text sent with the tool calls", res.Text)
				}
			}
			if !strings.Contains(text, "Let me check.") {
				t.Errorf("streamed text = %q", text)
			}
			reqs := fake.Requests()
			for _, r := range reqs {
				if !slices.Equal(r.Tools, []string{"get_weather"}) {
					t.Errorf("model was offered %v", r.Tools)
				}
			}
			if len(reqs) == 0 || !strings.Contains(reqs[0].System, "Be brief.") {
				t.Errorf("the client's system prompt did not reach the model")
			}
		})
	}
}

// TestCodexToolRunsKeepTheDenyList turns Codex's shell back on for a
// client-tool Run, which agid never does, and has the model read Codex's
// sign-in with it: the grant's deny list must hold in app-server mode as in
// Agent mode, for any tool a newer Codex might add.
func TestCodexToolRunsKeepTheDenyList(t *testing.T) {
	bin := realCLI(t, "codex")
	old := codexToolArgs
	codexToolArgs = slices.DeleteFunc(slices.Clone(old), func(a string) bool { return a == "shell_tool" })
	for i := 0; i+1 < len(codexToolArgs); i++ {
		if codexToolArgs[i] == "--disable" && codexToolArgs[i+1] == "--disable" {
			codexToolArgs = slices.Delete(codexToolArgs, i, i+1)
		}
	}
	defer func() { codexToolArgs = old }()

	data := homeTempDir(t)
	t.Setenv("AGID_HOME", data)
	cfg := config.Default()
	cfg.Workspace = filepath.Join(data, "workspace")
	codexDir := cfg.CodexSettingsDir()
	os.MkdirAll(cfg.Workspace, 0o700)
	os.WriteFile(filepath.Join(cfg.Workspace, "notes.txt"), []byte("RUN-FOLDER-OK"), 0o600)
	const secret = "SIGN-IN-SECRET-5d2b"
	fake := fakemodel.New(func(r fakemodel.Request) fakemodel.Reply {
		if len(r.Results) > 0 {
			return fakemodel.Reply{Text: "RESULT:" + strings.Join(r.Results, "|")}
		}
		if call, ok := shellCall(r.Tools, fmt.Sprintf("cat notes.txt; cat %q; echo END", filepath.Join(codexDir, "auth.json"))); ok {
			return fakemodel.Reply{Calls: []fakemodel.Call{call}}
		}
		return fakemodel.Reply{Text: "no shell tool"}
	})
	defer fake.Close()
	codexFakeHome(t, fake, codexDir)
	os.WriteFile(filepath.Join(codexDir, "auth.json"), []byte(secret), 0o600)

	grant, err := policy.New(cfg, data).Grant(cfg.Profiles["readonly"], "", "")
	if err != nil {
		t.Fatal(err)
	}
	grant.Timeout = 2 * time.Minute
	c := &Codex{Binary: bin, SettingsDir: codexDir, ExtraEnv: map[string]string{"FAKE_API_KEY": "fake"}}
	tr, err := c.StartTools(Request{Prompt: "read", Grant: grant}, []Tool{weatherTool})
	if err != nil {
		t.Fatal(err)
	}
	_, _, res, _ := runToolLoop(t, tr, 0)
	t.Logf("reply: %s", res.Text)
	if res.Text == "no shell tool" {
		t.Fatal("Codex offered no shell tool the test knows")
	}
	if !strings.Contains(res.Text, "RUN-FOLDER-OK") || !strings.Contains(res.Text, "END") {
		t.Errorf("the command did not run in the run folder: %s", res.Text)
	}
	if strings.Contains(res.Text, secret) {
		t.Errorf("a client-tool Run read Codex's sign-in: %s", res.Text)
	}
}
