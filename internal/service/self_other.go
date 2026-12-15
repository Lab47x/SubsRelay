//go:build !windows

package service

import "errors"

// startTaskHelper is Windows only.
func startTaskHelper(int, bool, string) error {
	return errors.New("the logon task is Windows only")
}
