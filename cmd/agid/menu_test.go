package main

import (
	"slices"
	"strings"
	"testing"
)

func TestMenuOptions(t *testing.T) {
	values := func(running, unlinked, canBackground bool, newer ...string) []string {
		var v []string
		for _, o := range menuOptions(running, unlinked, canBackground, strings.Join(newer, "")) {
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
	// A newer release: updating comes right after starting or opening SubsRelay.
	if got := values(true, false, true, "1.0.1"); got[1] != "update" || slices.Contains(values(true, false, true), "update") {
		t.Errorf("newer release: %v", got)
	}
	if o := menuOptions(false, false, true, "1.0.1")[2]; o.Value != "update" || o.Key != "Update SubsRelay to 1.0.1" {
		t.Errorf("update option: %+v", o)
	}
	// Uninstalling comes last before Quit, and not in Docker, where the container is the install.
	if got := values(true, false, true); got[len(got)-2] != "uninstall" {
		t.Errorf("no uninstall before quit: %v", got)
	}
	if got := values(false, false, false); slices.Contains(got, "uninstall") {
		t.Errorf("uninstall offered in Docker: %v", got)
	}
}
