package main

import (
	"os"
	"path/filepath"
	"sync"

	"github.com/lab47x/agenticid/internal/config"
)

// serveLogMax is the size at which logs/agid.log is moved to agid.log.1.
const serveLogMax = 10 << 20

// openServeLog opens logs/agid.log in the data folder for `agid serve
// --background`, which has no console to write to.
func openServeLog() (*rotatingLog, error) {
	dir := config.Path("logs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return openRotatingLog(filepath.Join(dir, "agid.log"), serveLogMax)
}

// rotatingLog is a log file that moves itself to <name>.1, replacing the one
// before, and starts again once a write takes it past max bytes. A copy that
// runs for weeks from the logon task keeps at most about two files' worth.
type rotatingLog struct {
	mu   sync.Mutex
	path string
	max  int64
	f    *os.File
	size int64
	next int64 // size at which to move the file next
}

func openRotatingLog(path string, max int64) (*rotatingLog, error) {
	if fi, err := os.Stat(path); err == nil && fi.Size() > max {
		_ = os.Rename(path, path+".1")
	}
	l := &rotatingLog{path: path, max: max}
	return l, l.open()
}

func (l *rotatingLog) open() error {
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	l.f, l.size, l.next = f, fi.Size(), fi.Size()+l.max
	if l.size < l.max {
		l.next = l.max
	}
	return nil
}

func (l *rotatingLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		if err := l.open(); err != nil {
			return 0, err
		}
	}
	n, err := l.f.Write(p)
	l.size += int64(n)
	if err == nil && l.size > l.next {
		l.rotate()
	}
	return n, err
}

// rotate moves the full file aside and opens a new one. If the move fails
// (on Windows, another program may hold the file open), writing goes on in the
// same file and the move is tried again after another max bytes.
func (l *rotatingLog) rotate() {
	l.f.Close()
	l.f = nil
	_ = os.Rename(l.path, l.path+".1")
	_ = l.open() // on failure, the next Write tries again
}

func (l *rotatingLog) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return nil
	}
	err := l.f.Close()
	l.f = nil
	return err
}
