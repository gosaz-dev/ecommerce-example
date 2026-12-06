package middleware_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/bootstrap"
	"github.com/gosaz-dev/gosaz/config"
	gosazlog "github.com/gosaz-dev/gosaz/log"
	"github.com/gosaz-dev/gosaz/server"
)

func newBare(t *testing.T, mutate func(*config.Config, *config.Settings), withLogger bool) *server.Server {
	t.Helper()
	migrationsRoot := locateMigrationsRoot(t)
	cfg := config.NewConfig()
	cfg.Set("security.secret_key", "test-security-secret-32-bytes-min!!")
	// session secret intentionally not set unless mutate sets it.
	settings := config.LoadSettings(cfg)
	settings.Admin.Enabled = true
	settings.Admin.Path = "/admin"
	if mutate != nil {
		mutate(cfg, settings)
	}
	var logger *gosazlog.Logger
	if withLogger {
		var err error
		logger, err = gosazlog.NewLogger(true)
		if err != nil {
			t.Fatalf("logger: %v", err)
		}
	}
	database := openFreshSQLite(t, cfg)
	// Migrate framework tables via bootstrap, then build a bare server for assertions.
	_, err := bootstrap.BuildServer(context.Background(), cfg, settings, logger, database, migrationsRoot)
	if err != nil {
		t.Fatalf("bootstrap.BuildServer: %v", err)
	}
	srv, err := server.NewServer(cfg, settings, logger, server.WithDatabase(database))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	return srv
}

// covers: F-middleware-004, F-middleware-002
func TestNewServerInstallsRequestID(t *testing.T) {
	srv := newBare(t, nil, false)
	srv.RegisterRoutes(func(r *server.Router) {
		r.Get("/ping", func(w http.ResponseWriter, req *http.Request) {
			w.Write([]byte("pong"))
		})
	})
	ts := httptest.NewServer(srv.Handler)
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/ping")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	rid := resp.Header.Get("X-Request-ID")
	if rid == "" {
		t.Fatalf("missing X-Request-ID header")
	}
	// Default request ID format is a UUID-like value (36 chars with hyphens) or at least non-trivial.
	if len(rid) < 8 {
		t.Fatalf("X-Request-ID too short: %q", rid)
	}
}

// covers: F-middleware-005, F-middleware-002
func TestNewServerInstallsErrorHandlerAndLogger(t *testing.T) {
	srv := newBare(t, nil, true)
	srv.RegisterRoutes(func(r *server.Router) {
		r.Get("/boom", func(w http.ResponseWriter, req *http.Request) {
			panic("kaboom")
		})
	})
	ts := httptest.NewServer(srv.Handler)
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/boom")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500 body=%s", resp.StatusCode, string(b))
	}
	ct := resp.Header.Get("Content-Type")
	if !strings.Contains(ct, "application/problem+json") {
		t.Fatalf("content-type = %q, want problem+json body=%s", ct, string(b))
	}
	// Body should be a problem details JSON, not a stack trace / panic string.
	body := string(b)
	if strings.Contains(body, "kaboom") || strings.Contains(body, "goroutine") {
		t.Fatalf("panic details leaked in body: %s", body)
	}
	if !strings.Contains(body, "\"status\":500") {
		t.Fatalf("problem json missing status 500: %s", body)
	}
}

// covers: F-middleware-007, F-middleware-002
func TestNewServerSessionManagerWhenSessionSecretConfigured(t *testing.T) {
	// No session secret -> no session manager.
	srvNo := newBare(t, func(cfg *config.Config, settings *config.Settings) {
		cfg.Set("security.session_secret", "")
		settings.Security.SessionSecret = ""
	}, false)
	if srvNo.SessionManager() != nil {
		t.Fatalf("expected nil SessionManager when session_secret empty")
	}

	// With session secret -> session manager installed.
	srvYes := newBare(t, func(cfg *config.Config, settings *config.Settings) {
		cfg.Set("security.session_secret", "test-session-secret-32-bytes-min!!!")
		settings.Security.SessionSecret = "test-session-secret-32-bytes-min!!!"
	}, false)
	if srvYes.SessionManager() == nil {
		t.Fatalf("expected non-nil SessionManager when session_secret configured")
	}
}
