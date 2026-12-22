package fulfillment

import "github.com/gosaz-dev/gosaz/schema"

// Shipment represents a parcel dispatched from a warehouse for an order.
type Shipment struct {
	ShipmentGenerated
}

func (Shipment) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("order_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("warehouse_id", schema.Required(), schema.DBIndex()),
		schema.StringField("carrier", schema.Required(), schema.MaxLength(64)),
		schema.StringField("tracking_number", schema.Optional(), schema.MaxLength(128), schema.DBIndex()),
		schema.StringField("status", schema.Default("pending"), schema.MaxLength(24), schema.OperationOnly(), schema.ChoicesFromPairsOpts("pending", "Pending", "packed", "Packed", "shipped", "Shipped", "in_transit", "In Transit", "delivered", "Delivered", "failed", "Failed")),
		schema.DateTimeField("shipped_at", schema.Optional()),
		schema.DateTimeField("delivered_at", schema.Optional()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (Shipment) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("order_id", "Order",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("shipments"),
		),
		schema.ForeignKeyField("warehouse_id", "Warehouse",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("shipments"),
		),
	}
}

func (Shipment) Meta() schema.Meta {
	return schema.Meta{
		TableName:           "shipments",
		TableComment:        "Warehouse dispatch shipments for customer orders",
		API:                 true,
		OrderBy:             []string{"-created_at"},
		OperationOnlyFields: []string{"status"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_shipments_status",
				Type:      schema.ConstraintTypeCheck,
				Condition: "status IN ('pending', 'packed', 'shipped', 'in_transit', 'delivered', 'failed')",
			},
		},
		Indexes: []schema.Index{
			{
				Name:   "idx_shipments_order_status",
				Fields: []string{"order_id", "status"},
			},
		},
	}
}

// ShipmentItem records how many units of an order item are packed in a shipment.
type ShipmentItem struct {
	ShipmentItemGenerated
}

func (ShipmentItem) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("shipment_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("order_item_id", schema.Required(), schema.DBIndex()),
		schema.Int32Field("quantity", schema.Required()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
	}
}

func (ShipmentItem) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("shipment_id", "Shipment",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("items"),
		),
		schema.ForeignKeyField("order_item_id", "OrderItem",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("shipment_items"),
		),
	}
}

func (ShipmentItem) Meta() schema.Meta {
	return schema.Meta{
		TableName:      "shipment_items",
		TableComment:   "Order line items packed inside each shipment",
		API:            false,
		UniqueTogether: [][]string{{"shipment_id", "order_item_id"}},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_shipment_items_qty_pos",
				Type:      schema.ConstraintTypeCheck,
				Condition: "quantity > 0",
			},
		},
	}
}

// ReturnRequest represents a customer Return Merchandise Authorization (RMA).
type ReturnRequest struct {
	ReturnRequestGenerated
}

func (ReturnRequest) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("rma_number", schema.Required(), schema.Unique(), schema.MaxLength(32), schema.Editable(false)),
		schema.Int64Field("order_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("user_id", schema.Optional(), schema.DBIndex()),
		schema.StringField("status", schema.Default("requested"), schema.MaxLength(24), schema.OperationOnly(), schema.ChoicesFromPairsOpts("requested", "Requested", "approved", "Approved", "received", "Received", "refunded", "Refunded", "rejected", "Rejected")),
		schema.StringField("reason", schema.Required(), schema.MaxLength(255)),
		schema.TextField("customer_notes", schema.Optional()),
		schema.Int64Field("restock_warehouse_id", schema.Optional()),
		schema.Int64Field("refund_id", schema.Optional()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (ReturnRequest) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("order_id", "Order",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("return_requests"),
		),
		schema.ForeignKeyField("user_id", "User",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("return_requests"),
		),
		schema.ForeignKeyField("restock_warehouse_id", "Warehouse",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("restocked_returns"),
		),
		schema.ForeignKeyField("refund_id", "Refund",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("return_requests"),
		),
	}
}

func (ReturnRequest) Meta() schema.Meta {
	return schema.Meta{
		TableName:           "return_requests",
		TableComment:        "Customer Return Merchandise Authorization (RMA) requests",
		API:                 true,
		OrderBy:             []string{"-created_at"},
		OperationOnlyFields: []string{"status", "refund_id"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_return_requests_status",
				Type:      schema.ConstraintTypeCheck,
				Condition: "status IN ('requested', 'approved', 'received', 'refunded', 'rejected')",
			},
		},
	}
}

// ReturnItem records each order line item included in a return request.
type ReturnItem struct {
	ReturnItemGenerated
}

func (ReturnItem) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("return_request_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("order_item_id", schema.Required(), schema.DBIndex()),
		schema.Int32Field("quantity", schema.Required()),
		schema.StringField("condition", schema.Default("unopened"), schema.MaxLength(32)),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
	}
}

func (ReturnItem) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("return_request_id", "ReturnRequest",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("items"),
		),
		schema.ForeignKeyField("order_item_id", "OrderItem",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("return_items"),
		),
	}
}

func (ReturnItem) Meta() schema.Meta {
	return schema.Meta{
		TableName:      "return_items",
		TableComment:   "Order line items included in a return request",
		API:            false,
		UniqueTogether: [][]string{{"return_request_id", "order_item_id"}},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_return_items_qty_pos",
				Type:      schema.ConstraintTypeCheck,
				Condition: "quantity > 0",
			},
			{
				Name:      "chk_return_items_condition",
				Type:      schema.ConstraintTypeCheck,
				Condition: "condition IN ('unopened', 'opened', 'damaged')",
			},
		},
	}
}
