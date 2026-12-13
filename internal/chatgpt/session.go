package chatgpt

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Session hands out access tokens for the saved sign-in, refreshing them
// before they run out. Refreshes are serialized: OpenAI rotates refresh
// tokens, so two at once would spend the same one twice.
type Session struct {
	Store     *Store
	Endpoints Endpoints // zero: OpenAI
	Client    *http.Client

	mu    sync.Mutex
	cred  *Credential
	mtime time.Time // of the record cred was read from
}

// refreshBefore is how long before expiry a token is refreshed.
const refreshBefore = 2 * time.Minute

func (s *Session) endpoints() Endpoints {
	if s.Endpoints.Token == "" {
		return OpenAI
	}
	return s.Endpoints
}

// load returns the saved sign-in, reading it again when the record changed
// on disk (a new `agid login chatgpt` while the server runs). Call with s.mu
// held.
func (s *Session) load() (*Credential, error) {
	mtime := s.Store.modTime()
	if s.cred == nil || !mtime.Equal(s.mtime) {
		c, err := s.Store.Load()
		if err != nil {
			return nil, err
		}
		s.cred, s.mtime = c, mtime
	}
	return s.cred, nil
}

// use makes c the sign-in in use after saving it. Call with s.mu held.
func (s *Session) use(c *Credential) {
	s.cred, s.mtime = c, s.Store.modTime()
}

// Credential returns a copy of the saved sign-in, or nil.
func (s *Session) Credential() (*Credential, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.load()
	if c == nil || err != nil {
		return nil, err
	}
	cp := *c
	return &cp, nil
}

// Token returns an access token that is good for at least a little longer.
func (s *Session) Token(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.load()
	if err != nil {
		return "", err
	}
	if !c.SignedIn() {
		return "", ErrSignedOut
	}
	if c.AccessToken != "" && time.Until(c.Expiry()) > refreshBefore {
		return c.AccessToken, nil
	}
	if err := s.refresh(ctx, c); err != nil {
		return "", err
	}
	return s.cred.AccessToken, nil
}

// Refresh gets a new access token now, for example after OpenAI refused
// the current one. stale is the token that was refused: when another
// request has already replaced it, nothing more is done.
func (s *Session) Refresh(ctx context.Context, stale string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.load()
	if err != nil {
		return err
	}
	if !c.SignedIn() {
		return ErrSignedOut
	}
	if c.AccessToken != stale {
		return nil
	}
	return s.refresh(ctx, c)
}

// terminalRefresh are refresh errors after which the sign-in cannot be
// saved: the Owner signs in again.
var terminalRefresh = map[string]bool{
	"invalid_grant": true, "invalid_refresh_token": true, "token_expired": true,
	"refresh_token_expired": true, "refresh_token_invalidated": true, "refresh_token_reused": true,
}

// refresh trades the refresh token for new tokens and saves them together.
// Call with s.mu held.
func (s *Session) refresh(ctx context.Context, c *Credential) error {
	ep := s.endpoints()
	tok, err := ep.exchange(ctx, httpClient(s.Client), url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {c.ClientID},
		"refresh_token": {c.RefreshToken},
		"resource":      {Resource},
	})
	var te *tokenError
	if errors.As(err, &te) && (terminalRefresh[te.Code] || te.Code == "invalid_client") {
		// Keep the account and client id, so signing in again picks them up.
		next := *c
		next.AccessToken, next.RefreshToken, next.ExpiresIn = "", "", 0
		_ = s.Store.Save(&next)
		s.use(&next)
		return fmt.Errorf("%w (OpenAI said %s)", ErrSignedOut, te.Code)
	}
	if err != nil {
		return fmt.Errorf("refreshing the ChatGPT sign-in: %w", err)
	}
	next := *c
	next.AccessToken, next.TokenType, next.ExpiresIn = tok.AccessToken, tok.TokenType, tok.ExpiresIn
	next.SavedAt = time.Now().UTC()
	if tok.RefreshToken != "" {
		next.RefreshToken = tok.RefreshToken
	}
	if tok.IDToken != "" {
		// A refresh carries no nonce; the rest is checked as at sign-in.
		if claims, err := ep.verifyIDToken(ctx, httpClient(s.Client), tok.IDToken, c.ClientID, ""); err == nil && claims.Subject == c.Subject {
			next.IDToken = tok.IDToken
		}
	}
	if sc := tok.scopes(""); len(sc) > 0 {
		next.Scopes = sc
	}
	if err := s.Store.Save(&next); err != nil {
		return fmt.Errorf("saving the refreshed ChatGPT sign-in: %w", err)
	}
	s.use(&next)
	return nil
}

// SignOut revokes the refresh token at OpenAI, when it can, and deletes the
// saved sign-in.
func (s *Session) SignOut(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.load()
	if err != nil {
		return err
	}
	var revokeErr error
	if c.SignedIn() {
		revokeErr = s.revoke(ctx, c)
	}
	if err := s.Store.Delete(); err != nil {
		return err
	}
	s.cred, s.mtime = nil, time.Time{}
	return revokeErr
}

func (s *Session) revoke(ctx context.Context, c *Credential) error {
	client := httpClient(s.Client)
	d, err := s.endpoints().discover(ctx, client)
	if err != nil {
		return err
	}
	if d.Revocation == "" {
		return errors.New("OpenAI names no revocation endpoint")
	}
	form := url.Values{"token": {c.RefreshToken}, "token_type_hint": {"refresh_token"}, "client_id": {c.ClientID}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.Revocation, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("revoking the ChatGPT sign-in: %w", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("revoking the ChatGPT sign-in: %s", resp.Status)
	}
	return nil
}
