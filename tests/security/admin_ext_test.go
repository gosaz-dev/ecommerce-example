package security_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gosaz-dev/gosaz/admin"
)

// covers: F-security-002, F-security-003
func TestAdminExtensionAssetTraversalAndNosniff(t *testing.T) {
	site := admin.NewSite("test")
	err := site.RegisterExtension(admin.Extension{
		Name: "orders",
		Assets: fstest.MapFS{
			"index.js": &fstest.MapFile{Data: []byte("console.log('ok');")},
		},
		Version: admin.ExtensionAPIVersion,
	})
	if err != nil {
		t.Fatalf("register extension: %v", err)
	}
	h := site.Handler()

	// Normal asset served with nosniff.
	req := httptest.NewRequest(http.MethodGet, "/ext/orders/index.js", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("asset status=%d", rec.Code)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing nosniff: %v", rec.Header())
	}

	// Traversal attempts return 404 and still include nosniff.
	for _, p := range []string{
		"/ext/orders/../orders/index.js",
		"/ext/orders/../../secret",
		"/ext/orders/%2e%2e/orders/index.js",
		"/ext/orders/styles/%2e%2e/%2e%2e/index.js",
	} {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		req.URL.Path = p
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("traversal %q status=%d want 404", p, rec.Code)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("traversal %q missing nosniff: %v", p, rec.Header())
		}
	}

	// Non-existent also 404 nosniff.
	req = httptest.NewRequest(http.MethodGet, "/ext/orders/missing.js", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing asset status=%d nosniff=%q", rec.Code, rec.Header().Get("X-Content-Type-Options"))
	}
	_ = strings.TrimSpace
}
