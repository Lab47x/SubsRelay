package server

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/keys"
	"github.com/lab47x/agenticid/internal/policy"
	"github.com/lab47x/agenticid/internal/provider"
	"github.com/lab47x/agenticid/internal/store"
)

const (
	sessionIdle  = 24 * time.Hour   // a transcript match must be newer than this
	sessionWait  = 30 * time.Second // how long a turn waits for a busy session
	maxSessionID = 128
)

// sessions is the session turn module. It decides which agent session a
// request continues, holds that session for the length of the turn, and
// records the turn when the run succeeds. A turn is begin, then commit (only
// after a successful run), then end.
//
// Matching a resent history to a session and recording the reply for the
// next match both happen here, so they always hash the same transcript.
type sessions struct {
	store  *store.Store
	policy *policy.Policy
	wait   time.Duration

	mu    sync.Mutex
	locks map[string]*sessionLock // session id -> lock, while a turn holds or waits for it
	// parked are turns paused on a client tool call, by session id. A new
	// turn of the same key in that session abandons the paused one.
	parked map[string]parkedTurn
}

// parkedTurn is a turn whose Run waits for the client's tool results.
type parkedTurn struct {
	keyID   string
	abandon func()
}

type sessionLock struct {
	ch   chan struct{}
	refs int // turns holding or waiting; the entry goes when this is zero
}

func newSessions(st *store.Store, p *policy.Policy) *sessions {
	return &sessions{store: st, policy: p, wait: sessionWait, locks: map[string]*sessionLock{}, parked: map[string]parkedTurn{}}
}

// turnAsk is what a request asks of a session turn.
type turnAsk struct {
	KeyID    string
	Profile  config.Profile
	Provider string
	Model    string        // model id, recorded on a new session
	Convo    []ChatMessage // the conversation without system messages; the last is the new user message
	// SessionID names a session to continue, or to create under that name.
	SessionID string
	// ForceNew starts a new session whatever the other fields say.
	ForceNew bool
	// Folder is the run folder the client asked for (x-agid-cwd), or "".
	Folder string
}

// turn is one run of an agent session, from begin to end.
type turn struct {
	s     *sessions
	id    string // the locked session's id
	sess  *store.Session
	isNew bool // the session row is written at commit
	convo []ChatMessage
	once  sync.Once
	free  func()

	// Grant is what the run may do; for a resumed session it keeps the
	// session's folder.
	Grant policy.Grant
	// Prompt is the whole history folded into one message when the agent
	// has not seen it, otherwise only the new message.
	Prompt string
	// ResumeID is the agent's own session id to resume, or "".
	ResumeID string
	// dropNative forgets the agent's own session at commit: the run did
	// not continue it and left none to resume, so a later turn folds the
	// whole history instead.
	dropNative bool
}

// apiError is a refused turn and the HTTP status that reports it.
type apiError struct {
	Status        int
	Type, Message string
}

func (e *apiError) Error() string { return e.Message }

func refuse(status int, typ, format string, a ...any) *apiError {
	return &apiError{Status: status, Type: typ, Message: fmt.Sprintf(format, a...)}
}

// begin finds or prepares the session for a request, waits for any turn
// already running in it, and checks the run folder with the run policy.
//
// Errors are *apiError, or *policy.Denied for a run folder the policy
// refused. On success the caller must call end, and commit after a
// successful run.
func (s *sessions) begin(ctx context.Context, ask turnAsk) (*turn, error) {
	if len(ask.SessionID) > maxSessionID {
		return nil, refuse(400, "invalid_request_error", "session id too long")
	}
	id, implicit := ask.SessionID, false
	if ask.ForceNew {
		id = ""
	}
	if id == "" && !ask.ForceNew && len(ask.Convo) > 1 {
		prefix := transcriptHash(ask.Convo[:len(ask.Convo)-1])
		if m, err := s.store.FindSessionByTranscript(ask.KeyID, ask.Provider, prefix, time.Now().Add(-sessionIdle)); err == nil {
			id, implicit = m.ID, true
		}
	}
	if id == "" {
		id = newSessionID()
	}

	t := &turn{s: s, convo: ask.Convo}
	if err := t.lock(ctx, id, ask.KeyID); err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			t.end()
		}
	}()

	// Read the session after the lock, so this turn sees the last commit.
	sess, err := s.store.GetSession(id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		sess = nil
	case err != nil:
		return nil, refuse(500, "server_error", "could not read session: %v", err)
	case sess.KeyID != ask.KeyID:
		return nil, refuse(404, "invalid_request_error", "session not found")
	case sess.Provider != ask.Provider:
		return nil, refuse(400, "invalid_request_error", "session %s belongs to %s, not %s", sess.ID, sess.Provider, ask.Provider)
	}
	if sess != nil {
		// A resumed session keeps the folder it started in, checked
		// against the key's profile as it is now.
		t.Grant, err = s.policy.Grant(ask.Profile, ask.Folder, sess.Cwd)
		if err != nil && !implicit {
			return nil, err
		}
		if err != nil {
			// A transcript match is a guess. One the run policy refuses,
			// such as a session in another folder, is no match.
			t.end()
			t = &turn{s: s, convo: ask.Convo}
			if err := t.lock(ctx, newSessionID(), ask.KeyID); err != nil {
				return nil, err
			}
			sess = nil
		}
	}
	if sess == nil {
		if t.Grant, err = s.policy.Grant(ask.Profile, ask.Folder, ""); err != nil {
			return nil, err
		}
		now := time.Now()
		sess = &store.Session{ID: t.id, KeyID: ask.KeyID, Provider: ask.Provider, Model: ask.Model,
			Cwd: t.Grant.Folder, CreatedAt: now, LastUsedAt: now}
		t.isNew = true
	}
	t.sess = sess
	t.ResumeID = sess.NativeID
	t.Prompt = foldHistory(ask.Convo)
	if sess.NativeID != "" {
		t.Prompt = ask.Convo[len(ask.Convo)-1].Text()
	}
	ok = true
	return t, nil
}

