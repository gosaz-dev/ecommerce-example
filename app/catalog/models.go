package catalog

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/orm"
	"github.com/gosaz-dev/gosaz/schema"
)

type dbContextKey struct{}

// WithDB attaches database to ctx so model hooks run against that specific
// database instead of package-global managers.
func WithDB(ctx context.Context, database *db.DB) context.Context {
	if database == nil {
		return ctx
	}
	return context.WithValue(ctx, dbContextKey{}, database)
}

// DBFromContext returns the database attached by WithDB, or nil if unset.
func DBFromContext(ctx context.Context) *db.DB {
	if ctx == nil {
		return nil
	}
	database, _ := ctx.Value(dbContextKey{}).(*db.DB)
	return database
}

var nonAlnumRe = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = nonAlnumRe.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

// Category groups products into a hierarchical catalog tree.
type Category struct {
	CategoryGenerated
}

func (Category) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("parent_id", schema.Optional()),
		schema.StringField("name", schema.Required(), schema.MaxLength(120)),
		schema.StringField("slug", schema.Required(), schema.MaxLength(140), schema.Unique()),
		schema.TextField("description", schema.Optional()),
		schema.URLField("image_url", schema.Optional(), schema.MaxLength(500)),
		schema.Int32Field("sort_order", schema.Required(), schema.Default(0)),
		schema.Int32Field("level", schema.Required(), schema.Default(0)),
		schema.BoolField("is_active", schema.Required(), schema.Default(true)),
		schema.DateTimeField("created_at", schema.AutoNowAdd()),
		schema.DateTimeField("updated_at", schema.AutoNow()),
	}
}

func (Category) Meta() schema.Meta {
	return schema.Meta{
		TableName:         "categories",
		VerboseName:       "Category",
		VerboseNamePlural: "Categories",
		OrderBy:           []string{"sort_order", "name"},
		Indexes: []schema.Index{
			{Name: "idx_categories_parent", Fields: []string{"parent_id"}},
		},
	}
}

func (Category) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("parent_id", "Category", schema.OnDelete(schema.CascadeSET_NULL), schema.RelatedName("children")),
	}
}

func (Category) Hooks() *schema.ModelHooks {
	return schema.NewModelHooks().
		WithBeforeSave(func(ctx context.Context, instance interface{}) error {
			c, ok := instance.(*Category)
			if !ok {
				return nil
			}
			now := time.Now().UTC()
			if c.CreatedAt.IsZero() {
				c.CreatedAt = now
			}
			c.UpdatedAt = now
			if strings.TrimSpace(c.Slug) == "" {
				c.Slug = slugify(c.Name)
			} else {
				c.Slug = slugify(c.Slug)
			}
			if c.ParentId > 0 {
				var catMgr *orm.Manager[Category]
				if database := DBFromContext(ctx); database != nil {
					catMgr, _ = orm.NewManagerWithDB[Category]("categories", database)
				} else if CategoryObjects.Database() != nil {
					catMgr = CategoryObjects
				}
				if catMgr != nil {
					if qs, err := catMgr.Filter(CategoryFieldsInstance.Id.Eq(c.ParentId)); err == nil {
						if parent, err := qs.Get(ctx); err == nil && parent != nil {
							c.Level = parent.Level + 1
						}
					}
				}
			}
			return nil
		})
}

// Tag labels products for merchandising and faceted filtering.
type Tag struct {
	TagGenerated
}

func (Tag) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required(), schema.MaxLength(64)),
		schema.StringField("slug", schema.Required(), schema.MaxLength(80), schema.Unique()),
		schema.StringField("color", schema.Required(), schema.MaxLength(16), schema.MinLength(4), schema.Default("#2563eb")),
	}
}

func (Tag) Meta() schema.Meta {
	return schema.Meta{
		TableName:         "tags",
		VerboseName:       "Tag",
		VerboseNamePlural: "Tags",
		OrderBy:           []string{"name"},
	}
}

func (Tag) Relations() []schema.Relation { return nil }

