package limits

import (
	"errors"
	"strings"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newLimiter(h History) (*Limiter, *clock) {
	c := &clock{t: time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)}
	l := New(h)
	l.now = c.now
	return l, c
}

func exceeded(t *testing.T, err error) *Exceeded {
	t.Helper()
	var ex *Exceeded
	if !errors.As(err, &ex) {
		t.Fatalf("err = %v, want *Exceeded", err)
	}
	return ex
}

func TestConcurrency(t *testing.T) {
	l, _ := newLimiter(nil)
	lim := Limits{MaxConcurrent: 2}
	r1, err := l.Start("k", lim)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Start("k", lim); err != nil {
		t.Fatal(err)
	}
	ex := exceeded(t, func() error { _, err := l.Start("k", lim); return err }())
	if ex.RetryAfter != 0 || !strings.Contains(ex.Message, "2 runs going") {
		t.Fatalf("third run: %+v", ex)
	}
	// Another key has its own count.
	if _, err := l.Start("other", lim); err != nil {
		t.Fatalf("other key: %v", err)
	}
	r1()
	r1() // releasing twice frees one slot, not two
	if _, err := l.Start("k", lim); err != nil {
		t.Fatalf("after a release: %v", err)
	}
	if _, err := l.Start("k", lim); err == nil {
		t.Fatal("a second release freed another slot")
	}
}

func TestHourly(t *testing.T) {
	l, c := newLimiter(nil)
	lim := Limits{RunsPerHour: 2}
	for i := 0; i < 2; i++ {
		release, err := l.Start("k", lim)
		if err != nil {
			t.Fatalf("run %d: %v", i+1, err)
		}
		release()
		c.advance(10 * time.Minute)
	}
	// Refusals count nothing, however often the client retries.
	for i := 0; i < 5; i++ {
		ex := exceeded(t, func() error { _, err := l.Start("k", lim); return err }())
		if ex.RetryAfter != 40*time.Minute {
			t.Fatalf("retry after %v, want 40m", ex.RetryAfter)
		}
	}
	c.advance(40 * time.Minute) // the first run leaves the window
	if _, err := l.Start("k", lim); err != nil {
		t.Fatalf("after the window moved: %v", err)
	}
	if _, err := l.Start("k", lim); err == nil {
		t.Fatal("the second run is still in the window")
	}
}

func TestRunsCountAtStart(t *testing.T) {
	// Runs still going count toward the hour, so a burst cannot overshoot.
	l, _ := newLimiter(nil)
	lim := Limits{RunsPerHour: 3}
	for i := 0; i < 3; i++ {
		if _, err := l.Start("k", lim); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := l.Start("k", lim); err == nil {
		t.Fatal("fourth run in a burst started")
	}
}

func TestHistory(t *testing.T) {
	calls := 0
	var since time.Time
	l, c := newLimiter(nil)
	l.history = func(key string, s time.Time) ([]time.Time, error) {
		calls++
		since = s
		if key != "k" {
			return nil, nil
		}
		return []time.Time{c.t.Add(-50 * time.Minute), c.t.Add(-5 * time.Minute)}, nil
	}
	lim := Limits{RunsPerHour: 2}
	ex := exceeded(t, func() error { _, err := l.Start("k", lim); return err }())
	if ex.RetryAfter != 10*time.Minute || !since.Equal(c.t.Add(-Window)) {
		t.Fatalf("retry after %v since %v", ex.RetryAfter, since)
	}
	c.advance(10 * time.Minute)
	if _, err := l.Start("k", lim); err != nil {
		t.Fatalf("after the older run left the window: %v", err)
	}
	if calls != 1 {
		t.Fatalf("history read %d times for one key, want once", calls)
	}
}

func TestHistoryError(t *testing.T) {
	l, _ := newLimiter(func(string, time.Time) ([]time.Time, error) { return nil, errors.New("disk gone") })
	if _, err := l.Start("k", Limits{RunsPerHour: 1}); err != nil {
		t.Fatalf("an unreadable history locked the key: %v", err)
	}
}

func TestNoLimits(t *testing.T) {
	l, _ := newLimiter(nil)
	for i := 0; i < 1000; i++ {
		if _, err := l.Start("k", Limits{}); err != nil {
			t.Fatal(err)
		}
	}
}
