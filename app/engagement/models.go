package engagement

import "github.com/gosaz-dev/gosaz/schema"

// Review represents a customer product rating and review (optionally linked to a verified purchase).
type Review struct {
	ReviewGenerated
}

func (Review) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("product_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("user_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("order_item_id", schema.Optional(), schema.DBComment("Non-null when linked to a verified purchase")),
		schema.Int32Field("rating", schema.Required()),
		schema.StringField("title", schema.Required(), schema.MaxLength(160)),
		schema.TextField("body", schema.Required()),
		schema.StringField("status", schema.Default("published"), schema.MaxLength(20), schema.ChoicesFromPairsOpts("pending", "Pending Moderation", "published", "Published", "rejected", "Rejected")),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (Review) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("product_id", "Product",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("reviews"),
		),
		schema.ForeignKeyField("user_id", "User",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("reviews"),
		),
		schema.ForeignKeyField("order_item_id", "OrderItem",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("reviews"),
		),
	}
}

func (Review) Meta() schema.Meta {
	return schema.Meta{
		TableName:      "reviews",
		TableComment:   "Product ratings and verified-purchase customer reviews",
		API:            true,
		OrderBy:        []string{"-created_at"},
		UniqueTogether: [][]string{{"product_id", "user_id"}},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_reviews_rating_range",
				Type:      schema.ConstraintTypeCheck,
				Condition: "rating >= 1 AND rating <= 5",
			},
			{
				Name:      "chk_reviews_status",
				Type:      schema.ConstraintTypeCheck,
				Condition: "status IN ('pending', 'published', 'rejected')",
			},
		},
	}
}

// WishlistItem represents a product variant saved to a customer's wishlist.
type WishlistItem struct {
	WishlistItemGenerated
}

func (WishlistItem) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("user_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("variant_id", schema.Required(), schema.DBIndex()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
	}
}

func (WishlistItem) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("user_id", "User",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("wishlist_items"),
		),
		schema.ForeignKeyField("variant_id", "ProductVariant",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("wishlist_items"),
		),
	}
}

func (WishlistItem) Meta() schema.Meta {
	return schema.Meta{
		TableName:      "wishlist_items",
		TableComment:   "Customer saved product variants",
		API:            true,
		UniqueTogether: [][]string{{"user_id", "variant_id"}},
	}
}
