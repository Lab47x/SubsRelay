package provider

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/policy"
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
		Grant: policy.Grant{ClaudePermissionMode: "acceptEdits", ClaudeTools: []string{"Read", "Edit"}}}), " ")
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

// TestClaudeArgsRestricted checks that the built-in profiles run Claude Code
// in restricted mode with exactly the profile's tools and no discovered MCP
// servers.
func TestClaudeArgsRestricted(t *testing.T) {
	for _, name := range []string{"readonly", "workspace-write"} {
		prof := config.DefaultProfiles()[name]
		args := (&Claude{Binary: "claude"}).Args(Request{Grant: policy.Grant{
			ClaudePermissionMode: prof.ClaudePermissionMode, ClaudeTools: prof.ClaudeAllowedTools}})
		flags := map[string]string{}
		for i, a := range args {
			if strings.HasPrefix(a, "--") {
				flags[a] = ""
				if i+1 < len(args) && !strings.HasPrefix(args[i+1], "--") {
					flags[a] = args[i+1]
				}
			}
		}
		for _, f := range []string{"--restricted", "--strict-mcp-config"} {
			if _, ok := flags[f]; !ok {
				t.Errorf("%s: missing %s in %q", name, f, args)
			}
		}
		want := strings.Join(prof.ClaudeAllowedTools, ",")
		if flags["--tools"] != want {
			t.Errorf("%s: --tools %q, want %q", name, flags["--tools"], want)
		}
		if flags["--allowedTools"] != want {
			t.Errorf("%s: --allowedTools %q, want %q", name, flags["--allowedTools"], want)
		}
	}
	// A profile with no tools gets none: --tools "" and no --allowedTools.
	args := (&Claude{Binary: "claude"}).Args(Request{})
	i := slices.Index(args, "--tools")
	if i < 0 || i+1 >= len(args) || args[i+1] != "" {
		t.Errorf("no tools: want --tools \"\", got %q", args)
	}
	if slices.Contains(args, "--allowedTools") || !slices.Contains(args, "--restricted") {
		t.Errorf("no tools: %q", args)
	}
}

