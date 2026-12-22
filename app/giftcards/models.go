package giftcards

import "github.com/gosaz-dev/gosaz/schema"

// GiftCard represents a prepaid digital gift card or store-credit instrument.
type GiftCard struct {
	GiftCardGenerated
}

func (GiftCard) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("code", schema.Required(), schema.Unique(), schema.MaxLength(32), schema.DBComment("Uppercase gift card redemption code")),
		schema.Int64Field("initial_balance_cents", schema.Required(), schema.Editable(false)),
		schema.Int64Field("balance_cents", schema.Required(), schema.OperationOnly(), schema.DBComment("Current remaining balance in minor units")),
		schema.StringField("currency", schema.Default("USD"), schema.MaxLength(3)),
		schema.StringField("status", schema.Default("active"), schema.MaxLength(20), schema.OperationOnly(), schema.ChoicesFromPairsOpts("active", "Active", "depleted", "Depleted", "disabled", "Disabled", "expired", "Expired")),
		schema.Int64Field("issued_to_user_id", schema.Optional(), schema.DBIndex()),
		schema.EmailField("recipient_email", schema.Optional(), schema.MaxLength(254)),
		schema.StringField("note", schema.Optional(), schema.MaxLength(255)),
		schema.DateTimeField("expires_at", schema.Optional()),
		schema.JSONField("metadata", schema.Default("{}"), schema.DBComment("Campaign or corporate issuance metadata")),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (GiftCard) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("issued_to_user_id", "User",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("gift_cards"),
		),
	}
}

func (GiftCard) Meta() schema.Meta {
	return schema.Meta{
		TableName:           "gift_cards",
		TableComment:        "Prepaid digital gift cards and store credit balances",
		API:                 true,
		OrderBy:             []string{"-created_at"},
		OperationOnlyFields: []string{"balance_cents", "status"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_gift_cards_status",
				Type:      schema.ConstraintTypeCheck,
				Condition: "status IN ('active', 'depleted', 'disabled', 'expired')",
			},
			{
				Name:      "chk_gift_cards_balance",
				Type:      schema.ConstraintTypeCheck,
				Condition: "initial_balance_cents > 0 AND balance_cents >= 0 AND balance_cents <= initial_balance_cents",
			},
		},
	}
}

// GiftCardTransaction is an immutable append-only ledger of every gift card balance change.
type GiftCardTransaction struct {
	GiftCardTransactionGenerated
}

func (GiftCardTransaction) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("gift_card_id", schema.Required(), schema.DBIndex()),
		schema.StringField("tx_type", schema.Required(), schema.MaxLength(20), schema.ChoicesFromPairsOpts("issue", "Issue", "redeem", "Redeem", "refund", "Refund", "adjust", "Adjust", "expire", "Expire")),
		schema.Int64Field("amount_delta_cents", schema.Required()),
		schema.Int64Field("balance_after_cents", schema.Required()),
		schema.Int64Field("order_id", schema.Optional(), schema.DBIndex()),
		schema.Int64Field("actor_id", schema.Optional()),
		schema.StringField("reason", schema.Optional(), schema.MaxLength(255)),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
	}
}

func (GiftCardTransaction) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("gift_card_id", "GiftCard",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("transactions"),
		),
		schema.ForeignKeyField("order_id", "Order",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("gift_card_transactions"),
		),
	}
}

func (GiftCardTransaction) Meta() schema.Meta {
	return schema.Meta{
		TableName:    "gift_card_transactions",
		TableComment: "Immutable append-only ledger of gift card issuances, redemptions, and refunds",
		API:          true,
		OrderBy:      []string{"-created_at"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_gift_card_tx_type",
				Type:      schema.ConstraintTypeCheck,
				Condition: "tx_type IN ('issue', 'redeem', 'refund', 'adjust', 'expire')",
			},
			{
				Name:      "chk_gift_card_tx_delta_nonzero",
				Type:      schema.ConstraintTypeCheck,
				Condition: "amount_delta_cents <> 0 AND balance_after_cents >= 0",
			},
		},
	}
}
