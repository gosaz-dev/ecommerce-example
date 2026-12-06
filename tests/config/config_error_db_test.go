package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/server"
)

// covers: F-config-014, F-config-015, F-config-016, F-config-017
func TestErrorSettingsMappingAndIdempotencyStoreType(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	clearGOSAZEnv(t)

	writeFile(t, filepath.Join(root, "config.yaml"), `
errors:
  problem_details:
    type_base_url: "https://shop.example.com/problems"
    include_stack_trace: true
    include_internal_details: true
  request_id:
    header_name: "X-Correlation-ID"
    generate_if_missing: false
    include_in_response: false
  sanitization:
    hide_database_errors: false
    hide_stack_traces: false
    redact_pii: false
  idempotency:
    enabled: false
    header_name: "X-Idem-Key"
    cache_ttl: 7200
    store_type: "memory"
    max_nesting_depth: 7
`)
	cfg := config.NewConfig()
	s := config.LoadSettings(cfg)

	// F-config-014
	if s.Errors.ProblemDetails.TypeBaseURL != "https://shop.example.com/problems" {
		t.Fatalf("type_base_url = %q", s.Errors.ProblemDetails.TypeBaseURL)
	}
	if !s.Errors.ProblemDetails.IncludeStackTrace || !s.Errors.ProblemDetails.IncludeInternalDetails {
		t.Fatalf("problem_details bools wrong: %+v", s.Errors.ProblemDetails)
	}

	// F-config-015
	if s.Errors.RequestID.HeaderName != "X-Correlation-ID" {
		t.Fatalf("request_id.header_name = %q", s.Errors.RequestID.HeaderName)
	}
	if s.Errors.RequestID.GenerateIfMissing || s.Errors.RequestID.IncludeInResponse {
		t.Fatalf("request_id bools wrong: %+v", s.Errors.RequestID)
	}

	// F-config-016
	if s.Errors.Sanitization.HideDatabaseErrors || s.Errors.Sanitization.HideStackTraces || s.Errors.Sanitization.RedactPII {
		t.Fatalf("sanitization bools wrong: %+v", s.Errors.Sanitization)
	}

	// F-config-017
	if s.Errors.Idempotency.Enabled {
		t.Fatalf("idempotency.enabled should be false")
	}
	if s.Errors.Idempotency.HeaderName != "X-Idem-Key" {
		t.Fatalf("idempotency.header_name = %q", s.Errors.Idempotency.HeaderName)
	}
	if s.Errors.Idempotency.CacheTTL != 7200 {
		t.Fatalf("idempotency.cache_ttl = %d", s.Errors.Idempotency.CacheTTL)
	}
	if s.Errors.Idempotency.StoreType != "memory" {
		t.Fatalf("idempotency.store_type = %q", s.Errors.Idempotency.StoreType)
	}
	if s.Errors.Idempotency.MaxNestingDepth != 7 {
		t.Fatalf("idempotency.max_nesting_depth = %d", s.Errors.Idempotency.MaxNestingDepth)
	}

	// Defaults from the framework when not set.
	root2 := t.TempDir()
	t.Chdir(root2)
	clearGOSAZEnv(t)
	cfg2 := config.NewConfig()
	d := config.LoadSettings(cfg2)
	if d.Errors.RequestID.HeaderName != "X-Request-ID" || !d.Errors.RequestID.GenerateIfMissing || !d.Errors.RequestID.IncludeInResponse {
		t.Fatalf("request_id defaults wrong: %+v", d.Errors.RequestID)
	}
	if !d.Errors.Sanitization.HideDatabaseErrors || !d.Errors.Sanitization.HideStackTraces || !d.Errors.Sanitization.RedactPII {
		t.Fatalf("sanitization defaults wrong: %+v", d.Errors.Sanitization)
	}
	if !d.Errors.Idempotency.Enabled || d.Errors.Idempotency.HeaderName != "Idempotency-Key" || d.Errors.Idempotency.CacheTTL != 3600 || d.Errors.Idempotency.StoreType != "memory" || d.Errors.Idempotency.MaxNestingDepth != 10 {
		t.Fatalf("idempotency defaults wrong: %+v", d.Errors.Idempotency)
	}

	// store_type behavior (F-config-017): unknown value => error; database with nil db => error.
	_, err := server.IdempotencyMiddlewareFromSettings(config.IdempotencySettings{Enabled: true, StoreType: "bogus", CacheTTL: 60, HeaderName: "Idempotency-Key"}, nil)
	if err == nil || !strings.Contains(err.Error(), "unsupported idempotency store_type") {
		t.Fatalf("expected unsupported store_type error, got %v", err)
	}
	_, err = server.IdempotencyMiddlewareFromSettings(config.IdempotencySettings{Enabled: true, StoreType: "database", CacheTTL: 60, HeaderName: "Idempotency-Key"}, nil)
	if err == nil || !strings.Contains(err.Error(), "requires a non-nil database") {
		t.Fatalf("expected nil-database error, got %v", err)
	}
	// memory store is accepted.
	mw, err := server.IdempotencyMiddlewareFromSettings(config.IdempotencySettings{Enabled: true, StoreType: "memory", CacheTTL: 60, HeaderName: "Idempotency-Key", MaxNestingDepth: 10}, nil)
	if err != nil || mw == nil {
		t.Fatalf("memory store should be accepted: mw=%v err=%v", mw, err)
	}
}

