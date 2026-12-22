package suppliers

import "github.com/gosaz-dev/gosaz/schema"

// Supplier represents an upstream vendor or manufacturer fulfilling purchase orders.
type Supplier struct {
	SupplierGenerated
}

func (Supplier) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("code", schema.Required(), schema.Unique(), schema.MaxLength(32)),
		schema.StringField("name", schema.Required(), schema.MaxLength(160)),
		schema.StringField("contact_name", schema.Optional(), schema.MaxLength(120)),
		schema.EmailField("contact_email", schema.Required(), schema.MaxLength(254)),
		schema.StringField("phone", schema.Optional(), schema.MaxLength(32)),
		schema.Int32Field("lead_time_days", schema.Default(14)),
		schema.StringField("currency", schema.Default("USD"), schema.MaxLength(3)),
		schema.StringField("payment_terms", schema.Default("net_30"), schema.MaxLength(24), schema.ChoicesFromPairsOpts("prepaid", "Prepaid", "net_15", "Net 15", "net_30", "Net 30", "net_60", "Net 60")),
		schema.StringField("status", schema.Default("active"), schema.MaxLength(20), schema.ChoicesFromPairsOpts("active", "Active", "paused", "Paused", "inactive", "Inactive")),
		schema.JSONField("metadata", schema.Default("{}"), schema.DBComment("EDI/ASN integration and compliance attributes")),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (Supplier) Meta() schema.Meta {
	return schema.Meta{
		TableName:    "suppliers",
		TableComment: "Upstream inventory vendors and manufacturers",
		API:          true,
		OrderBy:      []string{"name"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_suppliers_status",
				Type:      schema.ConstraintTypeCheck,
				Condition: "status IN ('active', 'paused', 'inactive')",
			},
			{
				Name:      "chk_suppliers_lead_time",
				Type:      schema.ConstraintTypeCheck,
				Condition: "lead_time_days >= 0",
			},
		},
	}
}

// PurchaseOrder tracks inbound replenishment orders from a Supplier into a Warehouse.
type PurchaseOrder struct {
	PurchaseOrderGenerated
}

func (PurchaseOrder) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("po_number", schema.Required(), schema.Unique(), schema.MaxLength(32), schema.Editable(false)),
		schema.Int64Field("supplier_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("destination_warehouse_id", schema.Required(), schema.DBIndex()),
		schema.StringField("status", schema.Default("submitted"), schema.MaxLength(24), schema.OperationOnly(), schema.ChoicesFromPairsOpts("draft", "Draft", "submitted", "Submitted", "partially_received", "Partially Received", "received", "Received", "cancelled", "Cancelled")),
		schema.Int64Field("total_cost_cents", schema.Default(0), schema.OperationOnly()),
		schema.StringField("currency", schema.Default("USD"), schema.MaxLength(3)),
		schema.DateTimeField("expected_at", schema.Optional()),
		schema.DateTimeField("received_at", schema.Optional(), schema.OperationOnly()),
		schema.TextField("notes", schema.Optional()),
		schema.Int64Field("created_by_id", schema.Optional()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (PurchaseOrder) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("supplier_id", "Supplier",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("purchase_orders"),
		),
		schema.ForeignKeyField("destination_warehouse_id", "Warehouse",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("inbound_purchase_orders"),
		),
		schema.ForeignKeyField("created_by_id", "User",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("created_purchase_orders"),
		),
	}
}

func (PurchaseOrder) Meta() schema.Meta {
	return schema.Meta{
		TableName:           "purchase_orders",
		TableComment:        "Inbound supplier replenishment purchase orders",
		API:                 true,
		OrderBy:             []string{"-created_at"},
		OperationOnlyFields: []string{"status", "total_cost_cents", "received_at"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_purchase_orders_status",
				Type:      schema.ConstraintTypeCheck,
				Condition: "status IN ('draft', 'submitted', 'partially_received', 'received', 'cancelled')",
			},
			{
				Name:      "chk_purchase_orders_total",
				Type:      schema.ConstraintTypeCheck,
				Condition: "total_cost_cents >= 0",
			},
		},
	}
}

