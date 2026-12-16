package service

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeCommands records the commands Remove runs; fail makes those that
// start with it fail.
func fakeCommands(t *testing.T, fail ...string) *[]string {
	t.Helper()
	var ran []string
	old := runCmd
	runCmd = func(name string, args ...string) error {
		c := strings.Join(append([]string{name}, args...), " ")
		ran = append(ran, c)
		for _, f := range fail {
			if strings.HasPrefix(c, f) {
				return errors.New("failed")
			}
		}
		return nil
	}
	t.Cleanup(func() { runCmd = old })
	return &ran
}

func TestRemoveLinux(t *testing.T) {
	defer func(g string) { goos = g }(goos)
	goos = "linux"
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // os.UserHomeDir on Windows
	ran := fakeCommands(t)
	if err := Remove(true); err != nil || len(*ran) != 0 || Installed() {
		t.Fatalf("nothing installed: %v %v", err, *ran)
	}
	dir := filepath.Join(home, ".config", "systemd", "user")
	unit, wants := filepath.Join(dir, "agenticid.service"), filepath.Join(dir, "default.target.wants", "agenticid.service")
	for _, p := range []string{unit, wants} {
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("[Unit]"), 0o644)
	}
	if !Installed() {
		t.Fatal("unit not seen")
	}
	if err := Remove(true); err != nil {
		t.Fatal(err)
	}
	if want := []string{"systemctl --user disable agenticid.service --now", "systemctl --user daemon-reload"}; !slices.Equal(*ran, want) {
		t.Fatalf("ran %v, want %v", *ran, want)
	}
	if _, err := os.Stat(unit); !os.IsNotExist(err) {
		t.Fatal("unit still there")
	}
	// Without a user session systemctl fails; the files go anyway.
	for _, p := range []string{unit, wants} {
		os.WriteFile(p, []byte("[Unit]"), 0o644)
	}
	*ran = nil
	fakeCommands(t, "systemctl")
	if err := Remove(false); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{unit, wants} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s still there", p)
		}
	}
}

func TestRemoveWindows(t *testing.T) {
	defer func(g string) { goos = g }(goos)
	goos = "windows"
	// No task: nothing to do.
	ran := fakeCommands(t, "schtasks /Query")
	if err := Remove(true); err != nil || len(*ran) != 1 {
		t.Fatalf("no task: %v %v", err, *ran)
	}
	ran = fakeCommands(t)
	if err := Remove(true); err != nil {
		t.Fatal(err)
	}
	if want := []string{"schtasks /Query /TN AgenticID", "schtasks /End /TN AgenticID", "schtasks /Delete /F /TN AgenticID"}; !slices.Equal(*ran, want) {
		t.Fatalf("stop: ran %v", *ran)
	}
	// From the dashboard, inside the SubsRelay the task started: the task goes, the SubsRelay keeps running.
	ran = fakeCommands(t)
	if err := Remove(false); err != nil || slices.Contains(*ran, "schtasks /End /TN AgenticID") {
		t.Fatalf("keep running: %v %v", err, *ran)
	}
}

func TestRemoveMac(t *testing.T) {
	defer func(g string) { goos = g }(goos)
	goos = "darwin"
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // os.UserHomeDir on Windows
	p := filepath.Join(home, "Library", "LaunchAgents", "dev.agenticid.plist")
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte("<plist/>"), 0o644)
	ran := fakeCommands(t)
	if err := Remove(false); err != nil || len(*ran) != 0 {
		t.Fatalf("keep running: %v %v", err, *ran)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("plist still there")
	}
	os.WriteFile(p, []byte("<plist/>"), 0o644)
	if err := Remove(true); err != nil || !slices.Equal(*ran, []string{"launchctl unload " + p}) {
		t.Fatalf("stop: %v %v", err, *ran)
	}
}
