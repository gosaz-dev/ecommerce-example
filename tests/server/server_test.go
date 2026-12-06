package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gosaz-dev/ecommerce-example/app/bootstrap"
	"github.com/gosaz-dev/gosaz/config"
	gosazlog "github.com/gosaz-dev/gosaz/log"
	"github.com/gosaz-dev/gosaz/server"
)

// covers: F-server-008
func TestHealthRegistryRegisterUnregisterUptime(t *testing.T) {
	reg := server.NewHealthRegistry()
	if reg.Uptime() < 0 {
		t.Fatalf("uptime negative")
	}
	time.Sleep(10 * time.Millisecond)
	if reg.Uptime() < 10*time.Millisecond {
		t.Fatalf("uptime did not advance: %v", reg.Uptime())
	}

	reg.RegisterFunc("ok", func(ctx context.Context) error { return nil })
	reg.Register("named", server.HealthCheckFunc(func(ctx context.Context) error { return nil }))
	reg.Unregister("named")
	reg.Unregister("missing") // no-op

	// Observe via a server health endpoint: only "ok" remains registered.
	app := newTestApp(t, nil)
	app.Server.Health().RegisterFunc("ok", func(ctx context.Context) error { return nil })
	app.Server.Health().Register("named2", server.HealthCheckFunc(func(ctx context.Context) error { return nil }))
	app.Server.Health().Unregister("named2")
	resp, err := http.Get(app.URL + "/health")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	body := mustJSON(t, readBody(t, resp))
	checks, _ := body["checks"].(map[string]any)
	if checks["ok"] != "healthy" {
		t.Fatalf("ok check = %v", checks["ok"])
	}
	if _, exists := checks["named2"]; exists {
		t.Fatalf("unregistered check still present: %v", checks)
	}
}

// covers: F-server-008, F-server-009
func TestHealthAndReadinessHandlers(t *testing.T) {
	app := newTestApp(t, nil)

	app.Server.Health().RegisterFunc("ok", func(ctx context.Context) error { return nil })
	app.Server.Health().RegisterFunc("broken", func(ctx context.Context) error { return errors.New("db host=secret.internal password=leak") })

	// Health: failing check => 503, public body does not leak internal error.
	resp, err := http.Get(app.URL + "/health")
	if err != nil {
		t.Fatalf("get health: %v", err)
	}
	defer resp.Body.Close()
	body := mustJSON(t, readBody(t, resp))
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("health status = %d body=%v", resp.StatusCode, body)
	}
	if body["status"] != "unhealthy" {
		t.Fatalf("health status field = %v", body["status"])
	}
	checks, _ := body["checks"].(map[string]any)
	if checks["ok"] != "healthy" {
		t.Fatalf("ok check = %v", checks["ok"])
	}
	if checks["broken"] != "unhealthy" {
		t.Fatalf("broken check = %v", checks["broken"])
	}
	// No raw error detail leaked.
	raw := fmtAny(body)
	if strings.Contains(raw, "secret.internal") || strings.Contains(raw, "leak") || strings.Contains(raw, "password") {
		t.Fatalf("health response leaked internal error: %s", raw)
	}

	// Readiness: also 503 and does not leak details.
	resp2, err := http.Get(app.URL + "/health/ready")
	if err != nil {
		t.Fatalf("get ready: %v", err)
	}
	defer resp2.Body.Close()
	body2 := mustJSON(t, readBody(t, resp2))
	if resp2.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("ready status = %d body=%v", resp2.StatusCode, body2)
	}
	if body2["status"] != "not ready" {
		t.Fatalf("ready status field = %v", body2["status"])
	}
	raw2 := fmtAny(body2)
	if strings.Contains(raw2, "secret.internal") || strings.Contains(raw2, "leak") {
		t.Fatalf("readiness response leaked internal error: %s", raw2)
	}
}

