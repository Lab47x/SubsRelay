package server

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/account"
	"github.com/lab47x/agenticid/internal/checkin"
	"github.com/lab47x/agenticid/internal/config"
)

// TestRunsNeedAPlan checks that with a build that trusts a machine service
// key, a Run needs a linked Machine and a Free Run left, that the response
// says how many are left, and that a request the key's limits refuse does
// not use one up.
func TestRunsNeedAPlan(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	t.Setenv("AGID_ACCOUNT_KEYS", base64.StdEncoding.EncodeToString(pub))
	e := newEnv(t, func(c *config.Config) {
		p := c.Profiles["readonly"]
		p.RunsPerHour = 3
		c.Profiles["readonly"] = p
	})
	dir := filepath.Join(e.dir, "account")
	acct, err := account.Open(dir, "test")
	if err != nil {
		t.Fatal(err)
	}
	e.srv.Account = acct
	chat := map[string]any{"model": "claude-code", "messages": msgs("user", "hi")}
	call := func() (int, string, string, string) {
		r := e.do("POST", "/v1/chat/completions", e.key, chat, nil)
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		return r.StatusCode, r.Header.Get("X-Agid-Runs-Left"), r.Header.Get("X-Agid-Plan-Warning"), string(b)
	}

	code, _, _, body := call()
	if code != 403 || !strings.Contains(body, "account_required") || !strings.Contains(body, "agid link") {
		t.Fatalf("unlinked machine: %d %s", code, body)
	}
	if len(e.claude.reqs) != 0 {
		t.Fatal("an unlinked machine ran a request")
	}

	// Link it, as `agid link` leaves the file, on Free with two Runs.
	signed, _ := checkin.Sign(priv, checkin.Statement{Version: 1, Machine: "m-1", Account: "abu-4821", Plan: checkin.Free,
		Allowance: 2, Month: "2026-12", Issued: time.Now().UTC(), CheckinIn: 21600})
	b, _ := json.Marshal(map[string]any{"service": "https://machines.example", "machine": "m-1", "token": "agid_mt_x",
		"plan": signed, "month": "2026-12", "runs": 0})
	os.MkdirAll(dir, 0o700)
	if err := os.WriteFile(filepath.Join(dir, "machine.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	if code, left, warn, body := call(); code != 200 || left != "1" || warn != "" {
		t.Fatalf("first run: %d left=%q warn=%q %s", code, left, warn, body)
	}
	if code, left, warn, _ := call(); code != 200 || left != "0" || !strings.Contains(warn, "0 of 2 Free runs left") {
		t.Fatalf("second run: %d left=%q warn=%q", code, left, warn)
	}
	code, _, _, body = call()
	if code != 429 || !strings.Contains(body, "insufficient_quota") || !strings.Contains(body, "Unlimited Local") {
		t.Fatalf("third run: %d %s", code, body)
	}

	// More Runs arrive with a check-in; the key's hourly limit (3) then refuses one, which is given back.
	signed, _ = checkin.Sign(priv, checkin.Statement{Version: 1, Machine: "m-1", Account: "abu-4821", Plan: checkin.Free,
		Allowance: 10, Month: "2026-12", Issued: time.Now().UTC(), CheckinIn: 21600})
	b, _ = json.Marshal(map[string]any{"service": "https://machines.example", "machine": "m-1", "token": "agid_mt_x",
		"plan": signed, "month": "2026-12", "runs": 2})
	os.WriteFile(filepath.Join(dir, "machine.json"), b, 0o600)
	later := time.Now().Add(2 * time.Second)
	os.Chtimes(filepath.Join(dir, "machine.json"), later, later)
	if code, left, _, body := call(); code != 200 || left != "7" {
		t.Fatalf("after more runs arrived: %d left=%q %s", code, left, body)
	}
	if code, _, _, body := call(); code != 429 || !strings.Contains(body, "rate_limit_exceeded") {
		t.Fatalf("over the key's hourly limit: %d %s", code, body)
	}
	if s := acct.Status(); s.Used != 3 || s.RunsLeft != 7 {
		t.Fatalf("the refused request used a Run: %+v", s)
	}
}
