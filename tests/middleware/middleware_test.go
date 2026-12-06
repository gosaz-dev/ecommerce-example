package middleware_test

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	idmw "github.com/gosaz-dev/gosaz/identity/middleware"
	"github.com/gosaz-dev/gosaz/server"
)

// covers: F-middleware-010, F-middleware-003
func TestCompressMiddleware(t *testing.T) {
	r := server.NewRouter()
	r.Use(server.Compress(5))
	r.Get("/big", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.Write([]byte(strings.Repeat("hello world ", 200)))
	})

	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/big", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if ce := resp.Header.Get("Content-Encoding"); ce != "gzip" {
		t.Fatalf("content-encoding = %q, want gzip", ce)
	}
	zr, err := gzip.NewReader(resp.Body)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	defer zr.Close()
	b, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("read gzip: %v", err)
	}
	if !strings.Contains(string(b), "hello world hello world") {
		t.Fatalf("decompressed body unexpected: %q", string(b[:40]))
	}
}

// covers: F-middleware-012, F-middleware-003
func TestRecovererMiddleware(t *testing.T) {
	r := server.NewRouter()
	r.Use(server.Recoverer)
	r.Get("/panic", func(w http.ResponseWriter, req *http.Request) {
		panic("boom")
	})

	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)

	resp, err := http.Get(srv.URL + "/panic")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	// Recoverer prevents process crash; response is 500-ish (chi Recoverer gives 500 or empty).
	if resp.StatusCode != http.StatusInternalServerError && resp.StatusCode != http.StatusOK {
		// chi's Recoverer returns 500 with no body by default; accept 500.
		t.Fatalf("status = %d, want 500", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", resp.StatusCode)
	}
}

// covers: F-middleware-012, F-middleware-003
func TestTimeoutMiddleware(t *testing.T) {
	r := server.NewRouter()
	r.Use(server.Timeout(50 * time.Millisecond))
	r.Get("/slow", func(w http.ResponseWriter, req *http.Request) {
		select {
		case <-time.After(500 * time.Millisecond):
			w.Write([]byte("late"))
		case <-req.Context().Done():
			return
		}
	})

	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)

	resp, err := http.Get(srv.URL + "/slow")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable && resp.StatusCode != http.StatusGatewayTimeout {
		// chi Timeout returns 503.
		t.Fatalf("status = %d, want 503/504 timeout response", resp.StatusCode)
	}
}

// covers: F-middleware-013
func TestStripSlashesMiddleware(t *testing.T) {
	r := server.NewRouter()
	r.Use(server.StripSlashes)
	r.Get("/hello", func(w http.ResponseWriter, req *http.Request) {
		w.Write([]byte("ok"))
	})
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)

	resp, err := http.Get(srv.URL + "/hello/")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || string(b) != "ok" {
		t.Fatalf("status=%d body=%q", resp.StatusCode, string(b))
	}
}

// covers: F-middleware-013
func TestRedirectSlashesMiddleware(t *testing.T) {
	r := server.NewRouter()
	r.Use(server.RedirectSlashes)
	r.Get("/hello", func(w http.ResponseWriter, req *http.Request) {
		w.Write([]byte("ok"))
	})
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)

	client := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	resp, err := client.Get(srv.URL + "/hello/")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusMovedPermanently && resp.StatusCode != http.StatusFound && resp.StatusCode != 301 {
		t.Fatalf("status = %d, want redirect", resp.StatusCode)
	}
	loc := resp.Header.Get("Location")
	if !strings.HasSuffix(loc, "/hello") {
		t.Fatalf("location = %q, want suffix /hello", loc)
	}
}

// covers: F-middleware-016
func TestRequirePermissionAllowsSuperuserDeniesNormalUser(t *testing.T) {
	app := harness.New(t)
	adminToken := app.Login(t, harness.AdminUsername, harness.AdminPassword)
	aliceToken := app.Login(t, harness.AliceUsername, harness.AlicePassword)

	mw := idmw.NewAuthenticationMiddlewareWithPermissionService(
		app.Identity.BackendRegistry,
		app.Identity.SessionRepo,
		app.Identity.UserRepo,
		app.Identity.PermissionService,
	)
	h := mw.RequireAuth(mw.RequirePermission("products.add_product")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})))

	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)

	do := func(token string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, ts.URL+"/", nil)
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("do: %v", err)
		}
		return resp
	}

	respAlice := do(aliceToken)
	defer respAlice.Body.Close()
	if respAlice.StatusCode != http.StatusForbidden {
		b, _ := io.ReadAll(respAlice.Body)
		t.Fatalf("alice status = %d, want 403 body=%s", respAlice.StatusCode, string(b))
	}

	respAdmin := do(adminToken)
	defer respAdmin.Body.Close()
	if respAdmin.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(respAdmin.Body)
		t.Fatalf("admin status = %d, want 200 body=%s", respAdmin.StatusCode, string(b))
	}
}
