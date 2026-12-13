package machines

import (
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
