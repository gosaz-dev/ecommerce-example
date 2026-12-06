package dbsetup

import (
	"context"
	"fmt"
	"github.com/gosaz-dev/ecommerce-example/migrations"
	"github.com/gosaz-dev/gosaz/audit"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/db/migrate/runner"
	"github.com/gosaz-dev/gosaz/identity"
	"github.com/gosaz-dev/gosaz/stores"
)

func EnsureSchema(ctx context.Context, database *db.DB) error {
	if database == nil {
		return fmt.Errorf("database is nil")
	}
	if err := stores.Migrate(ctx, database); err != nil {
		return fmt.Errorf("migrate framework stores: %w", err)
	}
	if err := identity.Migrate(ctx, database); err != nil {
		return fmt.Errorf("migrate identity: %w", err)
	}
	if err := audit.NewSQLSink(database).EnsureSchema(ctx); err != nil {
		return fmt.Errorf("migrate audit schema: %w", err)
	}
	src, err := migrations.Source(database.Driver)
	if err != nil {
		return err
	}
	r, err := runner.New(database.DB, runner.Config{Driver: database.Driver}, src)
	if err != nil {
		return fmt.Errorf("create migration runner: %w", err)
	}
	if err := r.Apply(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}
