package uninstall

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

const (
	createNoWindow         = 0x08000000
	createNewProcessGroup  = 0x00000200
	createBreakawayFromJob = 0x01000000
)

// RemoveLater starts the hidden PowerShell that deletes files, then the
// empty folders in dirs, once process pid has exited (see laterScript).
func RemoveLater(pid int, files, dirs []string) error {
	enc := encodedCommand(laterScript(pid, files, dirs))
	if len(enc) > maxCommandLine {
		return errors.New("too many files are still in use; delete them by hand once SubsRelay has stopped")
	}
	ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	if os.Getenv("SystemRoot") == "" {
		ps = "powershell.exe"
	}
	start := func(flags uint32) error {
		cmd := exec.Command(ps, "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-EncodedCommand", enc)
		// Not in a folder it may have to delete, such as the data folder.
		cmd.Dir = os.TempDir()
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: flags}
		if err := cmd.Start(); err != nil {
			return err
		}
		return cmd.Process.Release()
	}
	// Out of the logon task's job, if it allows that, so that the helper
	// outlives the SubsRelay the task started.
	flags := uint32(createNoWindow | createNewProcessGroup)
	if err := start(flags | createBreakawayFromJob); err != nil {
		return start(flags)
	}
	return nil
}

// OnPath reports whether dir is on the user's own PATH, where install.ps1
// puts the program's folder.
func OnPath(dir string) bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue("Path")
	if err != nil {
		return false
	}
	_, found := withoutDir(v, dir, expand)
	return found
}

// RemovePathEntry takes dir off the user's own PATH, keeping the value's
// type, so that entries such as %USERPROFILE%\bin still expand, and tells
// open programs that the environment changed.
func RemovePathEntry(dir string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	v, typ, err := k.GetStringValue("Path")
	if err != nil {
		return err
	}
	nv, changed := withoutDir(v, dir, expand)
	if !changed {
		return nil
	}
	if typ == registry.EXPAND_SZ {
		err = k.SetExpandStringValue("Path", nv)
	} else {
		err = k.SetStringValue("Path", nv)
	}
	if err != nil {
		return fmt.Errorf("could not change your PATH: %w", err)
	}
	broadcastEnvironment()
	return nil
}

func expand(s string) string {
	if e, err := registry.ExpandString(s); err == nil {
		return e
	}
	return s
}

// broadcastEnvironment sends WM_SETTINGCHANGE for "Environment", so that new
// terminals opened from Explorer get the new PATH.
func broadcastEnvironment() {
	const hwndBroadcast, wmSettingChange, smtoAbortIfHung = 0xffff, 0x001A, 0x0002
	env, _ := syscall.UTF16PtrFromString("Environment")
	var result uintptr
	_, _, _ = syscall.NewLazyDLL("user32.dll").NewProc("SendMessageTimeoutW").Call(
		hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(env)), smtoAbortIfHung, 5000, uintptr(unsafe.Pointer(&result)))
}
