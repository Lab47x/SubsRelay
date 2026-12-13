package machines

import (
	"net"
	"sync"
	"time"
)

// limiter allows each address a number of requests per fixed window. It keeps state in memory,
// which is enough for one copy of the service; the database's cap on open links backs it up.
type limiter struct {
	max    int
	window time.Duration

	mu      sync.Mutex
	started time.Time
	counts  map[string]int
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{max: max, window: window, counts: map[string]int{}}
}

func (l *limiter) allow(addr string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.started) >= l.window {
		l.started, l.counts = now, map[string]int{}
	}
	if l.counts[addr] >= l.max {
		return false
	}
	l.counts[addr]++
	return true
}

// limitKey is what the limiter counts an address as: an IPv4 address on its own, and an IPv6
// address by its /64, the block that one host or home network is usually given. Counting IPv6
// addresses one by one would let a single host open links without limit.
func limitKey(addr string) string {
	ip := net.ParseIP(addr)
	if ip == nil {
		return addr
	}
	if v4 := ip.To4(); v4 != nil {
		return v4.String()
	}
	return ip.Mask(net.CIDRMask(64, 128)).String() + "/64"
}
