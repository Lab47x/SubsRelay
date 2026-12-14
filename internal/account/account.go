// Package account links agid to the Owner's SubsRelay Account and holds the
// Machine to its Plan. It links through the browser, checks in with the
// machine service, keeps the signed statement of the Plan, and counts Runs
// against the Free Run allowance.
//
// The Machine's token lives in account/ in the data folder, file only and
// never in a system keyring, as the ChatGPT sign-in does. Runs may not read
// that folder.
package account

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/lab47x/agenticid/internal/checkin"
)

// Release builds set these with -ldflags:
//
//	-X github.com/lab47x/agenticid/internal/account.publicKeys=<base64>[,<base64>]
//	-X github.com/lab47x/agenticid/internal/account.serviceURL=https://machines.subsrelay.com
//
// publicKeys are the machine service's Ed25519 public keys, as `machine-service
// keygen` prints them. A build without them does not hold Runs to a Plan, so
// a build from source keeps working without an Account. Only such a build
// reads AGID_ACCOUNT_KEYS, to test against a staging machine service: a
// release build ignores it, so no one can make it trust a key of their own.
var (
	publicKeys = ""
	serviceURL = "https://machines.subsrelay.com"
	portalURL  = "https://portal.subsrelay.com"
)

const (
	warnShare  = 0.8                // warn when this share of the Free allowance is used
	warnExpiry = 7 * 24 * time.Hour // warn this long before an unlimited statement expires
	retryFirst = 15 * time.Minute   // first retry after a failed Check-in; doubles up to retryMost
	retryMost  = time.Hour
	kickGap    = 5 * time.Minute // at most one early Check-in this often, when a Run is refused
	// defaultCheckinEvery is used until a statement says otherwise.
	defaultCheckinEvery = 6 * time.Hour
	maxBodyBytes        = 64 << 10
	// linkWait is how long `agid link` waits for an approval, longer than the service keeps a
	// link open (10 minutes).
	linkWait = 15 * time.Minute
)

var (
	// ErrNotLinked is an operation that needs a linked Machine.
	ErrNotLinked = errors.New("this machine is not linked to a SubsRelay account; run `agid link`")
	// ErrLinked is `agid link` on a Machine that is linked already.
	ErrLinked = errors.New("this machine is already linked; run `agid unlink` first to link it to another account")
)

// Account is this Machine's link to its SubsRelay Account. Its methods are
// safe to call at once, and another agid process may change the file
// underneath: each call reads it again when it changed.
type Account struct {
	dir     string
	version string
	keys    []ed25519.PublicKey
	client  *http.Client
	now     func() time.Time

	mu       sync.Mutex
	st       *state             // nil when not linked
	plan     *checkin.Statement // st.Plan, decoded; nil when there is none or it is not valid
	stamp    stamp              // the file as last read or written
	next     time.Time          // when Run checks in next
	nextFor  string             // the token next was set for; a new link checks in at once
	failures int                // Check-ins failed in a row
	kicked   time.Time
	kick     chan struct{}

	pollEvery time.Duration // for tests: how often Link asks, instead of what the link says
}

// state is account/machine.json.
type state struct {
	Service      string          `json:"service"`
	Machine      string          `json:"machine"`
	Name         string          `json:"name,omitempty"`
	Token        string          `json:"token"`
	Plan         *checkin.Signed `json:"plan,omitempty"`
	Refusal      string          `json:"refusal,omitempty"` // why the machine service gave no Plan at the last Check-in
	Month        string          `json:"month"`             // the month Runs counts in: from the last statement, never the clock
	Runs         int64           `json:"runs"`
	Seen         time.Time       `json:"seen"` // the service's time at the last statement, or a later Run's; the clock never counts as earlier, so setting it back gains nothing
	LinkedAt     time.Time       `json:"linked_at"`
	CheckedIn    time.Time       `json:"checked_in,omitzero"`
	CheckinError string          `json:"checkin_error,omitempty"`
}

type stamp struct {
	mod  time.Time
	size int64
}

