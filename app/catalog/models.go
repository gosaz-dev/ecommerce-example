package catalog

import "github.com/gosaz-dev/gosaz/schema"

// Brand represents a product brand or manufacturer.
type Brand struct {
	BrandGenerated
}

func (Brand) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required(), schema.MaxLength(120)),
		schema.StringField("slug", schema.Required(), schema.Unique(), schema.MaxLength(140)),
		schema.URLField("logo_url", schema.Optional(), schema.MaxLength(500)),
		schema.TextField("description", schema.Optional()),
		schema.BoolField("is_active", schema.Default(true)),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (Brand) Meta() schema.Meta {
	return schema.Meta{
		TableName:    "brands",
		TableComment: "Product brands and manufacturers",
		API:          true,
		OrderBy:      []string{"name"},
	}
}

// Category represents a hierarchical product category.
type Category struct {
	CategoryGenerated
}

func (Category) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("parent_id", schema.Optional(), schema.DBIndex()),
		schema.StringField("name", schema.Required(), schema.MaxLength(120)),
		schema.StringField("slug", schema.Required(), schema.Unique(), schema.MaxLength(140)),
		schema.TextField("description", schema.Optional()),
		schema.Int32Field("position", schema.Default(0)),
		schema.BoolField("is_active", schema.Default(true)),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (Category) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("parent_id", "Category",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("children"),
		),
	}
}

func (Category) Meta() schema.Meta {
	return schema.Meta{
		TableName:    "categories",
		TableComment: "Hierarchical product taxonomy",
		API:          true,
		OrderBy:      []string{"position", "name"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_categories_not_self_parent",
				Type:      schema.ConstraintTypeCheck,
				Condition: "parent_id IS NULL OR parent_id <> id",
			},
		},
	}
}

// Product represents a Standard Product Unit (SPU) containing one or more sellable variants.
type Product struct {
	ProductGenerated
}

func (Product) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("brand_id", schema.Optional(), schema.DBIndex()),
		schema.Int64Field("category_id", schema.Required(), schema.DBIndex()),
		schema.StringField("title", schema.Required(), schema.MaxLength(200)),
		schema.StringField("slug", schema.Required(), schema.Unique(), schema.MaxLength(220)),
		schema.StringField("subtitle", schema.Optional(), schema.MaxLength(300)),
		schema.TextField("description", schema.Optional()),
		schema.StringField("status", schema.Default("draft"), schema.MaxLength(20), schema.ChoicesFromPairsOpts("draft", "Draft", "active", "Active", "archived", "Archived"), schema.DBComment("draft, active, or archived")),
		schema.StringField("tax_class", schema.Default("standard"), schema.MaxLength(32), schema.ChoicesFromPairsOpts("standard", "Standard", "reduced", "Reduced", "exempt", "Tax Exempt")),
		schema.JSONField("attributes", schema.Default("{}"), schema.DBComment("Arbitrary structured product specs")),
		schema.StringField("seo_title", schema.Optional(), schema.MaxLength(200)),
		schema.StringField("seo_description", schema.Optional(), schema.MaxLength(320)),
		schema.DateTimeField("published_at", schema.Optional()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (Product) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("brand_id", "Brand",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("products"),
		),
		schema.ForeignKeyField("category_id", "Category",
			schema.OnDelete(schema.CascadePROTECT),
			schema.RelatedName("products"),
		),
	}
}

func (Product) Meta() schema.Meta {
	return schema.Meta{
		TableName:    "products",
		TableComment: "Standard Product Units (SPUs) in the catalog",
		API:          true,
		OrderBy:      []string{"-created_at"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_products_status",
				Type:      schema.ConstraintTypeCheck,
				Condition: "status IN ('draft', 'active', 'archived')",
			},
		},
		Indexes: []schema.Index{
			{
				Name:   "idx_products_status_category",
				Fields: []string{"status", "category_id"},
			},
		},
	}
}

// ProductVariant represents a sellable SKU with concrete pricing and option values.
type ProductVariant struct {
	ProductVariantGenerated
}

func (ProductVariant) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("product_id", schema.Required(), schema.DBIndex()),
		schema.StringField("sku", schema.Required(), schema.Unique(), schema.MaxLength(64)),
		schema.StringField("barcode", schema.Optional(), schema.MaxLength(64)),
		schema.StringField("title", schema.Required(), schema.MaxLength(200)),
		schema.Int64Field("price_cents", schema.Required(), schema.DBComment("Current selling price in minor currency units")),
		schema.Int64Field("compare_at_cents", schema.Optional(), schema.DBComment("Optional MSRP/strike-through price in minor units")),
		schema.Int64Field("cost_cents", schema.Optional(), schema.DBComment("Internal unit cost in minor units")),
		schema.StringField("currency", schema.Default("USD"), schema.MaxLength(3)),
		schema.Int32Field("weight_grams", schema.Default(0)),
		schema.JSONField("options", schema.Default("{}"), schema.DBComment("Variant option values, e.g. color/size")),
		schema.Int32Field("position", schema.Default(0)),
		schema.BoolField("is_active", schema.Default(true)),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (ProductVariant) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("product_id", "Product",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("variants"),
		),
	}
}

