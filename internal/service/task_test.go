package service

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

const testSID = "S-1-5-21-1004336348-1177238915-682003330-1001"

// TestTaskXML checks the logon task: for this user's own logon, as this user
// without extra rights, and with none of the defaults that stop a server.
func TestTaskXML(t *testing.T) {
	bin := `C:\Users\A & B\.local\bin\agid.exe`
	var task struct {
		Trigger struct {
			Enabled bool   `xml:"Enabled"`
			UserID  string `xml:"UserId"`
		} `xml:"Triggers>LogonTrigger"`
		Principal struct {
			UserID    string `xml:"UserId"`
			LogonType string `xml:"LogonType"`
			RunLevel  string `xml:"RunLevel"`
		} `xml:"Principals>Principal"`
		Settings struct {
			Multiple       string `xml:"MultipleInstancesPolicy"`
			NoBattery      bool   `xml:"DisallowStartIfOnBatteries"`
			StopOnBattery  bool   `xml:"StopIfGoingOnBatteries"`
			Limit          string `xml:"ExecutionTimeLimit"`
			Enabled        bool   `xml:"Enabled"`
			RestartOnError struct {
				Count int `xml:"Count"`
			} `xml:"RestartOnFailure"`
		} `xml:"Settings"`
		Command   string `xml:"Actions>Exec>Command"`
		Arguments string `xml:"Actions>Exec>Arguments"`
	}
	d := xml.NewDecoder(strings.NewReader(taskXML(testSID, bin, `D:\A & B\data`)))
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	if err := d.Decode(&task); err != nil {
		t.Fatal(err)
	}
	if !task.Trigger.Enabled || task.Trigger.UserID != testSID || task.Principal.UserID != testSID {
		t.Fatalf("the task is not for this user only: %+v %+v", task.Trigger, task.Principal)
	}
	if task.Principal.LogonType != "InteractiveToken" || task.Principal.RunLevel != "LeastPrivilege" {
		t.Fatalf("principal %+v", task.Principal)
	}
	s := task.Settings
	if s.NoBattery || s.StopOnBattery || s.Limit != "PT0S" || !s.Enabled || s.Multiple != "IgnoreNew" || s.RestartOnError.Count == 0 {
		t.Fatalf("settings %+v", s)
	}
	if task.Command != bin || task.Arguments != `serve --background --data-dir "D:\A & B\data"` {
		t.Fatalf("action %q %q", task.Command, task.Arguments)
	}
}

// TestUTF16File checks the file schtasks /XML reads: UTF-16LE with a byte
// order mark and Windows line ends.
func TestUTF16File(t *testing.T) {
	b := utf16File("a\nü")
	if !bytes.HasPrefix(b, []byte{0xFF, 0xFE}) {
		t.Fatalf("no byte order mark: % x", b[:2])
	}
	u := make([]uint16, (len(b)-2)/2)
	binary.Read(bytes.NewReader(b[2:]), binary.LittleEndian, u)
	if got := string(utf16.Decode(u)); got != "a\r\nü" {
		t.Fatalf("decoded %q", got)
	}
}

// TestTaskXMLEnabled reads whether the task is on from schtasks' XML, in
// UTF-16 or plain text, looking at the task's setting, not the trigger's.
func TestTaskXMLEnabled(t *testing.T) {
	on := taskXML(testSID, `C:\agid.exe`, `C:\data`)
	off := strings.Replace(on, "<AllowStartOnDemand>true</AllowStartOnDemand>\n    <Enabled>true</Enabled>",
		"<AllowStartOnDemand>true</AllowStartOnDemand>\n    <Enabled>false</Enabled>", 1)
	if off == on {
		t.Fatal("test did not switch the task off")
	}
	for name, c := range map[string]struct {
		out  []byte
		want bool
	}{
		"utf-16 on":  {utf16File(on), true},
		"utf-16 off": {utf16File(off), false},
		"text on":    {[]byte(on), true},
		"text off":   {[]byte(off), false},
		"in <Tasks>": {[]byte("<?xml version=\"1.0\" encoding=\"UTF-16\"?>\n<Tasks>\n<!-- \\AgenticID -->\n" +
			strings.SplitN(off, "?>\n", 2)[1] + "</Tasks>\n"), false},
		// schtasks /Create /SC adds an Author before Settings; a name that
		// isn't ASCII must not stop the read.
		"utf-16 José":    {utf16File(withAuthor(off, `PC\José`)), false},
		"utf-16 李雷":      {utf16File(withAuthor(on, `PC\李雷`)), true},
		"utf-8 李雷":       {[]byte(withAuthor(off, `PC\李雷`)), false},
		"code page José": {[]byte(withAuthor(on, "PC\\Jos\xe9")), true},
		"no BOM, utf-16": {utf16File(withAuthor(off, `PC\José`))[2:], false},
	} {
		got, err := taskXMLEnabled(c.out)
		if err != nil || got != c.want {
			t.Errorf("%s: %v %v", name, got, err)
		}
	}
	if _, err := taskXMLEnabled([]byte("ERROR: The system cannot find the file specified.")); err == nil {
		t.Error("an error message read as a task")
	}
}

// withAuthor adds an Author to a task's RegistrationInfo, as tasks made by
// `schtasks /Create /SC` carry one.
func withAuthor(x, author string) string {
	return strings.Replace(x, "<RegistrationInfo>", "<RegistrationInfo>\n    <Author>"+author+"</Author>", 1)
}

func TestLaunchdDisabled(t *testing.T) {
	out := "disabled services = {\n\t\"com.apple.ftpd\" => disabled\n\t\"dev.agenticid\" => disabled\n}\n"
	if !launchdDisabled(out) {
		t.Error("recent macOS: disabled not seen")
	}
	if !launchdDisabled("\t\"dev.agenticid\" => true\n") {
		t.Error("older macOS: true not seen")
	}
	if launchdDisabled("\t\"dev.agenticid\" => enabled\n") || launchdDisabled("\t\"dev.agenticid.other\" => disabled\n") {
		t.Error("enabled, or another label, read as disabled")
	}
}

// TestRestartWindowsKeepsStartAtLogin restarts the logon task. A task that is
// off is switched on for this one start and off again; one that is on, or
// whose XML can't be read, is only ended and run, never switched off.
func TestRestartWindowsKeepsStartAtLogin(t *testing.T) {
	oldGOOS, oldRun, oldEnabled := goos, runCmd, taskEnabled
	t.Cleanup(func() { goos, runCmd, taskEnabled = oldGOOS, oldRun, oldEnabled })
	goos = "windows"
	var calls []string
	runCmd = func(name string, args ...string) error {
		calls = append(calls, strings.Join(args, " "))
		return nil
	}
	const q, end, run = "/Query /TN AgenticID", "/End /TN AgenticID", "/Run /TN AgenticID"
	for name, c := range map[string]struct {
		on   bool
		err  error
		want []string
	}{
		"on":         {true, nil, []string{q, end, run}},
		"off":        {false, nil, []string{q, "/Change /TN AgenticID /ENABLE", end, run, "/Change /TN AgenticID /DISABLE"}},
		"unreadable": {false, errors.New("reading the SubsRelay task: XML syntax error"), []string{q, end, run}},
	} {
		calls = nil
		taskEnabled = func() (bool, error) { return c.on, c.err }
		found, err := Restart()
		if !found || err != nil || !slices.Equal(calls, c.want) {
			t.Errorf("%s: %v %v, ran %q, want %q", name, found, err, calls, c.want)
		}
	}
}
