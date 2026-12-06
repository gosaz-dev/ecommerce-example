package config_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gosaz-dev/ecommerce-example/app/bootstrap"
	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	gosazlog "github.com/gosaz-dev/gosaz/log"
	gosazserver "github.com/gosaz-dev/gosaz/server"
)

// covers: F-config-005, F-config-040
func TestProfilingRoutesControlledByDebugAndProfiling(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	clearGOSAZEnv(t)

	// app.debug=true + server.enable_profiling=true (not production) => /debug/pprof/ is served.
	setEnv(t, "GOSAZ_APP_ENV", "development")
	setEnv(t, "GOSAZ_APP_DEBUG", "true")
	setEnv(t, "GOSAZ_SERVER_ENABLE_PROFILING", "true")
	setEnv(t, "GOSAZ_DATABASE_DRIVER", "sqlite3")
	setEnv(t, "GOSAZ_DATABASE_NAME", filepath.Join(root, "app.sqlite"))
	setEnv(t, "GOSAZ_SECURITY_SECRET_KEY", "this-is-a-very-long-secret-key-32b!")
	setEnv(t, "GOSAZ_SECURITY_SESSION_SECRET", "this-is-a-very-long-session-key-32!")

	cfg := config.NewConfig()
	settings := config.LoadSettings(cfg)
	logger, err := gosazlog.NewLogger(true)
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	database, err := db.NewDBFromConfig(cfg)
	if err != nil {
		t.Fatalf("NewDBFromConfig: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	srv, err := bootstrap.BuildServer(context.Background(), cfg, settings, logger, database, "../../migrations")
	if err != nil {
		t.Fatalf("BuildServer: %v", err)
	}
	ts := httptest.NewServer(srv.Handler)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/debug/pprof/")
	if err != nil {
		t.Fatalf("GET /debug/pprof/: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/debug/pprof/ status = %d, want 200 (debug=true, profiling=true)", resp.StatusCode)
	}

	// With debug=false (profiling still enabled) => not served.
	root2 := t.TempDir()
	// build a second server in a separate dir to avoid DB clash
	clearGOSAZEnv(t)
	t.Chdir(root2)
	setEnv(t, "GOSAZ_APP_ENV", "development")
	setEnv(t, "GOSAZ_APP_DEBUG", "false")
	setEnv(t, "GOSAZ_SERVER_ENABLE_PROFILING", "true")
	setEnv(t, "GOSAZ_DATABASE_DRIVER", "sqlite3")
	setEnv(t, "GOSAZ_DATABASE_NAME", filepath.Join(root2, "app2.sqlite"))
	setEnv(t, "GOSAZ_SECURITY_SECRET_KEY", "this-is-a-very-long-secret-key-32b!")
	setEnv(t, "GOSAZ_SECURITY_SESSION_SECRET", "this-is-a-very-long-session-key-32!")

	cfg2 := config.NewConfig()
	settings2 := config.LoadSettings(cfg2)
	database2, err := db.NewDBFromConfig(cfg2)
	if err != nil {
		t.Fatalf("NewDBFromConfig: %v", err)
	}
	t.Cleanup(func() { _ = database2.Close() })
	srv2, err := bootstrap.BuildServer(context.Background(), cfg2, settings2, logger, database2, "../../migrations")
	if err != nil {
		t.Fatalf("BuildServer: %v", err)
	}
	ts2 := httptest.NewServer(srv2.Handler)
	defer ts2.Close()

	resp2, err := http.Get(ts2.URL + "/debug/pprof/")
	if err != nil {
		t.Fatalf("GET /debug/pprof/: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusNotFound {
		t.Fatalf("/debug/pprof/ status = %d, want 404 when debug=false", resp2.StatusCode)
	}

	// Production rejects debug=true (F-config-040).
	clearGOSAZEnv(t)
	t.Chdir(root2)
	setEnv(t, "GOSAZ_APP_ENV", "production")
	setEnv(t, "GOSAZ_APP_DEBUG", "true")
	setEnv(t, "GOSAZ_SECURITY_SECRET_KEY", "this-is-a-very-long-secret-key-32b!")
	setEnv(t, "GOSAZ_SECURITY_SESSION_SECRET", "this-is-a-very-long-session-key-32!")
	setEnv(t, "GOSAZ_DATABASE_DRIVER", "sqlite3")
	setEnv(t, "GOSAZ_DATABASE_NAME", filepath.Join(root2, "app3.sqlite"))
	cfg3 := config.NewConfig()
	settings3 := config.LoadSettings(cfg3)
	_, err = gosazserver.NewServer(cfg3, settings3, logger)
	if err == nil {
		t.Fatalf("expected production+debug=true to be rejected")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "debug") {
		t.Fatalf("error should mention debug, got: %v", err)
	}
}

// covers: F-config-026
func TestStaticFilesServedFromConfiguredPath(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	clearGOSAZEnv(t)

	staticDir := filepath.Join(root, "public")
	if err := os.MkdirAll(staticDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(staticDir, "hello.txt"), []byte("hello-static"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	setEnv(t, "GOSAZ_SERVER_STATIC_FILES_PATH", staticDir)
	setEnv(t, "GOSAZ_DATABASE_DRIVER", "sqlite3")
	setEnv(t, "GOSAZ_DATABASE_NAME", filepath.Join(root, "app.sqlite"))
	setEnv(t, "GOSAZ_SECURITY_SECRET_KEY", "this-is-a-very-long-secret-key-32b!")
	setEnv(t, "GOSAZ_SECURITY_SESSION_SECRET", "this-is-a-very-long-session-key-32!")

	cfg := config.NewConfig()
	settings := config.LoadSettings(cfg)
	logger, err := gosazlog.NewLogger(true)
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	database, err := db.NewDBFromConfig(cfg)
	if err != nil {
		t.Fatalf("NewDBFromConfig: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	srv, err := bootstrap.BuildServer(context.Background(), cfg, settings, logger, database, "../../migrations")
	if err != nil {
		t.Fatalf("BuildServer: %v", err)
	}
	ts := httptest.NewServer(srv.Handler)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/static/hello.txt")
	if err != nil {
		t.Fatalf("GET /static/hello.txt: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if string(body) != "hello-static" {
		t.Fatalf("body = %q, want %q", string(body), "hello-static")
	}
}

// covers: F-config-048
func TestServerBinaryExitsOnUnreachablePostgres(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "serverbin")
	build := exec.Command("go", "build", "-o", bin, "./cmd/server")
	build.Dir = "../.." // tests/config -> repo root
	out, err := build.CombinedOutput()
	if err != nil {
		t.Fatalf("build ./cmd/server: %v\n%s", err, out)
	}

	cmd := exec.Command(bin)
	cmd.Dir = root
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
		"GOSAZ_DATABASE_DRIVER=postgres",
		"GOSAZ_DATABASE_HOST=127.0.0.1",
		"GOSAZ_DATABASE_PORT=1",
		"GOSAZ_DATABASE_USER=postgres",
		"GOSAZ_DATABASE_PASSWORD=postgres",
		"GOSAZ_DATABASE_NAME=nosuchdb",
		"GOSAZ_DATABASE_SSLMODE=disable",
		"GOSAZ_REQUIRE_POSTGRES=1",
		"GOSAZ_APP_ENV=development",
	}
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf

	if err := cmd.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatalf("expected non-zero exit, output:\n%s", buf.String())
		}
		exitErr, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("expected ExitError, got %v\n%s", err, buf.String())
		}
		if exitErr.ExitCode() != 1 {
			t.Fatalf("exit code = %d, want 1\n%s", exitErr.ExitCode(), buf.String())
		}
		lower := strings.ToLower(buf.String())
		if !strings.Contains(lower, "connect") && !strings.Contains(lower, "ping") && !strings.Contains(lower, "database") && !strings.Contains(lower, "postgres") {
			t.Fatalf("expected DB connection error in output, got:\n%s", buf.String())
		}
	case <-time.After(15 * time.Second):
		_ = cmd.Process.Signal(syscall.SIGKILL)
		t.Fatalf("server did not exit on unreachable postgres; output:\n%s", buf.String())
	}
}

// covers: F-config-050, F-config-051
func TestCSRFTrustedOriginsAllowlistedForCrossOriginWrites(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	clearGOSAZEnv(t)

	setEnv(t, "GOSAZ_SECURITY_CSRF_TRUSTED_ORIGINS", "https://shop.example.com")
	setEnv(t, "GOSAZ_DATABASE_DRIVER", "sqlite3")
	setEnv(t, "GOSAZ_DATABASE_NAME", filepath.Join(root, "app.sqlite"))
	setEnv(t, "GOSAZ_SECURITY_SECRET_KEY", "this-is-a-very-long-secret-key-32b!")
	setEnv(t, "GOSAZ_SECURITY_SESSION_SECRET", "this-is-a-very-long-session-key-32!")

	cfg := config.NewConfig()
	settings := config.LoadSettings(cfg)
	logger, err := gosazlog.NewLogger(true)
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	database, err := db.NewDBFromConfig(cfg)
	if err != nil {
		t.Fatalf("NewDBFromConfig: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	srv, err := bootstrap.BuildServer(context.Background(), cfg, settings, logger, database, "../../migrations")
	if err != nil {
		t.Fatalf("BuildServer: %v", err)
	}
	ts := httptest.NewServer(srv.Handler)
	defer ts.Close()

	// Trusted origin: cross-origin state-changing request is NOT rejected by CSRF.
	body := bytes.NewBufferString(`{"username":"nobody","password":"bad"}`)
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/auth/login", body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://shop.example.com")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST trusted origin: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden {
		t.Fatalf("trusted origin request was rejected by CSRF (status 403); want not 403")
	}

	// Evil origin: same cross-origin state-changing request IS rejected by CSRF.
	body2 := bytes.NewBufferString(`{"username":"nobody","password":"bad"}`)
	req2, err := http.NewRequest(http.MethodPost, ts.URL+"/api/auth/login", body2)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Origin", "https://evil.example.com")
	req2.Header.Set("Sec-Fetch-Site", "cross-site")
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatalf("POST evil origin: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusForbidden {
		t.Fatalf("evil origin status = %d, want 403 (CSRF rejection)", resp2.StatusCode)
	}
}
