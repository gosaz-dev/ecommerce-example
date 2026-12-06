package accounts

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gosaz-dev/gosaz/schema"
)

// CustomerProfile extends the built-in identity User with e-commerce profile data.
type CustomerProfile struct {
	CustomerProfileGenerated
}

func (CustomerProfile) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("user_id", schema.Required(), schema.Unique()),
		schema.StringField("full_name", schema.Required(), schema.MaxLength(150)),
		schema.StringField("phone", schema.Optional(), schema.MaxLength(32), schema.DBComment("E.164 format")),
		schema.DateField("birth_date", schema.Optional()),
		schema.TimeField("preferred_contact_time", schema.Optional()),
		schema.BytesField("avatar_thumbnail", schema.Optional()),
		schema.StringField("loyalty_tier", schema.Required(), schema.MaxLength(32), schema.Default("standard")),
		schema.StringField("default_currency", schema.Required(), schema.MaxLength(8), schema.Default("USD")),
		schema.Int32Field("total_orders", schema.Required(), schema.Default(0)),
		schema.Float64Field("total_spent", schema.Required(), schema.Default(0.0)),
		schema.BoolField("accepts_marketing", schema.Required(), schema.Default(false)),
		schema.DateTimeField("created_at", schema.AutoNowAdd()),
		schema.DateTimeField("updated_at", schema.AutoNow()),
	}
}

func (CustomerProfile) Meta() schema.Meta {
	return schema.Meta{
		TableName:         "customer_profiles",
		VerboseName:       "Customer Profile",
		VerboseNamePlural: "Customer Profiles",
		OrderBy:           []string{"-created_at"},
		Indexes: []schema.Index{
			{Name: "idx_customer_profiles_tier", Fields: []string{"loyalty_tier"}},
		},
	}
}

func (CustomerProfile) Relations() []schema.Relation {
	return []schema.Relation{
		schema.OneToOneField("user_id", "User", schema.OnDelete(schema.CascadeCASCADE), schema.RelatedName("profile")),
	}
}

func (CustomerProfile) Hooks() *schema.ModelHooks {
	return schema.NewModelHooks().
		WithBeforeSave(func(ctx context.Context, instance interface{}) error {
			p, ok := instance.(*CustomerProfile)
			if !ok {
				return nil
			}
			now := time.Now().UTC()
			if p.CreatedAt.IsZero() {
				p.CreatedAt = now
			}
			p.UpdatedAt = now
			p.DefaultCurrency = strings.ToUpper(strings.TrimSpace(p.DefaultCurrency))
			if p.DefaultCurrency == "" {
				p.DefaultCurrency = "USD"
			}
			if p.LoyaltyTier == "" {
				p.LoyaltyTier = "standard"
			}
			return nil
		}).
		WithClean(func(instance interface{}) error {
			p, ok := instance.(*CustomerProfile)
			if !ok {
				return nil
			}
			switch p.LoyaltyTier {
			case "standard", "silver", "vip":
			default:
				return fmt.Errorf("invalid loyalty_tier %q: must be standard, silver, or vip", p.LoyaltyTier)
			}
			if len(p.DefaultCurrency) != 3 {
				return fmt.Errorf("default_currency must be a 3-letter ISO code")
			}
			return nil
		})
}

// Address stores customer shipping and billing addresses.
type Address struct {
	AddressGenerated
}

func (Address) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("customer_id", schema.Required()),
		schema.StringField("label", schema.Required(), schema.MaxLength(40), schema.Default("Home")),
		schema.StringField("recipient_name", schema.Required(), schema.MaxLength(150)),
		schema.StringField("phone", schema.Optional(), schema.MaxLength(32)),
		schema.StringField("line1", schema.Required(), schema.MaxLength(255)),
		schema.StringField("line2", schema.Optional(), schema.MaxLength(255)),
		schema.StringField("city", schema.Required(), schema.MaxLength(120)),
		schema.StringField("state", schema.Optional(), schema.MaxLength(120)),
		schema.StringField("postal_code", schema.Required(), schema.MaxLength(32)),
		schema.StringField("country_code", schema.Required(), schema.MaxLength(2), schema.Default("US")),
		schema.BoolField("is_default_shipping", schema.Required(), schema.Default(false)),
		schema.BoolField("is_default_billing", schema.Required(), schema.Default(false)),
		schema.DateTimeField("created_at", schema.AutoNowAdd()),
		schema.DateTimeField("updated_at", schema.AutoNow()),
	}
}

func (Address) Meta() schema.Meta {
	return schema.Meta{
		TableName:         "addresses",
		VerboseName:       "Address",
		VerboseNamePlural: "Addresses",
		OrderBy:           []string{"-is_default_shipping", "-created_at"},
		Indexes: []schema.Index{
			{Name: "idx_addresses_customer", Fields: []string{"customer_id"}},
		},
	}
}

func (Address) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("customer_id", "CustomerProfile", schema.OnDelete(schema.CascadeCASCADE), schema.RelatedName("addresses"), schema.RelatedQueryName("address")),
	}
}

func (Address) Hooks() *schema.ModelHooks {
	return schema.NewModelHooks().
		WithBeforeSave(func(ctx context.Context, instance interface{}) error {
			a, ok := instance.(*Address)
			if !ok {
				return nil
			}
			now := time.Now().UTC()
			if a.CreatedAt.IsZero() {
				a.CreatedAt = now
			}
			a.UpdatedAt = now
			a.CountryCode = strings.ToUpper(strings.TrimSpace(a.CountryCode))
			if a.CountryCode == "" {
				a.CountryCode = "US"
			}
			return nil
		}).
		WithClean(func(instance interface{}) error {
			a, ok := instance.(*Address)
			if !ok {
				return nil
			}
			if len(a.CountryCode) != 2 {
				return fmt.Errorf("country_code must be a 2-letter ISO code")
			}
			return nil
		})
}

// APIKey stores hashed API keys for authenticating API requests.
type APIKey struct {
	APIKeyGenerated
}

func (APIKey) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("user_id", schema.Required()),
		schema.StringField("name", schema.MaxLength(100), schema.Default("")),
		schema.StringField("key_hash", schema.Required(), schema.MaxLength(64), schema.Unique()),
		schema.DateTimeField("created_at", schema.AutoNowAdd()),
	}
}

func (APIKey) Meta() schema.Meta {
	return schema.Meta{
		TableName:         "api_keys",
		VerboseName:       "API Key",
		VerboseNamePlural: "API Keys",
		OrderBy:           []string{"-created_at"},
		Indexes: []schema.Index{
			{Name: "idx_api_keys_user_id", Fields: []string{"user_id"}},
		},
	}
}

func (APIKey) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("user_id", "User", schema.OnDelete(schema.CascadeCASCADE), schema.RelatedName("api_keys")),
	}
}
