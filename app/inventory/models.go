package inventory

import "github.com/gosaz-dev/gosaz/schema"

// Warehouse represents a physical fulfillment center or retail stock location.
type Warehouse struct {
	WarehouseGenerated
}

func (Warehouse) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("code", schema.Required(), schema.Unique(), schema.MaxLength(32)),
		schema.StringField("name", schema.Required(), schema.MaxLength(120)),
		schema.StringField("country_code", schema.Required(), schema.MaxLength(2)),
		schema.StringField("city", schema.Required(), schema.MaxLength(100)),
		schema.Int32Field("priority", schema.Default(100), schema.DBComment("Lower priority value is allocated first")),
		schema.BoolField("is_active", schema.Default(true)),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (Warehouse) Meta() schema.Meta {
	return schema.Meta{
		TableName:    "warehouses",
		TableComment: "Multi-warehouse fulfillment locations",
		API:          true,
		OrderBy:      []string{"priority", "code"},
	}
}

// StockItem tracks on-hand and reserved quantity for a variant at a warehouse.
type StockItem struct {
	StockItemGenerated
}

func (StockItem) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("warehouse_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("variant_id", schema.Required(), schema.DBIndex()),
		schema.Int32Field("on_hand", schema.Default(0), schema.OperationOnly(), schema.DBComment("Physical units currently in warehouse")),
		schema.Int32Field("reserved", schema.Default(0), schema.OperationOnly(), schema.DBComment("Units held for active reservations or unshipped orders")),
		schema.Int32Field("safety_stock", schema.Default(0), schema.DBComment("Low-stock alert threshold")),
		schema.Int64Field("version", schema.Default(1), schema.OperationOnly(), schema.DBComment("Optimistic concurrency version")),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (StockItem) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("warehouse_id", "Warehouse",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("stock_items"),
		),
		schema.ForeignKeyField("variant_id", "ProductVariant",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("stock_items"),
		),
	}
}

func (StockItem) Meta() schema.Meta {
	return schema.Meta{
		TableName:           "stock_items",
		TableComment:        "Per-warehouse SKU inventory counters",
		API:                 true,
		UniqueTogether:      [][]string{{"warehouse_id", "variant_id"}},
		OperationOnlyFields: []string{"on_hand", "reserved", "version"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_stock_items_on_hand_nonneg",
				Type:      schema.ConstraintTypeCheck,
				Condition: "on_hand >= 0",
			},
			{
				Name:      "chk_stock_items_reserved_nonneg",
				Type:      schema.ConstraintTypeCheck,
				Condition: "reserved >= 0",
			},
			{
				Name:      "chk_stock_items_reserved_lte_on_hand",
				Type:      schema.ConstraintTypeCheck,
				Condition: "reserved <= on_hand",
			},
			{
				Name:      "chk_stock_items_safety_nonneg",
				Type:      schema.ConstraintTypeCheck,
				Condition: "safety_stock >= 0",
			},
		},
	}
}

// StockReservation tracks time-bounded stock holds during checkout and fulfillment.
type StockReservation struct {
	StockReservationGenerated
}

func (StockReservation) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("stock_item_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("order_id", schema.Optional(), schema.DBIndex()),
		schema.Int64Field("cart_id", schema.Optional(), schema.DBIndex()),
		schema.Int32Field("quantity", schema.Required()),
		schema.StringField("status", schema.Default("active"), schema.MaxLength(20), schema.OperationOnly(), schema.ChoicesFromPairsOpts("active", "Active", "committed", "Committed", "released", "Released", "expired", "Expired"), schema.DBComment("active, committed, released, or expired")),
		schema.DateTimeField("expires_at", schema.Required()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (StockReservation) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("stock_item_id", "StockItem",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("reservations"),
		),
		schema.ForeignKeyField("order_id", "Order",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("stock_reservations"),
		),
		schema.ForeignKeyField("cart_id", "Cart",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("stock_reservations"),
		),
	}
}

func (StockReservation) Meta() schema.Meta {
	return schema.Meta{
		TableName:           "stock_reservations",
		TableComment:        "Time-bounded inventory reservations for orders and carts",
		API:                 false,
		OperationOnlyFields: []string{"status"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_stock_res_qty_pos",
				Type:      schema.ConstraintTypeCheck,
				Condition: "quantity > 0",
			},
			{
				Name:      "chk_stock_res_status",
				Type:      schema.ConstraintTypeCheck,
				Condition: "status IN ('active', 'committed', 'released', 'expired')",
			},
		},
	}
}

// StockMovement is an immutable append-only ledger of every inventory mutation.
type StockMovement struct {
	StockMovementGenerated
}

func (StockMovement) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("stock_item_id", schema.Required(), schema.DBIndex()),
		schema.StringField("movement_type", schema.Required(), schema.MaxLength(24), schema.ChoicesFromPairsOpts("receive", "Receive", "reserve", "Reserve", "release", "Release", "commit", "Commit", "adjust", "Adjust", "return_restock", "Return Restock", "transfer_in", "Transfer In", "transfer_out", "Transfer Out"), schema.DBComment("receive, reserve, release, commit, adjust, return_restock, transfer_in, transfer_out")),
		schema.Int32Field("quantity_delta", schema.Required()),
		schema.Int32Field("on_hand_after", schema.Required()),
		schema.Int32Field("reserved_after", schema.Required()),
		schema.StringField("reference_type", schema.Optional(), schema.MaxLength(40)),
		schema.Int64Field("reference_id", schema.Optional()),
		schema.StringField("reason", schema.Optional(), schema.MaxLength(255)),
		schema.Int64Field("actor_id", schema.Optional()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
	}
}

func (StockMovement) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("stock_item_id", "StockItem",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("movements"),
		),
	}
}

func (StockMovement) Meta() schema.Meta {
	return schema.Meta{
		TableName:    "stock_movements",
		TableComment: "Immutable append-only inventory movement ledger",
		API:          true,
		OrderBy:      []string{"-created_at"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_stock_mov_delta_nonzero",
				Type:      schema.ConstraintTypeCheck,
				Condition: "quantity_delta <> 0",
			},
			{
				Name:      "chk_stock_mov_type",
				Type:      schema.ConstraintTypeCheck,
				Condition: "movement_type IN ('receive', 'reserve', 'release', 'commit', 'adjust', 'return_restock', 'transfer_in', 'transfer_out')",
			},
		},
		Indexes: []schema.Index{
			{
				Name:   "idx_stock_movements_item_created",
				Fields: []string{"stock_item_id", "created_at"},
			},
		},
	}
}