// covers: F-server-018
func TestReadinessPingsDBWhenWiredAndStandaloneUsesOnlyRegisteredChecks(t *testing.T) {
	// Standalone readiness handler (no DB wired) with no checks returns 200.
	standalone := server.ReadinessHandler()
	rr := httptest.NewRecorder()
	standalone.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("standalone readiness status = %d body=%s", rr.Code, rr.Body.String())
	}
	standaloneBody := mustJSON(t, rr.Body.Bytes())
	if standaloneBody["status"] != "ready" {
		t.Fatalf("standalone status = %v", standaloneBody["status"])
	}
	checks, _ := standaloneBody["checks"].(map[string]any)
	if len(checks) != 0 {
		t.Fatalf("standalone readiness should have no checks, got %v", checks)
	}

	// Wired into server.NewServer with a migrated DB but NO registered checks.
	// /health/ready pings the configured database automatically; /health runs only registered checks.
	app := newTestApp(t, nil)
	cfg := config.NewConfig()
	cfg.Set("security.secret_key", "test-security-secret-32-bytes-min!!")
	settings := config.LoadSettings(cfg)
	logger, err := gosazlog.NewLogger(true)
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	srv, err := server.NewServer(cfg, settings, logger, server.WithDatabase(app.DB))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts := httptest.NewServer(srv.Handler)
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/health/ready")
	if err != nil {
		t.Fatalf("get ready: %v", err)
	}
	body := mustJSON(t, readBody(t, resp))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("wired readiness status = %d body=%v", resp.StatusCode, body)
	}
	if body["status"] != "ready" {
		t.Fatalf("wired readiness status = %v", body["status"])
	}
	wiredChecks, _ := body["checks"].(map[string]any)
	if wiredChecks["database"] != "ready" {
		t.Fatalf("wired readiness missing/ unhealthy database check: %v", wiredChecks)
	}

	// /health on the wired server should run only registered checks (no automatic DB ping).
	respH, err := http.Get(ts.URL + "/health")
	if err != nil {
		t.Fatalf("get health: %v", err)
	}
	bodyH := mustJSON(t, readBody(t, respH))
	if respH.StatusCode != http.StatusOK {
		t.Fatalf("wired health status = %d body=%v", respH.StatusCode, bodyH)
	}
	hChecks, _ := bodyH["checks"].(map[string]any)
	if _, hasDB := hChecks["database"]; hasDB {
		t.Fatalf("/health should not include automatic database check when no checks registered: %v", hChecks)
	}
}

// covers: F-server-005, F-server-007, F-server-013, F-server-014
func TestMetricsAndInfoEndpointsGatedBySettings(t *testing.T) {
	app := newTestApp(t, func(cfg *config.Config, settings *config.Settings) {
		settings.Server.MetricsEnabled = true
		settings.Server.InfoEndpoint = true
	})

	// Metrics endpoint enabled.
	resp, body := app.DoJSON(t, http.MethodGet, "/metrics")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/metrics status = %d body=%s", resp.StatusCode, string(body))
	}
	m := mustJSON(t, body)
	if _, ok := m["uptime"]; !ok {
		t.Fatalf("/metrics missing uptime: %v", m)
	}

	// Info endpoint enabled.
	resp2, body2 := app.DoJSON(t, http.MethodGet, "/info")
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("/info status = %d body=%s", resp2.StatusCode, string(body2))
	}
	info := mustJSON(t, body2)
	if info["name"] == nil || info["version"] == nil || info["environment"] == nil {
		t.Fatalf("/info missing fields: %v", info)
	}
	if _, ok := info["debug"]; !ok {
		t.Fatalf("/info missing debug: %v", info)
	}
	if _, ok := info["uptime"]; !ok {
		t.Fatalf("/info missing uptime: %v", info)
	}

	// When disabled (default app), endpoints should not be exposed as 200 JSON.
	app2 := newTestApp(t, nil)
	resp3, _ := app2.DoJSON(t, http.MethodGet, "/metrics")
	if resp3.StatusCode == http.StatusOK {
		// could be 200 only if default happens to enable; default is false.
		t.Fatalf("/metrics should not be 200 when disabled")
	}
	resp4, _ := app2.DoJSON(t, http.MethodGet, "/info")
	if resp4.StatusCode == http.StatusOK {
		t.Fatalf("/info should not be 200 when disabled")
	}
}

