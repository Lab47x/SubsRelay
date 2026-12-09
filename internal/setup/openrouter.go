package setup

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"
)

// OpenRouterOAuth runs OpenRouter's PKCE flow and returns a user-owned API key.
// With a browser it listens on a localhost callback; without one it prints
// the URL and reads the code the user pastes back.
// See https://openrouter.ai/docs/guides/overview/auth/oauth.
func OpenRouterOAuth(ctx context.Context, headless bool, prompt func(url string) (string, error)) (string, error) {
	verifierBytes := make([]byte, 32)
	if _, err := rand.Read(verifierBytes); err != nil {
		return "", err
	}
	verifier := base64.RawURLEncoding.EncodeToString(verifierBytes)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	q := url.Values{"code_challenge": {challenge}, "code_challenge_method": {"S256"}}

	var code string
	if !headless {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return "", err
		}
		port := ln.Addr().(*net.TCPAddr).Port
		q.Set("callback_url", fmt.Sprintf("http://localhost:%d/callback", port))
		codeCh := make(chan string, 1)
		srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c := r.URL.Query().Get("code")
			if c == "" {
				http.Error(w, "missing code", 400)
				return
			}
			io.WriteString(w, "AgenticID is connected to OpenRouter. You can close this tab and return to the terminal.")
			select {
			case codeCh <- c:
			default:
			}
		})}
		go srv.Serve(ln)
		defer srv.Close()
		authURL := "https://openrouter.ai/auth?" + q.Encode()
		if !OpenBrowser(authURL) {
			fmt.Println("Open this link in your browser:\n  " + authURL)
		} else {
			fmt.Println("Your browser opened OpenRouter. If it did not, open:\n  " + authURL)
		}
		fmt.Println("Waiting for you to approve access (up to 10 minutes)...")
		select {
		case code = <-codeCh:
		case <-time.After(10 * time.Minute):
			return "", fmt.Errorf("timed out waiting for OpenRouter")
		case <-ctx.Done():
			return "", ctx.Err()
		}
	} else {
		authURL := "https://openrouter.ai/auth?" + q.Encode()
		c, err := prompt(authURL)
		if err != nil {
			return "", err
		}
		code = c
	}
	return exchangeOpenRouterCode(ctx, code, verifier)
}

func exchangeOpenRouterCode(ctx context.Context, code, verifier string) (string, error) {
	body, _ := json.Marshal(map[string]string{"code": code, "code_verifier": verifier, "code_challenge_method": "S256"})
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, "https://openrouter.ai/api/v1/auth/keys", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("OpenRouter key exchange failed (HTTP %d): %s", resp.StatusCode, string(b))
	}
	var out struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(b, &out); err != nil || out.Key == "" {
		return "", fmt.Errorf("OpenRouter returned no key")
	}
	return out.Key, nil
}
