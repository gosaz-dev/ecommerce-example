package catalog

import (
	"context"

	"github.com/forgego/forge/admin"
	"github.com/forgego/forge/orm"
)

// RegisterAdmin registers catalog models with the given Forge admin site.
func RegisterAdmin(site *admin.Site) error {
	if _, err := admin.RegisterWithSite(site, &admin.Config[Category]{
		ListDisplay: []admin.Field{
			CategoryFieldsInstance.Id,
			CategoryFieldsInstance.Name,
			CategoryFieldsInstance.Slug,
			CategoryFieldsInstance.Level,
			CategoryFieldsInstance.SortOrder,
			CategoryFieldsInstance.IsActive,
		},
		ListDisplayLinks: []admin.Field{CategoryFieldsInstance.Id, CategoryFieldsInstance.Name},
		ListFilter:       []admin.Field{CategoryFieldsInstance.IsActive, CategoryFieldsInstance.Level},
		SearchFields:     []admin.Field{CategoryFieldsInstance.Name, CategoryFieldsInstance.Slug},
		ReadOnlyFields:   []string{"level", "created_at", "updated_at"},
		Ordering:         []admin.Field{CategoryFieldsInstance.SortOrder, CategoryFieldsInstance.Name},
	}); err != nil {
		return err
	}

	if _, err := admin.RegisterWithSite(site, &admin.Config[Tag]{
		ListDisplay:  []admin.Field{TagFieldsInstance.Id, TagFieldsInstance.Name, TagFieldsInstance.Slug, TagFieldsInstance.Color},
		SearchFields: []admin.Field{TagFieldsInstance.Name, TagFieldsInstance.Slug},
	}); err != nil {
		return err
	}

	if _, err := admin.RegisterWithSite(site, &admin.Config[ProductTag]{
		ListDisplay: []admin.Field{ProductTagFieldsInstance.Id, ProductTagFieldsInstance.ProductId, ProductTagFieldsInstance.TagId},
	}); err != nil {
		return err
	}

	var productAdmin *admin.Admin[Product]
	var err error
	productAdmin, err = admin.RegisterWithSite(site, &admin.Config[Product]{
		ListDisplay: []admin.Field{
			ProductFieldsInstance.Id,
			ProductFieldsInstance.Sku,
			ProductFieldsInstance.Name,
			ProductFieldsInstance.CategoryId,
			ProductFieldsInstance.Price,
			ProductFieldsInstance.StockQuantity,
			ProductFieldsInstance.IsActive,
			ProductFieldsInstance.IsFeatured,
			ProductFieldsInstance.RatingAverage,
		},
		ListDisplayLinks: []admin.Field{ProductFieldsInstance.Id, ProductFieldsInstance.Name},
		ListFilter: []admin.Field{
			ProductFieldsInstance.CategoryId,
			ProductFieldsInstance.IsActive,
			ProductFieldsInstance.IsFeatured,
		},
		SearchFields:   []admin.Field{ProductFieldsInstance.Name, ProductFieldsInstance.Sku, ProductFieldsInstance.Slug},
		ReadOnlyFields: []string{"rating_average", "rating_count", "created_at", "updated_at"},
		Ordering:       []admin.Field{ProductFieldsInstance.IsFeatured.Desc(), ProductFieldsInstance.CreatedAt.Desc()},
		Fieldsets: []admin.Fieldset[Product]{
			{Name: "Catalog Info", Fields: []string{"category_id", "name", "slug", "sku", "short_description", "description", "image_url"}},
			{Name: "Pricing & Stock", Fields: []string{"price", "compare_at_price", "stock_quantity"}},
			{Name: "Visibility & Ratings", Fields: []string{"is_active", "is_featured", "rating_average", "rating_count"}},
		},
		Actions: []admin.Action[Product]{
			{
				Name:  "publish_products",
				Label: "Publish selected products",
				Handler: func(ctx context.Context, objs []*Product) error {
					for _, p := range objs {
						if err := productAdmin.Manager().UpdateFields(ctx, p.Id, orm.UpdateMap{"is_active": true}); err != nil {
							return err
						}
					}
					return nil
				},
			},
			{
				Name:  "feature_products",
				Label: "Mark as featured",
				Handler: func(ctx context.Context, objs []*Product) error {
					for _, p := range objs {
						if err := productAdmin.Manager().UpdateFields(ctx, p.Id, orm.UpdateMap{"is_featured": true}); err != nil {
							return err
						}
					}
					return nil
				},
			},
		},
	})
	if err != nil {
		return err
	}

	if _, err := admin.RegisterWithSite(site, &admin.Config[ProductVariant]{
		ListDisplay: []admin.Field{
			ProductVariantFieldsInstance.Id,
			ProductVariantFieldsInstance.ProductId,
			ProductVariantFieldsInstance.Sku,
			ProductVariantFieldsInstance.Name,
			ProductVariantFieldsInstance.StockQuantity,
			ProductVariantFieldsInstance.IsDefault,
			ProductVariantFieldsInstance.IsActive,
		},
		ListFilter:   []admin.Field{ProductVariantFieldsInstance.IsActive, ProductVariantFieldsInstance.IsDefault},
		SearchFields: []admin.Field{ProductVariantFieldsInstance.Sku, ProductVariantFieldsInstance.Name},
	}); err != nil {
		return err
	}

	var reviewAdmin *admin.Admin[ProductReview]
	reviewAdmin, err = admin.RegisterWithSite(site, &admin.Config[ProductReview]{
		ListDisplay: []admin.Field{
			ProductReviewFieldsInstance.Id,
			ProductReviewFieldsInstance.ProductId,
			ProductReviewFieldsInstance.CustomerId,
			ProductReviewFieldsInstance.Rating,
			ProductReviewFieldsInstance.Title,
			ProductReviewFieldsInstance.IsVerifiedPurchase,
			ProductReviewFieldsInstance.Status,
			ProductReviewFieldsInstance.CreatedAt,
		},
		ListFilter:     []admin.Field{ProductReviewFieldsInstance.Status, ProductReviewFieldsInstance.Rating, ProductReviewFieldsInstance.IsVerifiedPurchase},
		SearchFields:   []admin.Field{ProductReviewFieldsInstance.Title, ProductReviewFieldsInstance.Body},
		ReadOnlyFields: []string{"is_verified_purchase", "created_at"},
		Actions: []admin.Action[ProductReview]{
			{
				Name:  "approve_reviews",
				Label: "Approve selected reviews",
				Handler: func(ctx context.Context, objs []*ProductReview) error {
					for _, r := range objs {
						if err := reviewAdmin.Manager().UpdateFields(ctx, r.Id, orm.UpdateMap{"status": "approved"}); err != nil {
							return err
						}
						_ = RecomputeProductRatingWithDB(ctx, reviewAdmin.Manager().Database(), r.ProductId)
					}
					return nil
				},
			},
		},
	})
	if err != nil {
		return err
	}

	return nil
}
