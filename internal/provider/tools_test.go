package provider

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/policy"
)

func TestToolNames(t *testing.T) {
	long := strings.Repeat("a", 80)
	n := newToolNames([]Tool{{Name: "get_weather"}, {Name: "files.read"}, {Name: long}}, 64)
	if got := n.toCLI["get_weather"]; got != "get_weather" {
		t.Errorf("plain name became %q", got)
	}
	for _, name := range []string{"files.read", long} {
		cli := n.toCLI[name]
		if !safeToolName.MatchString(cli) || len(cli) > 64 || cli == name {
			t.Errorf("%q became %q", name, cli)
		}
		if n.client(cli) != name {
			t.Errorf("%q does not map back to %q", cli, name)
		}
	}
	if n.client("unknown") != "" {
		t.Error("an unknown CLI name maps to a client tool")
	}
}

func TestCheckTools(t *testing.T) {
	ok := []Tool{{Name: "a", Parameters: json.RawMessage(`{"type":"object"}`)}, {Name: "b"}}
	if err := CheckTools(ok); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]Tool{
		{{Name: " "}},
		{{Name: "a"}, {Name: "a"}},
		{{Name: "a", Parameters: json.RawMessage(`[1]`)}},
	} {
		if CheckTools(bad) == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
}

// TestClientToolsTooOld checks that a CLI too old for client tools is
// refused before it starts.
func TestClientToolsTooOld(t *testing.T) {
	req := Request{Prompt: "hi", Grant: policy.Grant{Folder: t.TempDir(), Timeout: time.Minute}}
	c := &Claude{Binary: fakeCLI(t, "claude", "2.1.300 (Claude Code)", "exit 1"), SettingsDir: t.TempDir()}
	if _, err := c.StartTools(req, nil); err == nil || !strings.Contains(err.Error(), "too old for client tools") {
		t.Errorf("old Claude Code: %v", err)
	}
	x := &Codex{Binary: fakeCLI(t, "codex", "codex-cli 0.160.0", "exit 1"), SettingsDir: homeTempDir(t)}
	if _, err := x.StartTools(req, nil); err == nil || !strings.Contains(err.Error(), "too old for client tools") {
		t.Errorf("old Codex: %v", err)
	}
}

// TestCodexToolCommandCarriesTheDenyList checks that client-tool Runs start
// the app-server with the grant's deny list as a permissions profile.
func TestCodexToolCommandCarriesTheDenyList(t *testing.T) {
	g := policy.Grant{DenyRead: []string{"/home/u/.agenticid"}, AllowRead: []string{"/home/u/.agenticid/settings/codex/tmp"}}
	got := strings.Join(codexToolCommand(g), " ")
	for _, want := range []string{
		`-c default_permissions="agid"`,
		`permissions.agid={extends=":read-only", filesystem={"/home/u/.agenticid"="deny", "/home/u/.agenticid/settings/codex/tmp"="read"}}`,
		"--disable shell_tool",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("command %q lacks %s", got, want)
		}
	}
	if got := strings.Join(codexToolCommand(policy.Grant{}), " "); strings.Contains(got, "default_permissions") {
		t.Errorf("no deny list, yet a profile: %q", got)
	}
}
