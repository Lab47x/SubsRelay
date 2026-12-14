package account

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/checkin"
)

// fake is a machine service that signs what the test sets.
type fake struct {
	t    *testing.T
	key  ed25519.PrivateKey
	pub  ed25519.PublicKey
	ts   *httptest.Server
	mu   sync.Mutex
	plan checkin.Statement // the statement the next poll or check-in signs
	// answer, when set, is the status and error message check-ins get instead.
	answer   int
	message  string
	polls    int
	reports  []checkin.CheckinRequest
	unlinked bool
	during   func() // runs while a check-in is being answered
}

func newFake(t *testing.T) *fake {
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	f := &fake{t: t, key: key, pub: pub}
	f.plan = checkin.Statement{Version: 1, Machine: "m-1", Account: "abu-4821", Plan: checkin.Free, Allowance: 5,
		Month: "2026-12", Issued: time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC), CheckinIn: 21600}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/link", func(w http.ResponseWriter, r *http.Request) {
		var req checkin.LinkRequest
		json.NewDecoder(r.Body).Decode(&req)
		if req.Name != "Studio" || req.Platform != runtime.GOOS+"/"+runtime.GOARCH {
			t.Errorf("link request %+v", req)
		}
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(checkin.Link{ID: "t-1", URL: "https://portal.example/device?ticket=x", Code: "ABCD-EFGH",
			Poll: "secret", Expires: time.Now().Add(time.Minute), Interval: 1})
	})
	mux.HandleFunc("POST /v1/link/poll", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		var req checkin.PollRequest
		json.NewDecoder(r.Body).Decode(&req)
		if req.Poll != "secret" {
			t.Errorf("poll %+v", req)
		}
		if f.polls++; f.polls == 1 {
			w.WriteHeader(202)
			json.NewEncoder(w).Encode(checkin.PollResult{Status: checkin.Pending})
			return
		}
		signed, _ := checkin.Sign(f.key, f.plan)
		json.NewEncoder(w).Encode(checkin.PollResult{Status: checkin.Linked, Machine: "m-1", Token: "agid_mt_token", Plan: &signed})
	})
	mux.HandleFunc("POST /v1/checkin", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer agid_mt_token" {
			t.Errorf("check-in without the token")
		}
		var req checkin.CheckinRequest
		json.NewDecoder(r.Body).Decode(&req)
		f.mu.Lock()
		f.reports = append(f.reports, req)
		during := f.during
		f.mu.Unlock()
		if during != nil {
			during()
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.answer != 0 {
			w.WriteHeader(f.answer)
			json.NewEncoder(w).Encode(checkin.Error{Error: f.message})
			return
		}
		signed, _ := checkin.Sign(f.key, f.plan)
		json.NewEncoder(w).Encode(signed)
	})
	mux.HandleFunc("POST /v1/unlink", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.unlinked = true
		f.mu.Unlock()
		w.WriteHeader(204)
	})
	f.ts = httptest.NewServer(mux)
	t.Cleanup(f.ts.Close)
	return f
}

