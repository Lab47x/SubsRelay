//go:build !windows

package proc

import (
	"os/exec"
	"syscall"
)

// treeSys puts the tree in a process group of its own, led by cmd.
type treeSys struct{}

func (treeSys) prepare(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}

func (treeSys) started(*exec.Cmd) {}

func (treeSys) end(cmd *exec.Cmd) {
	// The group keeps cmd's id while any member runs, even after cmd exits.
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	_ = cmd.Process.Kill()
}
