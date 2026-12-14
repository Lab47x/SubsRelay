package checkin

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestSignedStatementVerifiesOnlyWithTheRightKey(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	issued := time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC)
	st := Statement{Version: 1, Machine: "m1", Account: "abu-4821", Plan: Free, Allowance: 500,
		Month: MonthOf(issued), Issued: issued, CheckinIn: 21600}
	signed, err := Sign(priv, st)
	if err != nil {
		t.Fatal(err)
	}
	got, err := signed.Verify(other, pub)
	if err != nil {
		t.Fatal(err)
	}
	if got != st || got.Unlimited() {
		t.Fatalf("got %+v, want %+v", got, st)
	}
	// A Free statement has no expiry on the wire.
	body, _ := base64.RawURLEncoding.DecodeString(signed.Statement)
	if strings.Contains(string(body), "expires") {
		t.Errorf("free statement carries an expiry: %s", body)
	}

	if _, err := signed.Verify(other); !errors.Is(err, ErrSignature) {
		t.Errorf("verified with an untrusted key: %v", err)
	}
	// Raising the allowance on the Machine breaks the signature.
	var edited map[string]any
	json.Unmarshal(body, &edited)
	edited["allowance"] = 1e9
	b, _ := json.Marshal(edited)
	forged := signed
	forged.Statement = base64.RawURLEncoding.EncodeToString(b)
	if _, err := forged.Verify(pub); !errors.Is(err, ErrSignature) {
		t.Errorf("edited statement verified: %v", err)
	}
	// So does claiming another key id.
	forged = signed
	forged.Key = KeyID(other)
	if _, err := forged.Verify(pub, other); !errors.Is(err, ErrSignature) {
		t.Errorf("statement verified under another key id: %v", err)
	}
}

func TestUnlimitedStatementExpires(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	issued := time.Date(2026, 12, 13, 22, 0, 0, 0, time.UTC)
	signed, _ := Sign(priv, Statement{Version: 1, Plan: Local, Month: "2026-12", Issued: issued,
		Expires: issued.Add(30 * 24 * time.Hour)})
	got, err := signed.Verify(pub)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Unlimited() || !got.Expires.Equal(issued.Add(30*24*time.Hour)) {
		t.Fatalf("got %+v", got)
	}
}

func TestNewerStatementVersionAsksForAnUpdate(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	signed, _ := Sign(priv, Statement{Version: 2, Plan: Free})
	if _, err := signed.Verify(pub); err == nil || !strings.Contains(err.Error(), "update agid") {
		t.Fatalf("got %v", err)
	}
}

func TestMonthOfIsUTC(t *testing.T) {
	// 23:30 on 31 December in New York is already January in UTC.
	ny := time.FixedZone("EST", -5*3600)
	if got := MonthOf(time.Date(2026, 12, 31, 23, 30, 0, 0, ny)); got != "2027-01" {
		t.Fatalf("MonthOf = %s", got)
	}
}
