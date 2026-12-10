package setup

import (
	"os"
	"path/filepath"
	"testing"
)

// TestNpmNativeCodex checks that the native codex.exe inside a global npm
// install is found next to the npm folder that holds the codex.cmd shim.
func TestNpmNativeCodex(t *testing.T) {
	for _, tc := range []struct {
		goarch, pkg, triple string
	}{
		{"amd64", "codex-win32-x64", "x86_64-pc-windows-msvc"},
		{"arm64", "codex-win32-arm64", "aarch64-pc-windows-msvc"},
	} {
		npm := t.TempDir()
		if got := npmNativeCodex(npm, tc.goarch); got != "" {
			t.Fatalf("empty npm folder: %q", got)
		}
		exe := filepath.Join(npm, "node_modules", "@openai", "codex", "node_modules", "@openai", tc.pkg,
			"vendor", tc.triple, "bin", "codex.exe")
		os.MkdirAll(filepath.Dir(exe), 0o755)
		os.WriteFile(exe, []byte("MZ"), 0o755)
		if got := npmNativeCodex(npm, tc.goarch); got != exe {
			t.Fatalf("%s: got %q, want %q", tc.goarch, got, exe)
		}
	}
}
