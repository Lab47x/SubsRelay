package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/uninstall"
)

// fakeUninstall stands in for removing SubsRelay: it records what the
// dashboard asked for.
type fakeUninstall struct {
	mu       sync.Mutex
	removed  []string // service, shortcut, unlink
	finished chan uninstall.Mode
	failSvc  bool
}

func (f *fakeUninstall) note(s string) { f.mu.Lock(); f.removed = append(f.removed, s); f.mu.Unlock() }

func (f *fakeUninstall) hooks(dir string) *Uninstall {
	return &Uninstall{
		New: func() (*uninstall.Uninstaller, error) {
			return &uninstall.Uninstaller{Program: filepath.Join(dir, "bin", "agid"), DataDir: filepath.Join(dir, ".agenticid"), GOOS: "linux",
				Service: true, Shortcut: filepath.Join(dir, "shortcut"), Linked: true,
				RemoveService: func(stop bool) error {
					if stop {
						return errors.New("the dashboard must not stop the SubsRelay it runs in")
					}
					if f.failSvc {
						return errors.New("access is denied")
					}
					f.note("service")
					return nil
				},
				RemoveShortcut: func() error { f.note("shortcut"); return nil },
			}, nil
		},
		Finish: func(u *uninstall.Uninstaller, m uninstall.Mode) { f.finished <- m },
	}
}

func TestUninstallFromDashboard(t *testing.T) {
	e, call, c := settingsEnv(t)
	f := &fakeUninstall{finished: make(chan uninstall.Mode, 1)}
	e.srv.Uninstall = f.hooks(e.dir)

	code, m := call("GET", "uninstall", "", c)
	if code != 200 || m["available"] != true || m["local"] != true {
		t.Fatalf("plan: %d %v", code, m)
	}
	all := fmt.Sprint(m["everything"])
	prog := fmt.Sprint(m["program"])
	if !strings.Contains(all, "account") || strings.Contains(fmt.Sprint(m["program"].(map[string]any)["removes"]), "account") ||
		!strings.Contains(prog, "keeps") {
		t.Fatalf("plans: everything %s, program %s", all, prog)
	}

	if code, m := call("POST", "uninstall", `{"mode":"all"}`, c); code != 400 {
		t.Fatalf("unknown mode: %d %v", code, m)
	}
	code, m = call("POST", "uninstall", `{"mode":"program"}`, c)
	if code != 200 || m["program"] != filepath.Join(e.dir, "bin", "agid") {
		t.Fatalf("uninstall: %d %v", code, m)
	}
	select {
	case got := <-f.finished:
		if got != uninstall.ProgramOnly {
			t.Fatalf("finished %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the server wasn't asked to stop and delete the files")
	}
	if strings.Join(f.removed, ",") != "service,shortcut" {
		t.Fatalf("removed %v", f.removed)
	}
	// Once begun, it doesn't begin again.
	if code, m := call("POST", "uninstall", `{"mode":"everything"}`, c); code != 409 {
		t.Fatalf("second uninstall: %d %v", code, m)
	}
}

// TestUninstallStopsOnFailure deletes nothing, and doesn't stop SubsRelay,
// when a step such as removing the logon task fails, and says which.
func TestUninstallStopsOnFailure(t *testing.T) {
	e, call, c := settingsEnv(t)
	f := &fakeUninstall{finished: make(chan uninstall.Mode, 1), failSvc: true}
	e.srv.Uninstall = f.hooks(e.dir)
	code, m := call("POST", "uninstall", `{"mode":"everything"}`, c)
	if code != 500 || !strings.Contains(fmt.Sprint(m["steps"]), "access is denied") || !strings.Contains(fmt.Sprint(m["error"]), "Nothing was deleted") {
		t.Fatalf("failed uninstall: %d %v", code, m)
	}
	select {
	case <-f.finished:
		t.Fatal("went on to delete the files")
	default:
	}
	f.failSvc = false
	if code, m := call("POST", "uninstall", `{"mode":"everything"}`, c); code != 200 {
		t.Fatalf("trying again: %d %v", code, m)
	}
}

// TestUninstallRemote: a dashboard other computers can reach can't
// uninstall SubsRelay, and in Docker there is nothing to uninstall.
func TestUninstallRemote(t *testing.T) {
	e, call, c := settingsEnv(t)
	f := &fakeUninstall{finished: make(chan uninstall.Mode, 1)}
	e.srv.Uninstall = f.hooks(e.dir)

	// On a loopback address, a request through a proxy or tunnel names its
	// client in a forwarding header: the dashboard may then be reachable from
	// other devices, so it gets the same answer as a LAN address.
	for _, h := range []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Real-Ip"} {
		for _, method := range []string{"GET", "POST"} {
			req, _ := http.NewRequest(method, e.ts.URL+"/dashboard/api/uninstall", strings.NewReader(`{"mode":"everything"}`))
			req.Header.Set("X-Agid-Dashboard", "1")
			req.Header.Set(h, "203.0.113.7")
			r, err := c.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			m := decode(t, r)
			if method == "GET" && (r.StatusCode != 200 || m["local"] != false) {
				t.Fatalf("plan through a proxy (%s): %d %v", h, r.StatusCode, m)
			}
			if method == "POST" && (r.StatusCode != 403 || !strings.Contains(fmt.Sprint(m["error"]), "agid uninstall")) {
				t.Fatalf("uninstall through a proxy (%s): %d %v", h, r.StatusCode, m)
			}
		}
	}
	if len(f.removed) != 0 {
		t.Fatalf("removed through a proxy: %v", f.removed)
	}
	if code, m := call("GET", "uninstall", "", c); code != 200 || m["local"] != true {
		t.Fatalf("plan straight from this computer: %d %v", code, m)
	}

	e.srv.Cfg.Listen = "0.0.0.0:8787"
	if code, m := call("GET", "uninstall", "", c); code != 200 || m["local"] != false {
		t.Fatalf("plan: %d %v", code, m)
	}
	if code, m := call("POST", "uninstall", `{"mode":"everything"}`, c); code != 403 || !strings.Contains(fmt.Sprint(m["error"]), "agid uninstall") {
		t.Fatalf("uninstall from the LAN: %d %v", code, m)
	}
	if len(f.removed) != 0 {
		t.Fatalf("removed %v", f.removed)
	}
	e.srv.Uninstall = nil
	if code, m := call("GET", "uninstall", "", c); code != 200 || m["available"] != false {
		t.Fatalf("Docker plan: %d %v", code, m)
	}
	if code, _ := call("POST", "uninstall", `{"mode":"everything"}`, c); code != 404 {
		t.Fatalf("Docker uninstall: %d", code)
	}
}

