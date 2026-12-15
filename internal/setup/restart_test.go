package setup

import (
	"context"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/config"
)

// fakeHealth is a SubsRelay health check whose answer a test changes: the
// instance it reports, or no answer at all.
type fakeHealth struct {
	mu   sync.Mutex
	inst string
	up   bool
}

func (f *fakeHealth) set(inst string, up bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inst, f.up = inst, up
}

func (f *fakeHealth) serve(t *testing.T) *config.Config {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		inst, up := f.inst, f.up
		f.mu.Unlock()
		if !up {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if inst == "" {
			w.Write([]byte(`{"status":"ok"}`)) // a version before 1.1.1
			return
		}
		w.Write([]byte(`{"status":"ok","instance":"` + inst + `"}`))
	})}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	cfg := config.Default()
	cfg.Listen = ln.Addr().String()
	return cfg
}

func TestWaitRestarted(t *testing.T) {
	ctx := context.Background()
	f := &fakeHealth{inst: "old", up: true}
	cfg := f.serve(t)

	if inst, up := Instance(ctx, cfg); inst != "old" || !up {
		t.Fatalf("Instance = %q, %v", inst, up)
	}

	// The one being replaced keeps answering: that is not a restart.
	if WaitRestarted(ctx, cfg, "old", true, 600*time.Millisecond) {
		t.Fatal("an answer from the old SubsRelay counted as the restarted one")
	}

	// A new one answers a moment later.
	time.AfterFunc(300*time.Millisecond, func() { f.set("new", true) })
	if !WaitRestarted(ctx, cfg, "old", true, 3*time.Second) {
		t.Fatal("the new SubsRelay wasn't noticed")
	}

	// Versions before 1.1.1 report no instance: the new one is whatever
	// answers after SubsRelay was seen down.
	f.set("", true)
	if WaitRestarted(ctx, cfg, "", true, 600*time.Millisecond) {
		t.Fatal("an old version that never went down counted as restarted")
	}
	f.set("", false)
	time.AfterFunc(500*time.Millisecond, func() { f.set("", true) })
	if !WaitRestarted(ctx, cfg, "", true, 3*time.Second) {
		t.Fatal("an old version coming back after going down wasn't noticed")
	}

	// Going back to such a version: its answer has no instance, which differs.
	f.set("", true)
	if !WaitRestarted(ctx, cfg, "new", true, time.Second) {
		t.Fatal("a restart onto a version without instances wasn't noticed")
	}

	// Nothing ran before: any answer is the new one.
	if !WaitRestarted(ctx, cfg, "", false, time.Second) {
		t.Fatal("a first start wasn't noticed")
	}

	// Nothing answers: false once the time is up.
	f.set("", false)
	if _, up := Instance(ctx, cfg); up {
		t.Fatal("Instance found a SubsRelay that doesn't answer")
	}
	if WaitRestarted(ctx, cfg, "new", true, 400*time.Millisecond) {
		t.Fatal("WaitRestarted with nothing answering")
	}
}

func TestListenWait(t *testing.T) {
	ctx := context.Background()
	old, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := old.Addr().String()

	// The old SubsRelay lets go of the port a moment after the new one starts.
	time.AfterFunc(400*time.Millisecond, func() { old.Close() })
	ln, err := ListenWait(ctx, addr, 5*time.Second)
	if err != nil {
		t.Fatalf("ListenWait: %v", err)
	}
	ln.Close()

	// A port that stays taken: the address-in-use error, once the time is up.
	other, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	start := time.Now()
	if _, err := ListenWait(ctx, other.Addr().String(), 500*time.Millisecond); !AddrInUse(err) {
		t.Fatalf("ListenWait on a taken port: %v", err)
	}
	if waited := time.Since(start); waited < 500*time.Millisecond {
		t.Fatalf("gave up after %v", waited)
	}

	// Other errors don't wait.
	start = time.Now()
	if _, err := ListenWait(ctx, "127.0.0.1:not-a-port", 5*time.Second); err == nil || AddrInUse(err) || time.Since(start) > time.Second {
		t.Fatalf("bad address: %v after %v", err, time.Since(start))
	}
}
