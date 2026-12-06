package filters_test

import (
	"path/filepath"
	"testing"

	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
)

func openTestDB(t *testing.T) *db.DB {
	t.Helper()
	cfg := config.NewConfig()
	cfg.Set("database.driver", "sqlite3")
	cfg.Set("database.name", filepath.Join(t.TempDir(), "test.sqlite"))
	database, err := db.NewDBFromConfig(cfg)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	return database
}