func (ProductVariant) Meta() schema.Meta {
	return schema.Meta{
		TableName:    "product_variants",
		TableComment: "Sellable product SKUs with integer minor-unit pricing",
		API:          true,
		OrderBy:      []string{"position", "id"},
		Constraints: []schema.Constraint{
			{
				Name:      "chk_variants_price_nonneg",
				Type:      schema.ConstraintTypeCheck,
				Condition: "price_cents >= 0",
			},
			{
				Name:      "chk_variants_compare_at_gte_price",
				Type:      schema.ConstraintTypeCheck,
				Condition: "compare_at_cents IS NULL OR compare_at_cents >= price_cents",
			},
			{
				Name:      "chk_variants_cost_nonneg",
				Type:      schema.ConstraintTypeCheck,
				Condition: "cost_cents IS NULL OR cost_cents >= 0",
			},
			{
				Name:      "chk_variants_weight_nonneg",
				Type:      schema.ConstraintTypeCheck,
				Condition: "weight_grams >= 0",
			},
		},
		Indexes: []schema.Index{
			{
				Name:   "idx_variants_product_active",
				Fields: []string{"product_id", "is_active"},
			},
		},
	}
}

// ProductImage represents an ordered image attached to a product or specific variant.
type ProductImage struct {
	ProductImageGenerated
}

func (ProductImage) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("product_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("variant_id", schema.Optional(), schema.DBIndex()),
		schema.URLField("url", schema.Required(), schema.MaxLength(500)),
		schema.StringField("alt_text", schema.Optional(), schema.MaxLength(200)),
		schema.Int32Field("position", schema.Default(0)),
		schema.BoolField("is_primary", schema.Default(false)),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (ProductImage) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("product_id", "Product",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("images"),
		),
		schema.ForeignKeyField("variant_id", "ProductVariant",
			schema.OnDelete(schema.CascadeSET_NULL),
			schema.RelatedName("images"),
		),
	}
}

func (ProductImage) Meta() schema.Meta {
	return schema.Meta{
		TableName:    "product_images",
		TableComment: "Ordered media assets for products and variants",
		API:          true,
		OrderBy:      []string{"position", "id"},
	}
}

// Tag represents a discovery tag assigned to products.
type Tag struct {
	TagGenerated
}

func (Tag) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required(), schema.MaxLength(80)),
		schema.StringField("slug", schema.Required(), schema.Unique(), schema.MaxLength(100)),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (Tag) Meta() schema.Meta {
	return schema.Meta{
		TableName:    "tags",
		TableComment: "Product discovery tags",
		API:          true,
		OrderBy:      []string{"name"},
	}
}

// ProductTag links products and tags in a many-to-many join table.
type ProductTag struct {
	ProductTagGenerated
}

func (ProductTag) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("product_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("tag_id", schema.Required(), schema.DBIndex()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
	}
}

func (ProductTag) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("product_id", "Product",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("product_tags"),
		),
		schema.ForeignKeyField("tag_id", "Tag",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("product_tags"),
		),
	}
}

func (ProductTag) Meta() schema.Meta {
	return schema.Meta{
		TableName:      "product_tags",
		TableComment:   "Many-to-many join table between products and tags",
		API:            false,
		UniqueTogether: [][]string{{"product_id", "tag_id"}},
	}
}

// Collection represents a curated merchandising group of products.
type Collection struct {
	CollectionGenerated
}

func (Collection) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("title", schema.Required(), schema.MaxLength(160)),
		schema.StringField("slug", schema.Required(), schema.Unique(), schema.MaxLength(180)),
		schema.TextField("description", schema.Optional()),
		schema.BoolField("is_active", schema.Default(true)),
		schema.DateTimeField("starts_at", schema.Optional()),
		schema.DateTimeField("ends_at", schema.Optional()),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
		schema.DateTimeField("updated_at", schema.AutoNow(), schema.Editable(false)),
	}
}

func (Collection) Meta() schema.Meta {
	return schema.Meta{
		TableName:    "collections",
		TableComment: "Curated merchandising collections",
		API:          true,
		OrderBy:      []string{"title"},
	}
}

// CollectionProduct links curated collections to ordered products.
type CollectionProduct struct {
	CollectionProductGenerated
}

func (CollectionProduct) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("collection_id", schema.Required(), schema.DBIndex()),
		schema.Int64Field("product_id", schema.Required(), schema.DBIndex()),
		schema.Int32Field("position", schema.Default(0)),
		schema.DateTimeField("created_at", schema.AutoNowAdd(), schema.Editable(false)),
	}
}

func (CollectionProduct) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("collection_id", "Collection",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("collection_products"),
		),
		schema.ForeignKeyField("product_id", "Product",
			schema.OnDelete(schema.CascadeCASCADE),
			schema.RelatedName("collection_products"),
		),
	}
}

func (CollectionProduct) Meta() schema.Meta {
	return schema.Meta{
		TableName:      "collection_products",
		TableComment:   "Ordered product membership inside collections",
		API:            false,
		UniqueTogether: [][]string{{"collection_id", "product_id"}},
	}
}
