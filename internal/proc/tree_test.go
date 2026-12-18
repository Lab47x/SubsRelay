package proc

import (
	"bytes"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// leftover starts a program that starts a long-running helper, prints the
// helper's process id and exits, as Codex leaves `git ls-remote` behind.
func leftover(t *testing.T) *exec.Cmd {
	if runtime.GOOS == "windows" {
		if _, err := exec.LookPath("powershell"); err != nil {
			t.Skip("no powershell")
		}
		return exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
			"(Start-Process ping -ArgumentList '-n','60','127.0.0.1' -WindowStyle Hidden -PassThru).Id")
	}
	return exec.Command("sh", "-c", "sleep 60 >/dev/null 2>&1 & echo $!")
}

func helperPID(t *testing.T, out []byte) int {
	pid, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatalf("helper id %q: %v", out, err)
	}
	return pid
}

func waitGone(t *testing.T, pid int) {
	deadline := time.Now().Add(5 * time.Second)
	for running(pid) {
		if time.Now().After(deadline) {
			t.Fatalf("helper %d still runs after End", pid)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// TestRunEndsLeftovers: Run ends the helpers a program leaves running.
func TestRunEndsLeftovers(t *testing.T) {
	cmd := leftover(t)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := Run(cmd); err != nil {
		t.Fatal(err)
	}
	waitGone(t, helperPID(t, out.Bytes()))
}

// TestEndStopsRunningTree: End stops a program and its helpers while they
// run, as the Codex probe does when it is done.
func TestEndStopsRunningTree(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("covered by TestRunEndsLeftovers")
	}
	cmd := exec.Command("sh", "-c", "sleep 60 >/dev/null 2>&1 & echo $!; sleep 60")
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	tree, err := Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	line := make([]byte, 32)
	n, _ := out.Read(line)
	pid := helperPID(t, line[:n])
	tree.End()
	if err := cmd.Wait(); err == nil {
		t.Fatal("the program was not stopped")
	}
	waitGone(t, pid)
}
