// Package proc prepares the programs SubsRelay starts, and SubsRelay itself
// when it runs in the background.
package proc

import (
	"os/exec"
	"sync/atomic"
)

var hide atomic.Bool

// HideWindows makes the programs started from now on open no console window.
// `agid serve --background` calls it on Windows, where it has no console of
// its own for them to share, so each would otherwise open a window.
func HideWindows() { hide.Store(true) }

// Prepare readies cmd to start: after HideWindows, on Windows, it opens no
// console window. Its output still reaches the pipes SubsRelay reads.
func Prepare(cmd *exec.Cmd) *exec.Cmd {
	if hide.Load() {
		noWindow(cmd)
	}
	return cmd
}