func (f *fake) set(fn func(*fake)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

type testClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *testClock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *testClock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func open(t *testing.T, dir string, clock *testClock, keys ...ed25519.PublicKey) *Account {
	t.Helper()
	a, err := Open(dir, "1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	a.keys, a.now, a.pollEvery = keys, clock.now, 5*time.Millisecond
	return a
}

func link(t *testing.T, a *Account, f *fake) Status {
	t.Helper()
	shown := false
	s, err := a.Link(context.Background(), f.ts.URL, "Studio", func(l checkin.Link) { shown = l.Code == "ABCD-EFGH" })
	if err != nil || !shown {
		t.Fatalf("link: %v (code shown: %v)", err, shown)
	}
	return s
}

func start(t *testing.T, a *Account) (Notice, func(), *Refusal) {
	t.Helper()
	n, undo, err := a.Start()
	var r *Refusal
	if err != nil && !errors.As(err, &r) {
		t.Fatal(err)
	}
	return n, undo, r
}

func TestBuildsWithoutKeysDoNotEnforce(t *testing.T) {
	clock := &testClock{t: time.Now()}
	a := open(t, t.TempDir(), clock)
	if a.Enforced() {
		t.Fatal("a build without keys enforces")
	}
	n, undo, r := start(t, a)
	if r != nil || n.RunsLeft != -1 || n.Warning != "" {
		t.Fatalf("unlinked run in a dev build: %+v %v", n, r)
	}
	undo()
	if s := a.Status(); s.Problem != "" || s.Linked {
		t.Fatalf("status %+v", s)
	}
}

func TestReleaseKeysWinOverTheEnvironment(t *testing.T) {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	t.Setenv("AGID_ACCOUNT_KEYS", b64(other))
	keys, err := trustedKeys()
	if err != nil || len(keys) != 1 || !keys[0].Equal(other) {
		t.Fatalf("dev build should read AGID_ACCOUNT_KEYS: %v %v", keys, err)
	}
	old := publicKeys
	t.Cleanup(func() { publicKeys = old })
	publicKeys = b64(pub)
	keys, err = trustedKeys()
	if err != nil || len(keys) != 1 || !keys[0].Equal(pub) {
		t.Fatalf("release build trusted the environment: %v %v", keys, err)
	}
	publicKeys = "not-a-key"
	if _, err := trustedKeys(); err == nil {
		t.Fatal("a malformed key was accepted")
	}
}

func TestUnlinkedMachinesAreRefused(t *testing.T) {
	f := newFake(t)
	clock := &testClock{t: f.plan.Issued}
	a := open(t, t.TempDir(), clock, f.pub)
	_, _, r := start(t, a)
	if r == nil || r.Status != 403 || r.Type != "account_required" || !strings.Contains(r.Message, "agid link") {
		t.Fatalf("unlinked: %+v", r)
	}
	if s := a.Status(); !strings.Contains(s.Problem, "agid link") {
		t.Fatalf("status %+v", s)
	}
}

func TestFreeAllowance(t *testing.T) {
	f := newFake(t)
	clock := &testClock{t: f.plan.Issued}
	dir := t.TempDir()
	a := open(t, dir, clock, f.pub)
	s := link(t, a, f)
	if !s.Linked || s.Plan != "free" || s.Account != "abu-4821" || s.Allowance != 5 || s.RunsLeft != 5 || s.Problem != "" {
		t.Fatalf("status after link: %+v", s)
	}
	if _, err := a.Link(context.Background(), f.ts.URL, "Studio", func(checkin.Link) {}); !errors.Is(err, ErrLinked) {
		t.Fatalf("linking twice: %v", err)
	}
	fi, err := os.Stat(filepath.Join(dir, "machine.json"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("machine.json is %v", fi.Mode().Perm())
	}

	// Five runs, a warning from the fourth (80%), then a refusal.
	for i := 1; i <= 5; i++ {
		n, _, r := start(t, a)
		if r != nil || n.RunsLeft != int64(5-i) || (n.Warning != "") != (i >= 4) {
			t.Fatalf("run %d: %+v %v", i, n, r)
		}
	}
	_, _, r := start(t, a)
	if r == nil || r.Status != 429 || r.Type != "insufficient_quota" || !strings.Contains(r.Message, "December 2026") {
		t.Fatalf("sixth run: %+v", r)
	}
	if s := a.Status(); s.Used != 5 || s.RunsLeft != 0 || s.Problem == "" {
		t.Fatalf("status when used up: %+v", s)
	}

	// Editing the file does not give runs back once a check-in has reported them.
	if err := a.Checkin(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := f.reports[len(f.reports)-1]; got.Month != "2026-12" || got.Runs != 5 || got.Version != "1.2.3" {
		t.Fatalf("report %+v", got)
	}
	f.set(func(f *fake) { f.plan.Used = 5 })
	a.Checkin(context.Background())
	edit(t, dir, func(st *state) { st.Runs = 0 })
	if _, _, r := start(t, a); r == nil {
		t.Fatal("lowering the count in the file gave runs back")
	}

	// The allowance resets only when a statement for a new month arrives, not by the clock.
	clock.add(30 * 24 * time.Hour)
	if _, _, r := start(t, a); r == nil {
		t.Fatal("a new month on the clock reset the allowance")
	}
	f.set(func(f *fake) {
		f.plan.Month, f.plan.Used, f.plan.Issued = "2027-01", 0, clock.now()
		// A run that starts while the check-in is on its way counts in the new month.
		f.during = func() { a.mu.Lock(); a.st.Runs++; a.save(); a.mu.Unlock() }
	})
	if err := a.Checkin(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s := a.Status(); s.Month != "2027-01" || s.Used != 1 || s.RunsLeft != 4 || s.Problem != "" {
		t.Fatalf("after the new month's check-in: %+v", s)
	}
}

func TestUndoGivesTheRunBack(t *testing.T) {
	f := newFake(t)
	clock := &testClock{t: f.plan.Issued}
	a := open(t, t.TempDir(), clock, f.pub)
	link(t, a, f)
	_, undo, _ := start(t, a)
	undo()
	undo() // a second call does nothing
	if s := a.Status(); s.Used != 0 {
		t.Fatalf("used %d after undo", s.Used)
	}
}

func TestUnlimitedPlansNeedACheckinEvery30Days(t *testing.T) {
	f := newFake(t)
	f.plan.Plan, f.plan.Allowance, f.plan.Expires = checkin.Local, 0, f.plan.Issued.Add(30*24*time.Hour)
	clock := &testClock{t: f.plan.Issued}
	a := open(t, t.TempDir(), clock, f.pub)
	link(t, a, f)
	for i := 0; i < 20; i++ {
		if n, _, r := start(t, a); r != nil || n.RunsLeft != -1 || n.Warning != "" {
			t.Fatalf("unlimited run: %+v %v", n, r)
		}
	}
	clock.add(24 * 24 * time.Hour)
	if n, _, r := start(t, a); r != nil || !strings.Contains(n.Warning, "Runs pause on") {
		t.Fatalf("day 24: %+v %v", n, r)
	}
	// Setting the clock back after a run does not buy time.
	clock.add(-20 * 24 * time.Hour)
	if n, _, _ := start(t, a); n.Warning == "" {
		t.Fatal("setting the clock back hid the warning")
	}
	clock.add(27 * 24 * time.Hour)
	_, _, r := start(t, a)
	if r == nil || r.Status != 403 || !strings.Contains(r.Message, "paused") {
		t.Fatalf("day 31: %+v", r)
	}
	// The next check-in lifts it.
	f.set(func(f *fake) { f.plan.Issued = clock.now(); f.plan.Expires = clock.now().Add(30 * 24 * time.Hour) })
	if err := a.Checkin(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, _, r := start(t, a); r != nil {
		t.Fatalf("after check-in: %v", r)
	}
	if s := a.Status(); s.Used != 23 {
		t.Fatalf("unlimited runs are still counted for the report: %+v", s)
	}
}

func TestAClockOnceAheadDoesNotLockAnUpgrade(t *testing.T) {
	f := newFake(t)
	clock := &testClock{t: f.plan.Issued}
	a := open(t, t.TempDir(), clock, f.pub)
	link(t, a, f)
	clock.add(365 * 24 * time.Hour) // the clock is a year ahead for one Free run
	if _, _, r := start(t, a); r != nil {
		t.Fatal(r)
	}
	clock.add(-365 * 24 * time.Hour)
	f.set(func(f *fake) {
		f.plan.Plan, f.plan.Allowance = checkin.Local, 0
		f.plan.Issued, f.plan.Expires = clock.now(), clock.now().Add(30*24*time.Hour)
	})
	if err := a.Checkin(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, _, r := start(t, a); r != nil {
		t.Fatalf("refused after a fresh check-in: %s", r.Message)
	}
}

func TestAClockAheadWhileLinkingIsForgivenAtTheNextCheckin(t *testing.T) {
	f := newFake(t)
	f.plan.Plan, f.plan.Allowance, f.plan.Expires = checkin.Local, 0, f.plan.Issued.Add(30*24*time.Hour)
	clock := &testClock{t: f.plan.Issued.Add(365 * 24 * time.Hour)}
	a := open(t, t.TempDir(), clock, f.pub)
	link(t, a, f)
	// While the clock is a year ahead the plan looks expired, which is right for that clock.
	if _, _, r := start(t, a); r == nil || !strings.Contains(r.Message, "paused") {
		t.Fatalf("a year ahead: %+v", r)
	}
	clock.add(-365 * 24 * time.Hour)
	if err := a.Checkin(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, _, r := start(t, a); r != nil {
		t.Fatalf("refused after the clock was fixed and a check-in: %s", r.Message)
	}
}

func TestCheckinAnswers(t *testing.T) {
	f := newFake(t)
	clock := &testClock{t: f.plan.Issued}
	dir := t.TempDir()
	a := open(t, dir, clock, f.pub)
	link(t, a, f)

	// A downgrade that leaves this machine out: runs stop with the service's reason, until a check-in brings a plan.
	f.set(func(f *fake) { f.answer, f.message = 402, "Free includes one machine." })
	if err := a.Checkin(context.Background()); err == nil {
		t.Fatal("402 was not an error")
	}
	if _, _, r := start(t, a); r == nil || r.Status != 403 || r.Message != "Free includes one machine." {
		t.Fatalf("after 402: %+v", r)
	}
	f.set(func(f *fake) { f.answer = 0 })
	a.Checkin(context.Background())
	if _, _, r := start(t, a); r != nil {
		t.Fatalf("after the plan came back: %v", r)
	}

	// A failure keeps the plan, and says what failed.
	f.set(func(f *fake) { f.answer, f.message = 503, "busy" })
	a.Checkin(context.Background())
	if s := a.Status(); s.CheckinError != "busy" || s.Problem != "" {
		t.Fatalf("after 503: %+v", s)
	}

	// A statement signed by another key, or for another machine, is not taken.
	f.set(func(f *fake) { f.answer = 0; _, f.key, _ = ed25519.GenerateKey(rand.Reader) })
	if err := a.Checkin(context.Background()); err == nil || a.Status().Plan != "free" {
		t.Fatalf("a statement signed by another key: %v %+v", err, a.Status())
	}

	// Removed in the portal: the link is forgotten.
	f.set(func(f *fake) { f.answer, f.message = 401, "This machine is no longer linked." })
	if err := a.Checkin(context.Background()); !errors.Is(err, ErrNotLinked) {
		t.Fatalf("401: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "machine.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the token was kept after removal")
	}
	if _, _, r := start(t, a); r == nil || r.Type != "account_required" {
		t.Fatalf("after removal: %+v", r)
	}
}

func TestAnotherProcessLinks(t *testing.T) {
	f := newFake(t)
	clock := &testClock{t: f.plan.Issued}
	dir := t.TempDir()
	server := open(t, dir, clock, f.pub)
	if _, _, r := start(t, server); r == nil {
		t.Fatal("unlinked run allowed")
	}
	cli := open(t, dir, clock, f.pub) // `agid link` while `agid serve` runs
	link(t, cli, f)
	if _, _, r := start(t, server); r != nil {
		t.Fatalf("the server did not see the link: %v", r)
	}
	if !server.due() {
		t.Fatal("a new link should check in at once")
	}
}

func TestUnlink(t *testing.T) {
	f := newFake(t)
	clock := &testClock{t: f.plan.Issued}
	dir := t.TempDir()
	a := open(t, dir, clock, f.pub)
	link(t, a, f)
	start(t, a)
	told, err := a.Unlink(context.Background())
	if err != nil || !told || !f.unlinked {
		t.Fatalf("unlink: %v %v %v", told, err, f.unlinked)
	}
	if got := f.reports[len(f.reports)-1]; got.Runs != 1 {
		t.Fatalf("unlink did not report the runs first: %+v", got)
	}
	if a.Status().Linked {
		t.Fatal("still linked")
	}
	if _, err := a.Unlink(context.Background()); !errors.Is(err, ErrNotLinked) {
		t.Fatalf("second unlink: %v", err)
	}

	// With the service down the link is still forgotten here.
	f.polls = 0
	link(t, a, f)
	f.ts.Close()
	told, err = a.Unlink(context.Background())
	if err != nil || told || a.Status().Linked {
		t.Fatalf("unlink offline: %v %v", told, err)
	}
}

func TestRunChecksInOnSchedule(t *testing.T) {
	f := newFake(t)
	clock := &testClock{t: f.plan.Issued}
	a := open(t, t.TempDir(), clock, f.pub)
	link(t, a, f)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { a.Run(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)), 10*time.Millisecond); close(done) }()
	// reports is how many check-ins have been answered and scheduled the next.
	reports := func() int {
		a.mu.Lock()
		scheduled := a.next.After(clock.now())
		a.mu.Unlock()
		f.mu.Lock()
		defer f.mu.Unlock()
		if !scheduled {
			return -1
		}
		return len(f.reports)
	}
	waitFor(t, func() bool { return reports() == 1 })
	time.Sleep(50 * time.Millisecond)
	if reports() != 1 {
		t.Fatal("checked in before the statement said")
	}
	clock.add(6 * time.Hour)
	waitFor(t, func() bool { return reports() == 2 })

	// A failure retries after 15 minutes, then 30.
	f.set(func(f *fake) { f.answer, f.message = 500, "down" })
	clock.add(6 * time.Hour)
	waitFor(t, func() bool { return reports() == 3 })
	clock.add(15 * time.Minute)
	waitFor(t, func() bool { return reports() == 4 })
	clock.add(16 * time.Minute)
	time.Sleep(50 * time.Millisecond)
	if reports() != 4 {
		t.Fatal("the second retry came before 30 minutes")
	}
	cancel()
	<-done
}

func TestRefusedRunsCheckInEarly(t *testing.T) {
	f := newFake(t)
	f.plan.Allowance = 1
	clock := &testClock{t: f.plan.Issued}
	a := open(t, t.TempDir(), clock, f.pub)
	link(t, a, f)
	a.schedule(nil) // as if Run had just checked in
	start(t, a)
	if _, _, r := start(t, a); r == nil {
		t.Fatal("over the allowance")
	}
	if a.due() {
		t.Fatal("a refusal in the same month should not check in early")
	}
	clock.add(20 * 24 * time.Hour) // January on this clock
	start(t, a)
	if !a.due() {
		t.Fatal("a refusal in a new month should check in early")
	}
}

func TestCheckService(t *testing.T) {
	for in, ok := range map[string]bool{
		"https://machines.subsrelay.com":  true,
		"https://machines.subsrelay.com/": true,
		"http://127.0.0.1:8080":           true,
		"http://localhost:8080":           true,
		"http://machines.subsrelay.com":   false,
		"https://user:pw@example.com":     false,
		"ftp://example.com":               false,
		"machines.subsrelay.com":          false,
	} {
		if _, err := CheckService(in); (err == nil) != ok {
			t.Errorf("CheckService(%q) = %v", in, err)
		}
	}
}

func edit(t *testing.T, dir string, fn func(*state)) {
	t.Helper()
	p := filepath.Join(dir, "machine.json")
	b, _ := os.ReadFile(p)
	var st state
	json.Unmarshal(b, &st)
	fn(&st)
	b, _ = json.Marshal(st)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	// Make sure the change is seen even on a coarse file clock.
	later := time.Now().Add(2 * time.Second)
	os.Chtimes(p, later, later)
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("timed out")
}

func b64(k ed25519.PublicKey) string {
	b, _ := json.Marshal([]byte(k)) // a JSON string of std base64
	return strings.Trim(string(b), `"`)
}
