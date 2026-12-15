package setup

import (
	"context"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/lab47x/agenticid/internal/config"
)

func TestPortTakenByAnotherProgram(t *testing.T) {
	ctx := context.Background()
	other, err := net.Listen("tcp", "127.0.0.1:0") // another program: takes connections, answers nothing
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	cfg := config.Default()
	cfg.Listen = other.Addr().String()

	if !PortTakenByOther(ctx, cfg) {
		t.Fatal("a port another program holds should count as taken")
	}
	_, err = net.Listen("tcp", cfg.Listen)
	if !AddrInUse(err) {
		t.Fatalf("AddrInUse(%v) = false", err)
	}
	if msg := ListenError(ctx, cfg, err).Error(); !strings.Contains(msg, "another program is using port") || !strings.Contains(msg, "listen = ") {
		t.Fatalf("ListenError: %s", msg)
	}

	// Only a first setup moves, to a free port after it.
	w := &Wizard{ctx: ctx, cfg: cfg}
	w.freePort()
	if w.cfg.Listen != other.Addr().String() {
		t.Fatalf("an existing setup moved to %s", w.cfg.Listen)
	}
	w.fresh = true
	w.freePort()
	if w.cfg.Listen == other.Addr().String() || portBusy(w.cfg.Listen) {
		t.Fatalf("first setup listens at %s", w.cfg.Listen)
	}
}

func TestPortTakenBySubsRelay(t *testing.T) {
	ctx := context.Background()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.Write([]byte(`{"status":"ok"}`))
			return
		}
		http.NotFound(w, r)
	})}
	go srv.Serve(ln)
	defer srv.Close()
	cfg := config.Default()
	cfg.Listen = ln.Addr().String()

	// SubsRelay itself on the port: setup keeps the address, and serve says it already runs.
	if PortTakenByOther(ctx, cfg) || FreePort(ctx, cfg) != "" || cfg.Listen != ln.Addr().String() {
		t.Fatalf("SubsRelay's own port counted as taken (listen %s)", cfg.Listen)
	}
	_, err = net.Listen("tcp", cfg.Listen)
	if msg := ListenError(ctx, cfg, err).Error(); !strings.Contains(msg, "already running") {
		t.Fatalf("ListenError: %s", msg)
	}
	// A free port is not taken.
	free, _ := net.Listen("tcp", "127.0.0.1:0")
	cfg.Listen = free.Addr().String()
	free.Close()
	if PortTakenByOther(ctx, cfg) {
		t.Fatal("a free port counted as taken")
	}
}
