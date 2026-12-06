package harness

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/bootstrap"
	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/identity"
	gosazlog "github.com/gosaz-dev/gosaz/log"
)

// Seeded demo users from README.md (auto-seeded on startup by app/seeder).
const (
	AdminUsername = "admin"
	AdminEmail    = "admin@gosaz-shop.local"
	AdminPassword = "Admin123!"

	ManagerUsername = "manager"
	ManagerEmail    = "manager@gosaz-shop.local"
	ManagerPassword = "Manager123!"

	AliceUsername = "alice"
	AliceEmail    = "alice@example.com"
	AlicePassword = "Customer123!"

	BobUsername = "bob"
	BobEmail    = "bob@example.com"
	BobPassword = "Customer123!"
)

// App represents a running full-stack test instance backed by an isolated database.
type App struct {
	URL      string
	DB       *db.DB
	Identity *identity.IdentitySystem
	Client   *http.Client
}

const testJWTSecret = "test-jwt-secret-32-bytes-minimum!!"
const (
	testSecuritySecret = "test-security-secret-32-bytes-min!!"
	testSessionSecret  = "test-session-secret-32-bytes-min!!!"
)

// New boots the full application through bootstrap.BuildServer on a fresh database
// and serves it via httptest.NewServer, registering cleanup hooks on t.
//
// When GOSAZ_TEST_POSTGRES=1, New creates an isolated gosaz_test_<hex> database on
// the configured PostgreSQL server and drops it on cleanup. Otherwise it creates a
// fresh SQLite database inside t.TempDir().
func New(t testing.TB) *App {
	t.Helper()
	return newApp(t, true)
}

// NewWithoutJWT boots the app with no JWT secret configured.
func NewWithoutJWT(t testing.TB) *App {
	t.Helper()
	return newApp(t, false)
}

func newApp(t testing.TB, withJWT bool) *App {
	t.Helper()
	migrationsRoot, err := locateMigrationsRoot()
	if err != nil {
		t.Fatalf("locate migrations root: %v", err)
	}

	cfg := config.NewConfig()
	// Pass secrets through config (not env) so parallel tests do not race on
	// process-wide environment variables and t.Setenv is never used.
	cfg.Set("security.secret_key", testSecuritySecret)
	cfg.Set("security.session_secret", testSessionSecret)
	cfg.Set("security.csrf_exempt_paths", []string{"/admin/api", "/api"})
	if withJWT {
		cfg.Set("security.jwt_secret", testJWTSecret)
	} else {
		// Explicit empty value overrides any ambient GOSAZ_SECURITY_JWT_SECRET.
		cfg.Set("security.jwt_secret", "")
	}

	var database *db.DB
	if os.Getenv("GOSAZ_TEST_POSTGRES") == "1" {
		database = openFreshPostgres(t, cfg)
	} else {
		database = openFreshSQLite(t, cfg)
	}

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

	return &App{
		URL:      ts.URL,
		DB:       database,
		Identity: idSys,
		Client:   ts.Client(),
	}
}

// Login authenticates against POST /api/auth/login and returns the bearer session token.
func (a *App) Login(t testing.TB, username, password string) string {
	t.Helper()

	resp, body := a.DoJSON(t, http.MethodPost, "/api/auth/login", "", map[string]string{
		"username": username,
		"password": password,
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/auth/login for %q returned status %d: %s", username, resp.StatusCode, string(body))
	}

	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("decode login response for %q: %v (body=%s)", username, err, string(body))
	}

	token, _ := parsed["session_key"].(string)
	if token == "" {
		token, _ = parsed["token"].(string)
	}
	if token == "" {
		t.Fatalf("login response for %q did not include session_key or token: %s", username, string(body))
	}
	return token
}

