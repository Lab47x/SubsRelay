package proc

import (
	"errors"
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
// left running, and returns cmd's own result. A helper that holds cmd's
// output open delays Run by at most a second (unless cmd sets its own
// WaitDelay); what cmd wrote before it exited has been read by then.
func Run(cmd *exec.Cmd) error {
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = time.Second
	}
	t, err := Start(cmd)
	if err != nil {
		return err
	}
	err = cmd.Wait()
	if errors.Is(err, exec.ErrWaitDelay) {
		// cmd exited 0; only a helper still held its output open.
		err = nil
	}
	t.End()
	return err
}