// covers: F-config-037
func TestPostgresDSNQuotingAndEmptyPassword(t *testing.T) {
	dsn := db.PostgresKeywordDSN("db host", 5432, "user name", "p@ss word'\\", "my db", "require")
	// Values must be quoted (single-quoted keyword DSN).
	for _, want := range []string{"host='db host'", "port=", "user='user name'", "dbname='my db'", "sslmode='require'"} {
		if !strings.Contains(dsn, want) {
			t.Fatalf("dsn missing %q: %s", want, dsn)
		}
	}
	if !strings.Contains(dsn, "password='") {
		t.Fatalf("dsn missing quoted password: %s", dsn)
	}
	// Empty password is omitted so PGPASSWORD/pgpass can apply.
	dsn2 := db.PostgresKeywordDSN("localhost", 5432, "postgres", "", "app", "disable")
	if strings.Contains(dsn2, "password=") {
		t.Fatalf("empty password must be omitted: %s", dsn2)
	}
}

// covers: F-config-013, F-config-036
func TestDatabasePoolConfigFromConfig(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	clearGOSAZEnv(t)
	setEnv(t, "GOSAZ_DATABASE_MAX_OPEN_CONNS", "55")
	setEnv(t, "GOSAZ_DATABASE_MAX_IDLE_CONNS", "12")
	setEnv(t, "GOSAZ_DATABASE_CONN_MAX_LIFETIME", "9m")
	setEnv(t, "GOSAZ_DATABASE_CONN_MAX_IDLE_TIME", "4m")

	cfg := config.NewConfig()
	pool := cfg.GetPoolConfig()
	if pool.MaxOpenConns != 55 || pool.MaxIdleConns != 12 || pool.ConnMaxLifetime != 9*time.Minute || pool.ConnMaxIdleTime != 4*time.Minute {
		t.Fatalf("pool config = %+v", pool)
	}

	// Defaults via GetPoolConfig too.
	clearGOSAZEnv(t)
	cfg2 := config.NewConfig()
	pool2 := cfg2.GetPoolConfig()
	if pool2.MaxOpenConns != 25 || pool2.MaxIdleConns != 10 || pool2.ConnMaxLifetime != 5*time.Minute || pool2.ConnMaxIdleTime != 2*time.Minute {
		t.Fatalf("pool defaults = %+v", pool2)
	}
	_ = os.DevNull
}

// Verifies NewDBFromConfig pings and returns an error for unreachable DB
// (supports F-config-048; the process-exit-1 part is proven in config_running_behaviour_test.go).
func TestNewDBFromConfigPingFailureReturnsError(t *testing.T) {
	// The documented claim states "db.NewDBFromConfig pings the configured
	// database on startup and exits with status 1 on failure". The ping+error
	// is directly provable; process exit is the caller's (main.go) responsibility.
	root := t.TempDir()
	t.Chdir(root)
	clearGOSAZEnv(t)
	setEnv(t, "GOSAZ_DATABASE_DRIVER", "postgres")
	setEnv(t, "GOSAZ_DATABASE_HOST", "127.0.0.1")
	setEnv(t, "GOSAZ_DATABASE_PORT", "1") // closed port
	setEnv(t, "GOSAZ_DATABASE_USER", "postgres")
	setEnv(t, "GOSAZ_DATABASE_PASSWORD", "postgres")
	setEnv(t, "GOSAZ_DATABASE_NAME", "nosuchdb")
	setEnv(t, "GOSAZ_DATABASE_SSLMODE", "disable")

	cfg := config.NewConfig()
	database, err := db.NewDBFromConfig(cfg)
	if err == nil {
		if database != nil {
			_ = database.Close()
		}
		t.Fatalf("expected ping/connect error for unreachable database")
	}
	if !strings.Contains(err.Error(), "ping") && !strings.Contains(err.Error(), "connect") && !strings.Contains(err.Error(), "failed") {
		t.Fatalf("expected ping/connect failure error, got: %v", err)
	}
}
