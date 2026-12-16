package uninstall

import (
	"syscall"
	"testing"
)

// hold keeps p open until the test ends, without FILE_SHARE_DELETE, so
// Windows refuses to delete it, as it does a running program or an open log.
func hold(t *testing.T, p string) {
	t.Helper()
	name, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.CloseHandle(h) })
}
