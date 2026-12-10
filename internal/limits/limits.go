// Package limits holds each API key to its profile's run limits: how many
// runs may go at once, and how many may start in an hour.
//
// A run counts the moment it starts, so a burst cannot overshoot the hourly
// limit, and a request that was refused before it ran (a bad model name, a
// folder outside the profile, a limit) never counts.
package limits

import (
	"fmt"
	"sync"
	"time"
)

// Window is the span the hourly limit counts over.
const Window = time.Hour

// Limits are one profile's limits. Zero means no limit.
type Limits struct {
	MaxConcurrent int
	RunsPerHour   int
}

// Exceeded is a run a limit turned away.
type Exceeded struct {
	Message string
	// RetryAfter is when the hourly limit lets the next run start, or zero
	// for the concurrency limit, which frees up when a run ends.
	RetryAfter time.Duration
}

func (e *Exceeded) Error() string { return e.Message }

// History returns the times a key's runs started since a moment. The
// limiter reads it once per key, so the hourly limit survives a restart.
type History func(keyID string, since time.Time) ([]time.Time, error)

// Limiter counts runs per key. It is safe for concurrent use.
type Limiter struct {
	history History
	now     func() time.Time

	mu   sync.Mutex
	keys map[string]*key
}

type key struct {
	running int
	starts  []time.Time // within the window, oldest first
	seeded  bool
}

// New returns a limiter that reads past runs from history, which may be nil.
func New(history History) *Limiter {
	return &Limiter{history: history, now: time.Now, keys: map[string]*key{}}
}

// Start counts a run for keyID if lim allows it. The caller must call
// release when the run ends; calling it again does nothing. A refusal is an
// *Exceeded and counts nothing.
func (l *Limiter) Start(keyID string, lim Limits) (release func(), err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	k := l.key(keyID, now)
	kept := k.starts[:0]
	for _, t := range k.starts {
		if now.Sub(t) < Window {
			kept = append(kept, t)
		}
	}
	k.starts = kept

	if lim.RunsPerHour > 0 && len(k.starts) >= lim.RunsPerHour {
		wait := k.starts[len(k.starts)-lim.RunsPerHour].Add(Window).Sub(now)
		return nil, &Exceeded{
			Message:    fmt.Sprintf("This key reached its limit of %d runs per hour; the next run can start in %s.", lim.RunsPerHour, roundUp(wait)),
			RetryAfter: wait,
		}
	}
	if lim.MaxConcurrent > 0 && k.running >= lim.MaxConcurrent {
		return nil, &Exceeded{Message: fmt.Sprintf("This key already has %d runs going, its limit.", lim.MaxConcurrent)}
	}
	k.running++
	k.starts = append(k.starts, now)
	var once sync.Once
	return func() {
		once.Do(func() {
			l.mu.Lock()
			k.running--
			l.mu.Unlock()
		})
	}, nil
}

// key returns the state for id, reading its history the first time.
func (l *Limiter) key(id string, now time.Time) *key {
	k := l.keys[id]
	if k == nil {
		k = &key{}
		l.keys[id] = k
	}
	if !k.seeded && l.history != nil {
		// A store that cannot be read leaves the window empty, as before:
		// the limit is a guard rail, and a broken log should not lock keys.
		if past, err := l.history(id, now.Add(-Window)); err == nil {
			k.starts = append(past, k.starts...)
		}
	}
	k.seeded = true
	return k
}

func roundUp(d time.Duration) time.Duration {
	if d <= time.Second {
		return time.Second
	}
	return d.Round(time.Second)
}
