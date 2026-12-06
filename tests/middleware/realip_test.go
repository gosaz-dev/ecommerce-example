package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gosaz-dev/gosaz/netutil"
	"github.com/gosaz-dev/gosaz/server"
)

// covers: F-middleware-001
func TestRealIPHonorsForwardedHeadersOnlyFromTrustedProxies(t *testing.T) {
	// Global trusted-proxy state; restore and do not run in parallel.
	orig := netutil.TrustedProxies()
	t.Cleanup(func() {
		entries := make([]string, 0, len(orig))
		for _, p := range orig {
			entries = append(entries, p.String())
		}
		_ = netutil.SetTrustedProxies(entries)
	})

	h := server.RealIP(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Seen-Remote", r.RemoteAddr)
		w.WriteHeader(http.StatusOK)
	}))

	// Trusted proxy: forwarded client IP is used.
	if err := netutil.SetTrustedProxies([]string{"10.0.0.1/32"}); err != nil {
		t.Fatalf("SetTrustedProxies: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
	req.RemoteAddr = "10.0.0.1:12345"
	req.Header.Set("X-Forwarded-For", "203.0.113.9")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if got := rr.Header().Get("X-Seen-Remote"); got != "203.0.113.9" {
		t.Fatalf("trusted proxy remote = %q, want forwarded client ip", got)
	}

	// Untrusted peer: forwarded headers are ignored.
	if err := netutil.SetTrustedProxies([]string{"10.0.0.2/32"}); err != nil {
		t.Fatalf("SetTrustedProxies: %v", err)
	}
	req2 := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
	req2.RemoteAddr = "198.51.100.5:54321"
	req2.Header.Set("X-Forwarded-For", "203.0.113.9")
	req2.Header.Set("X-Real-IP", "203.0.113.10")
	rr2 := httptest.NewRecorder()
	h.ServeHTTP(rr2, req2)
	if got := rr2.Header().Get("X-Seen-Remote"); got != "198.51.100.5:54321" {
		t.Fatalf("untrusted peer remote = %q, want original peer addr (headers ignored)", got)
	}
}
