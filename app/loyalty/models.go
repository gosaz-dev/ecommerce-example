package loyalty

import "github.com/gosaz-dev/gosaz/schema"

// LoyaltyRule defines configurable point-earning multipliers and tier rules.
type LoyaltyRule struct {
	LoyaltyRuleGenerated
}

func (LoyaltyRule) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("code", schema.Required(), schema.Unique(), schema.MaxLength(40)),
		schema.StringField("name", schema.Required(), schema.MaxLength(140)),
		schema.StringField("min_tier", schema.Default("standard"), schema.MaxLength(20), schema.ChoicesFromPairsOpts("standard", "Standard", "silver", "Silver", "gold", "Gold", "vip", "VIP")),
		schema.Int32Field("points_per_dollar", schema.Default(1)),
		schema.Int32Field("bonus_percent", schema.Default(0), schema.DBComment("Extra percentage bonus applied on top of base points")),
		schema.BoolField("is_active", schema.Default(true)),
		schema.DateTimeField("starts_at", schema.Optional()),
		schema.DateTimeField("ends_at", schema.Optional()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (LoyaltyRule) Meta() schema.Meta {
	return schema.Meta{
		TableName:    "loyalty_rules",
		TableComment: "Configurable loyalty point earn rates and tier multipliers",
		API:          true,
		OrderBy:      []string{"code"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_loyalty_rules_tier",
				Type:      schema.ConstraintTypeCheck,
				Condition: "min_tier IN ('standard', 'silver', 'gold', 'vip')",
			},
			{
				Name:      "chk_loyalty_rules_rates",
				Type:      schema.ConstraintTypeCheck,
				Condition: "points_per_dollar >= 1 AND bonus_percent >= 0",
			},
		},
	}
}

// LoyaltyTransaction is an immutable append-only ledger of customer loyalty point movements.
type LoyaltyTransaction struct {
	LoyaltyTransactionGenerated
}

func (LoyaltyTransaction) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("user_id", schema.Required(), schema.DBIndex()),
		schema.StringField("tx_type", schema.Required(), schema.MaxLength(20), schema.ChoicesFromPairsOpts("earn", "Earn", "redeem", "Redeem", "expire", "Expire", "adjust", "Adjust", "tier_bonus", "Tier Bonus")),
		schema.Int64Field("points_delta", schema.Required()),
		schema.Int64Field("balance_after", schema.Required()),
		schema.Int64Field("order_id", schema.Optional(), schema.DBIndex()),
		schema.StringField("reason", schema.Required(), schema.MaxLength(255)),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
	}
}

func (LoyaltyTransaction) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("user_id", "User",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("loyalty_transactions"),
		),
		schema.ForeignKeyField("order_id", "Order",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("loyalty_transactions"),
		),
	}
}

func (LoyaltyTransaction) Meta() schema.Meta {
	return schema.Meta{
		TableName:    "loyalty_transactions",
		TableComment: "Immutable append-only ledger of customer loyalty points earned and redeemed",
		API:          true,
		OrderBy:      []string{"-created_at"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_loyalty_tx_type",
				Type:      schema.ConstraintTypeCheck,
				Condition: "tx_type IN ('earn', 'redeem', 'expire', 'adjust', 'tier_bonus')",
			},
			{
				Name:      "chk_loyalty_tx_delta_nonzero",
				Type:      schema.ConstraintTypeCheck,
				Condition: "points_delta <> 0 AND balance_after >= 0",
			},
		},
	}
}
