package keys

import (
	"strings"
	"testing"
)

func TestGenerateParseHash(t *testing.T) {
	id, full, err := Generate()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(full, Prefix+id+"_") {
		t.Fatalf("key %q does not start with prefix and id %q", full, id)
	}
	gotID, secret, err := Parse(full)
	if err != nil || gotID != id || len(secret) != secretLen {
		t.Fatalf("Parse(%q) = %q, %q, %v", full, gotID, secret, err)
	}
	s := []byte("server-secret-0123456789abcdef!!")
	if !Equal(Hash(s, secret), Hash(s, secret)) {
		t.Fatal("hash not stable")
	}
	if Equal(Hash(s, secret), Hash([]byte("other"), secret)) {
		t.Fatal("hash ignores server secret")
	}
	_, full2, _ := Generate()
	if full2 == full {
		t.Fatal("keys repeat")
	}
}

func TestParseRejects(t *testing.T) {
	for _, bad := range []string{"", "sk-123", Prefix, Prefix + "short_x", Prefix + strings.Repeat("a", 60)} {
		if _, _, err := Parse(bad); err == nil {
			t.Errorf("Parse(%q) accepted a malformed key", bad)
		}
	}
}