// PurchaseOrderItem tracks ordered and received quantities per SKU on a PurchaseOrder.
type PurchaseOrderItem struct {
	PurchaseOrderItemGenerated
}

func (PurchaseOrderItem) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("purchase_order_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("variant_id", schema.Required(), schema.DBIndex()),
		schema.Int32Field("quantity_ordered", schema.Required()),
		schema.Int32Field("quantity_received", schema.Default(0), schema.OperationOnly()),
		schema.Int64Field("unit_cost_cents", schema.Required()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (PurchaseOrderItem) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("purchase_order_id", "PurchaseOrder",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("items"),
		),
		schema.ForeignKeyField("variant_id", "ProductVariant",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("purchase_order_items"),
		),
	}
}

func (PurchaseOrderItem) Meta() schema.Meta {
	return schema.Meta{
		TableName:           "purchase_order_items",
		TableComment:        "Line items on inbound supplier purchase orders",
		API:                 false,
		UniqueTogether:      [][]string{{"purchase_order_id", "variant_id"}},
		OperationOnlyFields: []string{"quantity_received"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_po_items_qty_bounds",
				Type:      schema.ConstraintTypeCheck,
				Condition: "quantity_ordered > 0 AND quantity_received >= 0 AND quantity_received <= quantity_ordered",
			},
			{
				Name:      "chk_po_items_cost_nonneg",
				Type:      schema.ConstraintTypeCheck,
				Condition: "unit_cost_cents >= 0",
			},
		},
	}
}

// StockTransfer tracks inter-warehouse inventory transfers with two-step dispatch/receipt.
type StockTransfer struct {
	StockTransferGenerated
}

func (StockTransfer) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("transfer_number", schema.Required(), schema.Unique(), schema.MaxLength(32), schema.Editable(false)),
		schema.Int64Field("from_warehouse_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("to_warehouse_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("variant_id", schema.Required(), schema.DBIndex()),
		schema.Int32Field("quantity", schema.Required()),
		schema.StringField("status", schema.Default("in_transit"), schema.MaxLength(20), schema.OperationOnly(), schema.ChoicesFromPairsOpts("draft", "Draft", "in_transit", "In Transit", "completed", "Completed", "cancelled", "Cancelled")),
		schema.StringField("notes", schema.Optional(), schema.MaxLength(255)),
		schema.Int64Field("created_by_id", schema.Optional()),
		schema.DateTimeField("shipped_at", schema.Optional(), schema.OperationOnly()),
		schema.DateTimeField("received_at", schema.Optional(), schema.OperationOnly()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (StockTransfer) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("from_warehouse_id", "Warehouse",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("outbound_transfers"),
		),
		schema.ForeignKeyField("to_warehouse_id", "Warehouse",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("inbound_transfers"),
		),
		schema.ForeignKeyField("variant_id", "ProductVariant",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("stock_transfers"),
		),
		schema.ForeignKeyField("created_by_id", "User",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("stock_transfers"),
		),
	}
}

func (StockTransfer) Meta() schema.Meta {
	return schema.Meta{
		TableName:           "stock_transfers",
		TableComment:        "Inter-warehouse SKU inventory transfers",
		API:                 true,
		OrderBy:             []string{"-created_at"},
		OperationOnlyFields: []string{"status", "shipped_at", "received_at"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_stock_transfers_diff_wh",
				Type:      schema.ConstraintTypeCheck,
				Condition: "from_warehouse_id <> to_warehouse_id",
			},
			{
				Name:      "chk_stock_transfers_qty_pos",
				Type:      schema.ConstraintTypeCheck,
				Condition: "quantity > 0",
			},
			{
				Name:      "chk_stock_transfers_status",
				Type:      schema.ConstraintTypeCheck,
				Condition: "status IN ('draft', 'in_transit', 'completed', 'cancelled')",
			},
		},
	}
}
