package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/policy"
	"github.com/lab47x/agenticid/internal/provider"
	"github.com/lab47x/agenticid/internal/store"
)

// These tests drive the session turn module through begin, commit and end,
// with a temporary SQLite store and the real run policy.

type turnEnv struct {
	t   *testing.T
	s   *sessions
	cfg *config.Config
	ws  string // the workspace, symlinks resolved
}

func newTurnEnv(t *testing.T) *turnEnv {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	cfg := config.Default()
	cfg.Workspace = filepath.Join(dir, "ws")
	if err := os.MkdirAll(filepath.Join(cfg.Workspace, "proj"), 0o700); err != nil {
		t.Fatal(err)
	}
	ws, _ := filepath.EvalSymlinks(cfg.Workspace)
	return &turnEnv{t: t, s: newSessions(st, policy.New(cfg, filepath.Join(dir, ".agenticid"))), cfg: cfg, ws: ws}
}

func (e *turnEnv) ask(convo ...string) turnAsk {
	return turnAsk{KeyID: "k1", Profile: e.cfg.Profiles["readonly"], Provider: provider.NameClaude,
		Model: "claude-code", Convo: chat(convo...)}
}

func chat(pairs ...string) []ChatMessage {
	var out []ChatMessage
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, ChatMessage{Role: pairs[i], Content: mustJSON(pairs[i+1])})
	}
	return out
}

func (e *turnEnv) begin(a turnAsk) *turn {
	e.t.Helper()
	t, err := e.s.begin(context.Background(), a)
	if err != nil {
		e.t.Fatalf("begin: %v", err)
	}
	return t
}

// run begins a turn, commits a reply with the given cumulative cost and
// native id, and ends the turn.
func (e *turnEnv) run(a turnAsk, reply string, cost float64) *turn {
	e.t.Helper()
	t := e.begin(a)
	defer t.end()
	if _, err := t.commit(&provider.Result{Text: reply, NativeID: "native-" + t.ID(), Usage: provider.Usage{CostUSD: cost, Cumulative: true}}, reply); err != nil {
		e.t.Fatalf("commit: %v", err)
	}
	return t
}

func status(err error) int {
	var ae *apiError
	if errors.As(err, &ae) {
		return ae.Status
	}
	return 0
}

func TestTurnResumesResentHistory(t *testing.T) {
	e := newTurnEnv(t)
	first := e.begin(e.ask("user", "hi"))
	if first.Prompt != "hi" || first.ResumeID != "" || first.Grant.Folder != e.ws {
		t.Fatalf("first turn: prompt %q resume %q folder %q", first.Prompt, first.ResumeID, first.Grant.Folder)
	}
	if _, err := first.commit(&provider.Result{NativeID: "n1"}, "Hello"); err != nil {
		t.Fatal(err)
	}
	first.end()

	// The client resends the history with the reply it saw.
	next := e.begin(e.ask("user", "hi", "assistant", "Hello", "user", "more"))
	if next.ID() != first.ID() || next.ResumeID != "n1" || next.Prompt != "more" {
		t.Fatalf("resent history: id %q resume %q prompt %q", next.ID(), next.ResumeID, next.Prompt)
	}
	next.end()

	// A history the module never recorded starts a new session with the
	// history folded into the prompt.
	other := e.begin(e.ask("user", "hi", "assistant", "Something else", "user", "more"))
	if other.ID() == first.ID() || other.ResumeID != "" || !strings.Contains(other.Prompt, "<Assistant>\nSomething else\n</Assistant>") {
		t.Fatalf("unknown history: id %q resume %q prompt %q", other.ID(), other.ResumeID, other.Prompt)
	}
	other.end()

	// So does the same history under another key or provider.
	a := e.ask("user", "hi", "assistant", "Hello", "user", "more")
	a.KeyID = "k2"
	if x := e.begin(a); x.ID() == first.ID() {
		t.Fatal("matched another key's session")
	} else {
		x.end()
	}
	a = e.ask("user", "hi", "assistant", "Hello", "user", "more")
	a.Provider = provider.NameCodex
	if x := e.begin(a); x.ID() == first.ID() {
		t.Fatal("matched another provider's session")
	} else {
		x.end()
	}

	// ForceNew ignores the match.
	a = e.ask("user", "hi", "assistant", "Hello", "user", "more")
	a.ForceNew = true
	if x := e.begin(a); x.ID() == first.ID() {
		t.Fatal("ForceNew resumed")
	} else {
		x.end()
	}
}