func (Tag) Hooks() *schema.ModelHooks {
	return schema.NewModelHooks().
		WithBeforeSave(func(ctx context.Context, instance interface{}) error {
			t, ok := instance.(*Tag)
			if !ok {
				return nil
			}
			if strings.TrimSpace(t.Slug) == "" {
				t.Slug = slugify(t.Name)
			} else {
				t.Slug = slugify(t.Slug)
			}
			return nil
		})
}

// ProductTag is the explicit join table for Product <-> Tag many-to-many relations.
type ProductTag struct {
	ProductTagGenerated
}

func (ProductTag) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("product_id", schema.Required()),
		schema.Int64Field("tag_id", schema.Required()),
	}
}

func (ProductTag) Meta() schema.Meta {
	return schema.Meta{
		TableName:         "product_tags",
		VerboseName:       "Product Tag",
		VerboseNamePlural: "Product Tags",
		Constraints: []schema.Constraint{
			{Type: schema.ConstraintTypeUnique, Name: "uq_product_tag", Fields: []string{"product_id", "tag_id"}},
		},
	}
}

func (ProductTag) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("product_id", "Product", schema.OnDelete(schema.CascadeCASCADE)),
		schema.ForeignKeyField("tag_id", "Tag", schema.OnDelete(schema.CascadeCASCADE)),
	}
}

func (ProductTag) Hooks() *schema.ModelHooks { return nil }

// Product represents a sellable catalog item.
type Product struct {
	ProductGenerated
}

func (Product) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("category_id", schema.Required()),
		schema.StringField("name", schema.Required(), schema.MaxLength(200)),
		schema.StringField("slug", schema.Required(), schema.MaxLength(220), schema.Unique()),
		schema.StringField("sku", schema.Required(), schema.MaxLength(64), schema.Unique()),
		schema.StringField("short_description", schema.Optional(), schema.MaxLength(280)),
		schema.TextField("description", schema.Optional()),
		schema.StringField("image_url", schema.Optional(), schema.MaxLength(500)),
		schema.DecimalField("price", schema.Required()),
		schema.DecimalField("compare_at_price", schema.Optional()),
		schema.DecimalField("cost_price", schema.Optional(), schema.MaxDigits(10), schema.DecimalPlaces(2), schema.WriteOnly()),
		schema.Float32Field("weight_grams", schema.Optional(), schema.MinValue(0)),
		schema.DateField("released_on", schema.Optional()),
		schema.Int32Field("view_count", schema.Required(), schema.Default(0), schema.DBDefault("0"), schema.Editable(false)),
		schema.Int32Field("stock_quantity", schema.Required(), schema.Default(0)),
		schema.BoolField("is_active", schema.Required(), schema.Default(true)),
		schema.BoolField("is_featured", schema.Required(), schema.Default(false)),
		schema.Float64Field("rating_average", schema.Required(), schema.Default(0.0)),
		schema.Int32Field("rating_count", schema.Required(), schema.Default(0)),
		schema.DateTimeField("created_at", schema.AutoNowAdd()),
		schema.DateTimeField("updated_at", schema.AutoNow()),
	}
}

func (Product) Meta() schema.Meta {
	return schema.Meta{
		TableName:         "products",
		VerboseName:       "Product",
		VerboseNamePlural: "Products",
		OrderBy:           []string{"-is_featured", "-created_at"},
		Indexes: []schema.Index{
			{Name: "idx_products_category", Fields: []string{"category_id"}},
			{Name: "idx_products_active_featured", Fields: []string{"is_active", "is_featured"}},
		},
	}
}

func (Product) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("category_id", "Category", schema.OnDelete(schema.CascadePROTECT), schema.RelatedName("products")),
		schema.ManyToManyField("tags", "Tag", schema.Through("product_tags"), schema.RelatedName("products")),
	}
}

