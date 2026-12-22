package auth

import "github.com/gosaz-dev/gosaz/schema"

// User extends Gosaz's built-in identity user with customer and storefront profile fields.
// Base columns are owned by Gosaz identity migrations; custom columns must be nullable or defaulted.
type User struct {
	UserGenerated
}

func (User) Fields() []schema.Field {
	return []schema.Field{
		schema.StringField("display_name", schema.Optional(), schema.MaxLength(150), schema.DBComment("Public display name for storefront and reviews")),
		schema.StringField("phone", schema.Optional(), schema.MaxLength(32), schema.DBComment("Customer contact phone in E.164 or local format")),
		schema.StringField("customer_tier", schema.Default("standard"), schema.MaxLength(20), schema.OperationOnly(), schema.ChoicesFromPairsOpts("standard", "Standard", "silver", "Silver", "gold", "Gold", "vip", "VIP"), schema.DBComment("Loyalty tier: standard, silver, gold, vip")),
		schema.Int64Field("loyalty_points", schema.Default(0), schema.OperationOnly(), schema.DBComment("Accumulated loyalty points balance")),
		schema.BoolField("marketing_opt_in", schema.Default(false), schema.DBComment("Whether the customer opted into marketing emails")),
		schema.StringField("default_currency", schema.Default("USD"), schema.MaxLength(3), schema.DBComment("Preferred ISO-4217 currency code")),
	}
}

func (User) Meta() schema.Meta {
	return schema.Meta{
		Extends:             schema.ExtendsIdentityUser,
		API:                 false,
		OperationOnlyFields: []string{"customer_tier", "loyalty_points"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_users_customer_tier",
				Type:      schema.ConstraintTypeCheck,
				Condition: "customer_tier IN ('standard', 'silver', 'gold', 'vip')",
			},
			{
				Name:      "chk_users_loyalty_points_nonneg",
				Type:      schema.ConstraintTypeCheck,
				Condition: "loyalty_points >= 0",
			},
		},
	}
}

// Address stores a saved shipping or billing address belonging to a user.
type Address struct {
	AddressGenerated
}

func (Address) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("user_id", schema.Required(), schema.DBIndex()),
		schema.StringField("label", schema.Optional(), schema.MaxLength(64)),
		schema.StringField("address_type", schema.Default("shipping"), schema.MaxLength(16), schema.ChoicesFromPairsOpts("shipping", "Shipping", "billing", "Billing"), schema.DBComment("shipping or billing")),
		schema.StringField("recipient_name", schema.Required(), schema.MaxLength(120)),
		schema.StringField("phone", schema.Optional(), schema.MaxLength(32)),
		schema.StringField("line1", schema.Required(), schema.MaxLength(200)),
		schema.StringField("line2", schema.Optional(), schema.MaxLength(200)),
		schema.StringField("city", schema.Required(), schema.MaxLength(100)),
		schema.StringField("state", schema.Optional(), schema.MaxLength(100)),
		schema.StringField("postal_code", schema.Required(), schema.MaxLength(32)),
		schema.StringField("country_code", schema.Required(), schema.MaxLength(2), schema.DBComment("ISO-3166-1 alpha-2 country code")),
		schema.BoolField("is_default", schema.Default(false)),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (Address) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("user_id", "User",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("addresses"),
		),
	}
}

func (Address) Meta() schema.Meta {
	return schema.Meta{
		TableName:    "addresses",
		TableComment: "Saved shipping and billing addresses for customers",
		API:          true,
		Constraints: []schema.Constraint{
			{
				Name:      "chk_addresses_type",
				Type:      schema.ConstraintTypeCheck,
				Condition: "address_type IN ('shipping', 'billing')",
			},
		},
		Indexes: []schema.Index{
			{
				Name:   "idx_addresses_user_type",
				Fields: []string{"user_id", "address_type"},
			},
		},
	}
}
