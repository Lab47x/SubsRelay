package server

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/config"
)

// settingsEnv is a server whose config.toml is on disk, as `agid serve` has it.
func settingsEnv(t *testing.T) (*env, func(method, path, body string, c *http.Client) (int, map[string]any), *http.Client) {
	t.Helper()
	t.Setenv("AGID_HOME", t.TempDir())
	e := newEnv(t, nil)
	if err := e.srv.Cfg.Save(); err != nil {
		t.Fatal(err)
	}
	login := func() *http.Client {
		tok := fmt.Sprintf("tok-%d", time.Now().UnixNano())
		e.store.AddLoginToken(tok, time.Minute)
		c := &http.Client{Jar: &cookieJar{m: map[string][]*http.Cookie{}},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		if r, err := c.Get(e.ts.URL + "/dashboard/login?token=" + tok); err != nil || r.StatusCode != 302 {
			t.Fatalf("login: %v %v", err, r)
		}
		return c
	}
	call := func(method, path, body string, c *http.Client) (int, map[string]any) {
		t.Helper()
		if c == nil {
			c = login()
		}
		req, _ := http.NewRequest(method, e.ts.URL+"/dashboard/api/"+path, strings.NewReader(body))
		req.Header.Set("X-Agid-Dashboard", "1")
		r, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return r.StatusCode, decode(t, r)
	}
	return e, call, login()
}

// TestSettingsWorkspace changes the working folder from the dashboard: it is
// saved to config.toml and new runs use it.
func TestSettingsWorkspace(t *testing.T) {
	e, call, c := settingsEnv(t)
	code, m := call("GET", "settings", "", c)
	if code != 200 || m["workspace"] != e.srv.Cfg.Workspace || m["local"] != true || m["password_set"] != false {
		t.Fatalf("settings: %d %v", code, m)
	}

	// A folder that is not absolute, or holds SubsRelay's own data, is refused.
	for _, bad := range []string{"relative/folder", filepath.Join(e.dir, ".agenticid"), e.dir} {
		if code, m := call("POST", "settings/workspace", fmt.Sprintf(`{"workspace":%q}`, bad), c); code != 400 {
			t.Fatalf("workspace %q: %d %v", bad, code, m)
		}
	}

	ws := filepath.Join(e.dir, "projects", "agents")
	code, m = call("POST", "settings/workspace", fmt.Sprintf(`{"workspace":%q}`, ws+"/"), c)
	if code != 200 || m["workspace"] != ws {
		t.Fatalf("set workspace: %d %v", code, m)
	}
	saved, err := config.Load()
	if err != nil || saved.Workspace != ws {
		t.Fatalf("config.toml workspace: %v %v", saved, err)
	}
	if r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": "claude-code", "messages": msgs("user", "hi")}, nil); r.StatusCode != 200 {
		t.Fatalf("run after the change: %d", r.StatusCode)
	}
	// Runs get the folder with symlinks resolved: on macOS the temp folder
	// /var/folders/... is really /private/var/folders/....
	want, err := filepath.EvalSymlinks(ws)
	if err != nil {
		t.Fatal(err)
	}
	if got := e.claude.last().Grant.Folder; got != want {
		t.Fatalf("run folder %q, want %q", got, want)
	}
}

// TestSettingsWorkspaceRemote checks that a dashboard other computers can
// reach can't change the working folder: that is done in config.toml.
func TestSettingsWorkspaceRemote(t *testing.T) {
	e, call, c := settingsEnv(t)
	before := e.srv.Policy.Workspace()
	e.srv.Cfg.Listen = "0.0.0.0:8787" // as config.toml has it for a LAN; the test server ignores it
	if code, m := call("GET", "settings", "", c); code != 200 || m["local"] != false {
		t.Fatalf("settings: %d %v", code, m)
	}
	ws := filepath.Join(e.dir, "projects", "agents")
	code, m := call("POST", "settings/workspace", fmt.Sprintf(`{"workspace":%q}`, ws), c)
	if code != 403 || !strings.Contains(fmt.Sprint(m["error"]), "config.toml") {
		t.Fatalf("set workspace from a LAN dashboard: %d %v", code, m)
	}
	if saved, err := config.Load(); err != nil || saved.Workspace != before {
		t.Fatalf("config.toml workspace changed: %v %v", saved, err)
	}
	if got := e.srv.Policy.Workspace(); got != before {
		t.Fatalf("workspace %q, want %q", got, before)
	}
	// The password can still be changed: that needs the current password.
	if code, m := call("POST", "settings/password", `{"password":"correct horse"}`, c); code != 200 {
		t.Fatalf("set password: %d %v", code, m)
	}
}

