package server_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/config"
	gosazlog "github.com/gosaz-dev/gosaz/log"
	"github.com/gosaz-dev/gosaz/server"
)

// covers: F-server-017
func TestNewServerConfiguresRouterSessionsCSRFHealthAndDBStores(t *testing.T) {
	app := harness.New(t)

	cfg := config.NewConfig()
	cfg.Set("security.secret_key", "test-security-secret-32-bytes-min!!")
	cfg.Set("security.session_secret", "test-session-secret-32-bytes-min!!!")
	// No CSRF exempt paths: CSRF should be active on normal routes.
	settings := config.LoadSettings(cfg)
	logger, err := gosazlog.NewLogger(true)
	if err != nil {
		t.Fatalf("logger: %v", err)
	}

	srv, err := server.NewServer(cfg, settings, logger, server.WithDatabase(app.DB))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	if srv.SessionManager() == nil {
		t.Fatal("expected session manager to be configured")
	}

	// Register routes that exercise session storage.
	srv.RegisterRoutes(func(r *server.Router) {
		r.Get("/sess/put", func(w http.ResponseWriter, req *http.Request) {
			srv.SessionManager().Put(req, "user", req.URL.Query().Get("u"))
			w.WriteHeader(http.StatusNoContent)
		})
		r.Get("/sess/get", func(w http.ResponseWriter, req *http.Request) {
			_, _ = io.WriteString(w, srv.SessionManager().SessionManager.GetString(req.Context(), "user"))
		})
		r.Post("/sess/echo", func(w http.ResponseWriter, req *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})
	})
	ts := httptest.NewServer(srv.Handler)
	defer ts.Close()

	// Health route configured.
	healthResp, err := http.Get(ts.URL + "/health")
	if err != nil {
		t.Fatalf("health: %v", err)
	}
	healthBody, _ := io.ReadAll(healthResp.Body)
	_ = healthResp.Body.Close()
	if healthResp.StatusCode != http.StatusOK {
		t.Fatalf("health status=%d body=%s", healthResp.StatusCode, string(healthBody))
	}
	if !strings.Contains(string(healthBody), "healthy") {
		t.Fatalf("health body missing healthy: %s", string(healthBody))
	}

	// Sessions configured (DB-backed): write then read back with cookie.
	putResp, err := http.Get(ts.URL + "/sess/put?u=alice")
	if err != nil {
		t.Fatalf("put session: %v", err)
	}
	_ = putResp.Body.Close()
	if putResp.StatusCode != http.StatusNoContent {
		t.Fatalf("put status=%d", putResp.StatusCode)
	}
	var sessionCookie *http.Cookie
	for _, c := range putResp.Cookies() {
		if c.Name == "gosaz_session" {
			sessionCookie = c
		}
	}
	if sessionCookie == nil {
		t.Fatal("expected gosaz_session cookie to be set")
	}
	getReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/sess/get", nil)
	getReq.AddCookie(sessionCookie)
	getResp, err := http.DefaultClient.Do(getReq)
	if err != nil {
		t.Fatalf("get session: %v", err)
	}
	getBody, _ := io.ReadAll(getResp.Body)
	_ = getResp.Body.Close()
	if string(getBody) != "alice" {
		t.Fatalf("session round trip got %q want alice", string(getBody))
	}

	// CSRF configured: cross-origin POST to a non-exempt route should be forbidden.
	postReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/sess/echo", strings.NewReader("{}"))
	postReq.Header.Set("Content-Type", "application/json")
	postReq.Header.Set("Origin", "https://evil.example.com")
	postResp, err := http.DefaultClient.Do(postReq)
	if err != nil {
		t.Fatalf("post without csrf: %v", err)
	}
	_ = postResp.Body.Close()
	if postResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin POST without CSRF token, got %d", postResp.StatusCode)
	}
}
