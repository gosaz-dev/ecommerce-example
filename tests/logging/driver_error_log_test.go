package logging_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	apierrors "github.com/gosaz-dev/gosaz/api/errors"
	gosazlog "github.com/gosaz-dev/gosaz/log"
)

// covers: F-logging-003, F-logging-012
func TestAPILogsSanitizedDriverErrorWithoutRawValues(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()

	// Find an existing category slug to trigger a unique constraint violation.
	var existingSlug string
	if err := app.DB.QueryRowContext(ctx, "SELECT slug FROM categories LIMIT 1").Scan(&existingSlug); err != nil {
		t.Fatalf("read existing category slug: %v", err)
	}

	logPath := filepath.Join(t.TempDir(), "api.log")
	logger, err := gosazlog.NewLoggerFromConfig(&gosazlog.LoggingConfig{
		Level:  gosazlog.LevelInfo,
		Format: gosazlog.FormatJSON,
		Outputs: []gosazlog.OutputConfig{
			{Type: gosazlog.OutputFile, Enabled: true, Level: gosazlog.LevelInfo, Format: gosazlog.FormatJSON,
				File: gosazlog.FileOutputConfig{Path: logPath, Rotation: gosazlog.RotationConfig{MaxSize: 100, MaxAge: 1, MaxBackups: 1}}},
		},
	})
	if err != nil {
		t.Fatalf("new logger: %v", err)
	}
	defer func() { _ = logger.Close() }()

	// Trigger a real DB constraint violation, then pass it through the API error handler.
	sentinel := "LEAKYSECRETVAL123"
	_, dbErr := app.DB.ExecContext(ctx, app.DB.Rebind(
		"INSERT INTO categories (name, slug, sort_order, level, is_active, created_at, updated_at) VALUES ($1,$2,0,0,true,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)"),
		"leak-"+sentinel, existingSlug)
	if dbErr == nil {
		t.Fatal("expected DB constraint violation")
	}

	h := apierrors.NewHandler(&apierrors.HandlerConfig{
		Logger:    logger.Logger,
		Sanitizer: apierrors.DefaultSanitizer(),
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/categories/", nil)
	rec := httptest.NewRecorder()
	h.HandleError(rec, req, dbErr)
	if rec.Code < 400 {
		t.Fatalf("expected error status from handler, got %d", rec.Code)
	}

	_ = logger.Sync()
	logBytes, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	logText := string(logBytes)
	if logText == "" {
		t.Fatal("log file is empty")
	}

	hasCode := strings.Contains(logText, "sqlstate") || strings.Contains(logText, "sqlite_code") || strings.Contains(logText, "23505") || strings.Contains(logText, "2067")
	if !hasCode {
		t.Fatalf("log missing SQLSTATE/SQLite code (status=%d): %s", rec.Code, tail(logText, 4000))
	}
	hasConstraint := strings.Contains(strings.ToLower(logText), "constraint") || strings.Contains(logText, "db_table") || strings.Contains(strings.ToLower(logText), "slug")
	if !hasConstraint {
		t.Fatalf("log missing constraint/table/column info: %s", tail(logText, 4000))
	}
	// Must not leak raw row values or raw driver message/detail.
	if strings.Contains(logText, sentinel) {
		t.Fatalf("log leaked raw sentinel value: %s", tail(logText, 4000))
	}
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}
