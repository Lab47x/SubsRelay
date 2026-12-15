package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/config"
)

// health is a background SubsRelay as its health check shows it: the
// instance that answers, or none.
type health struct {
	mu   sync.Mutex
	inst string // "" = nothing answers
}

func (h *health) set(inst string) { h.mu.Lock(); h.inst = inst; h.mu.Unlock() }

func (h *health) serve(t *testing.T) *config.Config {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		inst := h.inst
		h.mu.Unlock()
		if inst == "" {
			w.WriteHeader(http.StatusServiceUnavailable)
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

// TestRestartAndWait checks that a restart waits for the new SubsRelay. On
// Windows the old one keeps answering for a few seconds after the restart
// was asked for, and the new one may not come up at all: neither may count
// as restarted.
func TestRestartAndWait(t *testing.T) {
	ctx := context.Background()
	defer func(w time.Duration, r func() (bool, error)) { restartWait, serviceRestart = w, r }(restartWait, serviceRestart)
	restartWait = 800 * time.Millisecond
	h := &health{inst: "a"}
	cfg := h.serve(t)
	calls := 0
	restart := func(then func()) func() (bool, error) {
		return func() (bool, error) {
			calls++
			go then()
			return true, nil
		}
	}

	// The old one answers a little longer, then the new one comes up.
	calls = 0
	serviceRestart = restart(func() { time.Sleep(300 * time.Millisecond); h.set("b") })
	if ok, err := restartAndWait(ctx, cfg); !ok || err != nil || calls != 1 {
		t.Fatalf("restart: %v, %v after %d restarts", ok, err, calls)
	}

	// The old one stops and nothing replaces it: the restart is asked for
	// once more, and the new one answers.
	h.set("b")
	calls = 0
	serviceRestart = func() (bool, error) {
		calls++
		if calls == 1 {
			go func() { time.Sleep(100 * time.Millisecond); h.set("") }()
		} else {
			go func() { time.Sleep(100 * time.Millisecond); h.set("c") }()
		}
		return true, nil
	}
	if ok, err := restartAndWait(ctx, cfg); !ok || err != nil || calls != 2 {
		t.Fatalf("dropped start: %v, %v after %d restarts", ok, err, calls)
	}

	// Only the old one ever answers: not a restart, though it answers.
	h.set("c")
	calls = 0
	serviceRestart = restart(func() {})
	if ok, err := restartAndWait(ctx, cfg); !ok || err == nil || !strings.Contains(err.Error(), "hasn't answered") {
		t.Fatalf("old one only: %v, %v", ok, err)
	}

	// No background service, or the restart itself fails.
	serviceRestart = func() (bool, error) { return false, nil }
	if ok, err := restartAndWait(ctx, cfg); ok || err != nil {
		t.Fatalf("no service: %v, %v", ok, err)
	}
	serviceRestart = func() (bool, error) { return true, errors.New("schtasks failed") }
	if _, err := restartAndWait(ctx, cfg); err == nil || !strings.Contains(err.Error(), "couldn't restart") {
		t.Fatalf("failed restart: %v", err)
	}
}
