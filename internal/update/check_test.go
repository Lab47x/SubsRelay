package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCheck(t *testing.T) {
	dir := t.TempDir()
	if c := LoadCheck(dir); c.Latest != "" || !c.Due(time.Now()) {
		t.Fatalf("no file: %+v, want an empty check that is due", c)
	}
	latest := "v1.0.1\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if latest == "" {
			http.Error(w, "down", http.StatusBadGateway)
			return
		}
		w.Write([]byte(latest))
	}))
	defer srv.Close()

	c, err := Refresh(context.Background(), srv.Client(), srv.URL, dir)
	if err != nil || c.Latest != "v1.0.1" || c.Due(time.Now()) {
		t.Fatalf("Refresh = %+v, %v", c, err)
	}
	if got := LoadCheck(dir); got.Latest != "v1.0.1" || got.Checked.IsZero() {
		t.Fatalf("saved check = %+v", got)
	}
	for current, want := range map[string]string{"1.0.0": "1.0.1", "v1.0.0": "1.0.1", "1.0.1": "", "1.1.0": "", "dev": ""} {
		if got := c.Available(current); got != want {
			t.Errorf("Available(%q) = %q, want %q", current, got, want)
		}
	}

	// A failed ask keeps the release found before and isn't due again until tomorrow.
	latest = ""
	c, err = Refresh(context.Background(), srv.Client(), srv.URL, dir)
	if err == nil || c.Latest != "v1.0.1" || c.Due(time.Now()) {
		t.Fatalf("failed Refresh = %+v, %v", c, err)
	}
	if !c.Due(time.Now().Add(CheckEvery)) {
		t.Fatal("a check a day old should be due")
	}

	// A file that doesn't hold a release name is no check at all.
	os.WriteFile(filepath.Join(dir, CheckFile), []byte(`{"latest":"v1.0.1; rm -rf /","checked":"2026-12-15T00:00:00Z"}`), 0o600)
	if got := LoadCheck(dir); got.Latest != "" {
		t.Fatalf("bad file read as %+v", got)
	}
	if Release("dev") || !Release("1.0.0") {
		t.Fatal("Release")
	}
}
