package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRotatingLog writes past the limit while running and finds the full file
// moved to agid.log.1 and a new, small agid.log.
func TestRotatingLog(t *testing.T) {
	p := filepath.Join(t.TempDir(), "agid.log")
	l, err := openRotatingLog(p, 100)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	line := strings.Repeat("x", 39) + "\n" // 40 bytes
	for range 3 {                          // 120 bytes: past 100 on the third line
		if _, err := l.Write([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	if fi, err := os.Stat(p + ".1"); err != nil || fi.Size() != 120 {
		t.Fatalf("agid.log.1: %v %v", fi, err)
	}
	if fi, err := os.Stat(p); err != nil || fi.Size() != 0 {
		t.Fatalf("new agid.log: %v %v", fi, err)
	}
	l.Write([]byte("after\n"))
	if b, _ := os.ReadFile(p); string(b) != "after\n" {
		t.Fatalf("agid.log after the move: %q", b)
	}
	// Past the limit again, the next move replaces the older agid.log.1.
	for range 3 {
		l.Write([]byte(line))
	}
	if b, _ := os.ReadFile(p + ".1"); !strings.HasPrefix(string(b), "after\n") {
		t.Fatalf("agid.log.1 not replaced: %q", b)
	}

	// A file already past the limit when SubsRelay starts is moved first.
	l.Close()
	os.WriteFile(p, []byte(strings.Repeat(line, 4)), 0o600)
	l2, err := openRotatingLog(p, 100)
	if err != nil {
		t.Fatal(err)
	}
	defer l2.Close()
	if fi, _ := os.Stat(p); fi.Size() != 0 {
		t.Fatalf("agid.log at start: %d bytes", fi.Size())
	}
}
