package server_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	gosazlog "github.com/gosaz-dev/gosaz/log"
	"github.com/gosaz-dev/gosaz/server"
	"github.com/gosaz-dev/gosaz/stores"
	_ "github.com/mattn/go-sqlite3"
)

// covers: F-server-011
func TestNewServerFailsWhenFrameworkTablesMissingAndAdminReturns503(t *testing.T) {
	// Empty SQLite DB (no framework migrations applied).
	database, err := db.NewDBWithDriver("sqlite3", filepath.Join(t.TempDir(), "empty.sqlite"))
	if err != nil {
		t.Fatalf("open empty db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	cfg := config.NewConfig()
	cfg.Set("security.secret_key", "test-security-secret-32-bytes-min!!")
	cfg.Set("security.session_secret", "test-session-secret-32-bytes-min!!!")
	settings := config.LoadSettings(cfg)
	logger, err := gosazlog.NewLogger(true)
	if err != nil {
		t.Fatalf("logger: %v", err)
	}

	_, err = server.NewServer(cfg, settings, logger, server.WithDatabase(database))
	if err == nil {
		t.Fatal("expected NewServer to fail when framework tables are missing")
	}
	if !strings.Contains(err.Error(), "saz migrate up") {
		t.Fatalf("expected migration hint in error, got: %v", err)
	}
	if !errors.Is(err, stores.ErrNotMigrated) {
		t.Fatalf("expected ErrNotMigrated, got: %v", err)
	}

	// Admin side: when stores are unavailable on an unmigrated DB, admin should return 503.
	site := admin.NewSite("missing-tables")
	site.SetDB(database)
	ts := httptest.NewServer(site.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/config")
	if err != nil {
		t.Fatalf("get admin config: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 from admin when stores unavailable, got %d body=%s", resp.StatusCode, string(body))
	}
	if !strings.Contains(string(body), "run saz migrate up") {
		t.Fatalf("expected migrate hint in 503 body, got: %s", string(body))
	}
}
