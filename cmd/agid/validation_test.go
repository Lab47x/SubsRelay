package main

import (
	"testing"
	"time"
)

func TestKeyExpiryInput(t *testing.T) {
	for _, s := range []string{"0oopsd", "1.5d", "-1d", "0d", "0h", "999999999d", "90days"} {
		if _, err := parseDuration(s); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
	for s, want := range map[string]time.Duration{"": 0, "never": 0, "1h": time.Hour, "90d": 90 * 24 * time.Hour} {
		if got, err := parseDuration(s); err != nil || got != want {
			t.Errorf("%s: %s %v", s, got, err)
		}
	}
}

func TestSessionsRejectsInvalidCommand(t *testing.T) {
	t.Setenv("AGID_HOME", t.TempDir())
	for _, args := range [][]string{{"end"}, {"end", "id", "extra"}, {"typo"}, {"list", "id"}} {
		if err := sessionsCmd(args); err == nil || err.Error() != "usage: agid sessions [list | end <id>]" {
			t.Errorf("%v: %v", args, err)
		}
	}
}