func TestTurnNamedSession(t *testing.T) {
	e := newTurnEnv(t)
	a := e.ask("user", "hi")
	a.SessionID = "mine"
	if got := e.run(a, "ok", 0).ID(); got != "mine" {
		t.Fatalf("named session id = %q", got)
	}
	x := e.begin(a)
	if x.ResumeID != "native-mine" || x.Prompt != "hi" {
		t.Fatalf("named resume: %q %q", x.ResumeID, x.Prompt)
	}
	x.end()

	cases := []struct {
		name string
		edit func(*turnAsk)
		want int
	}{
		{"another key", func(a *turnAsk) { a.KeyID = "k2" }, 404},
		{"another provider", func(a *turnAsk) { a.Provider = provider.NameCodex }, 400},
		{"too long", func(a *turnAsk) { a.SessionID = strings.Repeat("x", 129) }, 400},
	}
	for _, c := range cases {
		b := a
		c.edit(&b)
		if _, err := e.s.begin(context.Background(), b); status(err) != c.want {
			t.Errorf("%s: %v, want %d", c.name, err, c.want)
		}
	}
	b := a
	b.ForceNew = true
	if x := e.begin(b); x.ID() == "mine" {
		t.Fatal("ForceNew reused the named session")
	} else {
		x.end()
	}
}

func TestTurnFolder(t *testing.T) {
	e := newTurnEnv(t)
	proj := filepath.Join(e.ws, "proj")
	a := e.ask("user", "hi")
	a.Folder = proj
	first := e.run(a, "Hello", 0)

	// A resumed session keeps its folder when the client leaves it out.
	next := e.begin(e.ask("user", "hi", "assistant", "Hello", "user", "more"))
	if next.ID() != first.ID() || next.Grant.Folder != proj {
		t.Fatalf("resume: id %q folder %q", next.ID(), next.Grant.Folder)
	}
	next.end()

	// A resent history in another folder is not a match: it starts a new
	// session there.
	b := e.ask("user", "hi", "assistant", "Hello", "user", "more")
	b.Folder = e.ws
	moved := e.begin(b)
	if moved.ID() == first.ID() || moved.Grant.Folder != e.ws || moved.ResumeID != "" {
		t.Fatalf("history in another folder: id %q folder %q resume %q", moved.ID(), moved.Grant.Folder, moved.ResumeID)
	}
	moved.end()

	// A named session in another folder is refused.
	c := e.ask("user", "x")
	c.SessionID, c.Folder = first.ID(), e.ws
	var d *policy.Denied
	if _, err := e.s.begin(context.Background(), c); !errors.As(err, &d) || d.Kind != policy.Moved {
		t.Fatalf("named session in another folder: %v", err)
	}

	// Once the profile no longer allows the folder, a named session is
	// refused and a resent history starts over in an allowed folder.
	other := t.TempDir()
	p := e.cfg.Profiles["readonly"]
	p.Folders = []string{other}
	c = e.ask("user", "x")
	c.SessionID, c.Profile = first.ID(), p
	if _, err := e.s.begin(context.Background(), c); !errors.As(err, &d) || d.Kind != policy.Revoked {
		t.Fatalf("named session outside the profile: %v", err)
	}
	b = e.ask("user", "hi", "assistant", "Hello", "user", "more")
	b.Profile = p
	fresh := e.begin(b)
	if want, _ := filepath.EvalSymlinks(other); fresh.ID() == first.ID() || fresh.Grant.Folder != want {
		t.Fatalf("history outside the profile: id %q folder %q", fresh.ID(), fresh.Grant.Folder)
	}
	fresh.end()
}