func (Product) Hooks() *schema.ModelHooks {
	return schema.NewModelHooks().
		WithBeforeSave(func(ctx context.Context, instance interface{}) error {
			p, ok := instance.(*Product)
			if !ok {
				return nil
			}
			now := time.Now().UTC()
			if p.CreatedAt.IsZero() {
				p.CreatedAt = now
			}
			p.UpdatedAt = now
			if strings.TrimSpace(p.Slug) == "" {
				p.Slug = slugify(p.Name)
			} else {
				p.Slug = slugify(p.Slug)
			}
			p.Sku = strings.ToUpper(strings.TrimSpace(p.Sku))
			return nil
		}).
		WithClean(func(instance interface{}) error {
			p, ok := instance.(*Product)
			if !ok {
				return nil
			}
			if p.Price < 0 {
				return fmt.Errorf("price cannot be negative")
			}
			if p.CompareAtPrice > 0 && p.CompareAtPrice < p.Price {
				return fmt.Errorf("compare_at_price must be greater than or equal to price")
			}
			if p.StockQuantity < 0 {
				return fmt.Errorf("stock_quantity cannot be negative")
			}
			return nil
		})
}

// ProductVariant models SKU-level options such as size and color.
type ProductVariant struct {
	ProductVariantGenerated
}

func (ProductVariant) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("product_id", schema.Required()),
		schema.StringField("sku", schema.Required(), schema.MaxLength(64), schema.Unique()),
		schema.StringField("name", schema.Required(), schema.MaxLength(150)),
		schema.StringField("option1_name", schema.Optional(), schema.MaxLength(64)),
		schema.StringField("option1_value", schema.Optional(), schema.MaxLength(64)),
		schema.StringField("option2_name", schema.Optional(), schema.MaxLength(64)),
		schema.StringField("option2_value", schema.Optional(), schema.MaxLength(64)),
		schema.DecimalField("price_override", schema.Optional()),
		schema.Int32Field("stock_quantity", schema.Required(), schema.Default(0)),
		schema.BoolField("is_default", schema.Required(), schema.Default(false)),
		schema.BoolField("is_active", schema.Required(), schema.Default(true)),
	}
}

func (ProductVariant) Meta() schema.Meta {
	return schema.Meta{
		TableName:         "product_variants",
		VerboseName:       "Product Variant",
		VerboseNamePlural: "Product Variants",
		OrderBy:           []string{"-is_default", "id"},
		Indexes: []schema.Index{
			{Name: "idx_product_variants_product", Fields: []string{"product_id"}},
		},
	}
}

func (ProductVariant) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("product_id", "Product", schema.OnDelete(schema.CascadeCASCADE), schema.RelatedName("variants")),
	}
}

func (ProductVariant) Hooks() *schema.ModelHooks {
	return schema.NewModelHooks().
		WithBeforeSave(func(ctx context.Context, instance interface{}) error {
			v, ok := instance.(*ProductVariant)
			if !ok {
				return nil
			}
			v.Sku = strings.ToUpper(strings.TrimSpace(v.Sku))
			return nil
		}).
		WithClean(func(instance interface{}) error {
			v, ok := instance.(*ProductVariant)
			if !ok {
				return nil
			}
			if v.StockQuantity < 0 {
				return fmt.Errorf("variant stock_quantity cannot be negative")
			}
			if v.PriceOverride < 0 {
				return fmt.Errorf("variant price_override cannot be negative")
			}
			return nil
		})
}

// ProductReview stores customer ratings and reviews for products.
type ProductReview struct {
	ProductReviewGenerated
}

func (ProductReview) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("product_id", schema.Required()),
		schema.Int64Field("customer_id", schema.Required()),
		schema.Int64Field("order_id", schema.Optional()),
		schema.Int32Field("rating", schema.Required(), schema.MinValue(1), schema.MaxValue(5)),
		schema.StringField("title", schema.Required(), schema.MaxLength(160)),
		schema.TextField("body", schema.Required()),
		schema.BoolField("is_verified_purchase", schema.Required(), schema.Default(false)),
		schema.StringField("status", schema.Required(), schema.MaxLength(24), schema.Default("approved")),
		schema.Int32Field("helpful_count", schema.Required(), schema.Default(0)),
		schema.DateTimeField("created_at", schema.AutoNowAdd()),
	}
}

func (ProductReview) Meta() schema.Meta {
	return schema.Meta{
		TableName:         "product_reviews",
		VerboseName:       "Product Review",
		VerboseNamePlural: "Product Reviews",
		OrderBy:           []string{"-created_at"},
		Constraints: []schema.Constraint{
			{Type: schema.ConstraintTypeUnique, Name: "uq_review_product_customer", Fields: []string{"product_id", "customer_id"}},
		},
		Indexes: []schema.Index{
			{Name: "idx_reviews_product_status", Fields: []string{"product_id", "status"}},
		},
	}
}

