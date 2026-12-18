package proc

import (
	"os/exec"
	"time"
)

// Tree is a started program and every process it starts in turn. A CLI can
// leave a helper running after it exits or is stopped: Codex starts `git
// ls-remote` in its settings folder, which outlives Codex by up to 15 s, and
// on Windows a running program keeps its folder from being deleted. End
// stops them all.
type Tree struct {
	cmd *exec.Cmd
	sys treeSys
}

// Start starts cmd as the root of a Tree.
func Start(cmd *exec.Cmd) (*Tree, error) {
	t := &Tree{cmd: cmd}
	t.sys.prepare(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	t.sys.started(cmd)
	return t, nil
}

// End stops every process of the tree that is still running, cmd itself
// included. It does not wait for cmd: call cmd.Wait as usual.
func (t *Tree) End() { t.sys.end(t.cmd) }

// Run runs cmd to the end as a Tree, like cmd.Run, then ends whatever it
// left running. A helper that holds cmd's output open delays Run by at most
// a second (unless cmd sets its own WaitDelay).
func Run(cmd *exec.Cmd) error {
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = time.Second
	}
	t, err := Start(cmd)
	if err != nil {
		return err
	}
	err = cmd.Wait()
	t.End()
	return err
}
