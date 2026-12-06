package admin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/bootstrap"
	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/identity"
	gosazlog "github.com/gosaz-dev/gosaz/log"
)

type testApp struct {
	URL      string
	DB       *db.DB
	Identity *identity.IdentitySystem
	Client   *http.Client
}

func newAdminApp(t *testing.T) *testApp {
	t.Helper()
	migrationsRoot, err := locateMigrationsRoot()
	if err != nil {
		t.Fatalf("locate migrations root: %v", err)
	}
	cfg := config.NewConfig()
	cfg.Set("security.secret_key", "test-security-secret-32-bytes-min!!")
	cfg.Set("security.session_secret", "test-session-secret-32-bytes-min!!!")
	cfg.Set("security.csrf_exempt_paths", []string{"/admin/api", "/api"})
	cfg.Set("security.jwt_secret", "test-jwt-secret-32-bytes-minimum!!")

	database := openFreshSQLite(t, cfg)

	settings := config.LoadSettings(cfg)
	settings.Admin.Enabled = true
	settings.Admin.Path = "/admin"

	logger, err := gosazlog.NewLogger(true)
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	srv, err := bootstrap.BuildServer(context.Background(), cfg, settings, logger, database, migrationsRoot)
	if err != nil {
		t.Fatalf("bootstrap.BuildServer: %v", err)
	}
	idSys, err := identity.SetupIdentitySystem(database, nil)
	if err != nil {
		t.Fatalf("identity.SetupIdentitySystem: %v", err)
	}
	ts := httptest.NewServer(srv.Handler)
	t.Cleanup(ts.Close)
	return &testApp{URL: ts.URL, DB: database, Identity: idSys, Client: ts.Client()}
}

func openFreshSQLite(t *testing.T, cfg *config.Config) *db.DB {
	t.Helper()
	dir := t.TempDir()
	cfg.Set("database.driver", "sqlite3")
	cfg.Set("database.name", dir+"/test.db")
	database, err := db.NewDBFromConfig(cfg)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}

func locateMigrationsRoot() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	d := cwd
	for i := 0; i < 8; i++ {
		if _, err := os.Stat(d + "/go.mod"); err == nil {
			return d + "/migrations", nil
		}
		d = d + "/.."
	}
	return cwd + "/migrations", nil
}

func (a *testApp) DoJSON(t testing.TB, method, path, token string, body any, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	var reqBody io.Reader
	if body != nil {
		buf := &bytes.Buffer{}
		if err := json.NewEncoder(buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
		reqBody = buf
	}
	req, err := http.NewRequest(method, a.URL+path, reqBody)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := a.Client.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	raw, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	return resp, raw
}

func newAdminAppNoCreds(t *testing.T) *testApp {
	t.Helper()
	// Ensure no admin creds leak from environment.
	t.Setenv("GOSAZ_ADMIN_USERNAME", "")
	t.Setenv("GOSAZ_ADMIN_PASSWORD", "")
	return newAdminApp(t)
}
