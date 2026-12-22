package payments

import "github.com/gosaz-dev/gosaz/schema"

// Payment records a payment attempt, authorization, or capture against an order.
type Payment struct {
	PaymentGenerated
}

func (Payment) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("order_id", schema.Required(), schema.DBIndex()),
		schema.StringField("provider", schema.Default("simulated"), schema.MaxLength(32)),
		schema.StringField("provider_reference", schema.Optional(), schema.MaxLength(128)),
		schema.StringField("method", schema.Default("card"), schema.MaxLength(32), schema.ChoicesFromPairsOpts("card", "Card", "gift_card", "Gift Card", "b2b_credit", "B2B Net Terms", "bank_transfer", "Bank Transfer")),
		schema.StringField("status", schema.Default("pending"), schema.MaxLength(24), schema.OperationOnly(), schema.ChoicesFromPairsOpts("pending", "Pending", "authorized", "Authorized", "captured", "Captured", "failed", "Failed", "voided", "Voided", "refunded", "Refunded")),
		schema.Int64Field("amount_cents", schema.Required(), schema.OperationOnly()),
		schema.StringField("currency", schema.Default("USD"), schema.MaxLength(3)),
		schema.StringField("idempotency_key", schema.Optional(), schema.Unique(), schema.MaxLength(128)),
		schema.StringField("failure_reason", schema.Optional(), schema.MaxLength(255)),
		schema.DateTimeField("authorized_at", schema.Optional()),
		schema.DateTimeField("captured_at", schema.Optional(), schema.OperationOnly()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (Payment) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("order_id", "Order",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("payments"),
		),
	}
}

func (Payment) Meta() schema.Meta {
	return schema.Meta{
		TableName:           "payments",
		TableComment:        "Order payment attempts and captures",
		API:                 true,
		OrderBy:             []string{"-created_at"},
		OperationOnlyFields: []string{"status", "amount_cents", "captured_at"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_payments_status",
				Type:      schema.ConstraintTypeCheck,
				Condition: "status IN ('pending', 'authorized', 'captured', 'failed', 'voided', 'refunded')",
			},
			{
				Name:      "chk_payments_amount_pos",
				Type:      schema.ConstraintTypeCheck,
				Condition: "amount_cents > 0",
			},
		},
	}
}

// Refund records a partial or full refund issued against a captured payment.
type Refund struct {
	RefundGenerated
}

func (Refund) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("payment_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("order_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("amount_cents", schema.Required(), schema.OperationOnly()),
		schema.StringField("currency", schema.Default("USD"), schema.MaxLength(3)),
		schema.StringField("reason", schema.Required(), schema.MaxLength(255)),
		schema.StringField("status", schema.Default("pending"), schema.MaxLength(24), schema.OperationOnly(), schema.ChoicesFromPairsOpts("pending", "Pending", "succeeded", "Succeeded", "failed", "Failed")),
		schema.StringField("provider_reference", schema.Optional(), schema.MaxLength(128)),
		schema.Int64Field("created_by_id", schema.Optional()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (Refund) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("payment_id", "Payment",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("refunds"),
		),
		schema.ForeignKeyField("order_id", "Order",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("refunds"),
		),
		schema.ForeignKeyField("created_by_id", "User",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("issued_refunds"),
		),
	}
}

func (Refund) Meta() schema.Meta {
	return schema.Meta{
		TableName:           "refunds",
		TableComment:        "Partial or full refunds issued against captured payments",
		API:                 true,
		OrderBy:             []string{"-created_at"},
		OperationOnlyFields: []string{"amount_cents", "status"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_refunds_status",
				Type:      schema.ConstraintTypeCheck,
				Condition: "status IN ('pending', 'succeeded', 'failed')",
			},
			{
				Name:      "chk_refunds_amount_pos",
				Type:      schema.ConstraintTypeCheck,
				Condition: "amount_cents > 0",
			},
		},
	}
}