// DoJSON sends an HTTP request with optional JSON body, bearer token, and headers,
// returning the response and full response body bytes.
func (a *App) DoJSON(
	t testing.TB,
	method, path, token string,
	body any,
	headers map[string]string,
) (*http.Response, []byte) {
	t.Helper()

	var reqBody io.Reader
	if body != nil {
		var buf bytes.Buffer
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode request body for %s %s: %v", method, path, err)
		}
		reqBody = &buf
	}

	targetURL := path
	if !strings.HasPrefix(path, "http://") && !strings.HasPrefix(path, "https://") {
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		targetURL = a.URL + path
	}

	req, err := http.NewRequest(method, targetURL, reqBody)
	if err != nil {
		t.Fatalf("create request %s %s: %v", method, targetURL, err)
	}

	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	client := a.Client
	if client == nil {
		client = http.DefaultClient
	}

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("execute request %s %s: %v", method, targetURL, err)
	}
	raw, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatalf("read response body for %s %s: %v", method, targetURL, err)
	}
	resp.Body = io.NopCloser(bytes.NewReader(raw))

	return resp, raw
}

func locateMigrationsRoot() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", fmt.Errorf("runtime.Caller failed")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	migrationsRoot := filepath.Join(repoRoot, "migrations")
	info, err := os.Stat(migrationsRoot)
	if err != nil {
		return "", fmt.Errorf("stat %s: %w", migrationsRoot, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", migrationsRoot)
	}
	return migrationsRoot, nil
}

func openFreshSQLite(t testing.TB, cfg *config.Config) *db.DB {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "test.sqlite")
	cfg.Set("database.driver", "sqlite3")
	cfg.Set("database.name", dbPath)

	database, err := db.NewDBFromConfig(cfg)
	if err != nil {
		t.Fatalf("open sqlite database %s: %v", dbPath, err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}

func openFreshPostgres(t testing.TB, cfg *config.Config) *db.DB {
	t.Helper()

	host := envOrDefault("GOSAZ_DATABASE_HOST", "localhost")
	portStr := envOrDefault("GOSAZ_DATABASE_PORT", "5432")
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatalf("invalid GOSAZ_DATABASE_PORT %q: %v", portStr, err)
	}
	user := envOrDefault("GOSAZ_DATABASE_USER", "postgres")
	password := os.Getenv("GOSAZ_DATABASE_PASSWORD")
	sslmode := envOrDefault("GOSAZ_DATABASE_SSLMODE", "disable")

	var randBytes [8]byte
	if _, err := rand.Read(randBytes[:]); err != nil {
		t.Fatalf("generate random database suffix: %v", err)
	}
	dbName := "gosaz_test_" + hex.EncodeToString(randBytes[:])

	adminCfg := config.NewConfig()
	adminCfg.Set("database.driver", "postgres")
	adminCfg.Set("database.host", host)
	adminCfg.Set("database.port", port)
	adminCfg.Set("database.user", user)
	adminCfg.Set("database.password", password)
	adminCfg.Set("database.name", "postgres")
	adminCfg.Set("database.sslmode", sslmode)

	adminDB, err := db.NewDBFromConfig(adminCfg)
	if err != nil {
		t.Fatalf("connect postgres admin database: %v", err)
	}

	if _, err := adminDB.ExecContext(context.Background(), "CREATE DATABASE "+dbName); err != nil {
		_ = adminDB.Close()
		t.Fatalf("create postgres test database %s: %v", dbName, err)
	}

	// Register DROP cleanup before opening the test DB so LIFO cleanup closes the
	// test server and test DB pool before dropping the database.
	t.Cleanup(func() {
		_, _ = adminDB.ExecContext(
			context.Background(),
			`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()`,
			dbName,
		)
		if _, err := adminDB.ExecContext(context.Background(), "DROP DATABASE IF EXISTS "+dbName); err != nil {
			t.Logf("warning: drop postgres test database %s: %v", dbName, err)
		}
		_ = adminDB.Close()
	})

	cfg.Set("database.driver", "postgres")
	cfg.Set("database.host", host)
	cfg.Set("database.port", port)
	cfg.Set("database.user", user)
	cfg.Set("database.password", password)
	cfg.Set("database.name", dbName)
	cfg.Set("database.sslmode", sslmode)

	database, err := db.NewDBFromConfig(cfg)
	if err != nil {
		t.Fatalf("open postgres test database %s: %v", dbName, err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
