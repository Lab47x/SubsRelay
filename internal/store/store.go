// Package store keeps API keys, sessions and the request log in SQLite.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Store wraps the SQLite database.
type Store struct{ db *sql.DB }

// ErrNotFound is returned when a row does not exist.
var ErrNotFound = errors.New("not found")

const schema = `
CREATE TABLE IF NOT EXISTS api_keys (
	id          TEXT PRIMARY KEY,
	name        TEXT NOT NULL,
	hash        TEXT NOT NULL,
	profile     TEXT NOT NULL,
	created_at  INTEGER NOT NULL,
	expires_at  INTEGER,
	last_used_at INTEGER,
	revoked_at  INTEGER,
	scope       TEXT NOT NULL DEFAULT 'local',
	disabled_at INTEGER
);
CREATE TABLE IF NOT EXISTS sessions (
	id           TEXT PRIMARY KEY,
	key_id       TEXT NOT NULL,
	provider     TEXT NOT NULL,
	model        TEXT NOT NULL,
	native_id    TEXT NOT NULL DEFAULT '',
	cwd          TEXT NOT NULL,
	transcript_hash TEXT NOT NULL DEFAULT '',
	cost_total   REAL NOT NULL DEFAULT 0,
	turns        INTEGER NOT NULL DEFAULT 0,
	created_at   INTEGER NOT NULL,
	last_used_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS sessions_hash ON sessions(key_id, transcript_hash);
CREATE TABLE IF NOT EXISTS requests (
	id            INTEGER PRIMARY KEY AUTOINCREMENT,
	ts            INTEGER NOT NULL,
	key_id        TEXT NOT NULL,
	key_name      TEXT NOT NULL,
	provider      TEXT NOT NULL,
	model         TEXT NOT NULL,
	endpoint      TEXT NOT NULL,
	status        INTEGER NOT NULL,
	error_type    TEXT NOT NULL DEFAULT '',
	error_message TEXT NOT NULL DEFAULT '',
	latency_ms    INTEGER NOT NULL,
	ttft_ms       INTEGER NOT NULL DEFAULT 0,
	input_tokens  INTEGER NOT NULL DEFAULT 0,
	output_tokens INTEGER NOT NULL DEFAULT 0,
	cached_tokens INTEGER NOT NULL DEFAULT 0,
	cost_usd      REAL NOT NULL DEFAULT 0,
	session_id    TEXT NOT NULL DEFAULT '',
	streamed      INTEGER NOT NULL DEFAULT 0,
	tool_calls    INTEGER NOT NULL DEFAULT 0,
	prompt        TEXT NOT NULL DEFAULT '',
	response      TEXT NOT NULL DEFAULT '',
	started       INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS requests_ts ON requests(ts);
CREATE INDEX IF NOT EXISTS requests_key_ts ON requests(key_id, ts);
CREATE TABLE IF NOT EXISTS login_tokens (
	token      TEXT PRIMARY KEY,
	expires_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS admin_sessions (
	token      TEXT PRIMARY KEY,
	expires_at INTEGER NOT NULL
);
`

// Open opens (and migrates) the database at path.
func Open(path string) (*Store, error) {
	// SQLite treats the filename as a URI. Escape its delimiters without
	// changing drive letters, separators or relative paths.
	escaped := strings.NewReplacer("%", "%25", "#", "%23", "?", "%3F").Replace(path)
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)", escaped)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(4)
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate %s: %w", path, err)
	}
	return &Store{db: db}, nil
}

