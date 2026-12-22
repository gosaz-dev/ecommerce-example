package promotions

import "github.com/gosaz-dev/gosaz/schema"

// Coupon represents a promotional discount code.
type Coupon struct {
	CouponGenerated
}

func (Coupon) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("code", schema.Required(), schema.Unique(), schema.MaxLength(40), schema.DBComment("Uppercase coupon code")),
		schema.StringField("name", schema.Required(), schema.MaxLength(120)),
		schema.StringField("discount_type", schema.Required(), schema.MaxLength(20), schema.ChoicesFromPairsOpts("percentage", "Percentage (%)", "fixed_amount", "Fixed Amount", "free_shipping", "Free Shipping"), schema.DBComment("percentage, fixed_amount, or free_shipping")),
		schema.Int64Field("discount_value", schema.Required(), schema.DBComment("Percent 1..100 for percentage, minor units for fixed_amount, 1 for free_shipping")),
		schema.Int64Field("min_order_cents", schema.Default(0)),
		schema.Int64Field("max_discount_cents", schema.Optional()),
		schema.Int32Field("usage_limit", schema.Optional()),
		schema.Int32Field("per_user_limit", schema.Default(1)),
		schema.Int32Field("usage_count", schema.Default(0), schema.OperationOnly()),
		schema.DateTimeField("starts_at", schema.Optional()),
		schema.DateTimeField("ends_at", schema.Optional()),
		schema.BoolField("is_active", schema.Default(true)),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (Coupon) Meta() schema.Meta {
	return schema.Meta{
		TableName:           "coupons",
		TableComment:        "Promotional discount codes and usage limits",
		API:                 true,
		OrderBy:             []string{"-created_at"},
		OperationOnlyFields: []string{"usage_count"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_coupons_discount_type",
				Type:      schema.ConstraintTypeCheck,
				Condition: "discount_type IN ('percentage', 'fixed_amount', 'free_shipping')",
			},
			{
				Name:      "chk_coupons_discount_value_pos",
				Type:      schema.ConstraintTypeCheck,
				Condition: "discount_value > 0",
			},
			{
				Name:      "chk_coupons_min_order_nonneg",
				Type:      schema.ConstraintTypeCheck,
				Condition: "min_order_cents >= 0",
			},
			{
				Name:      "chk_coupons_usage_bounds",
				Type:      schema.ConstraintTypeCheck,
				Condition: "usage_count >= 0 AND (usage_limit IS NULL OR usage_count <= usage_limit)",
			},
			{
				Name:      "chk_coupons_per_user_pos",
				Type:      schema.ConstraintTypeCheck,
				Condition: "per_user_limit > 0",
			},
		},
	}
}

// CouponRedemption records each order-level redemption of a coupon.
type CouponRedemption struct {
	CouponRedemptionGenerated
}

func (CouponRedemption) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("coupon_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("user_id", schema.Optional(), schema.DBIndex()),
		schema.Int64Field("order_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("discount_applied_cents", schema.Required()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
	}
}

func (CouponRedemption) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("coupon_id", "Coupon",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("redemptions"),
		),
		schema.ForeignKeyField("user_id", "User",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("coupon_redemptions"),
		),
		schema.ForeignKeyField("order_id", "Order",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("coupon_redemptions"),
		),
	}
}

func (CouponRedemption) Meta() schema.Meta {
	return schema.Meta{
		TableName:      "coupon_redemptions",
		TableComment:   "Per-order coupon redemption audit log",
		API:            false,
		UniqueTogether: [][]string{{"coupon_id", "order_id"}},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_coupon_redemptions_nonneg",
				Type:      schema.ConstraintTypeCheck,
				Condition: "discount_applied_cents >= 0",
			},
		},
		Indexes: []schema.Index{
			{
				Name:   "idx_coupon_redemptions_coupon_user",
				Fields: []string{"coupon_id", "user_id"},
			},
		},
	}
}
