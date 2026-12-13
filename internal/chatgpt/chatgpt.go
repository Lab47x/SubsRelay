// Package chatgpt signs SubsRelay in with OpenAI's "Sign in with ChatGPT",
// so chatgpt/<model> requests use the Owner's own ChatGPT Plus or Pro plan,
// and keeps the access token fresh.
//
// Sign-in is OAuth with PKCE and a loopback redirect to 127.0.0.1. The first
// sign-in registers SubsRelay on this machine (client_id
// dynamic_agent_client); OpenAI then issues a client id of its own, which
// later sign-ins and refreshes use. The credential record lives in
// chatgpt/credential.json in the data folder (owner-only), and the refresh
// token in the operating system's keyring where there is one.
//
// See https://developers.openai.com/siwc/token-sharing-open-source/sign-in.
package chatgpt

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Endpoints are OpenAI's sign-in addresses; tests point them at fakes.
type Endpoints struct {
	Issuer    string // the ID token's iss
	Authorize string
	Token     string
	// Discovery is the OpenID configuration, which names the signing keys
	// and the revocation endpoint.
	Discovery string
}

// OpenAI is the real sign-in service.
var OpenAI = Endpoints{
	Issuer:    "https://auth.openai.com",
	Authorize: "https://auth.openai.com/api/accounts/authorize",
	Token:     "https://auth.openai.com/api/accounts/oauth/token",
	Discovery: "https://auth.openai.com/.well-known/openid-configuration",
}

const (
	// Resource is the API the tokens are for.
	Resource = "https://api.openai.com/v1"
	// Scopes are asked for at every sign-in. UsageScope is the one that lets
	// requests use the ChatGPT plan.
	Scopes     = "openid profile email offline_access resource.invoke chatgpt.tokens.use.direct"
	UsageScope = "chatgpt.tokens.use.direct"
	// newClient starts a new registration; OpenAI answers with the client id
	// to use from then on.
	newClient = "dynamic_agent_client"
	// AppName is the name OpenAI shows the Owner on first registration.
	AppName = "SubsRelay"

	callbackPath = "/auth/callback"
	defaultPort  = 1455
)

// ErrSignedOut means there is no usable sign-in: the Owner signs in with
// `agid login chatgpt`.
var ErrSignedOut = errors.New("ChatGPT is not signed in for SubsRelay: run `agid login chatgpt`")

// Dir is the folder in the data folder dir that holds the ChatGPT sign-in.
func Dir(dataDir string) string { return filepath.Join(dataDir, "chatgpt") }

// HostID returns this data folder's stable host id, which OpenAI ties the
// registration to, creating it on first use. It is a random UUID: never an
// email or a user id.
func HostID(dir string) (string, error) {
	path := filepath.Join(dir, "host_id")
	if b, err := os.ReadFile(path); err == nil {
		if id := strings.TrimSpace(string(b)); strings.HasPrefix(id, "urn:uuid:") {
			return id, nil
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	var u [16]byte
	if _, err := rand.Read(u[:]); err != nil {
		return "", err
	}
	u[6] = u[6]&0x0f | 0x40 // version 4
	u[8] = u[8]&0x3f | 0x80 // RFC 4122 variant
	h := hex.EncodeToString(u[:])
	id := fmt.Sprintf("urn:uuid:%s-%s-%s-%s-%s", h[0:8], h[8:12], h[12:16], h[16:20], h[20:32])
	if err := writePrivate(path, []byte(id+"\n")); err != nil {
		return "", err
	}
	return id, nil
}

// Credential is the saved sign-in, in the record format OpenAI's guide
// gives. RefreshToken is empty in the file when the keyring holds it.
type Credential struct {
	Email        string    `json:"email,omitempty"`
	Issuer       string    `json:"issuer"`
	Subject      string    `json:"subject"`
	ClientID     string    `json:"client_id"`
	HostID       string    `json:"ext_agent_host_id"`
	IDToken      string    `json:"id_token,omitempty"`
	AccessToken  string    `json:"access_token,omitempty"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	TokenType    string    `json:"token_type,omitempty"`
	ExpiresIn    int64     `json:"expires_in,omitempty"`
	Scopes       []string  `json:"scopes,omitempty"`
	SavedAt      time.Time `json:"saved_at"`
	// InKeyring means the refresh token is in the keyring, not this file.
	InKeyring bool `json:"refresh_token_in_keyring,omitempty"`
}

// Expiry is when the access token runs out.
func (c *Credential) Expiry() time.Time {
	return c.SavedAt.Add(time.Duration(c.ExpiresIn) * time.Second)
}

// SignedIn reports whether the record can still get access tokens.
func (c *Credential) SignedIn() bool {
	return c != nil && c.ClientID != "" && c.RefreshToken != ""
}

// HasScope reports whether the sign-in granted scope.
func (c *Credential) HasScope(scope string) bool {
	for _, s := range c.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}

func httpClient(c *http.Client) *http.Client {
	if c != nil {
		return c
	}
	return &http.Client{Timeout: 30 * time.Second}
}

// randomString is n random bytes, base64url without padding.
func randomString(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b64(b)
}
