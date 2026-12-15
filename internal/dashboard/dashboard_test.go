package dashboard

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/lab47x/agenticid/brand"
)

func staticFiles(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := fs.WalkDir(Files, "static", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(Files, path)
		out[path] = string(b)
		return err
	})
	if err != nil || len(out) == 0 {
		t.Fatalf("read static files: %v (%d files)", err, len(out))
	}
	return out
}

var (
	providerColour = regexp.MustCompile(`--p-[a-z0-9-]+:\s*#[0-9a-fA-F]{3,8};`)
	hexColour      = regexp.MustCompile(`(?:^|[^\w&/])(#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3,4}))\b`)
	colourFunc     = regexp.MustCompile(`\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch)\(`)
	varUse         = regexp.MustCompile(`var\((--[a-z0-9-]+)`)
	varDef         = regexp.MustCompile(`(--[a-z0-9-]+)\s*:`)
)

// The dashboard writes no colour of its own: they come from brand/tokens.css. The one exception
// is each provider's own colour (--p-*), used for chart bars and dots.
func TestColoursComeFromTheBrand(t *testing.T) {
	for path, text := range staticFiles(t) {
		text = providerColour.ReplaceAllString(text, "")
		for _, m := range hexColour.FindAllStringSubmatch(text, -1) {
			t.Errorf("%s: raw colour %s; use a token from brand/tokens.css", path, m[1])
		}
		for _, m := range colourFunc.FindAllString(text, -1) {
			t.Errorf("%s: raw colour %s…); use a token from brand/tokens.css", path, m)
		}
	}
}

// The dashboard has a dark theme (brand/theme.js picks it), so it may read only the tokens that have
// a dark value, plus a few that look right in both: --action keeps its fill on purpose, --shadow is a
// faint dark shadow, and the type stacks have no colour.
func TestOnlyTokensWithADarkValue(t *testing.T) {
	tokens, err := fs.ReadFile(brand.Files, "tokens.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(tokens)
	start := strings.Index(css, ":root[data-theme='dark']")
	if start < 0 {
		t.Fatal("tokens.css has no dark set under :root[data-theme='dark']")
	}
	dark := css[start:]
	dark = dark[:strings.Index(dark, "}")]
	allowed := map[string]bool{"--action": true, "--shadow": true, "--sans": true, "--mono": true}
	for _, m := range varDef.FindAllStringSubmatch(dark, -1) {
		allowed[m[1]] = true
	}
	if len(allowed) < 10 {
		t.Fatalf("found only %d tokens with a dark value", len(allowed))
	}
	files := staticFiles(t)
	for _, text := range files {
		for _, m := range varDef.FindAllStringSubmatch(text, -1) {
			allowed[m[1]] = true // the dashboard's own --p-* colours
		}
	}
	for path, text := range files {
		for _, m := range varUse.FindAllStringSubmatch(text, -1) {
			if !allowed[m[1]] {
				t.Errorf("%s: var(%s) has no dark value; use a core token or color-mix of one", path, m[1])
			}
		}
	}
}

func TestPageLoadsTheBrand(t *testing.T) {
	page := staticFiles(t)["static/index.html"]
	for _, want := range []string{
		`<html lang="en">`,
		`<title>SubsRelay</title>`,
		`src="brand/theme.js"`,
		`href="brand/tokens.css"`,
		`href="brand/fonts.css"`,
		`src="brand/mark.svg"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("index.html is missing %s", want)
		}
	}
	if strings.Index(page, `href="brand/tokens.css"`) > strings.Index(page, `href="style.css"`) {
		t.Error("index.html must load brand/tokens.css before style.css")
	}
	// The sidebar's theme button picks the other theme through theme.js.
	if !strings.Contains(page, `<button id="theme"`) || !strings.Contains(staticFiles(t)["static/app.js"], "window.subsrelayTheme.pick(") {
		t.Error("the sidebar needs its theme button, wired to window.subsrelayTheme.pick")
	}
	// theme.js sets the theme before anything paints, so it runs first, from <head>.
	if strings.Index(page, `src="brand/theme.js"`) > strings.Index(page, `<link`) {
		t.Error("index.html must run brand/theme.js before it loads any stylesheet")
	}
	if strings.Contains(page, "AgenticID") {
		t.Error("index.html still shows the old name AgenticID")
	}
	// The brand route serves these names; keep them in step with brand.go.
	for _, name := range []string{"tokens.css", "theme.js", "fonts.css", "mark.svg"} {
		if _, err := fs.Stat(brand.Files, name); err != nil {
			t.Errorf("brand.Files has no %s: %v", name, err)
		}
	}
}
