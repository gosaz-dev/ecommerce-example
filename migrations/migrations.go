package migrations

import (
	"fmt"
	"github.com/gosaz-dev/ecommerce-example/migrations/postgres"
	"github.com/gosaz-dev/ecommerce-example/migrations/sqlite"
	"github.com/gosaz-dev/gosaz/db/migrate/runner"
	"strings"
)

func Source(driver string) (runner.Source, error) {
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case "postgres", "postgresql":
		return postgres.Source(), nil
	case "sqlite", "sqlite3":
		return sqlite.Source(), nil
	default:
		return nil, fmt.Errorf("unsupported database driver: %q", driver)
	}
}
