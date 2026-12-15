package server

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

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

// TestUpdateNow installs the newest release from the dashboard: the answer
// comes before SubsRelay restarts, one update runs at a time, and a failed
// one can be tried again.
func TestUpdateNow(t *testing.T) {
	e, call, c := settingsEnv(t)

	// Where SubsRelay can't update itself (Docker, a development build).
	e.srv.Release = Release{Version: "1.0.0", Newer: func() string { return "1.0.1" }, Command: "docker compose pull"}
	if code, m := call("GET", "version", "", c); code != 200 || m["can_update"] != false {
		t.Fatalf("no Update now: %d %v", code, m)
	}
	if code, m := call("POST", "update", "", c); code != 404 || !strings.Contains(fmt.Sprint(m["error"]), "docker compose pull") {
		t.Fatalf("update without Update: %d %v", code, m)
	}

	var (
		mu        sync.Mutex
		installs  int
		restarted chan struct{}
		fail      error
		restart   = true
		release   = make(chan struct{}) // holds an update until closed
	)
	set := func(f func()) { mu.Lock(); f(); mu.Unlock() }
	e.srv.Release.Update = func(ctx context.Context) (Updated, error) {
		mu.Lock()
		wait := release
		mu.Unlock()
		<-wait
		mu.Lock()
		defer mu.Unlock()
		installs++
		if fail != nil {
			return Updated{}, fail
		}
		u := Updated{Version: "1.0.1"}
		if restart {
			done := restarted
			u.Restart = func() { close(done) }
		}
		return u, nil
	}
	if code, m := call("GET", "version", "", c); code != 200 || m["can_update"] != true || m["update"] != "1.0.1" {
		t.Fatalf("Update now: %d %v", code, m)
	}

	// A failed update says why, and can be tried again.
	failed := errors.New("could not download checksums.txt, so nothing was installed")
	set(func() { fail = failed; close(release) })
	if code, m := call("POST", "update", "", c); code != 502 || m["error"] != failed.Error() {
		t.Fatalf("failed update: %d %v", code, m)
	}

	// SubsRelay running in a terminal: installed, and nothing restarts it.
	set(func() { fail, restart = nil, false })
	if code, m := call("POST", "update", "", c); code != 200 || m["version"] != "1.0.1" || m["restarting"] != false {
		t.Fatalf("update in a terminal: %d %v", code, m)
	}

	// The background service: the answer comes first, then the restart; a
	// second update meanwhile is refused, and so is any after it.
	done := make(chan struct{})
	set(func() { restart, restarted, release = true, done, make(chan struct{}) })
	first := make(chan error, 1)
	go func() {
		code, m := call("POST", "update", "", c)
		if code != 200 || m["version"] != "1.0.1" || m["restarting"] != true {
			first <- fmt.Errorf("update: %d %v", code, m)
			return
		}
		select {
		case <-done:
			first <- nil
		case <-time.After(5 * time.Second):
			first <- errors.New("SubsRelay did not restart")
		}
	}()
	waitFor(t, func() bool { return e.srv.updating.Load() })
	if code, m := call("POST", "update", "", c); code != 409 {
		t.Fatalf("second update while one runs: %d %v", code, m)
	}
	set(func() { close(release) })
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if code, _ := call("POST", "update", "", c); code != 409 {
		t.Fatalf("update after the restart began: %d", code)
	}
	var n int
	set(func() { n = installs })
	if n != 3 {
		t.Fatalf("installs = %d, want 3", n)
	}

	// Only a signed-in dashboard updates, and only with the dashboard's header.
	if code, _ := call("POST", "update", "", e.ts.Client()); code != 401 {
		t.Fatalf("signed out: %d", code)
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("timed out")
}
