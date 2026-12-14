package cart

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/gosaz-dev/gosaz/schema"
)

// Coupon defines promotional discount codes applied to carts and orders.
type Coupon struct {
	CouponGenerated
}

func (Coupon) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("code", schema.Required(), schema.MaxLength(40), schema.Unique()),
		schema.StringField("name", schema.Required(), schema.MaxLength(120)),
		schema.StringField("discount_type", schema.Required(), schema.MaxLength(24), schema.Default("percentage")),
		schema.DecimalField("discount_value", schema.Required()),
		schema.DecimalField("min_order_amount", schema.Required(), schema.Default(0.0)),
		schema.DecimalField("max_discount_amount", schema.Optional()),
		schema.Int32Field("usage_limit", schema.Required(), schema.Default(1000)),
		schema.Int32Field("usage_count", schema.Required(), schema.Default(0)),
		schema.DateTimeField("valid_from", schema.Required()),
		schema.DateTimeField("valid_until", schema.Required()),
		schema.BoolField("is_active", schema.Required(), schema.Default(true)),
	}
}

func (Coupon) Meta() schema.Meta {
	return schema.Meta{
		TableName:         "coupons",
		VerboseName:       "Coupon",
		VerboseNamePlural: "Coupons",
		OrderBy:           []string{"-id"},
	}
}

func (Coupon) Relations() []schema.Relation { return nil }

func (Coupon) Hooks() *schema.ModelHooks {
	return schema.NewModelHooks().
		WithBeforeSave(func(ctx context.Context, instance interface{}) error {
			c, ok := instance.(*Coupon)
			if !ok {
				return nil
			}
			c.Code = strings.ToUpper(strings.TrimSpace(c.Code))
			if c.ValidFrom.IsZero() {
				c.ValidFrom = time.Now().UTC().Add(-time.Hour)
			}
			if c.ValidUntil.IsZero() {
				c.ValidUntil = c.ValidFrom.Add(365 * 24 * time.Hour)
			}
			return nil
		}).
		WithClean(func(instance interface{}) error {
			c, ok := instance.(*Coupon)
			if !ok {
				return nil
			}
			switch c.DiscountType {
			case "percentage", "fixed", "free_shipping":
			default:
				return fmt.Errorf("invalid discount_type %q", c.DiscountType)
			}
			if c.DiscountType != "free_shipping" && c.DiscountValue <= 0 {
				return fmt.Errorf("discount_value must be positive")
			}
			if c.DiscountType == "percentage" && c.DiscountValue > 100 {
				return fmt.Errorf("percentage discount_value cannot exceed 100")
			}
			if !c.ValidUntil.After(c.ValidFrom) {
				return fmt.Errorf("valid_until must be after valid_from")
			}
			return nil
		})
}

// Cart holds active shopping cart state for a customer or guest session.
type Cart struct {
	CartGenerated
}

func (Cart) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("customer_id", schema.Optional()),
		schema.StringField("session_token", schema.Optional(), schema.MaxLength(128)),
		schema.Int64Field("coupon_id", schema.Optional()),
		schema.DecimalField("subtotal", schema.Required(), schema.Default(0.0)),
		schema.DecimalField("discount_amount", schema.Required(), schema.Default(0.0)),
		schema.DecimalField("tax_amount", schema.Required(), schema.Default(0.0)),
		schema.DecimalField("shipping_amount", schema.Required(), schema.Default(0.0)),
		schema.DecimalField("total", schema.Required(), schema.Default(0.0)),
		schema.StringField("status", schema.Required(), schema.MaxLength(24), schema.Default("active")),
		schema.DateTimeField("expires_at", schema.Optional()),
		schema.DateTimeField("created_at", schema.AutoNowAdd()),
		schema.DateTimeField("updated_at", schema.AutoNow()),
	}
}

func (Cart) Meta() schema.Meta {
	return schema.Meta{
		TableName:         "carts",
		VerboseName:       "Cart",
		VerboseNamePlural: "Carts",
		OrderBy:           []string{"-updated_at"},
		Indexes: []schema.Index{
			{Name: "idx_carts_customer_status", Fields: []string{"customer_id", "status"}},
			{Name: "idx_carts_session", Fields: []string{"session_token"}},
		},
	}
}

func (Cart) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("coupon_id", "Coupon", schema.OnDelete(schema.CascadeSET_NULL), schema.RelatedName("carts")),
	}
}

func (Cart) Hooks() *schema.ModelHooks {
	return schema.NewModelHooks().
		WithBeforeSave(func(ctx context.Context, instance interface{}) error {
			c, ok := instance.(*Cart)
			if !ok {
				return nil
			}
			now := time.Now().UTC()
			if c.CreatedAt.IsZero() {
				c.CreatedAt = now
			}
			c.UpdatedAt = now
			if c.ExpiresAt == nil || c.ExpiresAt.IsZero() {
				exp := now.Add(14 * 24 * time.Hour)
				c.ExpiresAt = &exp
			}
			if c.Status == "" {
				c.Status = "active"
			}
			return nil
		})
}

// CartItem stores line items inside a shopping cart.
type CartItem struct {
	CartItemGenerated
}

func (CartItem) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("cart_id", schema.Required()),
		schema.Int64Field("product_id", schema.Required()),
		schema.Int64Field("variant_id", schema.Optional()),
		schema.Int32Field("quantity", schema.Required(), schema.Default(1)),
		schema.DecimalField("unit_price", schema.Required()),
		schema.DecimalField("line_total", schema.Required()),
	}
}

func (CartItem) Meta() schema.Meta {
	return schema.Meta{
		TableName:         "cart_items",
		VerboseName:       "Cart Item",
		VerboseNamePlural: "Cart Items",
		OrderBy:           []string{"id"},
		Constraints: []schema.Constraint{
			{Type: schema.ConstraintTypeUnique, Name: "uq_cart_product_variant", Fields: []string{"cart_id", "product_id", "variant_id"}},
		},
		Indexes: []schema.Index{
			{Name: "idx_cart_items_cart", Fields: []string{"cart_id"}},
		},
	}
}

func (CartItem) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("cart_id", "Cart", schema.OnDelete(schema.CascadeCASCADE), schema.RelatedName("items")),
	}
}

func (CartItem) Hooks() *schema.ModelHooks {
	return schema.NewModelHooks().
		WithBeforeSave(func(ctx context.Context, instance interface{}) error {
			ci, ok := instance.(*CartItem)
			if !ok {
				return nil
			}
			ci.LineTotal = float64(ci.Quantity) * ci.UnitPrice
			return nil
		}).
		WithClean(func(instance interface{}) error {
			ci, ok := instance.(*CartItem)
			if !ok {
				return nil
			}
			if ci.Quantity <= 0 {
				return fmt.Errorf("quantity must be at least 1")
			}
			if ci.UnitPrice < 0 {
				return fmt.Errorf("unit_price cannot be negative")
			}
			return nil
		})
}