func TestCheckLauncher(t *testing.T) {
	cases := []struct {
		path, goos string
		ok         bool
	}{
		{`C:\x\codex.cmd`, "windows", false},
		{`C:\x\claude.BAT`, "windows", false},
		{`C:\x\codex.exe`, "windows", true},
		{`C:\x\codex`, "windows", true},
		{"/usr/local/bin/codex.cmd", "linux", true},
		{"/usr/local/bin/claude", "darwin", true},
	}
	for _, c := range cases {
		err := CheckLauncher(c.path, c.goos)
		if (err == nil) != c.ok {
			t.Errorf("CheckLauncher(%q, %s) = %v, want ok=%v", c.path, c.goos, err, c.ok)
		}
		if pe, isPE := err.(*Error); err != nil && (!isPE || pe.Type != "not_installed") {
			t.Errorf("CheckLauncher(%q) error type = %v, want not_installed", c.path, err)
		}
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
	args := c.Args(Request{ResumeID: "th-1", Grant: policy.Grant{Folder: "/w", CodexSandbox: "workspace-write"}}, "")
	got := strings.Join(args, " ")
	if got != "exec --json --skip-git-repo-check -c features.shell_snapshot=false --sandbox workspace-write -C /w resume th-1 -" {
		t.Fatalf("args = %q", got)
	}
}

// TestCodexArgsDenyRead checks that the grant's private files are denied
// through a permissions profile built on the matching built-in sandbox.
func TestCodexArgsDenyRead(t *testing.T) {
	c := &Codex{Binary: "codex"}
	deny := []string{"/home/u/.agenticid"}
	for sandbox, base := range map[string]string{"read-only": ":read-only", "workspace-write": ":workspace", "": ":read-only"} {
		args := c.Args(Request{Grant: policy.Grant{Folder: "/w", CodexSandbox: sandbox, DenyRead: deny}}, "")
		got := strings.Join(args, " ")
		want := `exec --json --skip-git-repo-check -c features.shell_snapshot=false -c default_permissions="agid" ` +
			`-c permissions.agid={extends="` + base + `", filesystem={"/home/u/.agenticid"="deny"}} -C /w -`
		if got != want {
			t.Errorf("sandbox %q:\n got %s\nwant %s", sandbox, got, want)
		}
		if strings.Contains(got, "--sandbox") {
			t.Errorf("sandbox %q: --sandbox would make Codex ignore the permissions profile", sandbox)
		}
	}
	// A run folder inside the data folder needs no extra entry: only the
	// private files are denied, so the folder itself stays readable.
	files := policy.Grant{Folder: "/home/u/.agenticid/workspace", DenyRead: []string{"/home/u/.agenticid/secrets.json", "/home/u/.agenticid/secret"}}
	got := strings.Join(c.Args(Request{Grant: files}, ""), " ")
	if !strings.Contains(got, `filesystem={"/home/u/.agenticid/secrets.json"="deny", "/home/u/.agenticid/secret"="deny"}`) ||
		strings.Contains(got, `"/home/u/.agenticid/workspace"=`) {
		t.Errorf("workspace inside the data folder: %s", got)
	}
	// AllowRead reopens folders inside a denied one, such as the helper
	// programs Codex keeps in its own settings folder.
	helpers := policy.Grant{Folder: "/w", DenyRead: []string{"/d/settings"}, AllowRead: []string{"/d/settings/codex/tmp"}}
	got = strings.Join(c.Args(Request{Grant: helpers}, ""), " ")
	if !strings.Contains(got, `filesystem={"/d/settings"="deny", "/d/settings/codex/tmp"="read"}`) {
		t.Errorf("allow read: %s", got)
	}
	// danger-full-access cannot be extended; it keeps the legacy flag.
	got = strings.Join(c.Args(Request{Grant: policy.Grant{CodexSandbox: "danger-full-access", DenyRead: deny}}, ""), " ")
	if !strings.Contains(got, "--sandbox danger-full-access") || strings.Contains(got, "default_permissions") {
		t.Errorf("danger-full-access: %q", got)
	}
}

func TestTOMLString(t *testing.T) {
	cases := map[string]string{
		`C:\Users\a\.agenticid`:  `"C:\\Users\\a\\.agenticid"`,
		`/home/a "b"/.agenticid`: `"/home/a \"b\"/.agenticid"`,
		"tab\there":              `"tab\u0009here"`,
	}
	for in, want := range cases {
		if got := tomlString(in); got != want {
			t.Errorf("tomlString(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestCodexVersionGate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fake")
	}
	for _, tc := range []struct {
		version string
		ok      bool
	}{{"codex-cli 0.120.0", false}, {"codex-cli 0.133.0", true}, {"codex-cli 0.175.0", true}, {"codex-cli 1.2.0-alpha.1", true}} {
		dir := t.TempDir()
		out := filepath.Join(dir, "out.jsonl")
		os.WriteFile(out, []byte(codexOK+"\n"), 0o600)
		script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo '" + tc.version + "'; exit 0; fi\ncat >/dev/null\ncat " + out + "\n"
		bin := filepath.Join(dir, "codex")
		os.WriteFile(bin, []byte(script), 0o755)
		c := &Codex{Binary: bin}
		res, err := c.Run(context.Background(), Request{Prompt: "hi", Grant: policy.Grant{Folder: dir, DenyRead: []string{dir}}}, func(Event) {})
		if tc.ok && (err != nil || res.Text == "") {
			t.Errorf("%s: %v", tc.version, err)
		}
		if !tc.ok {
			if pe, isPE := err.(*Error); !isPE || pe.Type != "not_installed" || !strings.Contains(pe.Message, MinCodexVersion) {
				t.Errorf("%s: err = %v, want a too-old error", tc.version, err)
			}
		}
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
	res, err := c.Run(context.Background(), Request{Prompt: "hi there", Grant: policy.Grant{Folder: dir}}, func(Event) {})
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
	// The Owner's own settings folders: runs get AgenticID's instead.
	t.Setenv("CLAUDE_CONFIG_DIR", "/home/u/.claude-work")
	t.Setenv("CODEX_HOME", "/home/u/.codex-work")
	for _, kv := range SafeEnv(nil) {
		if strings.HasPrefix(kv, "OPENAI_API_KEY=") || strings.HasPrefix(kv, "AGID_") ||
			strings.HasPrefix(kv, "CLAUDE_CONFIG_DIR=") || strings.HasPrefix(kv, "CODEX_HOME=") {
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

// TestSettingsFolder checks that each CLI runs and is checked with
// AgenticID's settings folder, not the Owner's, and that the folder is
// created for this user only.
func TestSettingsFolder(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", "/owner/.claude")
	t.Setenv("CODEX_HOME", "/owner/.codex")
	root := t.TempDir()
	out := filepath.Join(root, "seen")
	report := `echo "$CLAUDE_CONFIG_DIR|$CODEX_HOME" > '` + out + `'; `
	claudeDir, codexDir := filepath.Join(root, "settings", "claude-code"), filepath.Join(root, "settings", "codex")

	claude := &Claude{Binary: fakeCLI(t, "claude", "2.1.345 (Claude Code)", report+`echo '{"loggedIn":true,"authMethod":"claude.ai"}'`), SettingsDir: claudeDir}
	if r := claude.Check(context.Background()); !r.Ready || r.Settings != claudeDir {
		t.Fatalf("claude check: %+v", r)
	}
	if b, _ := os.ReadFile(out); strings.TrimSpace(string(b)) != claudeDir+"|" {
		t.Fatalf("claude saw %q", b)
	}
	codex := &Codex{Binary: fakeCLI(t, "codex", "codex-cli 0.175.0", report+fakeCodexAccount(`{"type":"chatgpt"}`)), SettingsDir: codexDir}
	if r := codex.Check(context.Background()); !r.Ready || r.Settings != codexDir {
		t.Fatalf("codex check: %+v", r)
	}
	if b, _ := os.ReadFile(out); strings.TrimSpace(string(b)) != "|"+codexDir {
		t.Fatalf("codex saw %q", b)
	}
	for _, d := range []string{claudeDir, codexDir} {
		st, err := os.Stat(d)
		if err != nil {
			t.Fatal(err)
		}
		if runtime.GOOS != "windows" && st.Mode().Perm() != 0o700 {
			t.Errorf("%s has mode %v, want 0700", d, st.Mode().Perm())
		}
	}
}
