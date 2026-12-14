package machines

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/lab47x/agenticid/internal/checkin"
)

// Handler serves agid's requests.
func (s *Service) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.DB.Ping(r.Context()); err != nil {
			writeError(w, http.StatusServiceUnavailable, "database unavailable")
			return
		}
		w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("POST /v1/link", s.handleLink)
	mux.HandleFunc("POST /v1/link/poll", s.handlePoll)
	mux.HandleFunc("POST /v1/checkin", s.handleCheckin)
	mux.HandleFunc("POST /v1/unlink", s.handleUnlink)
	return http.MaxBytesHandler(mux, 16<<10)
}

type httpError struct {
	status  int
	message string
}

func (e *httpError) Error() string { return e.message }

func fail(status int, message string) error { return &httpError{status, message} }

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, checkin.Error{Error: message})
}

// respond writes v, or the error: an *httpError as itself, anything else as a logged 500.
func (s *Service) respond(w http.ResponseWriter, r *http.Request, status int, v any, err error) {
	var he *httpError
	switch {
	case errors.As(err, &he):
		writeError(w, he.status, he.message)
	case err != nil:
		s.Log.Error("request failed", "path", r.URL.Path, "err", err)
		writeError(w, http.StatusInternalServerError, "Something went wrong. Try again shortly.")
	default:
		writeJSON(w, status, v)
	}
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fail(http.StatusBadRequest, "The request body is not valid JSON for this endpoint.")
	}
	return nil
}

// clientIP is the caller's address, from the trusted proxy's header when one is configured.
func (s *Service) clientIP(r *http.Request) string {
	if s.ClientIPHeader != "" {
		if v := strings.TrimSpace(strings.Split(r.Header.Get(s.ClientIPHeader), ",")[0]); v != "" {
			return v
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// cleanLabel checks a name or platform agid sends: printable, one line, 1-64 characters.
func cleanLabel(v, what string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" || utf8.RuneCountInString(v) > 64 || !utf8.ValidString(v) || strings.ContainsFunc(v, func(r rune) bool {
		return r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) || r == 0x2028 || r == 0x2029
	}) {
		return "", fail(http.StatusBadRequest, "Give the machine's "+what+" as 1 to 64 printable characters.")
	}
	return v, nil
}

func (s *Service) handleLink(w http.ResponseWriter, r *http.Request) {
	link, err := s.link(r)
	s.respond(w, r, http.StatusCreated, link, err)
}

