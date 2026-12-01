package dbsetup

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/forgego/forge/db"
	"github.com/forgego/forge/stores"
)

// EnsureSchema applies framework store migrations and then runs the driver-specific
// application SQL migrations under <migrationsRoot>/<driver> using Forge's MigrationRunner.
func EnsureSchema(ctx context.Context, database *db.DB, migrationsRoot string) error {
	if database == nil {
		return fmt.Errorf("database is nil")
	}

	if err := stores.Migrate(ctx, database); err != nil {
		return fmt.Errorf("migrate framework stores: %w", err)
	}

	subDir, err := driverDir(database.Driver)
	if err != nil {
		return err
	}

	dir := filepath.Join(migrationsRoot, subDir)
	runner, err := db.NewMigrationRunner(database, dir)
	if err != nil {
		return fmt.Errorf("create migration runner for %s: %w", dir, err)
	}
	// Do not call runner.Close(): golang-migrate's sqlite3 and postgres WithInstance
	// drivers close the underlying shared *sql.DB on Close().
	if err := runner.Migrate(ctx); err != nil {
		return fmt.Errorf("apply migrations from %s: %w", dir, err)
	}

	return nil
}

func driverDir(driver string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(driver)) {
	case "postgres", "postgresql":
		return "postgres", nil
	case "sqlite", "sqlite3":
		return "sqlite", nil
	default:
		return "", fmt.Errorf("unsupported database driver: %q", driver)
	}
}
