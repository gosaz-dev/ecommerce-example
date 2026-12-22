package notifications

import "github.com/gosaz-dev/gosaz/schema"

// WebhookEndpoint stores an outbound event webhook subscription with a write-only signing secret.
type WebhookEndpoint struct {
	WebhookEndpointGenerated
}

func (WebhookEndpoint) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required(), schema.MaxLength(120)),
		schema.URLField("url", schema.Required(), schema.MaxLength(500)),
		schema.StringField("secret", schema.Required(), schema.MaxLength(128), schema.WriteOnly(), schema.DBComment("HMAC-SHA256 signing secret (write-only, never serialized in responses)")),
		schema.JSONField("subscribed_events", schema.Default("[\"*\"]"), schema.DBComment("JSON array of event names subscribed by this endpoint")),
		schema.BoolField("is_active", schema.Default(true)),
		schema.Int32Field("failure_count", schema.Default(0), schema.OperationOnly()),
		schema.DateTimeField("last_delivered_at", schema.Optional(), schema.OperationOnly()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (WebhookEndpoint) Meta() schema.Meta {
	return schema.Meta{
		TableName:           "webhook_endpoints",
		TableComment:        "Enterprise outbound webhook subscriptions for commerce domain events",
		API:                 true,
		OrderBy:             []string{"name"},
		OperationOnlyFields: []string{"failure_count", "last_delivered_at"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_webhook_endpoints_failures",
				Type:      schema.ConstraintTypeCheck,
				Condition: "failure_count >= 0",
			},
		},
	}
}

// WebhookDelivery records transactional-outbox webhook events enqueued by post-commit operation.Effect callbacks.
type WebhookDelivery struct {
	WebhookDeliveryGenerated
}

func (WebhookDelivery) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("endpoint_id", schema.Required(), schema.DBIndex()),
		schema.StringField("event_type", schema.Required(), schema.MaxLength(64), schema.DBIndex()),
		schema.StringField("idempotency_key", schema.Required(), schema.Unique(), schema.MaxLength(128)),
		schema.JSONField("payload", schema.Required(), schema.DBComment("Structured JSON event payload")),
		schema.StringField("status", schema.Default("pending"), schema.MaxLength(20), schema.OperationOnly(), schema.ChoicesFromPairsOpts("pending", "Pending", "delivered", "Delivered", "failed", "Failed")),
		schema.Int32Field("response_status", schema.Optional()),
		schema.Int32Field("attempts", schema.Default(0)),
		schema.StringField("last_error", schema.Optional(), schema.MaxLength(500)),
		schema.DateTimeField("delivered_at", schema.Optional()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (WebhookDelivery) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("endpoint_id", "WebhookEndpoint",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("deliveries"),
		),
	}
}

func (WebhookDelivery) Meta() schema.Meta {
	return schema.Meta{
		TableName:           "webhook_deliveries",
		TableComment:        "Outbound webhook outbox and delivery audit records",
		API:                 true,
		OrderBy:             []string{"-created_at"},
		OperationOnlyFields: []string{"status"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_webhook_deliveries_status",
				Type:      schema.ConstraintTypeCheck,
				Condition: "status IN ('pending', 'delivered', 'failed')",
			},
		},
	}
}

// BackInStockAlert registers customer interest in restocked SKUs.
type BackInStockAlert struct {
	BackInStockAlertGenerated
}

func (BackInStockAlert) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("user_id", schema.Optional(), schema.DBIndex()),
		schema.EmailField("email", schema.Required(), schema.MaxLength(254)),
		schema.Int64Field("variant_id", schema.Required(), schema.DBIndex()),
		schema.StringField("status", schema.Default("subscribed"), schema.MaxLength(20), schema.OperationOnly(), schema.ChoicesFromPairsOpts("subscribed", "Subscribed", "notified", "Notified", "cancelled", "Cancelled")),
		schema.DateTimeField("notified_at", schema.Optional(), schema.OperationOnly()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (BackInStockAlert) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("user_id", "User",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("back_in_stock_alerts"),
		),
		schema.ForeignKeyField("variant_id", "ProductVariant",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("back_in_stock_alerts"),
		),
	}
}

func (BackInStockAlert) Meta() schema.Meta {
	return schema.Meta{
		TableName:           "back_in_stock_alerts",
		TableComment:        "Customer notifications triggered when out-of-stock SKUs are replenished",
		API:                 true,
		OrderBy:             []string{"-created_at"},
		UniqueTogether:      [][]string{{"email", "variant_id"}},
		OperationOnlyFields: []string{"status", "notified_at"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_back_in_stock_status",
				Type:      schema.ConstraintTypeCheck,
				Condition: "status IN ('subscribed', 'notified', 'cancelled')",
			},
		},
	}
}
