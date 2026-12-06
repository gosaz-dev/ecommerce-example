package inventory

import (
	"context"
	"fmt"
	"time"

	"github.com/gosaz-dev/gosaz/schema"
)

// InventoryLog records an immutable ledger of every stock change.
type InventoryLog struct {
	InventoryLogGenerated
}

func (InventoryLog) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("product_id", schema.Required()),
		schema.Int64Field("variant_id", schema.Optional()),
		schema.StringField("change_type", schema.Required(), schema.MaxLength(32)),
		schema.Int32Field("delta", schema.Required()),
		schema.Int32Field("quantity_before", schema.Required()),
		schema.Int32Field("quantity_after", schema.Required()),
		schema.StringField("reference_type", schema.Optional(), schema.MaxLength(32)),
		schema.Int64Field("reference_id", schema.Optional()),
		schema.Int64Field("actor_user_id", schema.Optional()),
		schema.StringField("note", schema.Optional(), schema.MaxLength(255)),
		schema.DateTimeField("created_at", schema.AutoNowAdd()),
	}
}

func (InventoryLog) Meta() schema.Meta {
	return schema.Meta{
		TableName:         "inventory_logs",
		VerboseName:       "Inventory Log",
		VerboseNamePlural: "Inventory Logs",
		OrderBy:           []string{"-created_at"},
		Indexes: []schema.Index{
			{Name: "idx_inventory_logs_product", Fields: []string{"product_id"}},
		},
	}
}

func (InventoryLog) Relations() []schema.Relation { return nil }

func (InventoryLog) Hooks() *schema.ModelHooks {
	return schema.NewModelHooks().
		WithBeforeCreate(func(ctx context.Context, instance interface{}) error {
			l, ok := instance.(*InventoryLog)
			if !ok {
				return nil
			}
			if l.CreatedAt.IsZero() {
				l.CreatedAt = time.Now().UTC()
			}
			l.QuantityAfter = l.QuantityBefore + l.Delta
			return nil
		}).
		WithClean(func(instance interface{}) error {
			l, ok := instance.(*InventoryLog)
			if !ok {
				return nil
			}
			switch l.ChangeType {
			case "restock", "sale", "return", "adjustment":
			default:
				return fmt.Errorf("invalid change_type %q", l.ChangeType)
			}
			if l.QuantityAfter < 0 {
				return fmt.Errorf("insufficient stock: resulting quantity %d cannot be negative", l.QuantityAfter)
			}
			return nil
		})
}