// TestSettingsPassword sets, changes and removes the dashboard password.
// Changing it needs the current one and signs out other dashboard sessions.
func TestSettingsPassword(t *testing.T) {
	e, call, c := settingsEnv(t)
	otherClient := func() *http.Client {
		tok := "tok-other"
		e.store.AddLoginToken(tok, time.Minute)
		oc := &http.Client{Jar: &cookieJar{m: map[string][]*http.Cookie{}},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		if r, err := oc.Get(e.ts.URL + "/dashboard/login?token=" + tok); err != nil || r.StatusCode != 302 {
			t.Fatalf("login: %v %v", err, r)
		}
		return oc
	}()

	if code, m := call("POST", "settings/password", `{"password":"short"}`, c); code != 400 {
		t.Fatalf("short password: %d %v", code, m)
	}
	if code, m := call("POST", "settings/password", `{"password":"correct horse"}`, c); code != 200 || m["password_set"] != true {
		t.Fatalf("set password: %d %v", code, m)
	}
	saved, _ := config.Load()
	if saved.Dashboard.PasswordHash == "" || saved.Dashboard.PasswordHash != e.srv.passwordHash() {
		t.Fatal("password not saved to config.toml")
	}
	// The other session was signed out; this one was not.
	if code, _ := call("GET", "settings", "", otherClient); code != 401 {
		t.Fatalf("other session after a new password: %d", code)
	}
	if code, m := call("GET", "settings", "", c); code != 200 || m["password_set"] != true {
		t.Fatalf("this session after a new password: %d %v", code, m)
	}
	// The new password signs in.
	r := e.do("POST", "/dashboard/api/login", "", map[string]string{"password": "correct horse"}, nil)
	if r.StatusCode != 200 {
		t.Fatalf("sign in with the new password: %d", r.StatusCode)
	}
	r.Body.Close()

	if code, m := call("POST", "settings/password", `{"current":"wrong","password":"battery staple"}`, c); code != 403 {
		t.Fatalf("change with a wrong current password: %d %v", code, m)
	}
	if code, m := call("POST", "settings/password", `{"current":"correct horse","password":"battery staple"}`, c); code != 200 {
		t.Fatalf("change password: %d %v", code, m)
	}
	if code, m := call("POST", "settings/password", `{"current":"battery staple","password":""}`, c); code != 200 || m["password_set"] != false {
		t.Fatalf("remove password: %d %v", code, m)
	}
	if saved, _ := config.Load(); saved.Dashboard.PasswordHash != "" {
		t.Fatal("password still in config.toml after removing it")
	}
	r = e.do("POST", "/dashboard/api/login", "", map[string]string{"password": "battery staple"}, nil)
	if r.StatusCode != 401 {
		t.Fatalf("sign in after removing the password: %d", r.StatusCode)
	}
	r.Body.Close()
}

// TestSettingsKeepServeFlags checks that a change saves only itself: a
// --listen given to `agid serve` stays out of config.toml.
func TestSettingsKeepServeFlags(t *testing.T) {
	e, call, c := settingsEnv(t)
	onDisk := e.srv.Cfg.Listen
	e.srv.Cfg.Listen = "0.0.0.0:9999" // as `agid serve --listen` leaves it; the test server ignores it
	if code, m := call("POST", "settings/password", `{"password":"correct horse"}`, c); code != 200 {
		t.Fatalf("set password: %d %v", code, m)
	}
	if saved, _ := config.Load(); saved.Listen != onDisk {
		t.Fatalf("config.toml listen %q, want %q", saved.Listen, onDisk)
	}
}

// fakeStartup stands in for the system's start-at-login setting.
type fakeStartup struct {
	on  bool
	err error
}

func (f *fakeStartup) StartsAtLogin() (bool, error) { return f.on, nil }
func (f *fakeStartup) SetStartAtLogin(on bool) error {
	if f.err != nil {
		return f.err
	}
	f.on = on
	return nil
}

// TestSettingsStartAtLogin turns starting at login off and on from the
// dashboard, and hides it where the system has no such setting.
func TestSettingsStartAtLogin(t *testing.T) {
	e, call, c := settingsEnv(t)
	if _, m := call("GET", "settings", "", c); m["start_at_login"].(map[string]any)["available"] != false {
		t.Fatalf("without a system setting: %v", m["start_at_login"])
	}
	if code, _ := call("POST", "settings/start-at-login", `{"on":true}`, c); code != 404 {
		t.Fatalf("set without a system setting: %d", code)
	}

	st := &fakeStartup{on: true}
	e.srv.Startup = st
	if _, m := call("GET", "settings", "", c); m["start_at_login"].(map[string]any)["on"] != true {
		t.Fatalf("on: %v", m["start_at_login"])
	}
	if code, m := call("POST", "settings/start-at-login", `{"on":false}`, c); code != 200 || m["on"] != false || st.on {
		t.Fatalf("turn off: %d %v", code, m)
	}
	if code, _ := call("POST", "settings/start-at-login", `{}`, c); code != 400 {
		t.Fatalf("no on/off: %d", code)
	}
	st.err = fmt.Errorf("Windows refused")
	if code, m := call("POST", "settings/start-at-login", `{"on":true}`, c); code != 500 || !strings.Contains(fmt.Sprint(m["error"]), "refused") {
		t.Fatalf("refused: %d %v", code, m)
	}
}
