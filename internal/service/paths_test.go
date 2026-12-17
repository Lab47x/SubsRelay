package service

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackgroundPaths(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE"} {
		t.Setenv(key, home)
	}
	data := filepath.Join(home, "My data & logs 50%")
	t.Setenv("AGID_HOME", data)
	bin := filepath.Join(home, "A & B", "agid")
	if err := writePlist(bin); err != nil {
		t.Fatal(err)
	}
	path, err := plistPath()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var plist struct {
		Values []string `xml:"dict>dict>string"`
	}
	if err := xml.Unmarshal(b, &plist); err != nil {
		t.Fatal(err)
	}
	if len(plist.Values) < 1 || plist.Values[0] != data {
		t.Fatalf("unexpected plist %v", plist)
	}
	if err := writeUnit(bin); err != nil {
		t.Fatal(err)
	}
	unit, err := os.ReadFile(filepath.Join(home, ".config", "systemd", "user", name+".service"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(unit), `ExecStart="`) || !strings.Contains(string(unit), `Environment="AGID_HOME=`) || !strings.Contains(string(unit), `My data & logs 50%%"`) {
		t.Fatal("unquoted unit paths")
	}
}
