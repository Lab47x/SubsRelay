//go:build !windows

package uninstall

import "testing"

// hold does nothing here: the test's read-only folders already stop the
// deletions, as files in use do on Windows.
func hold(*testing.T, string) {}
