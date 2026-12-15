package service

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

const (
	createNoWindow         = 0x08000000
	createNewProcessGroup  = 0x00000200
	createBreakawayFromJob = 0x01000000
)

// startTaskHelper starts the hidden PowerShell of runTaskScript.
func startTaskHelper(pid int, enable bool, addr string) error {
	args, err := helperArgs(pid, enable, addr)
	if err != nil {
		return err
	}
	ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	if os.Getenv("SystemRoot") == "" {
		ps = "powershell.exe"
	}
	start := func(flags uint32) error {
		cmd := exec.Command(ps, args...)
		cmd.Dir = os.TempDir()
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: flags}
		if err := cmd.Start(); err != nil {
			return err
		}
		return cmd.Process.Release()
	}
	// Out of the logon task's job, if it allows that, so that Windows
	// doesn't count the helper as the task still running.
	flags := uint32(createNoWindow | createNewProcessGroup)
	if err := start(flags | createBreakawayFromJob); err != nil {
		return start(flags)
	}
	return nil
}
