package security_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/bootstrap"
	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/gosaz/audit"
	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/filter"
	"github.com/gosaz-dev/gosaz/identity"
	gosazlog "github.com/gosaz-dev/gosaz/log"
	"github.com/gosaz-dev/gosaz/operation"
	"github.com/gosaz-dev/gosaz/schema"
	"github.com/gosaz-dev/gosaz/server"
	"golang.org/x/crypto/bcrypt"
)

type secDummy struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (secDummy) TableName() string { return "sec_dummy" }
func (secDummy) Fields() []schema.Field {
	return []schema.Field{schema.Int64Field("id", schema.Primary()), schema.StringField("name")}
}

type denyActor struct{}

func (denyActor) ID() string                                          { return "user-1" }
func (denyActor) Kind() string                                        { return "user" }
func (denyActor) HasPermission(context.Context, string) (bool, error) { return false, nil }

type allowActor struct{}

func (allowActor) ID() string                                          { return "user-1" }
func (allowActor) Kind() string                                        { return "user" }
func (allowActor) HasPermission(context.Context, string) (bool, error) { return true, nil }

// covers: F-security-014
func TestOperationRunDeniesAndAudits(t *testing.T) {
	cfg := config.NewConfig()
	cfg.Set("database.driver", "sqlite3")
	cfg.Set("database.name", filepath.Join(t.TempDir(), "op.sqlite"))
	database, err := db.NewDBFromConfig(cfg)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	sink := audit.NewSQLSink(database)
	if err := sink.EnsureSchema(context.Background()); err != nil {
		t.Fatalf("ensure audit schema: %v", err)
	}

	runner := operation.NewRunner(database, sink)
	called := false
	op := operation.Operation[struct{}, string]{
		Name:       "sec.test",
		Permission: "sec.do",
		Run: func(context.Context, operation.Transaction, operation.Actor, struct{}) (string, []operation.Effect, error) {
			called = true
			return "ok", nil, nil
		},
	}

	_, err = operation.Run(context.Background(), runner, op, struct{}{})
	if !errors.Is(err, operation.ErrDenied) {
		t.Fatalf("missing actor err=%v want ErrDenied", err)
	}
	if called {
		t.Fatal("operation ran without actor")
	}

	ctx := operation.WithActor(context.Background(), denyActor{})
	_, err = operation.Run(ctx, runner, op, struct{}{})
	if !errors.Is(err, operation.ErrDenied) {
		t.Fatalf("denied actor err=%v want ErrDenied", err)
	}
	if called {
		t.Fatal("operation ran for denied actor")
	}

	ctx = operation.WithActor(context.Background(), allowActor{})
	out, err := operation.Run(ctx, runner, op, struct{}{})
	if err != nil {
		t.Fatalf("allowed run: %v", err)
	}
	if out != "ok" || !called {
		t.Fatalf("unexpected result out=%q called=%v", out, called)
	}

	var deniedCount int
	row := database.QueryRowContext(context.Background(), database.Rebind("SELECT COUNT(*) FROM gosaz_audit_events WHERE outcome = $1"), string(audit.OutcomeDenied))
	if err := row.Scan(&deniedCount); err != nil {
		t.Fatalf("count denied audits: %v", err)
	}
	if deniedCount < 2 {
		t.Fatalf("denied audit count=%d want >=2", deniedCount)
	}
}

