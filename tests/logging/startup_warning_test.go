package logging_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/config"
	gosazlog "github.com/gosaz-dev/gosaz/log"
	"github.com/gosaz-dev/gosaz/server"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

// covers: F-logging-008
func TestMalformedLoggingOutputsWarnedAtServerStartup(t *testing.T) {
	// Get a migrated DB via harness.
	app := harness.New(t)

	cfg := config.NewConfig()
	cfg.Set("security.secret_key", "test-security-secret-32-bytes-min!!")
	cfg.Set("logging.outputs", "not-a-list")
	settings := config.LoadSettings(cfg)
	settings.Server.Host = "127.0.0.1"
	settings.Server.Port = "0"

	core, obs := observer.New(zapcore.InfoLevel)
	logger := &gosazlog.Logger{Logger: zap.New(core)}

	srv, err := server.NewServer(cfg, settings, logger, server.WithDatabase(app.DB))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Start() }()
	// Give startup time to emit warnings.
	time.Sleep(200 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
	select {
	case <-errCh:
	case <-time.After(2 * time.Second):
	}

	entries := obs.All()
	found := false
	for _, e := range entries {
		msg := strings.ToLower(e.Message + " " + fmtFields(e.Context))
		if strings.Contains(msg, "logging") && (strings.Contains(msg, "output") || strings.Contains(msg, "malformed") || strings.Contains(msg, "ignored")) {
			found = true
			break
		}
	}
	if !found {
		var msgs []string
		for _, e := range entries {
			msgs = append(msgs, e.Message+"|"+fmtFields(e.Context))
		}
		t.Fatalf("expected startup warning about malformed logging.outputs, got logs: %v", msgs)
	}
}

func fmtFields(fields []zapcore.Field) string {
	var parts []string
	for _, f := range fields {
		parts = append(parts, f.Key+"="+f.String)
	}
	return strings.Join(parts, ",")
}
