package orders

import "github.com/gosaz-dev/gosaz/schema"

// Order represents an immutable customer order with financial and address snapshots.
type Order struct {
	OrderGenerated
}

func (Order) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("order_number", schema.Required(), schema.Unique(), schema.MaxLength(32), schema.Editable(false)),
		schema.Int64Field("user_id", schema.Optional(), schema.DBIndex()),
		schema.EmailField("guest_email", schema.Optional(), schema.MaxLength(254)),
		schema.StringField("status", schema.Default("pending_payment"), schema.MaxLength(24), schema.OperationOnly(), schema.ChoicesFromPairsOpts("pending_payment", "Pending Payment", "paid", "Paid", "processing", "Processing", "partially_shipped", "Partially Shipped", "shipped", "Shipped", "delivered", "Delivered", "completed", "Completed", "cancelled", "Cancelled", "refunded", "Refunded")),
		schema.StringField("payment_status", schema.Default("unpaid"), schema.MaxLength(24), schema.OperationOnly(), schema.ChoicesFromPairsOpts("unpaid", "Unpaid", "authorized", "Authorized", "paid", "Paid", "partially_refunded", "Partially Refunded", "refunded", "Refunded", "voided", "Voided")),
		schema.StringField("fulfillment_status", schema.Default("unfulfilled"), schema.MaxLength(24), schema.OperationOnly(), schema.ChoicesFromPairsOpts("unfulfilled", "Unfulfilled", "partially_fulfilled", "Partially Fulfilled", "fulfilled", "Fulfilled", "returned", "Returned")),
		schema.StringField("currency", schema.Default("USD"), schema.MaxLength(3)),
		schema.Int64Field("subtotal_cents", schema.Required(), schema.OperationOnly()),
		schema.Int64Field("discount_cents", schema.Default(0), schema.OperationOnly()),
		schema.Int64Field("shipping_cents", schema.Default(0), schema.OperationOnly()),
		schema.Int64Field("tax_cents", schema.Default(0), schema.OperationOnly()),
		schema.Int64Field("total_cents", schema.Required(), schema.OperationOnly()),
		schema.StringField("coupon_code_snapshot", schema.Optional(), schema.MaxLength(40)),
		schema.JSONField("shipping_address", schema.Required(), schema.DBComment("Immutable JSON snapshot of shipping address")),
		schema.JSONField("billing_address", schema.Required(), schema.DBComment("Immutable JSON snapshot of billing address")),
		schema.TextField("customer_notes", schema.Optional()),
		schema.DateTimeField("placed_at", schema.Required()),
		schema.DateTimeField("cancelled_at", schema.Optional()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (Order) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("user_id", "User",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("orders"),
		),
	}
}

func (Order) Meta() schema.Meta {
	return schema.Meta{
		TableName:    "orders",
		TableComment: "Customer orders with immutable financial and address snapshots",
		API:          true,
		OrderBy:      []string{"-placed_at"},
		OperationOnlyFields: []string{
			"status", "payment_status", "fulfillment_status",
			"subtotal_cents", "discount_cents", "shipping_cents", "tax_cents", "total_cents",
		},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_orders_status",
				Type:      schema.ConstraintTypeCheck,
				Condition: "status IN ('pending_payment', 'paid', 'processing', 'partially_shipped', 'shipped', 'delivered', 'completed', 'cancelled', 'refunded')",
			},
			{
				Name:      "chk_orders_payment_status",
				Type:      schema.ConstraintTypeCheck,
				Condition: "payment_status IN ('unpaid', 'authorized', 'paid', 'partially_refunded', 'refunded', 'voided')",
			},
			{
				Name:      "chk_orders_fulfillment_status",
				Type:      schema.ConstraintTypeCheck,
				Condition: "fulfillment_status IN ('unfulfilled', 'partially_fulfilled', 'fulfilled', 'returned')",
			},
			{
				Name:      "chk_orders_totals_nonneg",
				Type:      schema.ConstraintTypeCheck,
				Condition: "subtotal_cents >= 0 AND discount_cents >= 0 AND shipping_cents >= 0 AND tax_cents >= 0 AND total_cents >= 0",
			},
		},
		Indexes: []schema.Index{
			{
				Name:   "idx_orders_user_placed",
				Fields: []string{"user_id", "placed_at"},
			},
			{
				Name:   "idx_orders_status_placed",
				Fields: []string{"status", "placed_at"},
			},
		},
	}
}

// OrderItem captures an immutable line item snapshot belonging to an Order.
type OrderItem struct {
	OrderItemGenerated
}

func (OrderItem) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("order_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("variant_id", schema.Optional(), schema.DBIndex()),
		schema.StringField("sku_snapshot", schema.Required(), schema.MaxLength(64)),
		schema.StringField("product_title_snapshot", schema.Required(), schema.MaxLength(200)),
		schema.StringField("variant_title_snapshot", schema.Required(), schema.MaxLength(200)),
		schema.JSONField("variant_options_snapshot", schema.Default("{}")),
		schema.Int32Field("quantity", schema.Required()),
		schema.Int32Field("fulfilled_quantity", schema.Default(0), schema.OperationOnly()),
		schema.Int32Field("refunded_quantity", schema.Default(0), schema.OperationOnly()),
		schema.Int64Field("unit_price_cents", schema.Required()),
		schema.Int64Field("discount_cents", schema.Default(0)),
		schema.Int64Field("tax_cents", schema.Default(0)),
		schema.Int64Field("line_total_cents", schema.Required()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (OrderItem) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("order_id", "Order",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("items"),
		),
		schema.ForeignKeyField("variant_id", "ProductVariant",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("order_items"),
		),
	}
}

func (OrderItem) Meta() schema.Meta {
	return schema.Meta{
		TableName:           "order_items",
		TableComment:        "Immutable line-item snapshots for customer orders",
		API:                 false,
		OperationOnlyFields: []string{"fulfilled_quantity", "refunded_quantity"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_order_items_qty_pos",
				Type:      schema.ConstraintTypeCheck,
				Condition: "quantity > 0",
			},
			{
				Name:      "chk_order_items_fulfilled_bounds",
				Type:      schema.ConstraintTypeCheck,
				Condition: "fulfilled_quantity >= 0 AND fulfilled_quantity <= quantity",
			},
			{
				Name:      "chk_order_items_refunded_bounds",
				Type:      schema.ConstraintTypeCheck,
				Condition: "refunded_quantity >= 0 AND refunded_quantity <= quantity",
			},
			{
				Name:      "chk_order_items_money_nonneg",
				Type:      schema.ConstraintTypeCheck,
				Condition: "unit_price_cents >= 0 AND discount_cents >= 0 AND tax_cents >= 0 AND line_total_cents >= 0",
			},
		},
	}
}
