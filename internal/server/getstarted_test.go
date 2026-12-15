package server

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/account"
	"github.com/lab47x/agenticid/internal/checkin"
	"github.com/lab47x/agenticid/internal/config"
)

// dashboardClient signs in to the dashboard of e and returns a call that
// sends its API requests.
func dashboardClient(t *testing.T, e *env) func(method, path string) (int, map[string]any) {
	t.Helper()
	e.store.AddLoginToken("tok-start", time.Minute)
	client := &http.Client{Jar: &cookieJar{m: map[string][]*http.Cookie{}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if r, err := client.Get(e.ts.URL + "/dashboard/login?token=tok-start"); err != nil || r.StatusCode != 302 {
		t.Fatalf("login: %v %v", err, r)
	}
	return func(method, path string) (int, map[string]any) {
		t.Helper()
		req, _ := http.NewRequest(method, e.ts.URL+"/dashboard/api/"+path, nil)
		req.Header.Set("X-Agid-Dashboard", "1")
		r, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return r.StatusCode, decode(t, r)
	}
}

// TestGetStartedAgents checks the agents the Get started page lists and its
// test prompt, which runs with the readonly profile's limits.
func TestGetStartedAgents(t *testing.T) {
	e := newEnv(t, nil)
	call := dashboardClient(t, e)

	code, m := call("GET", "start")
	if code != 200 || m["keys"] != float64(1) || m["used"] != false || m["base_url"] != "http://"+e.srv.Cfg.Listen+"/v1" {
		t.Fatalf("start: %d %v", code, m)
	}
	// "Connect your first app" is done once an app has called SubsRelay with a key.
	e.do("GET", "/v1/models", e.key, nil, nil).Body.Close()
	if _, m := call("GET", "start"); m["used"] != true {
		t.Fatalf("after a request: used = %v", m["used"])
	}
	if _, ok := m["account"]; ok {
		t.Fatalf("a build that needs no account shows the link step: %v", m)
	}
	var claude map[string]any
	for _, a := range m["agents"].([]any) {
		if a := a.(map[string]any); a["name"] == "claude-code" {
			claude = a
		}
	}
	if claude == nil || claude["testable"] != true || claude["ready"] != true {
		t.Fatalf("claude-code on the page: %v", m["agents"])
	}

	code, m = call("POST", "providers/claude-code/test")
	if code != 200 || m["ok"] != true || m["reply"] != "Hello world" {
		t.Fatalf("test prompt: %d %v", code, m)
	}
	req := e.claude.last()
	if !strings.Contains(req.Prompt, "ready") || req.Grant.CodexSandbox != "read-only" ||
		!slices.Equal(req.Grant.ClaudeTools, config.DefaultProfiles()["readonly"].ClaudeAllowedTools) {
		t.Fatalf("test prompt request: %q %+v", req.Prompt, req.Grant)
	}
	if code, m := call("POST", "providers/codex/test"); code != 404 || !strings.Contains(fmt.Sprint(m["error"]), "not set up") {
		t.Fatalf("agent that is not set up: %d %v", code, m)
	}
	if code, _ := call("POST", "link"); code != 400 {
		t.Fatalf("link on a build that needs no account: %d", code)
	}
}

// TestGetStartedLinks links the Machine to an Account from the dashboard: the
// page gets the portal address and code at once and sees the link once the
// Owner approves it.
func TestGetStartedLinks(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	t.Setenv("AGID_ACCOUNT_KEYS", base64.StdEncoding.EncodeToString(pub))

	var mu sync.Mutex
	approved := false
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/link", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(checkin.Link{ID: "t-1", URL: "https://portal.example/device?ticket=x",
			Code: "ABCD-EFGH", Poll: "secret", Expires: time.Now().Add(time.Minute), Interval: 1})
	})
	mux.HandleFunc("POST /v1/link/poll", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if !approved {
			w.WriteHeader(202)
			json.NewEncoder(w).Encode(checkin.PollResult{Status: checkin.Pending})
			return
		}
		signed, _ := checkin.Sign(priv, checkin.Statement{Version: 1, Machine: "m-1", Account: "abu-4821",
			Plan: checkin.Free, Issued: time.Now().UTC(), CheckinIn: 21600})
		json.NewEncoder(w).Encode(checkin.PollResult{Status: checkin.Linked, Machine: "m-1", Token: "agid_mt_token",
			Plan: &signed})
	})
	service := httptest.NewServer(mux)
	t.Cleanup(service.Close)
	old := linkService
	linkService = func() string { return service.URL }
	t.Cleanup(func() { linkService = old })

	e := newEnv(t, nil)
	acct, err := account.Open(filepath.Join(e.dir, "account"), "test")
	if err != nil {
		t.Fatal(err)
	}
	e.srv.Account = acct
	call := dashboardClient(t, e)

	code, m := call("GET", "start")
	if code != 200 || m["account"].(map[string]any)["linked"] != false {
		t.Fatalf("start before linking: %d %v", code, m)
	}
	code, m = call("POST", "link")
	if code != 200 || m["code"] != "ABCD-EFGH" || m["url"] != "https://portal.example/device?ticket=x" || m["running"] != true {
		t.Fatalf("link: %d %v", code, m)
	}
	// Asked again while it waits, the same link is shown, not a new one.
	if code, again := call("POST", "link"); code != 200 || again["code"] != "ABCD-EFGH" {
		t.Fatalf("link while waiting: %d %v", code, again)
	}
	if _, m = call("GET", "start"); m["link"].(map[string]any)["code"] != "ABCD-EFGH" {
		t.Fatalf("start while waiting: %v", m)
	}

	// While it waits, the page asks GET link, which runs no agent's checks.
	checks := e.claude.checked()
	code, m = call("GET", "link")
	if l, _ := m["link"].(map[string]any); code != 200 || l["running"] != true || l["code"] != "ABCD-EFGH" ||
		m["account"].(map[string]any)["linked"] != false {
		t.Fatalf("link state while waiting: %d %v", code, m)
	}
	if got := e.claude.checked(); got != checks {
		t.Fatalf("GET link ran %d agent checks", got-checks)
	}

	mu.Lock()
	approved = true
	mu.Unlock()
	deadline := time.Now().Add(10 * time.Second)
	for {
		// The account is saved as linked a moment before the link stops running.
		_, m = call("GET", "start")
		if m["account"].(map[string]any)["linked"] == true && m["link"].(map[string]any)["running"] == false {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the link never finished: %v", m)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if st := m["account"].(map[string]any); st["account"] != "abu-4821" || st["plan"] != "free" {
		t.Fatalf("linked account: %v", st)
	}
	if l := m["link"].(map[string]any); l["running"] != false || l["error"] != "" || l["code"] != nil {
		t.Fatalf("link state after linking: %v", l)
	}
	if code, _ := call("POST", "link"); code != 409 {
		t.Fatalf("link when linked: %d", code)
	}
}

// TestGetStartedLinkFails shows the service's refusal on the page, without
// pointing at the command line.
func TestGetStartedLinkFails(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	t.Setenv("AGID_ACCOUNT_KEYS", base64.StdEncoding.EncodeToString(pub))
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(503)
		json.NewEncoder(w).Encode(checkin.Error{Error: "SubsRelay is down for maintenance"})
	}))
	t.Cleanup(service.Close)
	old := linkService
	linkService = func() string { return service.URL }
	t.Cleanup(func() { linkService = old })

	e := newEnv(t, nil)
	acct, err := account.Open(filepath.Join(e.dir, "account"), "test")
	if err != nil {
		t.Fatal(err)
	}
	e.srv.Account = acct
	call := dashboardClient(t, e)
	code, m := call("POST", "link")
	if code != 502 || !strings.Contains(fmt.Sprint(m["error"]), "maintenance") || strings.Contains(fmt.Sprint(m["error"]), "agid") {
		t.Fatalf("failed link: %d %v", code, m)
	}
	if _, m = call("GET", "start"); m["link"].(map[string]any)["running"] != false {
		t.Fatalf("start after a failed link: %v", m)
	}
}
