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
	st := Statement{Version: 1, Machine: "m1", Account: "abu-4821", Plan: Free, Issued: issued, CheckinIn: 21600}
	signed, err := Sign(priv, st)
	if err != nil {
		t.Fatal(err)
	}
	got, err := signed.Verify(other, pub)
	if err != nil {
		t.Fatal(err)
	}
	if got != st {
		t.Fatalf("got %+v, want %+v", got, st)
	}
	body, _ := base64.RawURLEncoding.DecodeString(signed.Statement)

	if _, err := signed.Verify(other); !errors.Is(err, ErrSignature) {
		t.Errorf("verified with an untrusted key: %v", err)
	}
	// Changing the Plan on the Machine breaks the signature.
	var edited map[string]any
	json.Unmarshal(body, &edited)
	edited["plan"] = Business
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

func TestNewerStatementVersionAsksForAnUpdate(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	signed, _ := Sign(priv, Statement{Version: 2, Plan: Free})
	if _, err := signed.Verify(pub); err == nil || !strings.Contains(err.Error(), "update agid") {
		t.Fatalf("got %v", err)
	}
}
