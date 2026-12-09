package provider

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func collect() (*[]Event, func(Event)) {
	var evs []Event
	return &evs, func(e Event) { evs = append(evs, e) }
}

const claudeOK = `{"type":"system","subtype":"init","session_id":"s-1"}
{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Hel"}},"parent_tool_use_id":null,"session_id":"s-1"}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{}}]},"parent_tool_use_id":null,"session_id":"s-1"}
{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"sub"}},"parent_tool_use_id":"tool_9","session_id":"s-1"}
{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"lo"}},"parent_tool_use_id":null,"session_id":"s-1"}
{"type":"result","subtype":"success","is_error":false,"result":"Hello","session_id":"s-1","total_cost_usd":0.25,"usage":{"input_tokens":10,"cache_read_input_tokens":90,"cache_creation_input_tokens":5,"output_tokens":7}}`

func TestClaudeParser(t *testing.T) {
	evs, emit := collect()
	p := &ClaudeParser{Emit: emit}
	for _, l := range strings.Split(claudeOK, "\n") {
		p.Line([]byte(l))
	}
	res, err := p.Finish("", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "Hello" || res.NativeID != "s-1" || res.ToolCalls != 1 {
		t.Fatalf("result = %+v", res)
	}
	if res.Usage.InputTokens != 105 || res.Usage.CachedTokens != 90 || res.Usage.OutputTokens != 7 || !res.Usage.Cumulative {
		t.Fatalf("usage = %+v", res.Usage)
	}
	var text strings.Builder
	for _, e := range *evs {
		if e.Type == EventDelta {
			text.WriteString(e.Text)
		}
	}
	if text.String() != "Hello" {
		t.Fatalf("streamed %q, want Hello (subagent text must be dropped)", text.String())
	}
}

func TestClaudeParserAuthError(t *testing.T) {
	_, emit := collect()
	p := &ClaudeParser{Emit: emit}
	p.Line([]byte(`{"type":"assistant","error":"authentication_failed","message":{"content":[{"type":"text","text":"x"}]},"parent_tool_use_id":null}`))
	p.Line([]byte(`{"type":"result","is_error":true,"result":"Not logged in","session_id":"s"}`))
	_, err := p.Finish("", nil)
	pe, ok := err.(*Error)
	if !ok || pe.Type != "auth_error" {
		t.Fatalf("err = %v, want auth_error", err)
	}
}

func TestClaudeArgs(t *testing.T) {
	c := &Claude{Binary: "claude"}
	args := strings.Join(c.Args(Request{Model: "opus", ResumeID: "abc", System: "be brief",
		Permissions: Permissions{ClaudePermissionMode: "acceptEdits", ClaudeAllowedTools: []string{"Read", "Edit"}}}), " ")
	for _, want := range []string{"-p", "--output-format stream-json", "--permission-mode acceptEdits", "--permission-prompts none",
		"--allowedTools Read,Edit", "--model opus", "--resume abc", "--append-system-prompt be brief"} {
		if !strings.Contains(args, want) {
			t.Errorf("args %q missing %q", args, want)
		}
	}
	if strings.Contains(args, "--bare") {
		t.Error("--bare must not be used: it skips the subscription sign-in")
	}
}

const codexOK = `{"type":"thread.started","thread_id":"th-1"}
{"type":"turn.started"}
{"type":"item.started","item":{"id":"i1","type":"command_execution","command":"ls"}}
{"type":"item.completed","item":{"id":"i1","type":"command_execution","command":"ls"}}
{"type":"item.completed","item":{"id":"i2","type":"agent_message","text":"Done."}}
{"type":"turn.completed","usage":{"input_tokens":50,"cached_input_tokens":20,"output_tokens":5}}`

func TestCodexParser(t *testing.T) {
	evs, emit := collect()
	p := &CodexParser{Emit: emit}
	for _, l := range strings.Split(codexOK, "\n") {
		p.Line([]byte(l))
	}
	res, err := p.Finish("", nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "Done." || res.NativeID != "th-1" || res.ToolCalls != 1 || res.Usage.InputTokens != 50 || res.Usage.CachedTokens != 20 {
		t.Fatalf("result = %+v", res)
	}
	if len(*evs) != 2 {
		t.Fatalf("events = %+v", *evs)
	}
}

func TestCodexParserFailure(t *testing.T) {
	_, emit := collect()
	p := &CodexParser{Emit: emit}
	p.Line([]byte(`{"type":"turn.failed","error":{"message":"You've hit your usage limit"}}`))
	_, err := p.Finish("", nil)
	if pe, ok := err.(*Error); !ok || pe.Type != "rate_limit" {
		t.Fatalf("err = %v", err)
	}
}

func TestCodexArgsResume(t *testing.T) {
	c := &Codex{Binary: "codex"}
	args := c.Args(Request{ResumeID: "th-1", Cwd: "/w", Permissions: Permissions{CodexSandbox: "workspace-write"}}, "")
	got := strings.Join(args, " ")
	if got != "exec --json --skip-git-repo-check --sandbox workspace-write -C /w resume th-1 -" {
		t.Fatalf("args = %q", got)
	}
}

// TestClaudeRunWithFakeCLI runs the adapter against a shell script that
// prints canned stream-json and checks the prompt arrives on stdin.
func TestClaudeRunWithFakeCLI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fake")
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "out.jsonl")
	os.WriteFile(out, []byte(claudeOK+"\n"), 0o600)
	stdinFile := filepath.Join(dir, "stdin.txt")
	script := "#!/bin/sh\ncat > " + stdinFile + "\ncat " + out + "\n"
	bin := filepath.Join(dir, "claude")
	os.WriteFile(bin, []byte(script), 0o755)
	c := &Claude{Binary: bin}
	res, err := c.Run(context.Background(), Request{Prompt: "hi there", Cwd: dir}, func(Event) {})
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "Hello" {
		t.Fatalf("text = %q", res.Text)
	}
	if b, _ := os.ReadFile(stdinFile); string(b) != "hi there" {
		t.Fatalf("stdin = %q", b)
	}
}

func TestSafeEnvDropsSecrets(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "leak")
	t.Setenv("AGID_SOMETHING", "leak")
	for _, kv := range SafeEnv(nil) {
		if strings.HasPrefix(kv, "OPENAI_API_KEY=") || strings.HasPrefix(kv, "AGID_") {
			t.Fatalf("SafeEnv leaked %s", kv)
		}
	}
	found := false
	for _, kv := range SafeEnv(map[string]string{"CODEX_API_KEY": "k"}) {
		found = found || kv == "CODEX_API_KEY=k"
	}
	if !found {
		t.Fatal("extra env missing")
	}
}
