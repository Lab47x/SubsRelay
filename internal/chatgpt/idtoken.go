package chatgpt

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"time"
)

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// discovery is the part of OpenAI's OpenID configuration SubsRelay reads.
type discovery struct {
	JWKSURI    string `json:"jwks_uri"`
	Revocation string `json:"revocation_endpoint"`
}

func getJSON(ctx context.Context, c *http.Client, url string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(v)
}

func (e Endpoints) discover(ctx context.Context, c *http.Client) (discovery, error) {
	var d discovery
	if err := getJSON(ctx, c, e.Discovery, &d); err != nil {
		return d, fmt.Errorf("reading OpenAI's sign-in configuration: %w", err)
	}
	return d, nil
}

// idClaims are the ID token claims SubsRelay checks and keeps.
type idClaims struct {
	Issuer   string          `json:"iss"`
	Subject  string          `json:"sub"`
	Audience json.RawMessage `json:"aud"`
	Expires  int64           `json:"exp"`
	Nonce    string          `json:"nonce"`
	Email    string          `json:"email"`
}

func (c idClaims) hasAudience(clientID string) bool {
	var one string
	if json.Unmarshal(c.Audience, &one) == nil {
		return one == clientID
	}
	var many []string
	if json.Unmarshal(c.Audience, &many) == nil {
		for _, a := range many {
			if a == clientID {
				return true
			}
		}
	}
	return false
}

// verifyIDToken checks the ID token's signature against OpenAI's published
// keys, its issuer, audience, expiry and (when nonce is set) nonce, and
// returns its claims.
func (e Endpoints) verifyIDToken(ctx context.Context, c *http.Client, token, clientID, nonce string) (idClaims, error) {
	var claims idClaims
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return claims, errors.New("the ID token is not a JWT")
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := decodePart(parts[0], &header); err != nil {
		return claims, fmt.Errorf("ID token header: %w", err)
	}
	if header.Alg != "RS256" {
		return claims, fmt.Errorf("the ID token is signed with %q; SubsRelay checks RS256", header.Alg)
	}
	d, err := e.discover(ctx, c)
	if err != nil {
		return claims, err
	}
	var jwks struct {
		Keys []struct {
			Kty string `json:"kty"`
			Kid string `json:"kid"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if err := getJSON(ctx, c, d.JWKSURI, &jwks); err != nil {
		return claims, fmt.Errorf("reading OpenAI's signing keys: %w", err)
	}
	var key *rsa.PublicKey
	for _, k := range jwks.Keys {
		if k.Kty == "RSA" && k.Kid == header.Kid {
			n, err1 := base64.RawURLEncoding.DecodeString(k.N)
			e, err2 := base64.RawURLEncoding.DecodeString(k.E)
			if err1 != nil || err2 != nil || len(e) > 4 {
				continue
			}
			key = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(new(big.Int).SetBytes(e).Int64())}
		}
	}
	if key == nil {
		return claims, fmt.Errorf("OpenAI publishes no key %q for the ID token", header.Kid)
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return claims, fmt.Errorf("ID token signature: %w", err)
	}
	h := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(key, crypto.SHA256, h[:], sig); err != nil {
		return claims, errors.New("the ID token's signature does not check out")
	}
	if err := decodePart(parts[1], &claims); err != nil {
		return claims, fmt.Errorf("ID token claims: %w", err)
	}
	switch {
	case claims.Issuer != e.Issuer:
		return claims, fmt.Errorf("the ID token comes from %q, not %q", claims.Issuer, e.Issuer)
	case !claims.hasAudience(clientID):
		return claims, errors.New("the ID token is for another app")
	case time.Now().After(time.Unix(claims.Expires, 0).Add(time.Minute)):
		return claims, errors.New("the ID token has expired")
	case nonce != "" && claims.Nonce != nonce:
		return claims, errors.New("the ID token does not answer this sign-in")
	case claims.Subject == "":
		return claims, errors.New("the ID token names no account")
	}
	return claims, nil
}

func decodePart(s string, v any) error {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}
