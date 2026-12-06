package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/gosaz-dev/gosaz/db/migrate/runner"
)

func init() {
	Register(runner.NewGoMigration(2, "seed_reference_data", up000002SeedReferenceData, runner.WithGoDown(down000002SeedReferenceData)))
}

func up000002SeedReferenceData(ctx context.Context, db runner.DBTX) error {
	now := time.Now().UTC()
	for _, c := range []struct {
		code, name, kind string
		value, minimum   float64
		maximum          any
		limit            int
	}{
		{"GOSAZ20", "20% Off Storewide", "percentage", 20, 50, 400, 500},
		{"SAVE25", "$25 Off Orders Over $100", "fixed", 25, 100, nil, 250},
		{"FREESHIP", "Free Express Shipping", "free_shipping", 0, 0, nil, 1000},
	} {
		_, err := db.ExecContext(ctx, `INSERT INTO coupons (code, name, discount_type, discount_value, min_order_amount, max_discount_amount, usage_limit, usage_count, valid_from, valid_until, is_active) VALUES ($1,$2,$3,$4,$5,$6,$7,0,$8,$9,$10) ON CONFLICT (code) DO NOTHING`, c.code, c.name, c.kind, c.value, c.minimum, c.maximum, c.limit, now.Add(-24*time.Hour), now.Add(365*24*time.Hour), true)
		if err != nil {
			return fmt.Errorf("seed coupon %s: %w", c.code, err)
		}
	}
	return nil
}

func down000002SeedReferenceData(ctx context.Context, db runner.DBTX) error {
	_, err := db.ExecContext(ctx, `DELETE FROM coupons WHERE code IN ($1,$2,$3)`, "GOSAZ20", "SAVE25", "FREESHIP")
	return err
}
