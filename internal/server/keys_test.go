package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/keys"
	"github.com/lab47x/agenticid/internal/provider"
)

// TestCloudEntrance checks that requests through Cloud take only global
// keys and reach only the API.
func TestCloudEntrance(t *testing.T) {
	e := newEnv(t, nil)
	cloud := httptest.NewServer(e.srv.CloudHandler())
	t.Cleanup(cloud.Close)
	global, _, err := e.srv.Keys.Issue("phone", "readonly", 0, keys.Global)
	if err != nil {
		t.Fatal(err)
	}
	get := func(base, path, key string) *http.Response {
		req, _ := http.NewRequest("GET", base+path, nil)
		req.Host = "abu-4821.example.app" // Cloud requests name the Owner's address
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := get(cloud.URL, "/v1/models", e.key)
	m := decode(t, r)
	if r.StatusCode != 403 || !strings.Contains(m["error"].(map[string]any)["message"].(string), "not through Cloud") {
		t.Fatalf("local key through Cloud: %d %v", r.StatusCode, m)
	}
	if r := get(cloud.URL, "/v1/models", global); r.StatusCode != 200 {
		t.Fatalf("global key through Cloud: %d", r.StatusCode)
	}
	for _, path := range []string{"/dashboard/", "/dashboard/api/keys", "/healthz"} {
		if r := get(cloud.URL, path, global); r.StatusCode != 404 {
			t.Errorf("%s through Cloud: %d, want 404", path, r.StatusCode)
		}
	}
	// Directly, both keys work.
	for _, k := range []string{e.key, global} {
		if r := e.do("GET", "/v1/models", k, nil, nil); r.StatusCode != 200 {
			t.Errorf("direct: %d", r.StatusCode)
		}
	}
}

// TestGlobalKeysStayOffTheDisk checks that a global key reaches only Runs
// that stay off the disk outside the Run folder: Codex Agent mode and
// Claude Code with a command tool are refused, on every entrance, while a
// local key with the same profiles is unchanged.
func TestGlobalKeysStayOffTheDisk(t *testing.T) {
	e := newEnv(t, func(c *config.Config) {
		c.Codex.Enabled = true
		c.Codex.Models = []string{"gpt-5.5"}
		p := c.Profiles["readonly"]
		p.ClaudeAllowedTools = append(p.ClaudeAllowedTools[:len(p.ClaudeAllowedTools):len(p.ClaudeAllowedTools)], "Bash(git:*)")
		c.Profiles["shell"] = p
	})
	e.srv.Providers.Use(provider.NameCodex, &fakeToolAgent{})
	e.srv.Providers.Use(provider.NameClaude, &fakeToolAgent{})
	cloud := httptest.NewServer(e.srv.CloudHandler())
	t.Cleanup(cloud.Close)
	issue := func(profile string, scope keys.Scope) string {
		full, _, err := e.srv.Keys.Issue("k-"+profile+"-"+string(scope), profile, 0, scope)
		if err != nil {
			t.Fatal(err)
		}
		return full
	}
	send := func(base, key string, body map[string]any) (int, map[string]any) {
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest("POST", base+"/v1/chat/completions", bytes.NewReader(b))
		if base == cloud.URL {
			req.Host = "abu-4821.example.app" // Cloud requests name the Owner's address
		}
		req.Header.Set("Authorization", "Bearer "+key)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return r.StatusCode, decode(t, r)
	}
	chat := func(base, key, model string) (int, string) {
		code, m := send(base, key, map[string]any{"model": model, "messages": msgs("user", "hi")})
		errObj, _ := m["error"].(map[string]any)
		msg, _ := errObj["message"].(string)
		return code, msg
	}
	models := func(key string) string {
		r := e.do("GET", "/v1/models", key, nil, nil)
		m := decode(t, r)
		if r.StatusCode != 200 {
			t.Fatalf("models: %d %v", r.StatusCode, m)
		}
		var ids []string
		for _, d := range m["data"].([]any) {
			ids = append(ids, d.(map[string]any)["id"].(string))
		}
		return strings.Join(ids, ",")
	}

	globalRO, globalShell := issue("readonly", keys.Global), issue("shell", keys.Global)
	localRO, localShell := issue("readonly", keys.Local), issue("shell", keys.Local)
	for _, c := range []struct {
		name, key, model string
		want             int
		says             string
	}{
		{"global readonly codex", globalRO, "codex", 403, "Global keys cannot use Codex (\"codex\") without client tools"},
		{"global readonly codex model", globalRO, "codex/gpt-5.5", 403, "Global keys cannot use Codex"},
		{"global readonly claude", globalRO, "claude-code", 200, ""},
		{"global readonly chat-only", globalRO, "openrouter/google/gemini-2.5-pro", 200, ""},
		{"global shell claude", globalShell, "claude-code/sonnet", 403, `profile "shell", which lets it run Bash(git:*)`},
		{"local readonly codex", localRO, "codex", 200, ""},
		{"local shell claude", localShell, "claude-code", 200, ""},
	} {
		for _, base := range []string{e.ts.URL, cloud.URL} {
			if base == cloud.URL && c.key != globalRO && c.key != globalShell {
				continue // local keys never pass the Cloud entrance
			}
			code, msg := chat(base, c.key, c.model)
			if code != c.want || !strings.Contains(msg, c.says) {
				t.Errorf("%s via %s: %d %q, want %d %q", c.name, base, code, msg, c.want, c.says)
			}
		}
	}

	// Client-tool Runs offer the model only the caller's tools, so a global
	// key may start them, and send their results, on any agent model.
	for _, c := range []struct{ key, model string }{
		{globalRO, "codex"}, {globalShell, "codex/gpt-5.5"}, {globalShell, "claude-code"},
	} {
		for _, base := range []string{e.ts.URL, cloud.URL} {
			user := map[string]any{"role": "user", "content": "Weather?"}
			code, m := send(base, c.key, map[string]any{"model": c.model, "tools": weatherTools, "messages": []any{user}})
			if code != 200 {
				t.Fatalf("tools on %s via %s: %d %v", c.model, base, code, m)
			}
			_, asked, calls := toolCallsOf(t, m)
			callID := calls[0].(map[string]any)["id"].(string)
			result := map[string]any{"role": "tool", "tool_call_id": callID, "content": "sunny"}
			code, m = send(base, c.key, map[string]any{"model": c.model, "messages": []any{user, asked, result}})
			if code != 200 {
				t.Fatalf("tool result on %s via %s: %d %v", c.model, base, code, m)
			}
			if _, msg, _ := toolCallsOf(t, m); msg["content"] != "It is sunny." {
				t.Errorf("tool result on %s via %s: %v", c.model, base, msg)
			}
		}
	}

	if got := models(globalRO); strings.Contains(got, "codex") || !strings.Contains(got, "claude-code") {
		t.Errorf("global readonly key lists %s", got)
	}
	if got := models(globalShell); strings.Contains(got, "codex") || strings.Contains(got, "claude-code") {
		t.Errorf("global shell key lists %s", got)
	}
	if got := models(localShell); !strings.Contains(got, "codex") || !strings.Contains(got, "claude-code") {
		t.Errorf("local shell key lists %s", got)
	}
}

// TestDashboardKeyStates drives disabling, enabling and scope changes
// through the dashboard's API.
func TestDashboardKeyStates(t *testing.T) {
	e := newEnv(t, nil)
	e.store.AddLoginToken("tok", time.Minute)
	client := &http.Client{Jar: &cookieJar{m: map[string][]*http.Cookie{}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if r, err := client.Get(e.ts.URL + "/dashboard/login?token=tok"); err != nil || r.StatusCode != 302 {
		t.Fatalf("login: %v %v", err, r)
	}
	call := func(method, path, body string) (int, map[string]any) {
		req, _ := http.NewRequest(method, e.ts.URL+"/dashboard/api/"+path, strings.NewReader(body))
		req.Header.Set("X-Agid-Dashboard", "1")
		r, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return r.StatusCode, decode(t, r)
	}
	keyState := func(id string) map[string]any {
		_, m := call("GET", "keys", "")
		for _, k := range m["keys"].([]any) {
			if k := k.(map[string]any); k["id"] == id {
				return k
			}
		}
		t.Fatalf("key %s not listed", id)
		return nil
	}

	code, m := call("POST", "keys", `{"name":"phone","profile":"readonly","scope":"global"}`)
	if code != 200 {
		t.Fatalf("create global: %d %v", code, m)
	}
	full, id := m["key"].(string), m["id"].(string)
	if k := keyState(id); k["scope"] != "global" || k["status"] != "active" {
		t.Fatalf("created %v", k)
	}
	if code, _ := call("POST", "keys", `{"name":"x","profile":"readonly","scope":"public"}`); code != 400 {
		t.Fatalf("unknown scope: %d", code)
	}

	if code, m := call("POST", "keys/"+id+"/disable", ""); code != 200 {
		t.Fatalf("disable: %d %v", code, m)
	}
	r := e.do("GET", "/v1/models", full, nil, nil)
	m = decode(t, r)
	if r.StatusCode != 401 || !strings.Contains(m["error"].(map[string]any)["message"].(string), "disabled") {
		t.Fatalf("disabled key: %d %v", r.StatusCode, m)
	}
	if k := keyState(id); k["status"] != "disabled" || k["disabled_at"] == nil || k["active"] != true {
		t.Fatalf("listed as %v", k)
	}
	if code, _ := call("POST", "keys/"+id+"/enable", ""); code != 200 {
		t.Fatalf("enable: %d", code)
	}
	if r := e.do("GET", "/v1/models", full, nil, nil); r.StatusCode != 200 {
		t.Fatalf("enabled key: %d", r.StatusCode)
	}

	if code, _ := call("POST", "keys/"+id+"/scope", `{"scope":"local"}`); code != 200 {
		t.Fatalf("scope: %d", code)
	}
	if k := keyState(id); k["scope"] != "local" {
		t.Fatalf("after scope change %v", k)
	}
	if code, _ := call("POST", "keys/"+id+"/scope", `{"scope":"everywhere"}`); code != 400 {
		t.Fatalf("bad scope: %d", code)
	}
	for _, path := range []string{"keys/nope/disable", "keys/nope/enable"} {
		if code, _ := call("POST", path, ""); code != 404 {
			t.Errorf("%s: %d, want 404", path, code)
		}
	}
	if code, _ := call("POST", "keys/"+id+"/revoke", ""); code != 200 {
		t.Fatal("revoke")
	}
	if code, m := call("POST", "keys/"+id+"/enable", ""); code != 400 {
		t.Fatalf("enable a revoked key: %d %v", code, m)
	}
}
