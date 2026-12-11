// Package keys holds AgenticID's API keys: the Keyring issues, checks,
// rotates and revokes them, and this file makes, parses and hashes them.
//
// A key looks like agid_sk_<id>_<secret>. The id is a short public lookup
// prefix that may appear in logs; the secret never does. Only an HMAC of the
// secret is stored.
package keys

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"math/big"
	"strings"
)

const (
	Prefix    = "agid_sk_"
	idLen     = 8
	secretLen = 43 // ~256 bits of base62
)

const alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// ErrMalformed is returned when a string is not an AgenticID key.
var ErrMalformed = errors.New("malformed API key")

// Generate returns a new key's public id and the full key string.
func Generate() (id, full string, err error) {
	id, err = randomString(idLen)
	if err != nil {
		return "", "", err
	}
	secret, err := randomString(secretLen)
	if err != nil {
		return "", "", err
	}
	return id, Prefix + id + "_" + secret, nil
}

// Parse splits a full key into its id and secret.
func Parse(full string) (id, secret string, err error) {
	if !strings.HasPrefix(full, Prefix) {
		return "", "", ErrMalformed
	}
	rest := strings.TrimPrefix(full, Prefix)
	if len(rest) != idLen+1+secretLen || rest[idLen] != '_' {
		return "", "", ErrMalformed
	}
	return rest[:idLen], rest[idLen+1:], nil
}

// Hash returns the hex HMAC-SHA256 of a key's secret under the server secret.
func Hash(serverSecret []byte, secret string) string {
	m := hmac.New(sha256.New, serverSecret)
	m.Write([]byte(secret))
	return hex.EncodeToString(m.Sum(nil))
}

// Equal compares two hex hashes in constant time.
func Equal(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// RandomToken returns a random base62 string of length n, for session ids and
// one-time tokens.
func RandomToken(n int) string {
	s, err := randomString(n)
	if err != nil {
		panic(err) // crypto/rand failing is unrecoverable
	}
	return s
}

func randomString(n int) (string, error) {
	b := make([]byte, n)
	max := big.NewInt(int64(len(alphabet)))
	for i := range b {
		v, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b[i] = alphabet[v.Int64()]
	}
	return string(b), nil
}
