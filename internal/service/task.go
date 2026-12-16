package service

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/proc"
)

// The Windows logon task. `schtasks /SC ONLOGON` makes a task for any user's
// logon, which Windows refuses to register without admin rights, and gives it
// defaults that stop a server: not on battery, and not past 72 hours. So the
// task is registered from XML, for the current user's own logon only, as that
// user with no extra rights.

func xmlText(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// taskXML is the task definition for the user with SID sid, running bin.
func taskXML(sid, bin, home string) string {
	// Windows paths cannot contain double quotes. Escape the trailing
	// backslash of a drive root so it cannot quote the closing delimiter.
	args := `serve --background --data-dir "` + home
	if strings.HasSuffix(home, `\`) {
		args += `\`
	}
	args += `"`
	return `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>Starts SubsRelay in the background when you sign in to Windows.</Description>
  </RegistrationInfo>
  <Triggers>
    <LogonTrigger>
      <Enabled>true</Enabled>
      <UserId>` + xmlText(sid) + `</UserId>
    </LogonTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author">
      <UserId>` + xmlText(sid) + `</UserId>
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>LeastPrivilege</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>false</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>
    <IdleSettings>
      <StopOnIdleEnd>false</StopOnIdleEnd>
      <RestartOnIdle>false</RestartOnIdle>
    </IdleSettings>
    <AllowStartOnDemand>true</AllowStartOnDemand>
    <Enabled>true</Enabled>
    <Hidden>false</Hidden>
    <RunOnlyIfIdle>false</RunOnlyIfIdle>
    <WakeToRun>false</WakeToRun>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>7</Priority>
    <RestartOnFailure>
      <Interval>PT1M</Interval>
      <Count>3</Count>
    </RestartOnFailure>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>` + xmlText(bin) + `</Command>
      <Arguments>` + xmlText(args) + `</Arguments>
    </Exec>
  </Actions>
</Task>
`
}

// utf16File is s as schtasks /XML reads it: UTF-16LE with a byte order mark.
func utf16File(s string) []byte {
	var b bytes.Buffer
	b.Write([]byte{0xFF, 0xFE})
	for _, u := range utf16.Encode([]rune(strings.ReplaceAll(s, "\n", "\r\n"))) {
		_ = binary.Write(&b, binary.LittleEndian, u)
	}
	return b.Bytes()
}

// registerTask creates or replaces the logon task for the current user,
// without starting it.
func registerTask(bin string) error {
	home, err := filepath.Abs(config.Home())
	if err != nil {
		return err
	}
	if strings.Contains(home, `"`) {
		return errors.New("invalid data folder")
	}
	u, err := user.Current()
	if err != nil {
		return err
	}
	f, err := os.CreateTemp("", "subsrelay-task-*.xml")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(utf16File(taskXML(u.Uid, bin, home)))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if err := runCmd("schtasks", "/Create", "/F", "/TN", taskName, "/XML", f.Name()); err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "access is denied") {
			return fmt.Errorf("Windows refused to replace the SubsRelay task, probably one made by an earlier "+
				"version with admin rights. Remove it once from a terminal opened with \"Run as administrator\": "+
				"schtasks /Delete /TN %s /F", taskName)
		}
		return err
	}
	return nil
}

// taskEnabled reports whether the logon task exists and is switched on, from
// its XML, which, unlike schtasks' other output, is not translated.
// Tests replace it.
var taskEnabled = func() (bool, error) {
	out, err := proc.Prepare(exec.Command("schtasks", "/Query", "/TN", taskName, "/XML")).Output()
	if err != nil {
		return false, nil // no task
	}
	return taskXMLEnabled(out)
}