// Open reads the Account in dir, account/ in the data folder.
func Open(dir, version string) (*Account, error) {
	keys, err := trustedKeys()
	if err != nil {
		return nil, err
	}
	return &Account{dir: dir, version: version, keys: keys, now: time.Now,
		client: &http.Client{Timeout: 30 * time.Second}, kick: make(chan struct{}, 1)}, nil
}

func trustedKeys() ([]ed25519.PublicKey, error) {
	list := publicKeys
	if list == "" {
		list = os.Getenv("AGID_ACCOUNT_KEYS")
	}
	var out []ed25519.PublicKey
	for _, k := range strings.Split(list, ",") {
		if k = strings.TrimSpace(k); k == "" {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(k)
		if err != nil || len(b) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("account public key %q is not a base64 Ed25519 public key", k)
		}
		out = append(out, ed25519.PublicKey(b))
	}
	return out, nil
}

// Enforced reports whether Runs are held to a Plan: whether this build trusts
// a machine service key.
func (a *Account) Enforced() bool { return len(a.keys) > 0 }

// DefaultService is the machine service `agid link` uses: AGID_ACCOUNT_SERVICE,
// or the build's own.
func DefaultService() string {
	if s := strings.TrimSpace(os.Getenv("AGID_ACCOUNT_SERVICE")); s != "" {
		return strings.TrimRight(s, "/")
	}
	return serviceURL
}

// Platform is what agid tells the machine service it runs on.
func Platform() string { return runtime.GOOS + "/" + runtime.GOARCH }

func (a *Account) path() string { return filepath.Join(a.dir, "machine.json") }

// load reads the file again if it changed since the last read or write.
func (a *Account) load() error {
	fi, err := os.Stat(a.path())
	if errors.Is(err, os.ErrNotExist) {
		a.st, a.plan, a.stamp = nil, nil, stamp{}
		return nil
	}
	if err != nil {
		return err
	}
	now := stamp{fi.ModTime(), fi.Size()}
	if now == a.stamp && a.st != nil {
		return nil
	}
	b, err := os.ReadFile(a.path())
	if err != nil {
		return err
	}
	var st state
	if err := json.Unmarshal(b, &st); err != nil {
		a.st, a.plan = nil, nil
		return fmt.Errorf("%s is damaged; run `agid link` to link this machine again: %w", a.path(), err)
	}
	a.st, a.stamp = &st, now
	a.decodePlan()
	return nil
}

// save writes the state in one step, readable only by the Owner.
func (a *Account) save() error {
	if a.st == nil {
		return nil
	}
	b, err := json.MarshalIndent(a.st, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(a.dir, 0o700); err != nil {
		return err
	}
	if err := writePrivate(a.path(), b); err != nil {
		return err
	}
	if fi, err := os.Stat(a.path()); err == nil {
		a.stamp = stamp{fi.ModTime(), fi.Size()}
	}
	return nil
}

// forget deletes the state: the Machine is no longer linked.
func (a *Account) forget() error {
	a.st, a.plan, a.stamp = nil, nil, stamp{}
	if err := os.Remove(a.path()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// decodePlan checks the saved statement. A build that trusts no key cannot
// check it, and reads it only to show the Plan.
func (a *Account) decodePlan() {
	a.plan = nil
	if a.st == nil || a.st.Plan == nil {
		return
	}
	st, err := a.verify(*a.st.Plan)
	if err == nil && st.Machine == a.st.Machine {
		a.plan = &st
	}
}

func (a *Account) verify(s checkin.Signed) (checkin.Statement, error) {
	if a.Enforced() {
		return s.Verify(a.keys...)
	}
	var st checkin.Statement
	b, err := base64.RawURLEncoding.DecodeString(s.Statement)
	if err == nil {
		err = json.Unmarshal(b, &st)
	}
	return st, err
}

// clock is the time, never earlier than a time this Machine has seen.
func (a *Account) clock() time.Time {
	now := a.now()
	if a.st != nil && a.st.Seen.After(now) {
		return a.st.Seen
	}
	return now
}

// writePrivate replaces path in one step with a file only the Owner can read.
func writePrivate(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(name, 0o600)
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	if err != nil {
		os.Remove(name)
	}
	return err
}
