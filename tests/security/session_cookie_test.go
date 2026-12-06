package security_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/server"
	"github.com/gosaz-dev/gosaz/stores/storestest"
)

// covers: F-security-021
func TestProductionSessionCookieFlags(t *testing.T) {
	cfg := config.NewConfig()
	settings := &config.Settings{
		App: config.AppSettings{Env: "production"},
		Security: config.SecuritySettings{
			SecretKey:     strings.Repeat("k", 32),
			SessionSecret: strings.Repeat("s", 32),
		},
	}
	srv, err := server.NewServer(cfg, settings, nil, server.WithDatabase(storestest.OpenMemory(t)))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	srv.RegisterRoutes(func(r *server.Router) {
		r.Get("/set-session", func(w http.ResponseWriter, req *http.Request) {
			srv.SessionManager().Put(req, "authenticated", true)
			w.WriteHeader(http.StatusOK)
		})
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/set-session", nil)
	srv.Handler.ServeHTTP(rec, req)

	var sessionCookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == "gosaz_session" {
			sessionCookie = c
			break
		}
	}
	if sessionCookie == nil {
		t.Fatal("session cookie gosaz_session not set")
	}
	if !sessionCookie.Secure {
		t.Fatal("session cookie must be Secure in production")
	}
	if !sessionCookie.HttpOnly {
		t.Fatal("session cookie must be HttpOnly")
	}
	if sessionCookie.SameSite != http.SameSiteStrictMode && sessionCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("session cookie SameSite must be Strict or Lax, got %v", sessionCookie.SameSite)
	}
	if sessionCookie.Path != "/" {
		t.Fatalf("session cookie Path=%q, want /", sessionCookie.Path)
	}

	// No CSRF cookie should be set.
	for _, c := range rec.Result().Cookies() {
		name := strings.ToLower(c.Name)
		if strings.Contains(name, "csrf") {
			t.Fatalf("unexpected CSRF cookie set: %s", c.Name)
		}
	}
}