// covers: F-server-006, F-server-015
func TestProfilingEndpointsGatedByProfilingAndDebug(t *testing.T) {
	// Enabled only when both enable_profiling and app.debug are true.
	app := newTestApp(t, func(cfg *config.Config, settings *config.Settings) {
		settings.Server.EnableProfiling = true
		settings.App.Debug = true
	})
	resp, body := app.DoJSON(t, http.MethodGet, "/debug/pprof/")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/debug/pprof/ status = %d body=%s", resp.StatusCode, string(body))
	}
	if !strings.Contains(string(body), "pprof") {
		t.Fatalf("/debug/pprof/ body does not look like pprof index: %q", string(body[:min(80, len(body))]))
	}

	// Debug off => not exposed.
	app2 := newTestApp(t, func(cfg *config.Config, settings *config.Settings) {
		settings.Server.EnableProfiling = true
		settings.App.Debug = false
	})
	resp2, _ := app2.DoJSON(t, http.MethodGet, "/debug/pprof/")
	if resp2.StatusCode == http.StatusOK {
		t.Fatalf("/debug/pprof/ should not be exposed when debug is false")
	}
}

// covers: F-server-004, F-server-016
func TestStaticFilesServedWhenConfigured(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("hello-static"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	app := newTestApp(t, func(cfg *config.Config, settings *config.Settings) {
		cfg.Set("server.static_files_path", dir)
		settings.Server.StaticFilesPath = dir
	})

	resp, err := http.Get(app.URL + "/static/hello.txt")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	b := readBody(t, resp)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d body=%s", resp.StatusCode, string(b))
	}
	if string(b) != "hello-static" {
		t.Fatalf("body = %q", string(b))
	}
}

// covers: F-server-003
func TestServerStartRefusesProductionDebug(t *testing.T) {
	cfg := config.NewConfig()
	cfg.Set("security.secret_key", "test-security-secret-32-bytes-min!!")
	cfg.Set("app.env", "production")
	cfg.Set("app.debug", true)
	settings := config.LoadSettings(cfg)
	settings.App.Env = "production"
	settings.App.Debug = true
	settings.Server.Host = "127.0.0.1"
	settings.Server.Port = "0"
	logger, err := gosazlog.NewLogger(true)
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	database := openFreshSQLite(t, cfg)
	migrationsRoot := locateMigrationsRoot(t)
	// Use bootstrap to migrate DB; it may refuse early (acceptable).
	_, buildErr := bootstrap.BuildServer(context.Background(), cfg, settings, logger, database, migrationsRoot)
	if buildErr != nil {
		msg := strings.ToLower(buildErr.Error())
		if strings.Contains(msg, "debug") || strings.Contains(msg, "production") {
			return // refused at construction
		}
		// If it failed for another reason (e.g. missing tables still), fall through to try NewServer.
	}
	srv, err := server.NewServer(cfg, settings, logger, server.WithDatabase(database))
	if err != nil {
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "debug") || strings.Contains(msg, "production") {
			return
		}
		t.Fatalf("NewServer: %v", err)
	}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Start() }()
	select {
	case err := <-errCh:
		if err == nil {
			t.Fatalf("expected Start() to refuse production+debug")
		}
		msg := strings.ToLower(err.Error())
		if !strings.Contains(msg, "debug") && !strings.Contains(msg, "production") {
			t.Fatalf("error = %v, want mention of production/debug", err)
		}
	case <-time.After(2 * time.Second):
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		t.Fatalf("Start() did not refuse production+debug; it started listening")
	}
}

func readBody(t *testing.T, resp *http.Response) []byte {
	t.Helper()
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return b
}

func fmtAny(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
