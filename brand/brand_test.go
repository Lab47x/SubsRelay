package brand

import (
	"io/fs"
	"strings"
	"testing"
)

func TestFilesAreEmbedded(t *testing.T) {
	for _, name := range []string{
		"tokens.css",
		"theme.js",
		"fonts.css",
		"mark.svg",
		"wordmark.svg",
		"fonts/dm-sans-latin-standard-normal.woff2",
		"fonts/ibm-plex-mono-latin-400-normal.woff2",
		"fonts/LICENSES.txt",
	} {
		data, err := fs.ReadFile(Files, name)
		if err != nil || len(data) == 0 {
			t.Errorf("%s: %v (%d bytes)", name, err, len(data))
		}
	}
	tokens, _ := fs.ReadFile(Files, "tokens.css")
	for _, want := range []string{"--paper:", "--signal:", `:root[data-theme='dark']`} {
		if !strings.Contains(string(tokens), want) {
			t.Errorf("tokens.css is missing %q", want)
		}
	}
	theme, _ := fs.ReadFile(Files, "theme.js")
	if !strings.Contains(string(theme), "data-theme") {
		t.Error("theme.js does not set data-theme")
	}
}
