package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestDashboardSessionLength: a dashboard only this computer can reach keeps
// its sign-in for 30 days; one other computers can reach, 12 hours.
func TestDashboardSessionLength(t *testing.T) {
	e := newEnv(t, nil)
	e.store.AddLoginToken("tok-len", time.Minute)
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := c.Get(e.ts.URL + "/dashboard/login?token=tok-len")
	if err != nil {
		t.Fatal(err)
	}
	var cookie *http.Cookie
	for _, ck := range r.Cookies() {
		if ck.Name == adminCookie {
			cookie = ck
		}
	}
	if cookie == nil || cookie.MaxAge != int(localTTL.Seconds()) {
		t.Fatalf("loopback sign-in cookie %+v, want max age %v", cookie, localTTL)
	}
	// Through a proxy or tunnel on this computer, which says so in a
	// forwarding header, the sign-in lasts 12 hours, and isn't renewed.
	e.store.AddLoginToken("tok-proxy", time.Minute)
	req, _ := http.NewRequest("GET", e.ts.URL+"/dashboard/login?token=tok-proxy", nil)
	req.Header.Set("X-Forwarded-For", "192.168.1.30")
	if r, err = c.Do(req); err != nil {
		t.Fatal(err)
	}
	cookie = nil
	for _, ck := range r.Cookies() {
		if ck.Name == adminCookie {
			cookie = ck
		}
	}
	if cookie == nil || cookie.MaxAge != int(adminTTL.Seconds()) {
		t.Fatalf("proxied sign-in cookie %+v, want max age %v", cookie, adminTTL)
	}

	plain := httptest.NewRequest("GET", "/dashboard/api/overview", nil)
	for listen, want := range map[string]time.Duration{"127.0.0.1:8787": localTTL, "[::1]:8787": localTTL,
		"localhost:8787": localTTL, "0.0.0.0:8787": adminTTL, "192.168.1.20:8787": adminTTL} {
		e.srv.Cfg.Listen = listen
		if got := e.srv.sessionTTL(plain); got != want {
			t.Errorf("listen %s: %v, want %v", listen, got, want)
		}
	}
	e.srv.Cfg.Listen = "127.0.0.1:8787"
	for _, h := range []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Real-Ip"} {
		r := httptest.NewRequest("GET", "/dashboard/api/overview", nil)
		r.Header.Set(h, "for=192.168.1.30")
		if got := e.srv.sessionTTL(r); got != adminTTL {
			t.Errorf("%s: %v, want %v", h, got, adminTTL)
		}
	}
}