func (s *Service) link(r *http.Request) (*checkin.Link, error) {
	if !s.limiter.allow(limitKey(s.clientIP(r)), s.now()) {
		return nil, fail(http.StatusTooManyRequests, "Too many link requests from this address. Try again in a few minutes.")
	}
	var req checkin.LinkRequest
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	name, err := cleanLabel(req.Name, "name")
	if err != nil {
		return nil, err
	}
	platform, err := cleanLabel(req.Platform, "platform")
	if err != nil {
		return nil, err
	}
	ctx := r.Context()
	var open int
	if err := s.DB.QueryRow(ctx, `select count(*) from relay.link_tickets where expires_at>$1 and consumed_at is null`,
		s.now()).Scan(&open); err != nil {
		return nil, err
	}
	if open >= MaxOpenLinks {
		return nil, fail(http.StatusServiceUnavailable, "Linking is busy right now. Try again in a few minutes.")
	}
	ticket, poll, code := secret(""), secret(""), displayCode()
	expires := s.now().Add(LinkTTL).UTC().Truncate(time.Second)
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var id string
	if err := tx.QueryRow(ctx, `insert into relay.link_tickets(id, ticket_hash, display_code, name, platform, expires_at)
		values (gen_random_uuid(), $1, $2, $3, $4, $5) returning id::text`,
		digest(ticket), code, name, platform, expires).Scan(&id); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into machine.link_secrets(ticket_id, poll_hash) values ($1, $2)`, id, digest(poll)); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &checkin.Link{
		ID:       id,
		URL:      s.PortalOrigin + "/device?ticket=" + url.QueryEscape(ticket),
		Code:     code,
		Poll:     poll,
		Expires:  expires,
		Interval: int(PollInterval / time.Second),
	}, nil
}

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func (s *Service) handlePoll(w http.ResponseWriter, r *http.Request) {
	res, err := s.poll(r)
	status := http.StatusOK
	if res != nil && res.Status == checkin.Pending {
		status = http.StatusAccepted
	}
	s.respond(w, r, status, res, err)
}

func (s *Service) poll(r *http.Request) (*checkin.PollResult, error) {
	var req checkin.PollRequest
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	if !uuidPattern.MatchString(req.ID) || req.Poll == "" {
		return nil, fail(http.StatusNotFound, "Unknown link. Run the link command again.")
	}
	res, approvedBy, err := s.pollOnce(r.Context(), req)
	if approvedBy == "" {
		return res, err
	}
	// The Owner has approved this link in the portal. Apply it now, with the Account's older
	// commands before it, rather than leave agid waiting for the hourly sweep.
	if _, err := s.applyReady(r.Context(), approvedBy); err != nil {
		return nil, err
	}
	res, still, err := s.pollOnce(r.Context(), req)
	if still != "" {
		return &checkin.PollResult{Status: checkin.Pending}, nil
	}
	return res, err
}

// pollOnce answers a poll. While the link waits for an approval that the portal has written but
// this service has not applied yet, it answers nothing and returns the approving Account instead.
func (s *Service) pollOnce(ctx context.Context, req checkin.PollRequest) (*checkin.PollResult, string, error) {
	unknown := fail(http.StatusNotFound, "Unknown link. Run the link command again.")
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return nil, "", err
	}
	defer tx.Rollback(ctx)
	var (
		pollHash  string
		machineID *string
		refusal   *string
		delivered *time.Time
		expires   time.Time
		userID    *string
	)
	err = tx.QueryRow(ctx, `select s.poll_hash, s.machine_id::text, s.refusal, s.delivered_at, t.expires_at, m.user_id
		from machine.link_secrets s join relay.link_tickets t on t.id=s.ticket_id
		left join relay.machines m on m.id=s.machine_id
		where s.ticket_id=$1 for update of s`, req.ID).Scan(&pollHash, &machineID, &refusal, &delivered, &expires, &userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", unknown
	}
	if err != nil {
		return nil, "", err
	}
	if subtle.ConstantTimeCompare([]byte(pollHash), []byte(digest(req.Poll))) != 1 {
		return nil, "", unknown
	}
	switch {
	case delivered != nil:
		return nil, "", fail(http.StatusGone, "This link already gave this machine its token. Run the link command again to link anew.")
	case refusal != nil:
		msg := *refusal
		if msg == "" {
			msg = "The link was refused."
		}
		return nil, "", fail(http.StatusGone, msg)
	case machineID == nil && !s.now().Before(expires):
		return nil, "", fail(http.StatusGone, "The link expired before it was approved. Run the link command again.")
	case machineID == nil:
		var approvedBy string
		err := tx.QueryRow(ctx, `select user_id from ready_commands where ticket=$1 and kind='approve'`, req.ID).Scan(&approvedBy)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, "", err
		}
		if approvedBy != "" {
			return nil, approvedBy, nil
		}
		return &checkin.PollResult{Status: checkin.Pending}, "", nil
	case userID == nil:
		return nil, "", fail(http.StatusGone, "The machine was removed before it collected its token. Run the link command again.")
	}
	token := secret("agid_mt_")
	if _, err := tx.Exec(ctx, `insert into machine.tokens(token_hash, machine_id, user_id) values ($1, $2, $3)`,
		digest(token), *machineID, *userID); err != nil {
		return nil, "", err
	}
	if _, err := tx.Exec(ctx, `update machine.link_secrets set delivered_at=$2 where ticket_id=$1`, req.ID, s.now()); err != nil {
		return nil, "", err
	}
	m := authed{MachineID: *machineID, UserID: *userID}
	signed, err := s.statement(ctx, tx, m)
	if err != nil {
		return nil, "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, "", err
	}
	return &checkin.PollResult{Status: checkin.Linked, Machine: *machineID, Token: token, Plan: signed}, "", nil
}

// authed is the Machine a token belongs to.
type authed struct {
	MachineID string
	UserID    string
}

// authenticate finds the token's Machine. Denials come first, as ADR 0011 asks: a Machine the
// Owner removed in the portal is refused from that moment, even before the removal is applied.
func (s *Service) authenticate(ctx context.Context, tx pgx.Tx, r *http.Request) (authed, error) {
	removed := fail(http.StatusUnauthorized, "This machine is no longer linked. Run the link command to link it again.")
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || !strings.HasPrefix(token, "agid_mt_") {
		return authed{}, removed
	}
	var m authed
	err := tx.QueryRow(ctx, `select t.machine_id::text, t.user_id from machine.tokens t
		join relay.machines m on m.id=t.machine_id and m.user_id=t.user_id
		where t.token_hash=$1`, digest(token)).Scan(&m.MachineID, &m.UserID)
	if errors.Is(err, pgx.ErrNoRows) {
		return authed{}, removed
	}
	if err != nil {
		return authed{}, err
	}
	var denied bool
	if err := tx.QueryRow(ctx, `select exists(select 1 from revoked_access
		where user_id=$1 and (machine_id is null or machine_id=$2))`, m.UserID, m.MachineID).Scan(&denied); err != nil {
		return authed{}, err
	}
	if denied {
		return authed{}, removed
	}
	return m, nil
}

// statement signs the Machine's current Plan. A locked Account, or a Machine beyond what Free
// allows, gets an error instead.
func (s *Service) statement(ctx context.Context, tx pgx.Tx, m authed) (*checkin.Signed, error) {
	e, err := readEntitlement(ctx, tx, m.UserID)
	if errors.Is(err, errNoAccount) {
		return nil, fail(http.StatusUnauthorized, "This machine's account no longer exists.")
	}
	if err != nil {
		return nil, err
	}
	if e.Locked {
		return nil, fail(http.StatusForbidden, "This account is locked. Contact support@subsrelay.com.")
	}
	now := s.now().UTC().Truncate(time.Second)
	st := checkin.Statement{
		Version:   1,
		Machine:   m.MachineID,
		Account:   e.Handle,
		Plan:      e.Plan,
		Month:     checkin.MonthOf(now),
		Issued:    now,
		CheckinIn: int(CheckinEvery / time.Second),
	}
	// What this Machine reported for the month, so agid counts on from there even if its own count
	// was lost, and what the Account's other Machines reported, so that removing a Machine and
	// linking anew does not start a fresh allowance.
	var others int64
	if err := tx.QueryRow(ctx, `select coalesce(sum(runs) filter (where machine_id <> $2), 0)::bigint,
		coalesce(sum(runs) filter (where machine_id = $2), 0)::bigint
		from machine.usage where user_id=$1 and month_start=$3`,
		m.UserID, m.MachineID, monthStart(now)).Scan(&others, &st.Used); err != nil {
		return nil, err
	}
	if e.Plan == checkin.Free {
		// Free covers one Machine: the one linked first, after a downgrade from a paid Plan.
		var first string
		if err := tx.QueryRow(ctx, `select id::text from relay.machines where user_id=$1 order by linked_at, id limit 1`,
			m.UserID).Scan(&first); err != nil {
			return nil, err
		}
		if first != m.MachineID {
			return nil, fail(http.StatusPaymentRequired,
				"Free includes one machine. Remove the other machines in the portal, or choose Unlimited Local.")
		}
		st.Allowance = max(0, s.FreeRuns-others)
	} else {
		st.Expires = now.Add(StatementTTL)
	}
	signed, err := checkin.Sign(s.Key, st)
	if err != nil {
		return nil, err
	}
	return &signed, nil
}

func (s *Service) handleCheckin(w http.ResponseWriter, r *http.Request) {
	signed, err := s.checkin(r)
	s.respond(w, r, http.StatusOK, signed, err)
}

func (s *Service) checkin(r *http.Request) (*checkin.Signed, error) {
	var req checkin.CheckinRequest
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	month, err := time.Parse("2006-01", req.Month)
	now := s.now().UTC()
	this := monthStart(now)
	// A Machine offline across the turn of a month still reports the month it counted in, which
	// comes from its last statement, never its own clock. A count for the future is an error.
	if err != nil || month.After(this) || req.Runs < 0 || req.Runs > 1e9 {
		return nil, fail(http.StatusBadRequest, "Report runs for a month up to this one, as YYYY-MM.")
	}
	// A count more than a year old is accepted and dropped, so a Machine offline that long still
	// gets its new statement.
	record := !month.Before(this.AddDate(-1, 0, 0))
	platform := ""
	if req.Platform != "" {
		if platform, err = cleanLabel(req.Platform, "platform"); err != nil {
			return nil, err
		}
	}
	ctx := r.Context()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	m, err := s.authenticate(ctx, tx, r)
	if err != nil {
		return nil, err
	}
	if err := lockAccount(ctx, tx, m.UserID); err != nil {
		return nil, err
	}
	// Counts only grow within a month, so a repeated or reordered Check-in cannot lower them.
	if record {
		if _, err := tx.Exec(ctx, `insert into machine.usage(machine_id, user_id, month_start, runs) values ($1, $2, $3, $4)
			on conflict (machine_id, month_start) do update set runs=greatest(machine.usage.runs, excluded.runs)`,
			m.MachineID, m.UserID, month, req.Runs); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, `insert into relay.monthly_usage(user_id, month_start, runs)
			select $1, $2, coalesce(sum(runs), 0) from machine.usage where user_id=$1 and month_start=$2
			on conflict (user_id, month_start) do update set runs=excluded.runs`, m.UserID, month); err != nil {
			return nil, err
		}
	}
	signed, err := s.statement(ctx, tx, m)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `update relay.machines set online=true, last_seen=$2,
		platform=coalesce(nullif($3, ''), platform) where id=$1`, m.MachineID, now, platform); err != nil {
		return nil, err
	}
	return signed, tx.Commit(ctx)
}

func (s *Service) handleUnlink(w http.ResponseWriter, r *http.Request) {
	err := s.unlink(r)
	if err == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	s.respond(w, r, 0, nil, err)
}

// unlink is agid removing its own Machine, as when the Owner signs agid out.
func (s *Service) unlink(r *http.Request) error {
	ctx := r.Context()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	m, err := s.authenticate(ctx, tx, r)
	if err != nil {
		return err
	}
	if err := lockAccount(ctx, tx, m.UserID); err != nil {
		return err
	}
	if err := removeMachines(ctx, tx, m.UserID, &m.MachineID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// monthStart is the first instant of t's calendar month, UTC.
func monthStart(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}
