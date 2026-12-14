package orders

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/gosaz-dev/gosaz/schema"
)

// Order represents a completed customer checkout and fulfillment lifecycle.
type Order struct {
	OrderGenerated
}

func (Order) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.UUIDField("public_id", schema.Editable(false)),
		schema.StringField("order_number", schema.Required(), schema.MaxLength(40), schema.Unique()),
		schema.Int64Field("customer_id", schema.Required()),
		schema.Int64Field("coupon_id", schema.Optional()),
		schema.EmailField("customer_email", schema.Required(), schema.MaxLength(255)),
		schema.JSONField("shipping_snapshot", schema.Optional()),
		schema.DecimalField("subtotal", schema.Required()),
		schema.DecimalField("discount_amount", schema.Required(), schema.Default(0.0)),
		schema.DecimalField("tax_amount", schema.Required(), schema.Default(0.0)),
		schema.DecimalField("shipping_amount", schema.Required(), schema.Default(0.0)),
		schema.DecimalField("total", schema.Required()),
		schema.StringField("status", schema.Required(), schema.MaxLength(24), schema.Default("pending"), schema.ChoicesFromPairsOpts(
			"pending", "Pending",
			"paid", "Paid",
			"processing", "Processing",
			"shipped", "Shipped",
			"delivered", "Delivered",
			"cancelled", "Cancelled",
			"refunded", "Refunded",
		)),
		schema.StringField("payment_status", schema.Required(), schema.MaxLength(24), schema.Default("pending")),
		schema.StringField("tracking_number", schema.Optional(), schema.MaxLength(100)),
		schema.StringField("carrier", schema.Optional(), schema.MaxLength(64)),
		schema.DateTimeField("paid_at", schema.Optional()),
		schema.DateTimeField("shipped_at", schema.Optional()),
		schema.DateTimeField("delivered_at", schema.Optional()),
		schema.DateTimeField("cancelled_at", schema.Optional()),
		schema.DateTimeField("created_at", schema.AutoNowAdd()),
		schema.DateTimeField("updated_at", schema.AutoNow()),
	}
}

func (Order) Meta() schema.Meta {
	return schema.Meta{
		TableName:         "orders",
		VerboseName:       "Order",
		VerboseNamePlural: "Orders",
		OrderBy:           []string{"-created_at"},
		TableComment:      "Customer orders",
		Indexes: []schema.Index{
			{Name: "idx_orders_customer", Fields: []string{"customer_id"}},
			{Name: "idx_orders_status", Fields: []string{"status"}},
			schema.IndexOn("idx_orders_status_created_at", "status", "created_at"),
			schema.UniqueIndexOn("idx_orders_public_id", "public_id"),
		},
	}
}

func (Order) Relations() []schema.Relation { return nil }

func (Order) Hooks() *schema.ModelHooks {
	return schema.NewModelHooks().
		WithBeforeSave(func(ctx context.Context, instance interface{}) error {
			o, ok := instance.(*Order)
			if !ok {
				return nil
			}
			if o.PublicId == "" {
				o.PublicId = uuid.NewString()
			}
			return nil
		}).
		WithBeforeCreate(func(ctx context.Context, instance interface{}) error {
			o, ok := instance.(*Order)
			if !ok {
				return nil
			}
			now := time.Now().UTC()
			if o.CreatedAt.IsZero() {
				o.CreatedAt = now
			}
			o.UpdatedAt = now
			if o.OrderNumber == "" {
				o.OrderNumber = fmt.Sprintf("ORD-%d", now.UnixNano()%1000000000)
			}
			if o.Status == "" {
				o.Status = "pending"
			}
			if o.PaymentStatus == "" {
				o.PaymentStatus = "pending"
			}
			return nil
		}).
		WithBeforeUpdate(func(ctx context.Context, instance interface{}) error {
			o, ok := instance.(*Order)
			if !ok {
				return nil
			}
			now := time.Now().UTC()
			o.UpdatedAt = now
			switch o.Status {
			case "paid":
				if o.PaidAt == nil || o.PaidAt.IsZero() {
					t := now
					o.PaidAt = &t
				}
			case "shipped":
				if o.ShippedAt == nil || o.ShippedAt.IsZero() {
					t := now
					o.ShippedAt = &t
				}
			case "delivered":
				if o.DeliveredAt == nil || o.DeliveredAt.IsZero() {
					t := now
					o.DeliveredAt = &t
				}
			case "cancelled":
				if o.CancelledAt == nil || o.CancelledAt.IsZero() {
					t := now
					o.CancelledAt = &t
				}
			}
			return nil
		}).
		WithClean(func(instance interface{}) error {
			o, ok := instance.(*Order)
			if !ok {
				return nil
			}
			switch o.Status {
			case "pending", "paid", "processing", "shipped", "delivered", "cancelled", "refunded":
			default:
				return fmt.Errorf("invalid order status %q", o.Status)
			}
			if o.Total < 0 {
				return fmt.Errorf("order total cannot be negative")
			}
			return nil
		})
}

