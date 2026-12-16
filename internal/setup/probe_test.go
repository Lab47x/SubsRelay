package setup

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/config"
)

// TestWaitReadyTLS finds a SubsRelay that listens with TLS and a certificate
// the usual check refuses for 127.0.0.1: it is accepted only when it is the
// certificate in tls_cert.
func TestWaitReadyTLS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"status":"ok"}`))
	}))
	defer srv.Close()
	dir := t.TempDir()
	write := func(name string, der []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	otherDER, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	for name, c := range map[string]struct {
		cert string
		want bool
	}{
		"its own certificate":     {write("own.pem", srv.Certificate().Raw), true},
		"another certificate":     {write("other.pem", otherDER), false},
		"no certificate file":     {filepath.Join(dir, "missing.pem"), false},
		"plain http to a TLS one": {"", false},
	} {
		cfg := &config.Config{Listen: srv.Listener.Addr().String(), TLSCert: c.cert}
		if got := WaitReady(ctx, cfg, 0); got != c.want {
			t.Errorf("%s: running %v, want %v", name, got, c.want)
		}
		// The menu's status line asks the same way.
		if got := Running(ctx, cfg); got != c.want {
			t.Errorf("%s: Running %v, want %v", name, got, c.want)
		}
	}
}

func TestRunningRejectsUnrelatedHTTPServer(t *testing.T) {
	for _, response := range []string{"", "<html>hello</html>", `{"status":"down"}`, "{}"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte(response))
		}))
		cfg := &config.Config{Listen: srv.Listener.Addr().String()}
		if Running(context.Background(), cfg) {
			t.Errorf("mistook %q for a running SubsRelay", response)
		}
		srv.Close()
	}
}
