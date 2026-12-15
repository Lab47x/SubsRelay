package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/update"
)

// TestUpdateNow checks the dashboard's Update now: it installs only a newer
// release, and asks SubsRelay to stop only once the background service will
// start it again on the new program.
func TestUpdateNow(t *testing.T) {
	oldVersion, oldLatest, oldInstall, oldRestart := version, latestRelease, installRelease, restartSelf
	t.Cleanup(func() {
		version, latestRelease, installRelease, restartSelf = oldVersion, oldLatest, oldInstall, oldRestart
	})
	home := t.TempDir()
	t.Setenv("AGID_HOME", home)
	version = "1.0.0"

	var (
		latest     = "v1.0.1"
		latestErr  error
		installed  []string
		installErr error
		restarts   []string
		restartOK  = true
		restartErr error
	)
	latestRelease = func(context.Context, *http.Client, string) (string, error) { return latest, latestErr }
	installRelease = func(_ context.Context, _ *http.Client, _, tag, _, _, exe string) error {
		if exe == "" {
			t.Error("no program to replace")
		}
		installed = append(installed, tag)
		return installErr
	}
	restartSelf = func(background bool, addr string) (bool, error) {
		restarts = append(restarts, addr)
		return restartOK, restartErr
	}
	cfg := config.Default()
	cfg.Listen = "0.0.0.0:9000"
	stopped := false
	stop := func() { stopped = true }
	run := func() (string, bool, error) {
		installed, restarts, stopped = nil, nil, false
		u, err := updateNow(context.Background(), cfg, true, stop)
		if u.Restart != nil {
			u.Restart()
		}
		return u.Version, stopped, err
	}

	// The background service: installed, then restarted.
	if v, stopped, err := run(); v != "1.0.1" || !stopped || err != nil || len(installed) != 1 || installed[0] != "v1.0.1" ||
		len(restarts) != 1 || restarts[0] != "127.0.0.1:9000" {
		t.Fatalf("update: %q %v %v installed %v restarts %v", v, stopped, err, installed, restarts)
	}
	if c := update.LoadCheck(home); c.Latest != "v1.0.1" {
		t.Fatalf("saved check: %+v", c)
	}

	// A terminal: installed, and left running for the user to restart.
	restartOK = false
	if v, stopped, err := run(); v != "1.0.1" || stopped || err != nil || len(installed) != 1 {
		t.Fatalf("terminal: %q %v %v %v", v, stopped, err, installed)
	}

	// A restart that couldn't be set up says the release is installed.
	restartOK, restartErr = true, errors.New("schtasks: access denied")
	if _, stopped, err := run(); stopped || err == nil || !strings.Contains(err.Error(), "1.0.1 is installed") || !strings.Contains(err.Error(), "agid service restart") {
		t.Fatalf("failed restart: %v %v", stopped, err)
	}
	restartErr = nil

	// Nothing is installed when the download fails, when no newer release is
	// out, or when the release can't be found.
	installErr = errors.New("checksum mismatch for agid_linux_amd64.tar.gz, so nothing was installed")
	if _, stopped, err := run(); stopped || !errors.Is(err, installErr) || len(restarts) != 0 {
		t.Fatalf("bad download: %v %v %v", stopped, err, restarts)
	}
	installErr = nil
	latest = "v1.0.0"
	if _, stopped, err := run(); stopped || err == nil || !strings.Contains(err.Error(), "1.0.0 is the newest release") || len(installed) != 0 {
		t.Fatalf("up to date: %v %v %v", stopped, err, installed)
	}
	latestErr = errors.New("could not find the latest SubsRelay release")
	if _, _, err := run(); !errors.Is(err, latestErr) || len(installed) != 0 {
		t.Fatalf("offline: %v %v", err, installed)
	}
}