// TestUninstallAndUpdateRefuseEachOther: while Update now runs, Uninstall is
// refused, and once Uninstall has begun, so is Update now, which could put
// the program back.
func TestUninstallAndUpdateRefuseEachOther(t *testing.T) {
	e, call, c := settingsEnv(t)
	f := &fakeUninstall{finished: make(chan uninstall.Mode, 1)}
	e.srv.Uninstall = f.hooks(e.dir)
	release := make(chan struct{})
	// Let a held update go before the server stops, even if the test fails.
	letGo := sync.OnceFunc(func() { close(release) })
	t.Cleanup(letGo)
	var installs atomic.Int32
	e.srv.Release = Release{Version: "1.0.0", Newer: func() string { return "1.0.1" }, Command: "agid update",
		Update: func(ctx context.Context) (Updated, error) {
			<-release
			installs.Add(1)
			return Updated{Version: "1.0.1"}, nil
		}}

	updated := make(chan int, 1)
	go func() { code, _ := call("POST", "update", "", c); updated <- code }()
	waitFor(t, func() bool { return e.srv.updating.Load() })
	if code, m := call("POST", "uninstall", `{"mode":"everything"}`, c); code != 409 || !strings.Contains(fmt.Sprint(m["error"]), "updating") {
		t.Fatalf("uninstall during an update: %d %v", code, m)
	}
	if len(f.removed) != 0 || e.srv.uninstalling.Load() {
		t.Fatalf("uninstall began during an update: %v", f.removed)
	}
	letGo()
	if code := <-updated; code != 200 {
		t.Fatalf("update: %d", code)
	}

	if code, m := call("POST", "uninstall", `{"mode":"everything"}`, c); code != 200 {
		t.Fatalf("uninstall: %d %v", code, m)
	}
	<-f.finished
	if code, m := call("POST", "update", "", c); code != 409 || !strings.Contains(fmt.Sprint(m["error"]), "uninstalled") {
		t.Fatalf("update during an uninstall: %d %v", code, m)
	}
	if n := installs.Load(); n != 1 {
		t.Fatalf("installs = %d, want 1", n)
	}
}
