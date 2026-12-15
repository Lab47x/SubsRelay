package main

import (
	"slices"
	"testing"
)

func TestMenuOptions(t *testing.T) {
	values := func(running, unlinked, canBackground bool) []string {
		var v []string
		for _, o := range menuOptions(running, unlinked, canBackground) {
			v = append(v, o.Value)
		}
		return v
	}
	// Not running: starting it comes first, and the dashboard, which needs it, is left out.
	got := values(false, false, true)
	if got[0] != "background" || got[1] != "serve" || slices.Contains(got, "dashboard") {
		t.Errorf("not running: %v", got)
	}
	// In Docker there is no background service, so only "in this window".
	got = values(false, false, false)
	if got[0] != "serve" || slices.Contains(got, "background") {
		t.Errorf("not running, no service: %v", got)
	}
	// Running: the dashboard first, and no second copy on the same port.
	got = values(true, true, true)
	if got[0] != "dashboard" || got[1] != "link" || slices.Contains(got, "serve") || slices.Contains(got, "background") {
		t.Errorf("running and unlinked: %v", got)
	}
	if got := values(true, false, true); slices.Contains(got, "link") || got[len(got)-1] != "quit" {
		t.Errorf("running and linked: %v", got)
	}
}
