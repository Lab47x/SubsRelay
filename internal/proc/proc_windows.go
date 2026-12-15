package proc

import (
	"os/exec"
	"syscall"
)

// createNoWindow is CREATE_NO_WINDOW: the program gets a console with no window.
const createNoWindow = 0x08000000

func noWindow(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= createNoWindow
	cmd.SysProcAttr.HideWindow = true
}

// Detach closes this process's console window, if it has one: the logon task
// starts `agid serve --background` with a console, which would otherwise stay
// open, and closing it would stop SubsRelay.
func Detach() error {
	r, _, err := syscall.NewLazyDLL("kernel32.dll").NewProc("FreeConsole").Call()
	if r == 0 {
		return err
	}
	return nil
}
