package config_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	gosazlog "github.com/gosaz-dev/gosaz/log"
	"github.com/gosaz-dev/gosaz/server"
	"github.com/gosaz-dev/gosaz/stores"
	_ "github.com/mattn/go-sqlite3"
)

// covers: F-config-032
func TestGracefulTimeoutConfigAndDrainHonored(t *testing.T) {
	// Env mapping.
	t.Setenv("GOSAZ_SERVER_GRACEFUL_TIMEOUT", "45")
	cfg := config.NewConfig()
	settings := config.LoadSettings(cfg)
	if settings.Server.GracefulTimeout != 45 {
		t.Fatalf("GracefulTimeout=%d want 45 (from env)", settings.Server.GracefulTimeout)
	}

	// Drain behavior honours configured timeout.
	database, err := db.NewDBWithDriver("sqlite3", filepath.Join(t.TempDir(), "grace.sqlite"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	// Do not defer close; Shutdown closes DB.
	if err := stores.Migrate(context.Background(), database); err != nil {
		t.Fatalf("migrate stores: %v", err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	cfg3 := config.NewConfig()
	cfg3.Set("security.secret_key", "test-security-secret-32-bytes-min!!")
	cfg3.Set("security.session_secret", "test-session-secret-32-bytes-min!!!")
	settings3 := config.LoadSettings(cfg3)
	settings3.Security.SecretKey = "test-security-secret-32-bytes-min!!"
	settings3.Security.SessionSecret = "test-session-secret-32-bytes-min!!!"
	settings3.Server.Host = "127.0.0.1"
	settings3.Server.Port = strconv.Itoa(port)
	settings3.Server.GracefulTimeout = 1 // 1 second

	logger, err := gosazlog.NewLogger(true)
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	srv, err := server.NewServer(cfg3, settings3, logger, server.WithDatabase(database))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	started := make(chan struct{}, 1)
	release := make(chan struct{})
	srv.RegisterRoutes(func(r *server.Router) {
		r.Get("/slow", func(w http.ResponseWriter, req *http.Request) {
			select {
			case started <- struct{}{}:
			default:
			}
			select {
			case <-req.Context().Done():
			case <-release:
			case <-time.After(5 * time.Second):
			}
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "done")
		})
	})

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Start() }()

	// wait for server ready
	base := "http://127.0.0.1:" + strconv.Itoa(port)
	ready := false
	for i := 0; i < 50; i++ {
		resp, err := http.Get(base + "/health")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == 200 {
				ready = true
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !ready {
		t.Fatal("server did not become ready")
	}

	reqDone := make(chan struct{})
	go func() {
		defer close(reqDone)
		resp, err := http.Get(base + "/slow")
		if err == nil {
			_ = resp.Body.Close()
		}
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("slow request did not start")
	}

	shutdownStart := time.Now()
	shutdownErr := srv.Shutdown(context.Background())
	elapsed := time.Since(shutdownStart)

	if shutdownErr != nil {
		// Shutdown may return context deadline exceeded when drain times out; that's acceptable
		// as long as it honored the configured timeout.
		t.Logf("shutdown returned: %v", shutdownErr)
	}
	if elapsed > 3*time.Second {
		t.Fatalf("shutdown took %v; graceful_timeout=1s was not honoured (drain waited too long)", elapsed)
	}
	if elapsed < 200*time.Millisecond {
		t.Fatalf("shutdown returned too fast (%v); did not attempt to drain", elapsed)
	}

	// Release the slow handler and let the in-flight request finish.
	close(release)
	select {
	case <-reqDone:
	case <-time.After(3 * time.Second):
		// best effort cleanup
	}
}
