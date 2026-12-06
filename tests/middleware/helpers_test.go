package middleware_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/bootstrap"
	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	gosazlog "github.com/gosaz-dev/gosaz/log"
	"github.com/gosaz-dev/gosaz/server"
)

type testApp struct {
	URL    string
	DB     *db.DB
	Server *server.Server
	Client *http.Client
}

func newTestApp(t *testing.T, mutate func(*config.Config, *config.Settings)) *testApp {
	t.Helper()
	migrationsRoot := locateMigrationsRoot(t)
	cfg := config.NewConfig()
	cfg.Set("security.secret_key", "test-security-secret-32-bytes-min!!")
	cfg.Set("security.session_secret", "test-session-secret-32-bytes-min!!!")
	cfg.Set("security.csrf_exempt_paths", []string{"/admin/api", "/api"})

	settings := config.LoadSettings(cfg)
	settings.Admin.Enabled = true
	settings.Admin.Path = "/admin"
	if mutate != nil {
		mutate(cfg, settings)
	}

	logger, err := gosazlog.NewLogger(true)
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	database := openFreshSQLite(t, cfg)
	srv, err := bootstrap.BuildServer(context.Background(), cfg, settings, logger, database, migrationsRoot)
	if err != nil {
		t.Fatalf("bootstrap.BuildServer: %v", err)
	}
	ts := httptest.NewServer(srv.Handler)
	t.Cleanup(ts.Close)
	return &testApp{URL: ts.URL, DB: database, Server: srv, Client: ts.Client()}
}

func newBareServer(t *testing.T, mutate func(*config.Config, *config.Settings), withLogger bool, withDB bool) *server.Server {
	t.Helper()
	cfg := config.NewConfig()
	cfg.Set("security.secret_key", "test-security-secret-32-bytes-min!!")
	// session secret intentionally not set unless mutate sets it.
	settings := config.LoadSettings(cfg)
	if mutate != nil {
		mutate(cfg, settings)
	}
	var logger *gosazlog.Logger
	var err error
	if withLogger {
		logger, err = gosazlog.NewLogger(true)
		if err != nil {
			t.Fatalf("logger: %v", err)
		}
	}
	var opts []server.Option
	if withDB {
		database := openFreshSQLite(t, cfg)
		opts = append(opts, server.WithDatabase(database))
	}
	srv, err := server.NewServer(cfg, settings, logger, opts...)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	return srv
}

func (a *testApp) DoJSON(t *testing.T, method, path, token string, body any) (*http.Response, []byte) {
	t.Helper()
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, a.URL+path, reqBody)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := a.Client.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	return resp, raw
}

func locateMigrationsRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatalf("runtime.Caller failed")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	return filepath.Join(repoRoot, "migrations")
}

func openFreshSQLite(t *testing.T, cfg *config.Config) *db.DB {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "test.sqlite")
	cfg.Set("database.driver", "sqlite3")
	cfg.Set("database.name", dbPath)
	database, err := db.NewDBFromConfig(cfg)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}

func mustJSONBody(t *testing.T, v any) io.Reader {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return bytes.NewReader(b)
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }
