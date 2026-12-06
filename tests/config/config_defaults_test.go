package config_test

import (
	"testing"
	"time"

	"github.com/gosaz-dev/gosaz/config"
)

// covers: F-config-002, F-config-003, F-config-004, F-config-006, F-config-007, F-config-008, F-config-009, F-config-010, F-config-011, F-config-012, F-config-013, F-config-023, F-config-024, F-config-025, F-config-027, F-config-028, F-config-029, F-config-030, F-config-031, F-config-033, F-config-035, F-config-036, F-config-041, F-config-042, F-config-043, F-config-044, F-config-045, F-config-046, F-config-047
func TestConfigDefaultsAndEnvMapping(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root) // no config.yaml / .env here
	clearGOSAZEnv(t)

	cfg := config.NewConfig()
	s := config.LoadSettings(cfg)

	// App defaults (F-config-002..005)
	if s.App.Name != "gosaz" {
		t.Fatalf("app.name default = %q, want gosaz", s.App.Name)
	}
	if s.App.Env != "development" {
		t.Fatalf("app.env default = %q, want development", s.App.Env)
	}
	if s.App.Version != "0.1.0" {
		t.Fatalf("app.version default = %q, want 0.1.0", s.App.Version)
	}
	if s.App.Debug != false {
		t.Fatalf("app.debug default = %v, want false", s.App.Debug)
	}

	// Database defaults (F-config-006..013,033,035,036,046,047)
	if s.Database.Driver != "postgres" {
		t.Fatalf("database.driver default = %q, want postgres", s.Database.Driver)
	}
	if s.Database.Host != "localhost" {
		t.Fatalf("database.host default = %q, want localhost", s.Database.Host)
	}
	if s.Database.Port != 5432 {
		t.Fatalf("database.port default = %d, want 5432", s.Database.Port)
	}
	if s.Database.User != "postgres" {
		t.Fatalf("database.user default = %q, want postgres", s.Database.User)
	}
	if s.Database.Password != "" {
		t.Fatalf("database.password default = %q, want empty", s.Database.Password)
	}
	if s.Database.Name != "gosaz" {
		t.Fatalf("database.name default = %q, want gosaz", s.Database.Name)
	}
	if s.Database.SSLMode != "disable" {
		t.Fatalf("database.sslmode default = %q, want disable", s.Database.SSLMode)
	}
	if s.Database.MaxOpenConns != 25 {
		t.Fatalf("database.max_open_conns default = %d, want 25", s.Database.MaxOpenConns)
	}
	if s.Database.MaxIdleConns != 10 {
		t.Fatalf("database.max_idle_conns default = %d, want 10", s.Database.MaxIdleConns)
	}
	if s.Database.ConnMaxLifetime != 5*time.Minute {
		t.Fatalf("database.conn_max_lifetime default = %v, want 5m", s.Database.ConnMaxLifetime)
	}
	if s.Database.ConnMaxIdleTime != 2*time.Minute {
		t.Fatalf("database.conn_max_idle_time default = %v, want 2m", s.Database.ConnMaxIdleTime)
	}

	// Server defaults (F-config-023..032,043,044,045)
	if s.Server.Host != "localhost" {
		t.Fatalf("server.host default = %q, want localhost", s.Server.Host)
	}
	if s.Server.Port != "8000" {
		t.Fatalf("server.port default = %q, want 8000", s.Server.Port)
	}
	if s.Server.ReadTimeout != 30 {
		t.Fatalf("server.read_timeout default = %d, want 30", s.Server.ReadTimeout)
	}
	if s.Server.WriteTimeout != 30 {
		t.Fatalf("server.write_timeout default = %d, want 30", s.Server.WriteTimeout)
	}
	if s.Server.GracefulTimeout != 30 {
		t.Fatalf("server.graceful_timeout default = %d, want 30", s.Server.GracefulTimeout)
	}
	if s.Server.MaxRequestSize != 10*1024*1024 {
		t.Fatalf("server.max_request_size default = %d, want %d", s.Server.MaxRequestSize, 10*1024*1024)
	}
	if s.Server.StaticFilesPath != "" {
		t.Fatalf("server.static_files_path default = %q, want empty", s.Server.StaticFilesPath)
	}
	if s.Server.HealthCheckPath != "/health" {
		t.Fatalf("server.health_check_path default = %q, want /health", s.Server.HealthCheckPath)
	}
	if s.Server.MetricsEnabled != false {
		t.Fatalf("server.metrics_enabled default = %v, want false", s.Server.MetricsEnabled)
	}
	if s.Server.MetricsPath != "/metrics" {
		t.Fatalf("server.metrics_path default = %q, want /metrics", s.Server.MetricsPath)
	}
	if s.Server.EnableProfiling != false {
		t.Fatalf("server.enable_profiling default = %v, want false", s.Server.EnableProfiling)
	}
	if s.Server.InfoEndpoint != false {
		t.Fatalf("server.info_endpoint default = %v, want false", s.Server.InfoEndpoint)
	}
	if len(s.Server.TrustedProxies) != 0 {
		t.Fatalf("server.trusted_proxies default = %v, want empty/nil", s.Server.TrustedProxies)
	}

	// Logging defaults (F-config-041,042)
	if s.Logging.Level != "info" {
		t.Fatalf("logging.level default = %q, want info", s.Logging.Level)
	}
	if s.Logging.Format != "json" {
		t.Fatalf("logging.format default = %q, want json", s.Logging.Format)
	}
}

// covers: F-config-002, F-config-003, F-config-004, F-config-006, F-config-007, F-config-008, F-config-009, F-config-010, F-config-011, F-config-012, F-config-013, F-config-023, F-config-024, F-config-025, F-config-027, F-config-028, F-config-029, F-config-030, F-config-031, F-config-033, F-config-035, F-config-036, F-config-038, F-config-041, F-config-042, F-config-043, F-config-044, F-config-045, F-config-046, F-config-047
func TestConfigEnvMapping(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	clearGOSAZEnv(t)

	setEnv(t, "GOSAZ_APP_NAME", "myapp")
	setEnv(t, "GOSAZ_APP_ENV", "staging")
	setEnv(t, "GOSAZ_APP_VERSION", "2.3.4")
	setEnv(t, "GOSAZ_APP_DEBUG", "true")

	setEnv(t, "GOSAZ_DATABASE_DRIVER", "sqlite3")
	setEnv(t, "GOSAZ_DATABASE_HOST", "db.example")
	setEnv(t, "GOSAZ_DATABASE_PORT", "6543")
	setEnv(t, "GOSAZ_DATABASE_USER", "alice")
	setEnv(t, "GOSAZ_DATABASE_PASSWORD", "s3cret")
	setEnv(t, "GOSAZ_DATABASE_NAME", "mydb")
	setEnv(t, "GOSAZ_DATABASE_SSLMODE", "require")
	setEnv(t, "GOSAZ_DATABASE_MAX_OPEN_CONNS", "50")
	setEnv(t, "GOSAZ_DATABASE_MAX_IDLE_CONNS", "20")
	setEnv(t, "GOSAZ_DATABASE_CONN_MAX_LIFETIME", "10m")
	setEnv(t, "GOSAZ_DATABASE_CONN_MAX_IDLE_TIME", "3m")

	setEnv(t, "GOSAZ_SERVER_HOST", "0.0.0.0")
	setEnv(t, "GOSAZ_SERVER_PORT", "9090")
	setEnv(t, "GOSAZ_SERVER_READ_TIMEOUT", "11")
	setEnv(t, "GOSAZ_SERVER_WRITE_TIMEOUT", "12")
	setEnv(t, "GOSAZ_SERVER_GRACEFUL_TIMEOUT", "13")
	setEnv(t, "GOSAZ_SERVER_MAX_REQUEST_SIZE", "2048")
	setEnv(t, "GOSAZ_SERVER_STATIC_FILES_PATH", "/srv/static")
	setEnv(t, "GOSAZ_SERVER_HEALTH_CHECK_PATH", "/healthz")
	setEnv(t, "GOSAZ_SERVER_METRICS_ENABLED", "true")
	setEnv(t, "GOSAZ_SERVER_METRICS_PATH", "/prom")
	setEnv(t, "GOSAZ_SERVER_ENABLE_PROFILING", "true")
	setEnv(t, "GOSAZ_SERVER_INFO_ENDPOINT", "true")
	setEnv(t, "GOSAZ_SERVER_TRUSTED_PROXIES", "10.0.0.1,10.0.0.0/8")

	setEnv(t, "GOSAZ_LOGGING_LEVEL", "debug")
	setEnv(t, "GOSAZ_LOGGING_FORMAT", "console")

	cfg := config.NewConfig()
	s := config.LoadSettings(cfg)

	if s.App.Name != "myapp" || s.App.Env != "staging" || s.App.Version != "2.3.4" || !s.App.Debug {
		t.Fatalf("app mapping wrong: %+v", s.App)
	}
	if s.Database.Driver != "sqlite3" || s.Database.Host != "db.example" || s.Database.Port != 6543 || s.Database.User != "alice" || s.Database.Password != "s3cret" || s.Database.Name != "mydb" || s.Database.SSLMode != "require" {
		t.Fatalf("database mapping wrong: %+v", s.Database)
	}
	if s.Database.MaxOpenConns != 50 || s.Database.MaxIdleConns != 20 || s.Database.ConnMaxLifetime != 10*time.Minute || s.Database.ConnMaxIdleTime != 3*time.Minute {
		t.Fatalf("database pool mapping wrong: %+v", s.Database)
	}
	if s.Server.Host != "0.0.0.0" || s.Server.Port != "9090" || s.Server.ReadTimeout != 11 || s.Server.WriteTimeout != 12 || s.Server.GracefulTimeout != 13 || s.Server.MaxRequestSize != 2048 {
		t.Fatalf("server mapping wrong: %+v", s.Server)
	}
	if s.Server.StaticFilesPath != "/srv/static" || s.Server.HealthCheckPath != "/healthz" || !s.Server.MetricsEnabled || s.Server.MetricsPath != "/prom" || !s.Server.EnableProfiling || !s.Server.InfoEndpoint {
		t.Fatalf("server flags mapping wrong: %+v", s.Server)
	}
	if len(s.Server.TrustedProxies) != 2 || s.Server.TrustedProxies[0] != "10.0.0.1" || s.Server.TrustedProxies[1] != "10.0.0.0/8" {
		t.Fatalf("trusted_proxies mapping wrong: %#v", s.Server.TrustedProxies)
	}
	if s.Logging.Level != "debug" || s.Logging.Format != "console" {
		t.Fatalf("logging mapping wrong: %+v", s.Logging)
	}
}
