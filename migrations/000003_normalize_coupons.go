package migrations

import (
	"context"

	"github.com/gosaz-dev/gosaz/db/migrate/runner"
)

func init() {
	Register(runner.NewGoMigration(
		3,
		"normalize_coupons",
		func(ctx context.Context, tx runner.DBTX) error {
			_, err := tx.ExecContext(ctx, `UPDATE coupons SET code = UPPER(TRIM(code)) WHERE code <> UPPER(TRIM(code))`)
			return err
		},
		runner.WithGoDown(func(_ context.Context, _ runner.DBTX) error {
			return nil
		}),
	))
}