// taskXMLEnabled reads Settings/Enabled from a task's XML, as schtasks prints
// it: in UTF-16 or in the console's code page.
func taskXMLEnabled(out []byte) (bool, error) {
	d := xml.NewDecoder(bytes.NewReader(taskText(out)))
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	for {
		tok, err := d.Token()
		if err != nil {
			return false, fmt.Errorf("reading the SubsRelay task: %w", err)
		}
		// The first Settings element is the task's, wrapped in <Tasks> or not.
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "Settings" {
			var st struct {
				Enabled *bool `xml:"Enabled"`
			}
			if err := d.DecodeElement(&st, &se); err != nil {
				return false, fmt.Errorf("reading the SubsRelay task: %w", err)
			}
			return st.Enabled == nil || *st.Enabled, nil
		}
	}
}

// taskText turns schtasks' output into UTF-8. UTF-16 (with a byte order mark,
// or with zero bytes, which text in a code page never has) is decoded, so
// that names such as PC\José or PC\李雷 survive; text in the console's code
// page keeps its ASCII, and other bytes become U+FFFD, which the XML decoder
// accepts.
func taskText(out []byte) []byte {
	if !bytes.HasPrefix(out, []byte{0xFF, 0xFE}) && bytes.IndexByte(out, 0) < 0 {
		return bytes.ToValidUTF8(out, []byte("\uFFFD"))
	}
	out = bytes.TrimPrefix(out, []byte{0xFF, 0xFE})
	u := make([]uint16, len(out)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(out[2*i:])
	}
	return []byte(string(utf16.Decode(u)))
}

// StartsAtLogin reports whether SubsRelay starts in the background when the
// user logs in.
func StartsAtLogin() (bool, error) {
	home, _ := os.UserHomeDir()
	switch goos {
	case "linux":
		// is-enabled exits non-zero for anything but enabled.
		out, _ := exec.Command("systemctl", "--user", "is-enabled", name+".service").Output()
		return strings.TrimSpace(string(out)) == "enabled", nil
	case "darwin":
		if _, err := os.Stat(filepath.Join(home, "Library", "LaunchAgents", label+".plist")); err != nil {
			return false, nil
		}
		out, err := exec.Command("launchctl", "print-disabled", fmt.Sprintf("gui/%d", os.Getuid())).Output()
		if err != nil {
			return false, err
		}
		return !launchdDisabled(string(out)), nil
	case "windows":
		return taskEnabled()
	}
	return false, ErrUnsupported
}

// launchdDisabled reports whether `launchctl print-disabled` lists SubsRelay
// as disabled ("disabled" on recent macOS, "true" on older ones).
func launchdDisabled(out string) bool {
	for _, line := range strings.Split(out, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "=>"); ok && strings.TrimSpace(k) == `"`+label+`"` {
			v = strings.TrimSpace(v)
			return v == "disabled" || v == "true"
		}
	}
	return false
}

// SetStartAtLogin turns starting at login on or off. Either way SubsRelay
// keeps running now: turning it on does not start a second copy, and turning
// it off does not stop this one.
func SetStartAtLogin(on bool) error {
	bin, err := exe()
	if err != nil {
		return err
	}
	switch goos {
	case "linux":
		if !on {
			return runCmd("systemctl", "--user", "disable", name+".service")
		}
		if err := writeUnit(bin); err != nil {
			return err
		}
		if err := runCmd("systemctl", "--user", "daemon-reload"); err != nil {
			return err
		}
		return runCmd("systemctl", "--user", "enable", name+".service")
	case "darwin":
		target := fmt.Sprintf("gui/%d/%s", os.Getuid(), label)
		if !on {
			return runCmd("launchctl", "disable", target)
		}
		if err := writePlist(bin); err != nil {
			return err
		}
		return runCmd("launchctl", "enable", target)
	case "windows":
		if !on {
			// No task, or one already off: nothing to do. A task whose XML
			// can't be read exists (no task gives no error), so it is
			// switched off anyway rather than reported as off.
			if ok, err := taskEnabled(); err == nil && !ok {
				return nil
			}
			return runCmd("schtasks", "/Change", "/TN", taskName, "/DISABLE")
		}
		return registerTask(bin)
	}
	return ErrUnsupported
}

// ErrUnsupported is starting at login on a system SubsRelay cannot set it up on.
var ErrUnsupported = errors.New("starting at login is not supported on this system")