// ID is the session id, which the client sends back to continue it.
func (t *turn) ID() string { return t.id }

// commit records a successful run: the agent's session id, the reply the
// client received (so a client that resends the history finds this session
// again), and the cost. It returns the cost of this turn alone.
func (t *turn) commit(res *provider.Result, reply string) (float64, error) {
	sess := t.sess
	cost := res.Usage.CostUSD
	if res.Usage.Cumulative {
		cost = max(0, res.Usage.CostUSD-sess.CostTotal)
		sess.CostTotal = res.Usage.CostUSD
	} else {
		sess.CostTotal += cost
	}
	switch {
	case t.dropNative:
		sess.NativeID = ""
	case res.NativeID != "":
		sess.NativeID = res.NativeID
	}
	full := append(append([]ChatMessage{}, t.convo...), ChatMessage{Role: "assistant", Content: mustJSON(reply)})
	sess.TranscriptHash = transcriptHash(full)
	sess.Turns++
	sess.LastUsedAt = time.Now()
	if t.isNew {
		if err := t.s.store.CreateSession(sess); err != nil {
			return cost, err
		}
		t.isNew = false
		return cost, nil
	}
	return cost, t.s.store.UpdateSession(sess)
}

// end lets the next turn of the session run. It is safe to call twice.
func (t *turn) end() {
	t.once.Do(func() {
		if t.free != nil {
			t.free()
		}
	})
}

// setConvo replaces the conversation the turn records at commit, for a Run
// that continued over several requests (client tool calls).
func (t *turn) setConvo(convo []ChatMessage) { t.convo = convo }

// park marks the turn as paused on client tool calls until unpark;
// abandon ends it if a new turn of the same key asks for the session.
func (t *turn) park(keyID string, abandon func()) {
	t.s.mu.Lock()
	t.s.parked[t.id] = parkedTurn{keyID: keyID, abandon: abandon}
	t.s.mu.Unlock()
}

func (t *turn) unpark() {
	t.s.mu.Lock()
	delete(t.s.parked, t.id)
	t.s.mu.Unlock()
}

// lock takes the session's lock, waiting up to the module's wait. Only one
// turn may wait behind the running one: waiting turns do not count toward
// the key's concurrency limit, so a longer queue is refused at once. A
// turn of the same key parked on client tool calls is abandoned first: the
// client has moved on without sending the tools' results.
func (t *turn) lock(ctx context.Context, id, keyID string) error {
	s := t.s
	s.mu.Lock()
	if p, ok := s.parked[id]; ok && p.keyID == keyID {
		delete(s.parked, id)
		s.mu.Unlock()
		p.abandon()
		s.mu.Lock()
	}
	l := s.locks[id]
	if l == nil {
		l = &sessionLock{ch: make(chan struct{}, 1)}
		s.locks[id] = l
	}
	if l.refs >= 2 {
		s.mu.Unlock()
		return busy()
	}
	l.refs++
	s.mu.Unlock()
	drop := func() {
		s.mu.Lock()
		if l.refs--; l.refs == 0 {
			delete(s.locks, id)
		}
		s.mu.Unlock()
	}

	timer := time.NewTimer(s.wait)
	defer timer.Stop()
	select {
	case l.ch <- struct{}{}:
		t.id, t.free = id, func() { <-l.ch; drop() }
		return nil
	case <-timer.C:
		drop()
		return busy()
	case <-ctx.Done():
		drop()
		return refuse(499, "client_closed", "the client disconnected")
	}
}

func busy() error {
	return refuse(409, "session_busy", "This session is already running a turn. Retry later, or start a new session with `x-agid-new-session: true`.")
}

func newSessionID() string { return "ses_" + keys.RandomToken(20) }