// covers: F-security-017
func TestFilterDefaultSecurityConfigDeniesAll(t *testing.T) {
	sec := filter.DefaultSecurityConfig()
	if sec.AllowAllFields {
		t.Fatal("default config must not allow all fields")
	}
	if len(sec.AllowedFields) != 0 {
		t.Fatalf("default AllowedFields must be empty, got %#v", sec.AllowedFields)
	}
	if sec.MaxJoinDepth <= 0 || sec.MaxConditions <= 0 || sec.MaxORBranches <= 0 || sec.TimeoutDuration <= 0 || sec.CostThreshold <= 0 {
		t.Fatalf("default limits must be configured: %#v", sec)
	}

	fs, err := filter.NewFilterSet[catalog.Product]()
	if err != nil {
		t.Fatalf("NewFilterSet[catalog.Product]: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/?name=foo", nil)
	_, err = fs.ApplyQueryParams(context.Background(), req)
	if err == nil {
		t.Fatal("expected error for unallowed field with default-deny config")
	}
}

// covers: F-security-022
func TestPasswordHashingBcryptNoPrehash(t *testing.T) {
	if identity.DefaultCost != 10 {
		t.Fatalf("DefaultCost=%d want 10", identity.DefaultCost)
	}
	if identity.DefaultCost != bcrypt.DefaultCost {
		t.Fatalf("DefaultCost=%d want bcrypt.DefaultCost=%d", identity.DefaultCost, bcrypt.DefaultCost)
	}
	if identity.MaxPasswordBytes != 72 {
		t.Fatalf("MaxPasswordBytes=%d want 72", identity.MaxPasswordBytes)
	}

	hash, err := identity.HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(hash, "$2") {
		t.Fatalf("hash not bcrypt: %q", hash)
	}
	cost, err := bcrypt.Cost([]byte(hash))
	if err != nil {
		t.Fatalf("bcrypt.Cost: %v", err)
	}
	if cost != 10 {
		t.Fatalf("bcrypt cost=%d want 10", cost)
	}
	if !identity.CheckPassword("correct horse battery staple", hash) {
		t.Fatal("CheckPassword rejected correct password")
	}
	if identity.CheckPassword("wrong", hash) {
		t.Fatal("CheckPassword accepted wrong password")
	}

	bcryptShaped := "$2b$12$not-a-real-hash-but-has-prefix"
	hash2, err := identity.HashPassword(bcryptShaped)
	if err != nil {
		t.Fatalf("HashPassword bcrypt-shaped: %v", err)
	}
	if hash2 == bcryptShaped {
		t.Fatal("HashPassword passed through bcrypt-shaped input")
	}
	if !identity.CheckPassword(bcryptShaped, hash2) {
		t.Fatal("hashed bcrypt-shaped input not verifiable")
	}

	tooLong := strings.Repeat("a", 73)
	_, err = identity.HashPassword(tooLong)
	if !errors.Is(err, identity.ErrPasswordTooLong) {
		t.Fatalf("too-long hash err=%v want ErrPasswordTooLong", err)
	}
	if identity.CheckPassword(tooLong, hash) {
		t.Fatal("CheckPassword should reject >72 byte password")
	}
}

// covers: F-security-026, F-security-029
func TestNewCSRFStandalone(t *testing.T) {
	csrf := server.NewCSRF()

	mux := http.NewServeMux()
	mux.HandleFunc("/write", func(w http.ResponseWriter, r *http.Request) {
		if !server.CSRFChecked(r) {
			http.Error(w, "csrf not checked", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	h := csrf.Middleware()(mux)

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/write", nil))
	if rr.Code != http.StatusNoContent {
		t.Fatalf("GET status=%d want 204", rr.Code)
	}

	req := httptest.NewRequest(http.MethodPost, "https://app.example/write", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("cross-site POST status=%d want 403", rr.Code)
	}

	if err := csrf.AddTrustedOrigin("https://store.example.com"); err != nil {
		t.Fatalf("AddTrustedOrigin: %v", err)
	}
	req = httptest.NewRequest(http.MethodPost, "https://app.example/write", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.Header.Set("Origin", "https://store.example.com")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("trusted-origin POST status=%d want 204", rr.Code)
	}

	csrf2 := server.NewCSRF()
	csrf2.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	}))
	h2 := csrf2.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	req = httptest.NewRequest(http.MethodPost, "https://app.example/write", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rr = httptest.NewRecorder()
	h2.ServeHTTP(rr, req)
	if rr.Code != http.StatusTeapot {
		t.Fatalf("custom deny status=%d want 418", rr.Code)
	}
}

func migrateRootFromHere(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "migrations"))
	if err != nil {
		t.Fatalf("migrations root: %v", err)
	}
	return root
}

// covers: F-security-013, F-security-016
func TestProductionRejectsMissingOrWeakOrDuplicateSecrets(t *testing.T) {
	migrationsRoot := migrateRootFromHere(t)
	mk := func(mut func(*config.Config)) *config.Config {
		cfg := config.NewConfig()
		cfg.Set("database.driver", "sqlite3")
		cfg.Set("database.name", filepath.Join(t.TempDir(), "app.sqlite"))
		cfg.Set("security.csrf_exempt_paths", []string{"/admin/api", "/api"})
		mut(cfg)
		return cfg
	}
	settingsFor := func(cfg *config.Config) *config.Settings {
		s := config.LoadSettings(cfg)
		s.App.Env = "production"
		s.Admin.Enabled = true
		s.Admin.Path = "/admin"
		return s
	}
	openDB := func(t *testing.T, cfg *config.Config) *db.DB {
		t.Helper()
		database, err := db.NewDBFromConfig(cfg)
		if err != nil {
			t.Fatalf("open db: %v", err)
		}
		t.Cleanup(func() { _ = database.Close() })
		return database
	}
	logger, err := gosazlog.NewLogger(true)
	if err != nil {
		t.Fatalf("logger: %v", err)
	}

	cases := []struct {
		name string
		cfg  *config.Config
	}{
		{"missing", mk(func(cfg *config.Config) {
			cfg.Set("security.secret_key", "")
			cfg.Set("security.session_secret", "")
		})},
		{"short", mk(func(cfg *config.Config) {
			cfg.Set("security.secret_key", "short")
			cfg.Set("security.session_secret", "also-short")
		})},
		{"duplicate", mk(func(cfg *config.Config) {
			v := "same-secret-value-32-bytes-minimum!!"
			cfg.Set("security.secret_key", v)
			cfg.Set("security.session_secret", v)
		})},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			database := openDB(t, tc.cfg)
			settings := settingsFor(tc.cfg)
			_, err := bootstrap.BuildServer(context.Background(), tc.cfg, settings, logger, database, migrationsRoot)
			if err == nil {
				t.Fatalf("expected production secret validation error for %s", tc.name)
			}
			if !strings.Contains(strings.ToLower(err.Error()), "secret") {
				t.Fatalf("error should mention secret: %v", err)
			}
		})
	}

	good := mk(func(cfg *config.Config) {
		cfg.Set("security.secret_key", "prod-secret-key-32-bytes-minimum!!")
		cfg.Set("security.session_secret", "prod-session-secret-32-bytes-min!!")
	})
	database := openDB(t, good)
	settings := settingsFor(good)
	srv, err := bootstrap.BuildServer(context.Background(), good, settings, logger, database, migrationsRoot)
	if err != nil {
		t.Fatalf("valid production secrets rejected: %v", err)
	}
	if srv == nil {
		t.Fatal("nil server")
	}
}