func (ProductReview) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("product_id", "Product", schema.OnDelete(schema.CascadeCASCADE), schema.RelatedName("reviews")),
	}
}

func (ProductReview) Hooks() *schema.ModelHooks {
	return schema.NewModelHooks().
		WithBeforeCreate(func(ctx context.Context, instance interface{}) error {
			r, ok := instance.(*ProductReview)
			if !ok {
				return nil
			}
			if r.CreatedAt.IsZero() {
				r.CreatedAt = time.Now().UTC()
			}
			if r.Status == "" {
				r.Status = "approved"
			}
			return nil
		}).
		WithClean(func(instance interface{}) error {
			r, ok := instance.(*ProductReview)
			if !ok {
				return nil
			}
			if r.Rating < 1 || r.Rating > 5 {
				return fmt.Errorf("rating must be between 1 and 5")
			}
			switch r.Status {
			case "pending", "approved", "rejected":
			default:
				return fmt.Errorf("invalid review status %q", r.Status)
			}
			return nil
		}).
		WithAfterSave(func(ctx context.Context, instance interface{}) error {
			r, ok := instance.(*ProductReview)
			if !ok {
				return nil
			}
			if database := DBFromContext(ctx); database != nil {
				return RecomputeProductRatingWithDB(ctx, database, r.ProductId)
			}
			if ProductReviewObjects.Database() == nil || ProductObjects.Database() == nil {
				return nil
			}
			return RecomputeProductRating(ctx, r.ProductId)
		}).
		WithAfterDelete(func(ctx context.Context, instance interface{}) error {
			r, ok := instance.(*ProductReview)
			if !ok {
				return nil
			}
			if database := DBFromContext(ctx); database != nil {
				return RecomputeProductRatingWithDB(ctx, database, r.ProductId)
			}
			if ProductReviewObjects.Database() == nil || ProductObjects.Database() == nil {
				return nil
			}
			return RecomputeProductRating(ctx, r.ProductId)
		})
}

// RecomputeProductRating recalculates rating_count and rating_average using orm.AggregateValues.
func RecomputeProductRating(ctx context.Context, productID int64) error {
	if database := DBFromContext(ctx); database != nil {
		return RecomputeProductRatingWithDB(ctx, database, productID)
	}
	return recomputeProductRatingWithManagers(ctx, ProductReviewObjects, ProductObjects, productID)
}

// RecomputeProductRatingWithDB recalculates rating_count and rating_average against database.
func RecomputeProductRatingWithDB(ctx context.Context, database *db.DB, productID int64) error {
	if database == nil {
		return nil
	}
	reviewMgr, err := orm.NewManagerWithDB[ProductReview]("product_reviews", database)
	if err != nil {
		return err
	}
	productMgr, err := orm.NewManagerWithDB[Product]("products", database)
	if err != nil {
		return err
	}
	return recomputeProductRatingWithManagers(ctx, reviewMgr, productMgr, productID)
}

func recomputeProductRatingWithManagers(
	ctx context.Context,
	reviewMgr *orm.Manager[ProductReview],
	productMgr *orm.Manager[Product],
	productID int64,
) error {
	qs, err := reviewMgr.Filter(
		orm.And(
			ProductReviewFieldsInstance.ProductId.Eq(productID),
			ProductReviewFieldsInstance.Status.Eq("approved"),
		),
	)
	if err != nil {
		return err
	}
	agg, err := orm.AggregateValues(ctx, qs, orm.Count("id"), orm.Avg("rating"))
	if err != nil {
		return err
	}
	var cnt int32
	if v, ok := agg["count"].(int64); ok {
		cnt = int32(v)
	}
	var avg float64
	if v, ok := agg["avg"].(float64); ok {
		avg = v
	}
	return productMgr.UpdateFields(ctx, productID, orm.UpdateMap{
		"rating_count":   cnt,
		"rating_average": avg,
	})
}