// OrderItem captures an immutable snapshot of a purchased product/variant.
type OrderItem struct {
	OrderItemGenerated
}

func (OrderItem) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("order_id", schema.Required()),
		schema.Int64Field("product_id", schema.Required()),
		schema.Int64Field("variant_id", schema.Optional()),
		schema.StringField("product_name", schema.Required(), schema.MaxLength(200)),
		schema.StringField("sku", schema.Required(), schema.MaxLength(64)),
		schema.StringField("variant_name", schema.Optional(), schema.MaxLength(150)),
		schema.Int32Field("quantity", schema.Required()),
		schema.DecimalField("unit_price", schema.Required()),
		schema.DecimalField("line_total", schema.Required()),
	}
}

func (OrderItem) Meta() schema.Meta {
	return schema.Meta{
		TableName:         "order_items",
		VerboseName:       "Order Item",
		VerboseNamePlural: "Order Items",
		OrderBy:           []string{"id"},
		Indexes: []schema.Index{
			{Name: "idx_order_items_order", Fields: []string{"order_id"}},
		},
	}
}

func (OrderItem) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("order_id", "Order", schema.OnDelete(schema.CascadeCASCADE), schema.RelatedName("items")),
	}
}

func (OrderItem) Hooks() *schema.ModelHooks {
	return schema.NewModelHooks().
		WithBeforeSave(func(ctx context.Context, instance interface{}) error {
			oi, ok := instance.(*OrderItem)
			if !ok {
				return nil
			}
			oi.LineTotal = float64(oi.Quantity) * oi.UnitPrice
			return nil
		}).
		WithClean(func(instance interface{}) error {
			oi, ok := instance.(*OrderItem)
			if !ok {
				return nil
			}
			if oi.Quantity <= 0 {
				return fmt.Errorf("quantity must be positive")
			}
			return nil
		})
}

// Payment records payment attempts and settlements for an order.
type Payment struct {
	PaymentGenerated
}

func (Payment) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("order_id", schema.Required()),
		schema.StringField("provider", schema.Required(), schema.MaxLength(40), schema.Default("demo_card")),
		schema.StringField("transaction_id", schema.Required(), schema.MaxLength(100), schema.Unique()),
		schema.DecimalField("amount", schema.Required()),
		schema.StringField("currency", schema.Required(), schema.MaxLength(8), schema.Default("USD")),
		schema.StringField("status", schema.Required(), schema.MaxLength(24), schema.Default("succeeded")),
		schema.StringField("card_last4", schema.Optional(), schema.MaxLength(4)),
		schema.DateTimeField("paid_at", schema.Optional()),
		schema.DateTimeField("created_at", schema.AutoNowAdd()),
	}
}

func (Payment) Meta() schema.Meta {
	return schema.Meta{
		TableName:         "payments",
		VerboseName:       "Payment",
		VerboseNamePlural: "Payments",
		OrderBy:           []string{"-created_at"},
		Indexes: []schema.Index{
			{Name: "idx_payments_order", Fields: []string{"order_id"}},
		},
	}
}

func (Payment) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("order_id", "Order", schema.OnDelete(schema.CascadeCASCADE), schema.RelatedName("payments")),
	}
}

func (Payment) Hooks() *schema.ModelHooks {
	return schema.NewModelHooks().
		WithBeforeCreate(func(ctx context.Context, instance interface{}) error {
			p, ok := instance.(*Payment)
			if !ok {
				return nil
			}
			now := time.Now().UTC()
			if p.CreatedAt.IsZero() {
				p.CreatedAt = now
			}
			if p.Status == "succeeded" && (p.PaidAt == nil || p.PaidAt.IsZero()) {
				t := now
				p.PaidAt = &t
			}
			return nil
		})
}
