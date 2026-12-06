package config_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	gosazlog "github.com/gosaz-dev/gosaz/log"
	"github.com/gosaz-dev/gosaz/server"
	"github.com/gosaz-dev/gosaz/stores"
	_ "github.com/mattn/go-sqlite3"
)

// covers: F-config-039
func TestProductionModeValidationAndSecureSessionCookie(t *testing.T) {
	// Case-insensitive env: "Production" (mixed case) enables production validation.
	t.Setenv("GOSAZ_APP_ENV", "Production")
	t.Setenv("GOSAZ_SECURITY_SECRET_KEY", "prod-secret-key-32-bytes-minimum!")
	t.Setenv("GOSAZ_SECURITY_SESSION_SECRET", "prod-session-secret-32-bytes-min!")

	cfg := config.NewConfig()
	settings := config.LoadSettings(cfg)
	if !strings.EqualFold(settings.App.Env, "production") {
		t.Fatalf("app.env=%q want production (case-insensitive)", settings.App.Env)
	}

	logger, err := gosazlog.NewLogger(true)
	if err != nil {
		t.Fatalf("logger: %v", err)
	}

	// Missing secrets rejected.
	badCfg := config.NewConfig()
	badCfg.Set("app.env", "production")
	badCfg.Set("security.secret_key", "")
	badCfg.Set("security.session_secret", "")
	badSettings := config.LoadSettings(badCfg)
	badSettings.App.Env = "production"
	badSettings.Security.SecretKey = ""
	badSettings.Security.SessionSecret = ""
	if _, err := server.NewServer(badCfg, badSettings, logger); err == nil {
		t.Fatal("expected production validation error for missing secrets")
	}

	// Short secret rejected.
	shortSettings := config.LoadSettings(badCfg)
	shortSettings.App.Env = "production"
	shortSettings.Security.SecretKey = "short"
	shortSettings.Security.SessionSecret = "prod-session-secret-32-bytes-min!"
	if _, err := server.NewServer(badCfg, shortSettings, logger); err == nil {
		t.Fatal("expected production validation error for short secret")
	}

	// Same secrets rejected.
	same := "same-secret-value-32-bytes-min!!!"
	sameSettings := config.LoadSettings(badCfg)
	sameSettings.App.Env = "production"
	sameSettings.Security.SecretKey = same
	sameSettings.Security.SessionSecret = same
	if _, err := server.NewServer(badCfg, sameSettings, logger); err == nil {
		t.Fatal("expected production validation error for identical secrets")
	}

	// Valid distinct secrets accepted, and session cookie is Secure in production.
	database, err := db.NewDBWithDriver("sqlite3", filepath.Join(t.TempDir(), "prod.sqlite"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if err := stores.Migrate(context.Background(), database); err != nil {
		t.Fatalf("migrate stores: %v", err)
	}

	// Use env-loaded config/settings (mixed-case env, secrets from env) to prove case-insensitivity end-to-end.
	goodCfg := config.NewConfig()
	goodSettings := config.LoadSettings(goodCfg)
	goodSettings.App.Env = settings.App.Env
	goodSettings.App.Debug = false
	goodSettings.Security.SecretKey = settings.Security.SecretKey
	goodSettings.Security.SessionSecret = settings.Security.SessionSecret

	srv, err := server.NewServer(goodCfg, goodSettings, logger, server.WithDatabase(database))
	if err != nil {
		t.Fatalf("NewServer with valid production secrets: %v", err)
	}
	if srv.SessionManager() == nil {
		t.Fatal("expected session manager with non-empty session secret")
	}
	srv.RegisterRoutes(func(r *server.Router) {
		r.Get("/put", func(w http.ResponseWriter, req *http.Request) {
			srv.SessionManager().Put(req, "k", "v")
			w.WriteHeader(http.StatusNoContent)
		})
	})
	ts := httptest.NewServer(srv.Handler)
	defer ts.Close()
	resp, err := http.Get(ts.URL + "/put")
	if err != nil {
		t.Fatalf("put: %v", err)
	}
	_ = resp.Body.Close()
	var sessionCookie *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == "gosaz_session" {
			sessionCookie = c
		}
	}
	if sessionCookie == nil {
		t.Fatal("expected gosaz_session cookie")
	}
	if !sessionCookie.Secure {
		t.Fatalf("expected Secure session cookie in production, got Secure=%v", sessionCookie.Secure)
	}
}
