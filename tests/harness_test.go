package tests

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/bootstrap"
	"github.com/gosaz-dev/ecommerce-example/app/seeder"
	"github.com/gosaz-dev/ecommerce-example/migrations"
	"github.com/gosaz-dev/gosaz/admin"
	auditmigrations "github.com/gosaz-dev/gosaz/audit/migrations"
	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/db/migrate/runner"
	"github.com/gosaz-dev/gosaz/identity"
	gosazlog "github.com/gosaz-dev/gosaz/log"
	"github.com/gosaz-dev/gosaz/orm"
	"github.com/gosaz-dev/gosaz/server"
	"github.com/gosaz-dev/gosaz/stores"
	_ "github.com/lib/pq"
)

type testEnv struct {
	DB      *db.DB
	Runtime *bootstrap.Runtime
	Server  *httptest.Server
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	ctx := context.Background()

	host := envOr("GOSAZ_DATABASE_HOST", "127.0.0.1")
	port := envOr("GOSAZ_DATABASE_PORT", "5432")
	user := envOr("GOSAZ_DATABASE_USER", "postgres")
	pass := envOr("GOSAZ_DATABASE_PASSWORD", "postgres")
	ssl := envOr("GOSAZ_DATABASE_SSLMODE", "disable")

	adminDSN := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=postgres sslmode=%s",
		host, port, user, pass, ssl)
	adminConn, err := sql.Open("postgres", adminDSN)
	if err != nil {
		t.Fatalf("open admin postgres: %v", err)
	}
	if err := adminConn.PingContext(ctx); err != nil {
		_ = adminConn.Close()
		t.Skipf("PostgreSQL not reachable at %s:%s (%v); start with `docker compose up -d db`", host, port, err)
	}

	var b [4]byte
	_, _ = rand.Read(b[:])
	dbName := "ecom_test_" + hex.EncodeToString(b[:])
	if _, err := adminConn.ExecContext(ctx, "CREATE DATABASE "+dbName); err != nil {
		_ = adminConn.Close()
		t.Fatalf("create test db %s: %v", dbName, err)
	}

	t.Cleanup(func() {
		_, _ = adminConn.ExecContext(context.Background(),
			`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()`, dbName)
		_, _ = adminConn.ExecContext(context.Background(), "DROP DATABASE IF EXISTS "+dbName)
		_ = adminConn.Close()
	})

	testDSN := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		host, port, user, pass, dbName, ssl)
	database, err := db.NewDBWithDriver("postgres", testDSN)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	orm.SetDefaultDB(database)

	// Apply framework, identity, audit, and app migrations.
	if err := stores.Migrate(ctx, database); err != nil {
		t.Fatalf("stores.Migrate: %v", err)
	}
	if err := identity.Migrate(ctx, database); err != nil {
		t.Fatalf("identity.Migrate: %v", err)
	}
	if err := auditmigrations.Migrate(ctx, database); err != nil {
		t.Fatalf("auditmigrations.Migrate: %v", err)
	}
	migRunner, err := runner.New(database.DB, runner.Config{Driver: runner.DriverPostgres}, migrations.Source())
	if err != nil {
		t.Fatalf("runner.New: %v", err)
	}
	if err := migRunner.Apply(ctx); err != nil {
		t.Fatalf("migrations apply: %v", err)
	}

	if err := seeder.SeedDemo(ctx, database); err != nil {
		t.Fatalf("SeedDemo: %v", err)
	}

	cfg := config.NewConfig()
	settings := config.LoadSettings(cfg)
	settings.App.Env = "development"
	settings.App.Debug = true
	settings.Security.SecretKey = "test-secret-key-for-ecommerce-suite-32b!"
	settings.Security.SessionSecret = "test-session-secret-ecommerce-suite-32b!"
	settings.Admin.Enabled = true
	settings.Admin.Path = "/admin"

	logger := gosazlog.QuickLogger()
	srv, err := server.NewServer(cfg, settings, logger, server.WithDatabase(database))
	if err != nil {
		t.Fatalf("server.NewServer: %v", err)
	}

	site := admin.NewSite("test-shop")
	site.Title = "Test Shop Admin"
	site.SetDB(database)
	uiCfg := site.GetUIConfig()
	uiCfg.Prefix = "/admin"
	site.WithUIConfig(uiCfg)
	if err := site.UseDatabaseStores(ctx); err != nil {
		t.Fatalf("admin.UseDatabaseStores: %v", err)
	}

	rt, err := bootstrap.Setup(ctx, database, site)
	if err != nil {
		t.Fatalf("bootstrap.Setup: %v", err)
	}

	srv.RegisterRoutes(func(r *server.Router) {
		rt.Mount(r, true, "/admin")
	})

	ts := httptest.NewServer(srv.Handler)
	t.Cleanup(ts.Close)

	return &testEnv{
		DB:      database,
		Runtime: rt,
		Server:  ts,
	}
}

func (e *testEnv) doJSON(t *testing.T, method, path string, body any, hdrs map[string]string) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, e.Server.URL+path, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdrs {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do request %s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, data
}

func (e *testEnv) login(t *testing.T, email, password string) string {
	t.Helper()
	resp, data := e.doJSON(t, http.MethodPost, "/api/auth/login", map[string]string{
		"email":    email,
		"password": password,
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login %s failed (%d): %s", email, resp.StatusCode, string(data))
	}
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	if tok, ok := payload["session_key"].(string); ok && tok != "" {
		return tok
	}
	if tok, ok := payload["token"].(string); ok && tok != "" {
		return tok
	}
	t.Fatalf("login response missing session_key/token: %s", string(data))
	return ""
}

func (e *testEnv) userIDByUsername(t *testing.T, username string) int64 {
	t.Helper()
	var id int64
	if err := e.DB.QueryRow(`SELECT id FROM users WHERE username = $1`, username).Scan(&id); err != nil {
		t.Fatalf("lookup user %s: %v", username, err)
	}
	return id
}

func (e *testEnv) variantIDBySKU(t *testing.T, sku string) int64 {
	t.Helper()
	var id int64
	if err := e.DB.QueryRow(`SELECT id FROM product_variants WHERE sku = $1`, sku).Scan(&id); err != nil {
		t.Fatalf("lookup sku %s: %v", sku, err)
	}
	return id
}

func (e *testEnv) warehouseIDByCode(t *testing.T, code string) int64 {
	t.Helper()
	var id int64
	if err := e.DB.QueryRow(`SELECT id FROM warehouses WHERE code = $1`, code).Scan(&id); err != nil {
		t.Fatalf("lookup warehouse %s: %v", code, err)
	}
	return id
}

func portInt(s string) int {
	p, _ := strconv.Atoi(s)
	return p
}
