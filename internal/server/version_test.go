package server

import "testing"

// TestVersionNotice tells the dashboard the running version and, once a newer
// release is out, how to update.
func TestVersionNotice(t *testing.T) {
	e, call, c := settingsEnv(t)
	newer := ""
	e.srv.Release = Release{Version: "1.0.0", Newer: func() string { return newer }, Command: "agid update"}
	code, m := call("GET", "version", "", c)
	if code != 200 || m["version"] != "1.0.0" || m["update"] != "" || m["command"] != nil {
		t.Fatalf("up to date: %d %v", code, m)
	}
	newer = "1.0.1"
	if code, m = call("GET", "version", "", c); code != 200 || m["update"] != "1.0.1" || m["command"] != "agid update" {
		t.Fatalf("newer release: %d %v", code, m)
	}
	// Only a signed-in dashboard asks.
	if code, _ := call("GET", "version", "", e.ts.Client()); code != 401 {
		t.Fatalf("signed out: %d", code)
	}
	// A build that never looks for releases, as in tests, has no notice.
	e.srv.Release = Release{Version: "dev"}
	if code, m = call("GET", "version", "", c); code != 200 || m["version"] != "dev" || m["update"] != "" {
		t.Fatalf("dev: %d %v", code, m)
	}
}
