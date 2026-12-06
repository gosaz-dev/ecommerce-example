package security_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/stores"
)

type okAdminAuth struct{}

func (okAdminAuth) AuthenticateAdmin(ctx context.Context, username, password string) (string, error) {
	return "admin", nil
}

// covers: F-security-015
func TestAdminLoginLockoutStoreFailureReturns503(t *testing.T) {
	// Use a separate SQLite DB handle so we can close it to force lockout store failure.
	dbPath := t.TempDir() + "/lockout.sqlite"
	cfg := config.NewConfig()
	cfg.Set("database.driver", "sqlite3")
	cfg.Set("database.name", dbPath)
	database, err := db.NewDBFromConfig(cfg)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := stores.Migrate(context.Background(), database); err != nil {
		_ = database.Close()
		t.Fatalf("migrate stores: %v", err)
	}

	site := admin.NewSite("lockout-admin")
	site.SetDB(database)
	ui := site.GetUIConfig()
	ui.Prefix = "/admin"
	site.WithUIConfig(ui)
	if err := site.UseDatabaseStores(context.Background()); err != nil {
		_ = database.Close()
		t.Fatalf("UseDatabaseStores: %v", err)
	}
	site.SetLoginAuthenticator(okAdminAuth{})

	ts := httptest.NewServer(site.Handler())
	defer ts.Close()

	// Force lockout store failure by closing the underlying DB handle.
	if err := database.Close(); err != nil {
		t.Fatalf("close db: %v", err)
	}

	b, _ := json.Marshal(map[string]string{"username": "admin", "password": "pw"})
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/login", bytes.NewReader(b))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	var body map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&body)

	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status=%d want 503 body=%v", resp.StatusCode, body)
	}
	code, _ := body["code"].(string)
	if code == "" {
		// Some handlers nest under error object.
		if errObj, ok := body["error"].(map[string]any); ok {
			code, _ = errObj["code"].(string)
		}
	}
	if code != "login_unavailable" {
		t.Fatalf("code=%q want login_unavailable body=%v", code, body)
	}
}
