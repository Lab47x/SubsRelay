package setup

import (
	"context"
	"errors"
	"fmt"
	"net"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"github.com/lab47x/agenticid/internal/config"
)

// portBusy reports whether something already listens at addr.
func portBusy(addr string) bool {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return AddrInUse(err)
	}
	ln.Close()
	return false
}

// AddrInUse reports whether err is "address already in use".
func AddrInUse(err error) bool {
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return false
	}
	return errno == syscall.EADDRINUSE || (runtime.GOOS == "windows" && errno == 10048) // WSAEADDRINUSE
}

// ListenWait listens at addr, waiting up to d for the address to come free
// while another program holds it. A restart of the background SubsRelay
// needs this: Windows ends the old process a few seconds after
// `schtasks /End` returns, and the new one starts before that.
func ListenWait(ctx context.Context, addr string, d time.Duration) (net.Listener, error) {
	deadline := time.Now().Add(d)
	for {
		ln, err := net.Listen("tcp", addr)
		if err == nil || !AddrInUse(err) || time.Now().After(deadline) {
			return ln, err
		}
		select {
		case <-ctx.Done():
			return nil, err
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// PortTakenByOther reports whether another program, not SubsRelay, holds
// the address SubsRelay listens on, so SubsRelay couldn't start there.
func PortTakenByOther(ctx context.Context, cfg *config.Config) bool {
	return portBusy(cfg.Listen) && !Running(ctx, cfg)
}

// FreePort moves a first setup off a port another program holds: to the
// next free one of the ten after it. It reports the address it moved from,
// or "" when it kept the address.
func FreePort(ctx context.Context, cfg *config.Config) string {
	if !PortTakenByOther(ctx, cfg) {
		return ""
	}
	host, p, err := net.SplitHostPort(cfg.Listen)
	n, err2 := strconv.Atoi(p)
	if err != nil || err2 != nil {
		return ""
	}
	for next := n + 1; next <= n+10 && next < 65536; next++ {
		addr := net.JoinHostPort(host, strconv.Itoa(next))
		if !portBusy(addr) {
			old := cfg.Listen
			cfg.Listen = addr
			return old
		}
	}
	return ""
}

// ListenError explains why SubsRelay couldn't listen at cfg.Listen: a
// SubsRelay already runs there, or another program holds the port.
func ListenError(ctx context.Context, cfg *config.Config, err error) error {
	if !AddrInUse(err) {
		return fmt.Errorf("couldn't listen at %s: %w", cfg.Listen, err)
	}
	if Running(ctx, cfg) {
		return fmt.Errorf("SubsRelay is already running at %s (in the background or in another window). "+
			"Open the dashboard with `agid dashboard`", BaseURL(cfg))
	}
	host, p, _ := net.SplitHostPort(cfg.Listen)
	other := cfg.Listen
	if n, err := strconv.Atoi(p); err == nil {
		other = net.JoinHostPort(host, strconv.Itoa(n+1))
	}
	return fmt.Errorf("another program is using port %s, so SubsRelay can't start. Stop that program, or give SubsRelay "+
		"another port: set listen = %q in %s, and point your programs at the new address", p, other, config.Path("config.toml"))
}
