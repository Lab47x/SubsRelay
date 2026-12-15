package service

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

// TestInUnit tells SubsRelay's systemd unit from a terminal on Linux.
func TestInUnit(t *testing.T) {
	for cg, want := range map[string]bool{
		"0::/user.slice/user-1000.slice/user@1000.service/app.slice/agenticid.service\n":                        true,
		"0::/user.slice/user-1000.slice/user@1000.service/agenticid.service":                                    true,
		"12:pids:/user.slice\n1:name=systemd:/user.slice/user-1000.slice/user@1000.service/agenticid.service\n": true,
		"0::/user.slice/user-1000.slice/session-3.scope\n":                                                      false,
		"0::/user.slice/user-1000.slice/user@1000.service/app.slice/not-agenticid.service.d\n":                  false,
		"0::/user.slice/user-1000.slice/user@1000.service/app.slice/myagenticid.service\n":                      false,
		"": false,
	} {
		if got := inUnit(cg); got != want {
			t.Errorf("inUnit(%q) = %v, want %v", cg, got, want)
		}
	}
}

// decode is the script in an -EncodedCommand argument.
func decode(t *testing.T, enc string) string {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(enc)
	if err != nil || len(b)%2 != 0 {
		t.Fatalf("not base64 UTF-16: %v", err)
	}
	u := make([]uint16, len(b)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(b[2*i:])
	}
	return string(utf16.Decode(u))
}

// TestRunTaskScript checks the Windows helper: it waits for SubsRelay to
// exit, then runs the task, again while nothing answers, and switches a task
// that was off back off after each start.
func TestRunTaskScript(t *testing.T) {
	args, err := helperArgs(4242, false, "127.0.0.1:8787")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(args[:4], []string{"-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden"}) || args[4] != "-EncodedCommand" {
		t.Fatalf("args = %q", args)
	}
	s := decode(t, args[5])
	wait, run := strings.Index(s, "Wait-Process -Id 4242 "), strings.Index(s, "schtasks /Run /TN AgenticID")
	if wait < 0 || run < wait || !strings.Contains(s, "$c.ConnectAsync('127.0.0.1', 8787).Wait(500)") || strings.Contains(s, "/ENABLE") {
		t.Fatalf("script:\n%s", s)
	}
	// A round ends after 10 seconds, and after 20 checks even where the
	// clock or the connection can't be made.
	if !strings.Contains(s, "$end = (Get-Date).AddSeconds(10)") || !strings.Contains(s, "$j -lt 20 -and (Get-Date) -lt $end") ||
		!strings.Contains(s, "$i -lt 6;") || !strings.Contains(s, "if ($c) { $c.Close() }") {
		t.Fatalf("script rounds:\n%s", s)
	}

	args, _ = helperArgs(7, true, "[::1]:9000")
	s = decode(t, args[5])
	on, off := strings.Index(s, "/ENABLE"), strings.Index(s, "/DISABLE")
	if run = strings.Index(s, "/Run"); on < 0 || !(on < run && run < off) || !strings.Contains(s, "ConnectAsync('::1', 9000)") {
		t.Fatalf("script for a task that is off:\n%s", s)
	}
	// A quote in the host can't end the PowerShell string.
	if s := runTaskScript(1, false, "a'b", "1"); !strings.Contains(s, "ConnectAsync('a''b', 1)") {
		t.Fatalf("quoting:\n%s", s)
	}
	for _, bad := range []string{"127.0.0.1", "127.0.0.1:http", "127.0.0.1:70000", "h:1;calc"} {
		if _, err := helperArgs(1, false, bad); err == nil {
			t.Errorf("helperArgs(%q) took it", bad)
		}
	}
}

// TestRestartSelf restarts SubsRelay only where its background service will
// start it again: never from a terminal.
func TestRestartSelf(t *testing.T) {
	oldGOOS, oldRun, oldEnabled, oldAfter, oldCgroup := goos, runCmd, taskEnabled, runTaskAfter, cgroupFile
	t.Cleanup(func() {
		goos, runCmd, taskEnabled, runTaskAfter, cgroupFile = oldGOOS, oldRun, oldEnabled, oldAfter, oldCgroup
	})
	var ran []string
	task := true
	runCmd = func(name string, args ...string) error {
		ran = append(ran, name+" "+strings.Join(args, " "))
		if name == "schtasks" && args[0] == "/Query" && !task {
			return errors.New("no task")
		}
		return nil
	}
	type helper struct {
		pid    int
		enable bool
		addr   string
	}
	var helpers []helper
	runTaskAfter = func(pid int, enable bool, addr string) error {
		helpers = append(helpers, helper{pid, enable, addr})
		return nil
	}

	// Linux: only inside SubsRelay's unit, which systemd restarts without
	// waiting for it to stop.
	goos = "linux"
	cg := filepath.Join(t.TempDir(), "cgroup")
	cgroupFile = cg
	os.WriteFile(cg, []byte("0::/user.slice/user-1000.slice/session-2.scope\n"), 0o600)
	if ok, err := RestartSelf(false, "127.0.0.1:8787"); ok || err != nil || len(ran) != 0 {
		t.Fatalf("linux terminal: %v %v %q", ok, err, ran)
	}
	os.WriteFile(cg, []byte("0::/user.slice/user-1000.slice/user@1000.service/app.slice/agenticid.service\n"), 0o600)
	if ok, err := RestartSelf(false, "127.0.0.1:8787"); !ok || err != nil || !slices.Equal(ran, []string{"systemctl --user restart --no-block agenticid.service"}) {
		t.Fatalf("linux unit: %v %v %q", ok, err, ran)
	}

	// macOS: launchd's own job, which KeepAlive starts again.
	goos, ran = "darwin", nil
	t.Setenv("XPC_SERVICE_NAME", "0")
	if ok, err := RestartSelf(false, "127.0.0.1:8787"); ok || err != nil {
		t.Fatalf("mac terminal: %v %v", ok, err)
	}
	t.Setenv("XPC_SERVICE_NAME", "dev.agenticid")
	if ok, err := RestartSelf(false, "127.0.0.1:8787"); !ok || err != nil || len(ran) != 0 {
		t.Fatalf("mac launchd: %v %v %q", ok, err, ran)
	}

	// Windows: the logon task's `serve --background`, by the helper.
	goos = "windows"
	if ok, err := RestartSelf(false, "127.0.0.1:8787"); ok || err != nil || len(helpers) != 0 {
		t.Fatalf("windows terminal: %v %v %v", ok, err, helpers)
	}
	task = false
	if ok, err := RestartSelf(true, "127.0.0.1:8787"); ok || err != nil || len(helpers) != 0 {
		t.Fatalf("windows without the task: %v %v %v", ok, err, helpers)
	}
	task = true
	for _, c := range []struct {
		on     bool
		err    error
		enable bool
	}{{true, nil, false}, {false, nil, true}, {false, errors.New("unreadable"), false}} {
		helpers = nil
		taskEnabled = func() (bool, error) { return c.on, c.err }
		ok, err := RestartSelf(true, "127.0.0.1:8787")
		if want := (helper{os.Getpid(), c.enable, "127.0.0.1:8787"}); !ok || err != nil || len(helpers) != 1 || helpers[0] != want {
			t.Fatalf("windows task on=%v err=%v: %v %v %v", c.on, c.err, ok, err, helpers)
		}
	}
}