// migrate creates the tables, and adds the columns that later versions
// introduced to a database an earlier version created.
func migrate(db *sql.DB) error {
	if _, err := db.Exec(schema); err != nil {
		return err
	}
	cols, err := columns(db, "requests")
	if err != nil {
		return err
	}
	if !cols["started"] {
		if _, err := db.Exec(`ALTER TABLE requests ADD COLUMN started INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
	}
	keyCols, err := columns(db, "api_keys")
	if err != nil {
		return err
	}
	for _, c := range []struct{ name, def string }{
		{"scope", `TEXT NOT NULL DEFAULT 'local'`},
		{"disabled_at", `INTEGER`},
	} {
		if !keyCols[c.name] {
			if _, err := db.Exec(`ALTER TABLE api_keys ADD COLUMN ` + c.name + ` ` + c.def); err != nil {
				return err
			}
		}
	}
	return nil
}

func columns(db *sql.DB, table string) (map[string]bool, error) {
	rows, err := db.Query(`SELECT name FROM pragma_table_info(?)`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out[name] = true
	}
	return out, rows.Err()
}

func (s *Store) Close() error { return s.db.Close() }

func nowUnix() int64 { return time.Now().Unix() }

// ---- API keys ----

// Key scopes: where a key may be used.
const (
	// ScopeLocal keys work only on requests that reach the Machine
	// directly.
	ScopeLocal = "local"
	// ScopeGlobal keys also work through Cloud.
	ScopeGlobal = "global"
)

type APIKey struct {
	ID         string
	Name       string
	Hash       string
	Profile    string
	Scope      string // ScopeLocal or ScopeGlobal
	CreatedAt  time.Time
	ExpiresAt  *time.Time
	LastUsedAt *time.Time
	RevokedAt  *time.Time
	DisabledAt *time.Time // set while the Owner has switched the key off
}

// Active reports whether the key is neither revoked nor expired. A
// disabled key is still active: it can be enabled again.
func (k *APIKey) Active(now time.Time) bool {
	if k.RevokedAt != nil {
		return false
	}
	return k.ExpiresAt == nil || now.Before(*k.ExpiresAt)
}

// Status is the key's state in a word: active, disabled, expired or
// revoked.
func (k *APIKey) Status(now time.Time) string {
	switch {
	case k.RevokedAt != nil:
		return "revoked"
	case !k.Active(now):
		return "expired"
	case k.DisabledAt != nil:
		return "disabled"
	}
	return "active"
}

const keyInsert = `INSERT INTO api_keys(id,name,hash,profile,scope,created_at,expires_at,disabled_at) VALUES(?,?,?,?,?,?,?,?)`

func keyInsertArgs(k *APIKey) []any {
	scope := k.Scope
	if scope == "" {
		scope = ScopeLocal
	}
	return []any{k.ID, k.Name, k.Hash, k.Profile, scope, k.CreatedAt.Unix(), unixOrNil(k.ExpiresAt), unixOrNil(k.DisabledAt)}
}

func unixOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Unix()
}

func (s *Store) CreateKey(k *APIKey) error {
	_, err := s.db.Exec(keyInsert, keyInsertArgs(k)...)
	return err
}

// ReplaceKey revokes a key and adds its replacement in one transaction. It
// returns ErrNotFound, and changes nothing, if the old key does not exist or
// was already revoked.
func (s *Store) ReplaceKey(oldID string, k *APIKey) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE api_keys SET revoked_at=? WHERE id=? AND revoked_at IS NULL`, nowUnix(), oldID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(keyInsert, keyInsertArgs(k)...); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) GetKey(id string) (*APIKey, error) {
	row := s.db.QueryRow(`SELECT `+keyColumns+` FROM api_keys WHERE id=?`, id)
	k, err := scanKey(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return k, err
}

func (s *Store) ListKeys() ([]*APIKey, error) {
	rows, err := s.db.Query(`SELECT ` + keyColumns + ` FROM api_keys ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*APIKey
	for rows.Next() {
		k, err := scanKey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (s *Store) RevokeKey(id string) error {
	res, err := s.db.Exec(`UPDATE api_keys SET revoked_at=? WHERE id=? AND revoked_at IS NULL`, nowUnix(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetKeyDisabled switches a key off (disabled true) or on again. It
// returns ErrNotFound for an unknown or revoked key.
func (s *Store) SetKeyDisabled(id string, disabled bool) error {
	var at any
	if disabled {
		at = nowUnix()
	}
	// A disabled key keeps the time it was first switched off.
	res, err := s.db.Exec(`UPDATE api_keys SET disabled_at=CASE WHEN ? IS NULL THEN NULL ELSE COALESCE(disabled_at, ?) END
		WHERE id=? AND revoked_at IS NULL`, at, at, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetKeyScope sets where a key may be used. It returns ErrNotFound for an
// unknown or revoked key.
func (s *Store) SetKeyScope(id, scope string) error {
	res, err := s.db.Exec(`UPDATE api_keys SET scope=? WHERE id=? AND revoked_at IS NULL`, scope, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) TouchKey(id string) {
	_, _ = s.db.Exec(`UPDATE api_keys SET last_used_at=? WHERE id=?`, nowUnix(), id)
}

type scanner interface{ Scan(...any) error }

const keyColumns = `id,name,hash,profile,scope,created_at,expires_at,last_used_at,revoked_at,disabled_at`

func scanKey(r scanner) (*APIKey, error) {
	var k APIKey
	var created int64
	var exp, used, rev, dis sql.NullInt64
	if err := r.Scan(&k.ID, &k.Name, &k.Hash, &k.Profile, &k.Scope, &created, &exp, &used, &rev, &dis); err != nil {
		return nil, err
	}
	k.CreatedAt = time.Unix(created, 0)
	k.ExpiresAt = optTime(exp)
	k.LastUsedAt = optTime(used)
	k.RevokedAt = optTime(rev)
	k.DisabledAt = optTime(dis)
	return &k, nil
}

func optTime(v sql.NullInt64) *time.Time {
	if !v.Valid {
		return nil
	}
	t := time.Unix(v.Int64, 0)
	return &t
}

// ---- Sessions ----

type Session struct {
	ID             string
	KeyID          string
	Provider       string
	Model          string
	NativeID       string
	Cwd            string
	TranscriptHash string
	CostTotal      float64
	Turns          int
	CreatedAt      time.Time
	LastUsedAt     time.Time
}

const sessionCols = `id,key_id,provider,model,native_id,cwd,transcript_hash,cost_total,turns,created_at,last_used_at`

func scanSession(r scanner) (*Session, error) {
	var x Session
	var c, u int64
	if err := r.Scan(&x.ID, &x.KeyID, &x.Provider, &x.Model, &x.NativeID, &x.Cwd, &x.TranscriptHash, &x.CostTotal, &x.Turns, &c, &u); err != nil {
		return nil, err
	}
	x.CreatedAt, x.LastUsedAt = time.Unix(c, 0), time.Unix(u, 0)
	return &x, nil
}

func (s *Store) CreateSession(x *Session) error {
	_, err := s.db.Exec(`INSERT INTO sessions(`+sessionCols+`) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		x.ID, x.KeyID, x.Provider, x.Model, x.NativeID, x.Cwd, x.TranscriptHash, x.CostTotal, x.Turns, x.CreatedAt.Unix(), x.LastUsedAt.Unix())
	return err
}

func (s *Store) UpdateSession(x *Session) error {
	_, err := s.db.Exec(`UPDATE sessions SET native_id=?, transcript_hash=?, cost_total=?, turns=?, last_used_at=? WHERE id=?`,
		x.NativeID, x.TranscriptHash, x.CostTotal, x.Turns, x.LastUsedAt.Unix(), x.ID)
	return err
}

func (s *Store) GetSession(id string) (*Session, error) {
	x, err := scanSession(s.db.QueryRow(`SELECT `+sessionCols+` FROM sessions WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return x, err
}

// FindSessionByTranscript finds the newest session of a key whose stored
// transcript hash matches, for clients that resend full history.
func (s *Store) FindSessionByTranscript(keyID, provider, hash string, idleAfter time.Time) (*Session, error) {
	x, err := scanSession(s.db.QueryRow(`SELECT `+sessionCols+` FROM sessions
		WHERE key_id=? AND provider=? AND transcript_hash=? AND last_used_at>=? ORDER BY last_used_at DESC LIMIT 1`,
		keyID, provider, hash, idleAfter.Unix()))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return x, err
}

func (s *Store) ListSessions(keyID string) ([]*Session, error) {
	q := `SELECT ` + sessionCols + ` FROM sessions`
	var args []any
	if keyID != "" {
		q += ` WHERE key_id=?`
		args = append(args, keyID)
	}
	rows, err := s.db.Query(q+` ORDER BY last_used_at DESC LIMIT 500`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Session
	for rows.Next() {
		x, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) DeleteSession(id string) error {
	res, err := s.db.Exec(`DELETE FROM sessions WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---- Request log ----

type Request struct {
	TS           time.Time
	KeyID        string
	KeyName      string
	Provider     string
	Model        string
	Endpoint     string
	Status       int
	ErrorType    string
	ErrorMessage string
	LatencyMS    int64
	TTFTMS       int64
	InputTokens  int64
	OutputTokens int64
	CachedTokens int64
	CostUSD      float64
	SessionID    string
	Streamed     bool
	ToolCalls    int
	Prompt       string
	Response     string
	// Started is true when the request ran: it passed every check and the
	// key's limits counted it.
	Started bool
}

func (s *Store) LogRequest(r *Request) error {
	_, err := s.db.Exec(`INSERT INTO requests(ts,key_id,key_name,provider,model,endpoint,status,error_type,error_message,
		latency_ms,ttft_ms,input_tokens,output_tokens,cached_tokens,cost_usd,session_id,streamed,tool_calls,prompt,response,started)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		r.TS.UnixMilli(), r.KeyID, r.KeyName, r.Provider, r.Model, r.Endpoint, r.Status, r.ErrorType, r.ErrorMessage,
		r.LatencyMS, r.TTFTMS, r.InputTokens, r.OutputTokens, r.CachedTokens, r.CostUSD, r.SessionID, boolInt(r.Streamed),
		r.ToolCalls, r.Prompt, r.Response, boolInt(r.Started))
	return err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// RunStarts returns when a key's runs started since a moment, oldest
// first. Requests that were refused before they ran are left out.
func (s *Store) RunStarts(keyID string, since time.Time) ([]time.Time, error) {
	rows, err := s.db.Query(`SELECT ts FROM requests WHERE key_id=? AND ts>=? AND started=1 ORDER BY ts`,
		keyID, since.UnixMilli())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []time.Time
	for rows.Next() {
		var ms int64
		if err := rows.Scan(&ms); err != nil {
			return nil, err
		}
		out = append(out, time.UnixMilli(ms))
	}
	return out, rows.Err()
}

// Prune deletes request rows older than the retention window and expired
// sessions and tokens.
func (s *Store) Prune(retentionDays int, sessionIdle time.Duration) error {
	now := time.Now()
	if retentionDays > 0 {
		if _, err := s.db.Exec(`DELETE FROM requests WHERE ts<?`, now.AddDate(0, 0, -retentionDays).UnixMilli()); err != nil {
			return err
		}
	}
	if _, err := s.db.Exec(`DELETE FROM sessions WHERE last_used_at<?`, now.Add(-sessionIdle).Unix()); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM login_tokens WHERE expires_at<?; DELETE FROM admin_sessions WHERE expires_at<?`, now.Unix(), now.Unix())
	return err
}

// ---- Dashboard auth ----

func (s *Store) AddLoginToken(token string, ttl time.Duration) error {
	_, err := s.db.Exec(`INSERT INTO login_tokens(token,expires_at) VALUES(?,?)`, token, time.Now().Add(ttl).Unix())
	return err
}

// UseLoginToken consumes a one-time token. It returns false if the token is
// unknown or expired.
func (s *Store) UseLoginToken(token string) (bool, error) {
	res, err := s.db.Exec(`DELETE FROM login_tokens WHERE token=? AND expires_at>=?`, token, nowUnix())
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

func (s *Store) AddAdminSession(token string, ttl time.Duration) error {
	_, err := s.db.Exec(`INSERT INTO admin_sessions(token,expires_at) VALUES(?,?)`, token, time.Now().Add(ttl).Unix())
	return err
}

// RenewAdminSession moves a live dashboard session's end to ttl from now,
// at most once a day, and reports whether it did.
func (s *Store) RenewAdminSession(token string, ttl time.Duration) bool {
	now := time.Now()
	until := now.Add(ttl).Unix()
	res, err := s.db.Exec(`UPDATE admin_sessions SET expires_at=? WHERE token=? AND expires_at>=? AND expires_at<?`,
		until, token, now.Unix(), until-int64((24*time.Hour).Seconds()))
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n == 1
}

func (s *Store) ValidAdminSession(token string) bool {
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM admin_sessions WHERE token=? AND expires_at>=?`, token, nowUnix()).Scan(&n)
	return n == 1
}

func (s *Store) DeleteAdminSession(token string) {
	_, _ = s.db.Exec(`DELETE FROM admin_sessions WHERE token=?`, token)
}

// DeleteOtherAdminSessions signs out every dashboard session but keep, as a
// new dashboard password does.
func (s *Store) DeleteOtherAdminSessions(keep string) error {
	_, err := s.db.Exec(`DELETE FROM admin_sessions WHERE token<>?`, keep)
	return err
}

// DB exposes the handle for analytics queries.
func (s *Store) DB() *sql.DB { return s.db }
