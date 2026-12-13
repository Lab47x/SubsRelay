// Package checkin is the protocol between agid and the machine service: linking a Machine to an
// Account, and the Check-ins that bring back a signed Plan.
//
// Linking. agid posts a LinkRequest to /v1/link and gets a Link: a portal URL for the Owner's
// browser, a short code to compare, and a poll secret that stays in agid. agid then posts a
// PollRequest to /v1/link/poll every Link.Interval until the Owner approves the link in the portal.
// The first poll after approval returns the Machine's token, once; later polls get 410.
//
// Check-ins. agid posts a CheckinRequest to /v1/checkin with its token as a Bearer credential, and
// gets a Signed statement of its Plan. agid verifies the signature with a public key it ships, so a
// statement cannot be edited or forged on the Machine. A Free statement carries the Run allowance
// for one calendar month: agid counts Runs against it and resets its count only when a statement
// for a later month arrives. A statement for an unlimited Plan expires 30 days after it was issued.
package checkin

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// LinkRequest starts linking. Name and Platform are shown to the Owner in the portal.
type LinkRequest struct {
	Name     string `json:"name"`
	Platform string `json:"platform"`
}

// Link is the machine service's answer to a LinkRequest.
type Link struct {
	ID       string    `json:"id"`       // the link ticket's id, sent back with each poll
	URL      string    `json:"url"`      // open in the Owner's browser
	Code     string    `json:"code"`     // show in the terminal; the portal shows the same code
	Poll     string    `json:"poll"`     // the poll secret: keep it in agid, never put it in a URL
	Expires  time.Time `json:"expires"`  // the Owner must approve before this
	Interval int       `json:"interval"` // seconds between polls
}

// PollRequest asks whether a link was approved.
type PollRequest struct {
	ID   string `json:"id"`
	Poll string `json:"poll"`
}

// Poll statuses.
const (
	Pending = "pending" // HTTP 202: ask again after Link.Interval
	Linked  = "linked"  // HTTP 200: Token and Plan are set
)

// PollResult answers a PollRequest. A refused or expired link is an HTTP 410 Error instead.
type PollResult struct {
	Status  string  `json:"status"`
	Machine string  `json:"machine,omitempty"`
	Token   string  `json:"token,omitempty"`
	Plan    *Signed `json:"plan,omitempty"`
}

// CheckinRequest reports the Runs this Machine counted in Month ("2006-01", UTC).
type CheckinRequest struct {
	Month    string `json:"month"`
	Runs     int64  `json:"runs"`
	Version  string `json:"version"`
	Platform string `json:"platform"`
}

// Error is the body of every refusal.
type Error struct {
	Error string `json:"error"`
}

// Plans, as the portal names them.
const (
	Free     = "free"
	Local    = "local"
	Cloud    = "cloud"
	Business = "business"
)

// Statement is a Machine's Plan as of a Check-in.
type Statement struct {
	Version int    `json:"v"`
	Machine string `json:"machine"`
	Account string `json:"account"` // the Account's username, such as abu-4821
	Plan    string `json:"plan"`
	// Allowance is how many Runs this Machine may start in Month: the Free allowance less what the
	// Account's other Machines reported for Month. Zero on unlimited Plans.
	Allowance int64     `json:"allowance,omitempty"`
	Used      int64     `json:"used,omitempty"` // Runs this Machine had reported for Month when this was issued
	Month     string    `json:"month"`          // the month the allowance is for, "2006-01" UTC
	Issued    time.Time `json:"issued"`
	Expires   time.Time `json:"expires,omitzero"` // unlimited Plans only; a Free statement never expires
	CheckinIn int       `json:"checkin_in"`       // seconds until agid should check in again
}

// Unlimited reports whether the Plan has no Run allowance.
func (s Statement) Unlimited() bool { return s.Plan != Free }

// Signed is a Statement and the machine service's Ed25519 signature over its exact bytes.
type Signed struct {
	Statement string `json:"statement"` // base64url of the Statement's JSON
	Signature string `json:"signature"` // base64url
	Key       string `json:"key"`       // KeyID of the signing key
}

// KeyID names a public key: the first 8 bytes of its SHA-256, in hex.
func KeyID(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:8])
}

// Sign encodes and signs a Statement.
func Sign(key ed25519.PrivateKey, s Statement) (Signed, error) {
	body, err := json.Marshal(s)
	if err != nil {
		return Signed{}, err
	}
	return Signed{
		Statement: base64.RawURLEncoding.EncodeToString(body),
		Signature: base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, body)),
		Key:       KeyID(key.Public().(ed25519.PublicKey)),
	}, nil
}

// ErrSignature is a statement no trusted key signed.
var ErrSignature = errors.New("plan statement is not signed by a trusted key")

// Verify checks the signature against the trusted keys, by KeyID, and decodes the Statement.
func (s Signed) Verify(trusted ...ed25519.PublicKey) (Statement, error) {
	body, err := base64.RawURLEncoding.DecodeString(s.Statement)
	if err != nil {
		return Statement{}, fmt.Errorf("plan statement: %w", err)
	}
	sig, err := base64.RawURLEncoding.DecodeString(s.Signature)
	if err != nil {
		return Statement{}, fmt.Errorf("plan signature: %w", err)
	}
	for _, pub := range trusted {
		if KeyID(pub) == s.Key && ed25519.Verify(pub, body, sig) {
			var st Statement
			if err := json.Unmarshal(body, &st); err != nil {
				return Statement{}, fmt.Errorf("plan statement: %w", err)
			}
			if st.Version != 1 {
				return Statement{}, fmt.Errorf("plan statement version %d is not supported; update agid", st.Version)
			}
			return st, nil
		}
	}
	return Statement{}, ErrSignature
}

// MonthOf is the calendar month (UTC) of t, as statements and check-ins write it.
func MonthOf(t time.Time) string { return t.UTC().Format("2006-01") }
