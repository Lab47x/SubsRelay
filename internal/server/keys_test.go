package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/keys"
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