func TestTurnCost(t *testing.T) {
	e := newTurnEnv(t)
	commit := func(a turnAsk, res *provider.Result) float64 {
		x := e.begin(a)
		defer x.end()
		cost, err := x.commit(res, res.Text)
		if err != nil {
			t.Fatal(err)
		}
		return cost
	}
	// Claude reports a running total for its session; a turn costs the
	// difference.
	a := e.ask("user", "hi")
	a.SessionID = "c"
	if got := commit(a, &provider.Result{Text: "1", Usage: provider.Usage{CostUSD: 0.25, Cumulative: true}}); got != 0.25 {
		t.Fatalf("first cost %v", got)
	}
	if got := commit(a, &provider.Result{Text: "2", Usage: provider.Usage{CostUSD: 0.75, Cumulative: true}}); got != 0.5 {
		t.Fatalf("second cost %v", got)
	}
	// Per-turn costs are taken as they are.
	b := e.ask("user", "hi")
	b.SessionID = "p"
	commit(b, &provider.Result{Text: "1", Usage: provider.Usage{CostUSD: 0.25}})
	if got := commit(b, &provider.Result{Text: "2", Usage: provider.Usage{CostUSD: 0.25}}); got != 0.25 {
		t.Fatalf("per-turn cost %v", got)
	}
	sess, err := e.s.store.GetSession("p")
	if err != nil || sess.CostTotal != 0.5 || sess.Turns != 2 {
		t.Fatalf("session p: %+v %v", sess, err)
	}
}

func TestTurnWithoutCommitLeavesNoSession(t *testing.T) {
	e := newTurnEnv(t)
	a := e.ask("user", "hi")
	a.SessionID = "failed"
	e.begin(a).end()
	if _, err := e.s.store.GetSession("failed"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a turn that never committed wrote a session: %v", err)
	}
	// The client can retry under the same name.
	if got := e.run(a, "ok", 0).ID(); got != "failed" {
		t.Fatalf("retry id %q", got)
	}
}

func TestTurnLock(t *testing.T) {
	e := newTurnEnv(t)
	e.s.wait = 20 * time.Millisecond
	a := e.ask("user", "hi")
	a.SessionID = "busy"
	first := e.begin(a)
	if _, err := e.s.begin(context.Background(), a); status(err) != 409 {
		t.Fatalf("second turn while the first runs: %v, want 409", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.s.begin(ctx, a); status(err) != 499 {
		t.Fatalf("client gone while waiting: %v, want 499", err)
	}

	// A waiting turn runs once the first ends, and sees its commit.
	e.s.wait = 5 * time.Second
	got := make(chan *turn)
	go func() {
		x, err := e.s.begin(context.Background(), a)
		if err != nil {
			t.Error(err)
		}
		got <- x
	}()
	time.Sleep(20 * time.Millisecond)
	first.commit(&provider.Result{NativeID: "n1"}, "ok")
	first.end()
	first.end() // ending twice is harmless
	second := <-got
	if second == nil || second.ResumeID != "n1" {
		t.Fatalf("waiting turn: %+v", second)
	}
	second.end()

	e.s.mu.Lock()
	n := len(e.s.locks)
	e.s.mu.Unlock()
	if n != 0 {
		t.Fatalf("%d session locks left after every turn ended", n)
	}
}

// TestTurnQueue checks that only one turn waits behind a running one: a
// third is refused at once instead of holding a connection for the wait.
func TestTurnQueue(t *testing.T) {
	e := newTurnEnv(t)
	e.s.wait = time.Minute
	a := e.ask("user", "hi")
	a.SessionID = "queued"
	first := e.begin(a)
	waiting := make(chan error, 1)
	go func() {
		x, err := e.s.begin(context.Background(), a)
		if err == nil {
			x.end()
		}
		waiting <- err
	}()
	for queued := false; !queued; {
		e.s.mu.Lock()
		queued = e.s.locks["queued"].refs == 2
		e.s.mu.Unlock()
		runtime.Gosched()
	}
	start := time.Now()
	if _, err := e.s.begin(context.Background(), a); status(err) != 409 || time.Since(start) > time.Second {
		t.Fatalf("third turn: %v after %v, want 409 at once", err, time.Since(start))
	}
	first.end()
	if err := <-waiting; err != nil {
		t.Fatalf("the waiting turn: %v", err)
	}
}
