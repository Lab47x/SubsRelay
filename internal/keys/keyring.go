package keys

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/store"
)

// MaxNameLen is the longest key name, in characters.
const MaxNameLen = 64

// Errors from Authenticate, Rotate and Revoke. Each is the reason a key
// cannot be used, safe to show to the client that sent it.
var (
	// ErrUnknown: no key has this id, or the secret does not match.
	ErrUnknown = errors.New("unknown API key")
	// ErrInactive: the key was revoked or has expired.
	ErrInactive = errors.New("this API key was revoked or has expired")
	// ErrNoProfile: the key's profile is no longer in config.toml.
	ErrNoProfile = errors.New("the key's profile no longer exists")
)

// Invalid is a key request that breaks a rule, such as an empty name or an
// unknown profile. Reason is written for the person who asked.
type Invalid struct{ Reason string }

func (e *Invalid) Error() string { return e.Reason }

func invalid(format string, a ...any) *Invalid { return &Invalid{Reason: fmt.Sprintf(format, a...)} }

// Keyring issues, checks, rotates and revokes API keys. It is the one place
// that knows a key's rules (names, profiles, lifetimes) and how its secret is
// stored. The server, the dashboard, setup and the CLI all go through it.
type Keyring struct {
	st     *store.Store
	secret []byte // the server secret that keys' HMACs use
	cfg    *config.Config
	now    func() time.Time
	close  func() error
}

// NewKeyring returns the keyring kept in st, hashing secrets with the
// server secret and checking profiles against cfg as it is on each call.
func NewKeyring(st *store.Store, secret []byte, cfg *config.Config) *Keyring {
	return &Keyring{st: st, secret: secret, cfg: cfg, now: time.Now}
}

// Open opens the keyring in AgenticID's data folder, for commands that run
// outside the server. Close it when done.
func Open(cfg *config.Config) (*Keyring, error) {
	secret, err := config.ServerSecret()
	if err != nil {
		return nil, err
	}
	st, err := store.Open(config.Path("state.db"))
	if err != nil {
		return nil, err
	}
	k := NewKeyring(st, secret, cfg)
	k.close = st.Close
	return k, nil
}

// Close closes the store if Open opened it.
func (k *Keyring) Close() error {
	if k.close == nil {
		return nil
	}
	return k.close()
}

// Issue makes a key for a program. lifetime zero means it never expires.
// The full key is returned only here; the keyring keeps an HMAC of it.
func (k *Keyring) Issue(name, profile string, lifetime time.Duration) (full string, key *store.APIKey, err error) {
	name = strings.TrimSpace(name)
	if err := CheckName(name); err != nil {
		return "", nil, err
	}
	if err := k.checkProfile(profile); err != nil {
		return "", nil, err
	}
	if lifetime < 0 {
		return "", nil, invalid("a key's lifetime cannot be negative")
	}
	full, key, err = k.make(name, profile, lifetime)
	if err != nil {
		return "", nil, err
	}
	return full, key, k.st.CreateKey(key)
}

// Authenticate checks a key a client sent and returns it with its profile,
// and records that it was used. A key whose profile was removed comes back
// with ErrNoProfile, so the caller can name the profile.
func (k *Keyring) Authenticate(raw string) (*store.APIKey, config.Profile, error) {
	id, secret, err := Parse(raw)
	if err != nil {
		return nil, config.Profile{}, ErrMalformed
	}
	key, err := k.st.GetKey(id)
	if err != nil || !Equal(key.Hash, Hash(k.secret, secret)) {
		return nil, config.Profile{}, ErrUnknown
	}
	if !key.Active(k.now()) {
		return nil, config.Profile{}, ErrInactive
	}
	prof, ok := k.cfg.Profiles[key.Profile]
	if !ok {
		return key, config.Profile{}, ErrNoProfile
	}
	k.st.TouchKey(key.ID)
	return key, prof, nil
}

// Rotate replaces a key with a new one of the same name, profile and
// lifetime, and revokes the old one in the same step. A revoked key cannot
// be rotated; an expired one can.
func (k *Keyring) Rotate(id string) (full string, key *store.APIKey, err error) {
	old, err := k.st.GetKey(id)
	if errors.Is(err, store.ErrNotFound) {
		return "", nil, ErrUnknown
	}
	if err != nil {
		return "", nil, err
	}
	if old.RevokedAt != nil {
		return "", nil, invalid("key %s was revoked; create a new key instead", id)
	}
	if err := k.checkProfile(old.Profile); err != nil {
		return "", nil, err
	}
	var lifetime time.Duration
	if old.ExpiresAt != nil {
		lifetime = old.ExpiresAt.Sub(old.CreatedAt)
	}
	full, key, err = k.make(old.Name, old.Profile, lifetime)
	if err != nil {
		return "", nil, err
	}
	if err := k.st.ReplaceKey(old.ID, key); errors.Is(err, store.ErrNotFound) {
		return "", nil, invalid("key %s was revoked; create a new key instead", id)
	} else if err != nil {
		return "", nil, err
	}
	return full, key, nil
}

// Revoke stops a key from working. Revoking a revoked key does nothing.
func (k *Keyring) Revoke(id string) error {
	err := k.st.RevokeKey(id)
	if errors.Is(err, store.ErrNotFound) {
		if _, err := k.st.GetKey(id); err == nil {
			return nil // already revoked
		}
		return ErrUnknown
	}
	return err
}

// List returns every key, newest first, revoked and expired ones included.
func (k *Keyring) List() ([]*store.APIKey, error) { return k.st.ListKeys() }

// CheckName reports whether name, trimmed, is a valid key name, for forms
// that ask for one before calling Issue.
func CheckName(name string) error {
	if n := utf8.RuneCountInString(strings.TrimSpace(name)); n == 0 || n > MaxNameLen {
		return invalid("a key needs a name of 1 to %d characters, such as the program that will use it", MaxNameLen)
	}
	return nil
}

func (k *Keyring) checkProfile(name string) error {
	if _, ok := k.cfg.Profiles[name]; ok {
		return nil
	}
	known := make([]string, 0, len(k.cfg.Profiles))
	for n := range k.cfg.Profiles {
		known = append(known, n)
	}
	sort.Strings(known)
	return invalid("unknown profile %q (known: %s)", name, strings.Join(known, ", "))
}

func (k *Keyring) make(name, profile string, lifetime time.Duration) (string, *store.APIKey, error) {
	id, full, err := Generate()
	if err != nil {
		return "", nil, err
	}
	_, secret, _ := Parse(full)
	now := k.now()
	key := &store.APIKey{ID: id, Name: name, Hash: Hash(k.secret, secret), Profile: profile, CreatedAt: now}
	if lifetime > 0 {
		t := now.Add(lifetime)
		key.ExpiresAt = &t
	}
	return full, key, nil
}
