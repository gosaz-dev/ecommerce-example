package cart

import "github.com/gosaz-dev/gosaz/schema"

// Cart represents an active, converted, or abandoned shopping cart for a user or guest session.
type Cart struct {
	CartGenerated
}

func (Cart) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("user_id", schema.Optional(), schema.DBIndex()),
		schema.StringField("session_token", schema.Optional(), schema.Unique(), schema.MaxLength(64)),
		schema.Int64Field("coupon_id", schema.Optional(), schema.DBIndex()),
		schema.StringField("currency", schema.Default("USD"), schema.MaxLength(3)),
		schema.StringField("status", schema.Default("active"), schema.MaxLength(20), schema.ChoicesFromPairsOpts("active", "Active", "converted", "Converted", "abandoned", "Abandoned"), schema.DBComment("active, converted, or abandoned")),
		schema.DateTimeField("expires_at", schema.Optional()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (Cart) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("user_id", "User",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("carts"),
		),
		schema.ForeignKeyField("coupon_id", "Coupon",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("carts"),
		),
	}
}

func (Cart) Meta() schema.Meta {
	return schema.Meta{
		TableName:    "carts",
		TableComment: "Customer and guest shopping carts",
		API:          false,
		Constraints: []schema.Constraint{
			{
				Name:      "chk_carts_status",
				Type:      schema.ConstraintTypeCheck,
				Condition: "status IN ('active', 'converted', 'abandoned')",
			},
		},
	}
}

// CartItem represents a single variant line item inside a shopping cart.
type CartItem struct {
	CartItemGenerated
}

func (CartItem) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("cart_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("variant_id", schema.Required(), schema.DBIndex()),
		schema.Int32Field("quantity", schema.Required()),
		schema.Int64Field("unit_price_snapshot_cents", schema.Required()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (CartItem) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("cart_id", "Cart",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("items"),
		),
		schema.ForeignKeyField("variant_id", "ProductVariant",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("cart_items"),
		),
	}
}

func (CartItem) Meta() schema.Meta {
	return schema.Meta{
		TableName:      "cart_items",
		TableComment:   "Line items inside a shopping cart",
		API:            false,
		UniqueTogether: [][]string{{"cart_id", "variant_id"}},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_cart_items_qty_range",
				Type:      schema.ConstraintTypeCheck,
				Condition: "quantity > 0 AND quantity <= 999",
			},
			{
				Name:      "chk_cart_items_price_nonneg",
				Type:      schema.ConstraintTypeCheck,
				Condition: "unit_price_snapshot_cents >= 0",
			},
		},
	}
}
