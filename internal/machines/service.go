// Package machines is the machine service: what a Machine talks to. It links Machines to Accounts,
// answers Check-ins with a signed Plan, and applies the link and removal commands the portal
// records. It meets the portal only in Postgres (ADR 0011): it reads the portal's views
// account_entitlements, ready_commands and revoked_access, and writes relay.* and its own machine.*
// schema. Cloud commands (assign, move) are refused until Cloud launches.
package machines

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// LinkTTL is how long the Owner has to approve a link in the portal.
	LinkTTL = 10 * time.Minute
	// PollInterval is how often agid asks whether a link was approved.
	PollInterval = 3 * time.Second
	// StatementTTL is how long an unlimited Plan's statement lasts without a Check-in.
	StatementTTL = 30 * 24 * time.Hour
	// CheckinEvery is how often agid should check in while it runs.
	CheckinEvery = 6 * time.Hour
	// OnlineFor is how long after a Check-in the portal shows a Machine as online.
	OnlineFor = CheckinEvery + time.Hour
	// SweepEvery is how often Run applies leftover commands and tidies.
	SweepEvery = time.Hour
	// MaxOpenLinks bounds unexpired link tickets, so a flood of link requests cannot fill the database.
	MaxOpenLinks = 10000
)

// Service is the machine service.
type Service struct {
	DB           *pgxpool.Pool
	Key          ed25519.PrivateKey // signs Plan statements
	PortalOrigin string             // such as https://portal.subsrelay.com
	FreeRuns     int64              // the Free Run allowance; the portal reads the same number
	Log          *slog.Logger
	// ClientIPHeader names the header a trusted proxy in front of the service puts the caller's
	// address in, such as CF-Connecting-IP. Empty means use the connection's address.
	ClientIPHeader string

	now     func() time.Time
	limiter *limiter
}

// New returns a Service. Call Run to apply commands and Handler to serve agid.
func New(db *pgxpool.Pool, key ed25519.PrivateKey, portalOrigin string, freeRuns int64) *Service {
	return &Service{
		DB: db, Key: key, PortalOrigin: portalOrigin, FreeRuns: freeRuns, Log: slog.Default(),
		now: time.Now, limiter: newLimiter(20, 10*time.Minute),
	}
}

// Run sweeps at once and then at the start of every period of every on the clock, such as each
// hour at :00, until ctx ends. A sweep applies whatever ready commands nobody asked for sooner and
// keeps Machine summaries current.
//
// The service touches the database only when agid calls it and at these sweeps, so a serverless
// database can sleep in between. A link the Owner approves is applied when agid next polls for it;
// a removal is refused from the moment the portal writes it and deleted at the next sweep. The
// portal's hourly cron runs at :00 too, so the two wake the database together.
func (s *Service) Run(ctx context.Context, every time.Duration) {
	for {
		if n, err := s.ApplyCommands(ctx); err != nil && ctx.Err() == nil {
			s.Log.Error("applying commands", "err", err)
		} else if n > 0 {
			s.Log.Info("applied commands", "count", n)
		}
		if err := s.Tidy(ctx); err != nil && ctx.Err() == nil {
			s.Log.Error("tidying", "err", err)
		}
		now := time.Now()
		t := time.NewTimer(now.Truncate(every).Add(every).Sub(now))
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

// Tidy marks Machines that stopped checking in as offline and deletes link tickets a day after
// they expired.
func (s *Service) Tidy(ctx context.Context) error {
	now := s.now()
	if _, err := s.DB.Exec(ctx, `update relay.machines set online=false where online and last_seen<$1`,
		now.Add(-OnlineFor)); err != nil {
		return err
	}
	_, err := s.DB.Exec(ctx, `delete from relay.link_tickets where expires_at<$1`, now.Add(-24*time.Hour))
	return err
}

// secret returns 32 random bytes as base64url, with a prefix that says what it is.
func secret(prefix string) string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand does not fail on supported platforms
	}
	return prefix + base64.RawURLEncoding.EncodeToString(b)
}

// digest is the SHA-256 of a secret in hex, as the portal's hash() writes it.
func digest(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// codeAlphabet leaves out letters and digits that look alike (0/O, 1/I/L).
const codeAlphabet = "ABCDEFGHJKMNPQRSTUVWXYZ23456789"

// displayCode is a short code such as KXRT-4Q9M for the Owner to compare in the terminal and portal.
func displayCode() string {
	b := make([]byte, 8)
	out := make([]byte, 0, 9)
	for len(out) < 9 {
		if _, err := rand.Read(b); err != nil {
			panic(err)
		}
		for _, c := range b {
			if int(c) >= 256-256%len(codeAlphabet) { // no modulo bias
				continue
			}
			if len(out) == 4 {
				out = append(out, '-')
			}
			out = append(out, codeAlphabet[int(c)%len(codeAlphabet)])
			if len(out) == 9 {
				break
			}
		}
	}
	return string(out)
}

// lockAccount serialises work on one Account within a transaction, as the portal's commands need.
func lockAccount(ctx context.Context, tx pgx.Tx, userID string) error {
	_, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext('machines:'||$1))`, userID)
	return err
}

// entitlement is an Account's Plan as the portal last recorded it.
type entitlement struct {
	Handle string
	Plan   string
	Seats  int
	Locked bool
}

var errNoAccount = errors.New("account not found")

func readEntitlement(ctx context.Context, q pgx.Tx, userID string) (entitlement, error) {
	var e entitlement
	err := q.QueryRow(ctx, `select handle, plan::text, seats, locked from account_entitlements where user_id=$1`,
		userID).Scan(&e.Handle, &e.Plan, &e.Seats, &e.Locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return e, errNoAccount
	}
	return e, err
}
