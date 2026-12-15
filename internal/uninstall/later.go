package uninstall

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"strings"
	"unicode/utf16"
)

// On Windows a running program can't be deleted, and neither can a file a
// program has open. What is left that way is deleted by a hidden PowerShell
// that waits for SubsRelay to exit and then tries for two minutes. It deletes
// only the files it is given, and folders only once they are empty, so it
// never follows a link out of SubsRelay's folders.

// laterScript is the PowerShell that waits for process pid to exit, then
// deletes files, then the folders in dirs that are empty (dirs are deepest
// first).
func laterScript(pid int, files, dirs []string) string {
	list := func(ps []string) string {
		q := make([]string, len(ps))
		for i, p := range ps {
			q[i] = "'" + psQuote.Replace(p) + "'"
		}
		return "@(" + strings.Join(q, ",") + ")"
	}
	return fmt.Sprintf(`$ErrorActionPreference = 'SilentlyContinue'
Wait-Process -Id %d -Timeout 300
$files = %s
$dirs = %s
for ($i = 0; $i -lt 60; $i++) {
  foreach ($f in $files) { if (Test-Path -LiteralPath $f) { Remove-Item -LiteralPath $f -Force } }
  foreach ($d in $dirs) { if ((Test-Path -LiteralPath $d) -and -not (Get-ChildItem -LiteralPath $d -Force)) { Remove-Item -LiteralPath $d -Force } }
  if (-not ($files + $dirs | Where-Object { Test-Path -LiteralPath $_ })) { break }
  Start-Sleep -Seconds 2
}
`, pid, list(files), list(dirs))
}

// psQuote escapes text for a single-quoted PowerShell string. PowerShell
// takes five characters as a single quote, not only ', so that a name such
// as O’Brien can't end the string; each is doubled, which leaves one. This
// works in every language mode, unlike decoding the paths with .NET calls,
// which Constrained Language Mode refuses.
var psQuote = strings.NewReplacer(
	"'", "''", "\u2018", "\u2018\u2018", "\u2019", "\u2019\u2019", "\u201A", "\u201A\u201A", "\u201B", "\u201B\u201B")

// encodedCommand is script as powershell -EncodedCommand takes it: base64 of
// UTF-16LE, which needs no quoting on a command line.
func encodedCommand(script string) string {
	u := utf16.Encode([]rune(script))
	b := make([]byte, 2*len(u))
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[2*i:], c)
	}
	return base64.StdEncoding.EncodeToString(b)
}

// maxCommandLine is how long a Windows command line may be, less room for
// powershell's own arguments.
const maxCommandLine = 32000
