package server

import (
	"slices"
	"testing"
)

// TestNewKeyCard gives the dashboard what a program needs with a new key: the
// base URL and the models the key's profile allows, the same ones
// GET /v1/models lists for it. Without Cloud, keys are local only.
func TestNewKeyCard(t *testing.T) {
	e, call, c := settingsEnv(t)
	code, m := call("POST", "keys", `{"name":"my-app","profile":"readonly"}`, c)
	if code != 200 || m["base_url"] != "http://"+e.srv.Cfg.Listen+"/v1" {
		t.Fatalf("create: %d %v", code, m)
	}
	var models []string
	for _, id := range m["models"].([]any) {
		models = append(models, id.(string))
	}
	r := e.do("GET", "/v1/models", m["key"].(string), nil, nil)
	var listed []string
	for _, x := range decode(t, r)["data"].([]any) {
		listed = append(listed, x.(map[string]any)["id"].(string))
	}
	if len(models) == 0 || !slices.Equal(models, listed) {
		t.Fatalf("card models %v, /v1/models %v", models, listed)
	}

	code, rot := call("POST", "keys/"+m["id"].(string)+"/rotate", "", c)
	if code != 200 || rot["key"] == m["key"] || rot["base_url"] != m["base_url"] || len(rot["models"].([]any)) != len(models) {
		t.Fatalf("rotate: %d %v", code, rot)
	}

	if code, list := call("GET", "keys", "", c); code != 200 || list["cloud"] != false {
		t.Fatalf("keys without an account: %d cloud=%v", code, list["cloud"])
	}
}
