package config_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	gosazlog "github.com/gosaz-dev/gosaz/log"
	"github.com/gosaz-dev/gosaz/server"
	"github.com/gosaz-dev/gosaz/stores"
	_ "github.com/mattn/go-sqlite3"
)

// covers: F-config-021
func TestSecuritySessionSecretEnvEnablesSessionMiddleware(t *testing.T) {
	// Env var mapping: GOSAZ_SECURITY_SESSION_SECRET -> security.session_secret
	t.Setenv("GOSAZ_SECURITY_SESSION_SECRET", "env-session-secret-32-bytes-min!!")
	cfg := config.NewConfig()
	if got := cfg.GetString("security.session_secret", ""); got != "env-session-secret-32-bytes-min!!" {
		t.Fatalf("security.session_secret=%q want env value", got)
	}

	// Non-empty session_secret enables scs session middleware.
	database, err := db.NewDBWithDriver("sqlite3", filepath.Join(t.TempDir(), "sess.sqlite"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if err := stores.Migrate(context.Background(), database); err != nil {
		// fallback: try via server path by creating schema? no, use stores.Migrate
		t.Fatalf("migrate stores: %v", err)
	}
	settings := config.LoadSettings(cfg)
	settings.Security.SessionSecret = "env-session-secret-32-bytes-min!!"
	settings.Security.SecretKey = "test-security-secret-32-bytes-min!!"
	logger, err := gosazlog.NewLogger(true)
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	srv, err := server.NewServer(cfg, settings, logger, server.WithDatabase(database))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	if srv.SessionManager() == nil {
		t.Fatal("expected session manager enabled when session_secret is non-empty")
	}
	srv.RegisterRoutes(func(r *server.Router) {
		r.Get("/put", func(w http.ResponseWriter, req *http.Request) {
			srv.SessionManager().Put(req, "k", "v")
			w.WriteHeader(http.StatusNoContent)
		})
		r.Get("/get", func(w http.ResponseWriter, req *http.Request) {
			_, _ = io.WriteString(w, srv.SessionManager().SessionManager.GetString(req.Context(), "k"))
		})
	})
	ts := httptest.NewServer(srv.Handler)
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/put")
	if err != nil {
		t.Fatalf("put: %v", err)
	}
	_ = resp.Body.Close()
	var cookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == "gosaz_session" {
			cookie = c
		}
	}
	if cookie == nil {
		t.Fatal("expected gosaz_session cookie when session middleware enabled")
	}

	// Empty session_secret => no session middleware.
	cfg2 := config.NewConfig()
	cfg2.Set("security.session_secret", "")
	cfg2.Set("security.secret_key", "test-security-secret-32-bytes-min!!")
	settings2 := config.LoadSettings(cfg2)
	settings2.Security.SessionSecret = ""
	settings2.Security.SecretKey = "test-security-secret-32-bytes-min!!"
	srv2, err := server.NewServer(cfg2, settings2, logger, server.WithDatabase(database))
	if err != nil {
		t.Fatalf("NewServer empty secret: %v", err)
	}
	if srv2.SessionManager() != nil {
		t.Fatal("expected no session manager when session_secret is empty")
	}
}
