//go:build !windows

package proc

import "os/exec"

func noWindow(*exec.Cmd) {}

// Detach does nothing outside Windows: launchd and systemd start SubsRelay
// without a terminal.
func Detach() error { return nil }
