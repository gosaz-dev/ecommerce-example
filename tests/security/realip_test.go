package security_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gosaz-dev/gosaz/netutil"
	"github.com/gosaz-dev/gosaz/server"
)

// covers: F-security-011
func TestTrustedProxyRealIPResolution(t *testing.T) {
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

	// Trusted peer: X-Forwarded-For and X-Real-IP are honored.
	if err := netutil.SetTrustedProxies([]string{"10.0.0.0/8"}); err != nil {
		t.Fatalf("SetTrustedProxies: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
	req.RemoteAddr = "10.0.0.5:12345"
	req.Header.Set("X-Forwarded-For", "203.0.113.9")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if got := rr.Header().Get("X-Seen-Remote"); got != "203.0.113.9" {
		t.Fatalf("trusted peer XFF: remote=%q want 203.0.113.9", got)
	}

	req2 := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
	req2.RemoteAddr = "10.0.0.5:12345"
	req2.Header.Set("X-Real-IP", "203.0.113.10")
	rr2 := httptest.NewRecorder()
	h.ServeHTTP(rr2, req2)
	if got := rr2.Header().Get("X-Seen-Remote"); got != "203.0.113.10" {
		t.Fatalf("trusted peer X-Real-IP: remote=%q want 203.0.113.10", got)
	}

	// Untrusted peer: forwarded headers are ignored.
	if err := netutil.SetTrustedProxies([]string{"10.0.0.2/32"}); err != nil {
		t.Fatalf("SetTrustedProxies: %v", err)
	}
	req3 := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
	req3.RemoteAddr = "198.51.100.5:54321"
	req3.Header.Set("X-Forwarded-For", "203.0.113.9")
	req3.Header.Set("X-Real-IP", "203.0.113.10")
	rr3 := httptest.NewRecorder()
	h.ServeHTTP(rr3, req3)
	if got := rr3.Header().Get("X-Seen-Remote"); got != "198.51.100.5:54321" {
		t.Fatalf("untrusted peer: remote=%q want original peer addr", got)
	}
}
