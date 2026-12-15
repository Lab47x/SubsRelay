//go:build !windows

package uninstall

// Outside Windows a running program and open files can be deleted, and the
// installer changes no PATH, so there is nothing to do later or to undo.

// RemoveLater is nil: nothing waits for SubsRelay to exit.
var RemoveLater func(pid int, files, dirs []string) error

// OnPath reports false: install.sh changes no PATH.
func OnPath(string) bool { return false }

// RemovePathEntry is nil: there is no PATH entry to remove.
var RemovePathEntry func(dir string) error
