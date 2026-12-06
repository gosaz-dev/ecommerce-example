package config_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/bootstrap"
	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	gosazlog "github.com/gosaz-dev/gosaz/log"
)

// covers: F-config-027, F-config-028, F-config-029, F-config-031
func TestServerUsesLoadedConfigValues(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	clearGOSAZEnv(t)

	// Configure non-default server endpoints via env (as the app does).
	setEnv(t, "GOSAZ_SERVER_HEALTH_CHECK_PATH", "/healthz")
	setEnv(t, "GOSAZ_SERVER_METRICS_ENABLED", "true")
	setEnv(t, "GOSAZ_SERVER_METRICS_PATH", "/prom")
	setEnv(t, "GOSAZ_SERVER_INFO_ENDPOINT", "true")
	setEnv(t, "GOSAZ_ADMIN_PATH", "/backoffice")
	// Provide explicit secrets so no ephemeral warning noise matters.
	setEnv(t, "GOSAZ_SECURITY_SECRET_KEY", "this-is-a-very-long-secret-key-32b!")
	setEnv(t, "GOSAZ_SECURITY_SESSION_SECRET", "this-is-a-very-long-session-key-32!")

	// NewServer requires a database for session/throttle stores.
	setEnv(t, "GOSAZ_DATABASE_DRIVER", "sqlite3")
	setEnv(t, "GOSAZ_DATABASE_NAME", filepath.Join(root, "app.sqlite"))

	cfg := config.NewConfig()
	settings := config.LoadSettings(cfg)
	logger, err := gosazlog.NewLogger(true)
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	database, err := db.NewDBFromConfig(cfg)
	if err != nil {
		t.Fatalf("NewDBFromConfig: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	srv, err := bootstrap.BuildServer(context.Background(), cfg, settings, logger, database, "../../migrations")
	if err != nil {
		t.Fatalf("BuildServer: %v", err)
	}

	ts := httptest.NewServer(srv.Handler)
	defer ts.Close()

	// Custom health path is served (F-config-027, F-config-031).
	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/healthz status = %d, want 200", resp.StatusCode)
	}

	// Default /health should NOT be the configured path when overridden.
	resp2, err := http.Get(ts.URL + "/health")
	if err != nil {
		t.Fatalf("GET /health: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode == http.StatusOK {
		t.Fatalf("/health should not be active when health_check_path is /healthz")
	}

	// Metrics enabled at configured path (F-config-028).
	resp3, err := http.Get(ts.URL + "/prom")
	if err != nil {
		t.Fatalf("GET /prom: %v", err)
	}
	resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("/prom status = %d, want 200", resp3.StatusCode)
	}

	// Info endpoint enabled (F-config-029).
	resp4, err := http.Get(ts.URL + "/info")
	if err != nil {
		t.Fatalf("GET /info: %v", err)
	}
	resp4.Body.Close()
	if resp4.StatusCode != http.StatusOK {
		t.Fatalf("/info status = %d, want 200", resp4.StatusCode)
	}

	// Admin path comes from config and is used by the app (F-config-023/024 values reach running app).
	resp5, err := http.Get(ts.URL + "/backoffice/")
	if err != nil {
		t.Fatalf("GET /backoffice/: %v", err)
	}
	resp5.Body.Close()
	if resp5.StatusCode == http.StatusNotFound {
		t.Fatalf("/backoffice/ returned 404; admin path from config was not applied")
	}
}
