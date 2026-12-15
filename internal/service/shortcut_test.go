package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShortcut(t *testing.T) {
	defer func(g string) { goos = g }(goos)
	dir := t.TempDir()
	t.Setenv("APPDATA", filepath.Join(dir, "AppData"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(dir, "share"))
	for _, c := range []struct{ goos, file, want string }{
		{"windows", filepath.Join(dir, "AppData", "Microsoft", "Windows", "Start Menu", "Programs", "SubsRelay dashboard.url"),
			"[InternetShortcut]\r\nURL=http://127.0.0.1:8787/dashboard/\r\n"},
		{"linux", filepath.Join(dir, "share", "applications", "subsrelay-dashboard.desktop"),
			"Exec=xdg-open http://127.0.0.1:8787/dashboard/\n"},
	} {
		goos = c.goos
		p, err := AddShortcut("http://127.0.0.1:8787/dashboard/")
		if err != nil || p != c.file {
			t.Fatalf("%s: AddShortcut = %q, %v", c.goos, p, err)
		}
		b, _ := os.ReadFile(p)
		if !strings.Contains(string(b), c.want) {
			t.Fatalf("%s shortcut:\n%s", c.goos, b)
		}
		if err := RemoveShortcut(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s: shortcut still there", c.goos)
		}
		if err := RemoveShortcut(); err != nil {
			t.Fatalf("%s: removing it again: %v", c.goos, err)
		}
	}
	goos = "darwin"
	if p, err := AddShortcut("http://127.0.0.1:8787/dashboard/"); p != "" || err != nil {
		t.Fatalf("macOS: %q, %v", p, err)
	}
}
