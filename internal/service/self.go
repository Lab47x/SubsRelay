package service

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"unicode/utf16"
)

// RestartSelf has the background service start SubsRelay again, on the
// program now on disk, once this process exits: the dashboard's Update now
// installs a release and then stops SubsRelay. It reports false, and does
// nothing, when this process isn't the background service's, as when it
// runs in a terminal, where nothing would start it again.
//
// background is whether this is `agid serve --background`, as the Windows
// logon task runs it; addr is the host and port SubsRelay listens on, which
// tells, on Windows, when the new one has started.
//
//	Linux:   systemd restarts the unit, stopping this process first.
//	macOS:   launchd starts the agent again when it exits (KeepAlive).
//	Windows: a hidden PowerShell waits for this process to exit, then runs
//	         the logon task, which runs one copy at a time.
func RestartSelf(background bool, addr string) (bool, error) {
	switch goos {
	case "linux":
		b, _ := os.ReadFile(cgroupFile)
		if !inUnit(string(b)) {
			return false, nil
		}
		// --no-block: the restart stops this process, which is the one asking.
		return true, runCmd("systemctl", "--user", "restart", "--no-block", name+".service")
	case "darwin":
		// launchd names the job it started in XPC_SERVICE_NAME.
		return os.Getenv("XPC_SERVICE_NAME") == label, nil
	case "windows":
		if !background || runCmd("schtasks", "/Query", "/TN", taskName) != nil {
			return false, nil
		}
		// A task switched off (start at login turned off) won't run: the
		// helper allows it for this one start. Only when it is known to be
		// off, as in Restart.
		on, err := taskEnabled()
		return true, runTaskAfter(os.Getpid(), err == nil && !on, addr)
	}
	return false, nil
}

// cgroupFile names this process's control groups on Linux; tests replace it.
var cgroupFile = "/proc/self/cgroup"

// runTaskAfter starts the hidden PowerShell of runTaskScript, which runs the
// logon task once process pid has exited (Windows only); tests replace it.
var runTaskAfter = startTaskHelper

// inUnit reports whether /proc/self/cgroup (given as text) places this
// process in SubsRelay's systemd unit.
func inUnit(cgroup string) bool {
	for _, line := range strings.Split(cgroup, "\n") {
		// "0::/user.slice/user-1000.slice/user@1000.service/app.slice/agenticid.service"
		_, path, ok := strings.Cut(line, "::")
		if !ok {
			if i := strings.LastIndex(line, ":"); i >= 0 {
				path, ok = line[i+1:], true // cgroup v1: "1:name=systemd:/…"
			}
		}
		if ok && strings.HasSuffix(strings.TrimSpace(path), "/"+name+".service") {
			return true
		}
	}
	return false
}

// runTaskScript is the PowerShell that starts the logon task once process
// pid has exited, and again every 10 seconds while nothing answers at
// host:port, as when the start came while Windows still counted the old one
// as running. With enable, it switches the task on for each start and off
// again.
//
// Each check waits at most half a second for the port: on Windows a connect
// to a closed port takes about 2 seconds to be refused, which would stretch
// the 10 seconds to almost a minute. A round also ends after 20 checks, so
// the helper still exits after about a minute where PowerShell refuses
// .NET types (Constrained Language Mode on locked-down PCs).
func runTaskScript(pid int, enable bool, host, port string) string {
	run := "schtasks /Run /TN " + taskName + " | Out-Null"
	if enable {
		run = "schtasks /Change /TN " + taskName + " /ENABLE | Out-Null\n  " + run +
			"\n  schtasks /Change /TN " + taskName + " /DISABLE | Out-Null"
	}
	return fmt.Sprintf(`$ErrorActionPreference = 'SilentlyContinue'
Wait-Process -Id %d -Timeout 120
for ($i = 0; $i -lt 6; $i++) {
  %s
  $end = (Get-Date).AddSeconds(10)
  for ($j = 0; $j -lt 20 -and (Get-Date) -lt $end; $j++) {
    Start-Sleep -Milliseconds 500
    $c = New-Object System.Net.Sockets.TcpClient
    try { if ($c.ConnectAsync('%s', %s).Wait(500) -and $c.Connected) { exit 0 } } catch {} finally { if ($c) { $c.Close() } }
  }
}
`, pid, run, strings.ReplaceAll(host, "'", "''"), port)
}

// encodedCommand is script as powershell -EncodedCommand takes it: base64 of
// UTF-16LE, which needs no quoting on a command line.
func encodedCommand(script string) string {
	u := utf16.Encode([]rune(script))
	b := make([]byte, 2*len(u))
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[2*i:], c)
	}
	return base64.StdEncoding.EncodeToString(b)
}

// helperArgs is the hidden PowerShell's command line for runTaskScript, for
// SubsRelay listening at addr.
func helperArgs(pid int, enable bool, addr string) ([]string, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	if _, err := strconv.ParseUint(port, 10, 16); err != nil {
		return nil, fmt.Errorf("port %q: %w", port, err)
	}
	return []string{"-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden",
		"-EncodedCommand", encodedCommand(runTaskScript(pid, enable, host, port))}, nil
}
