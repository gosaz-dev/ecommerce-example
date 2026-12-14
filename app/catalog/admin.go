package catalog

import (
	"context"

	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/orm"
)

// RegisterAdmin registers catalog models with the given Gosaz admin site.
func RegisterAdmin(site *admin.Site) error {
	var catAdmin *admin.Admin[Category]
	var err error
	catAdmin, err = admin.RegisterWithSite(site, &admin.Config[Category]{
		Group: "Catalog",
		ListDisplay: []admin.Field[Category]{
			CategoryFields.Id,
			CategoryFields.Name,
			CategoryFields.Slug,
			CategoryFields.ParentId,
			CategoryFields.Level,
			CategoryFields.SortOrder,
			CategoryFields.IsActive,
		},
		ListDisplayLinks: []admin.Field[Category]{CategoryFields.Id, CategoryFields.Name},
		ListFilter:       []admin.Field[Category]{CategoryFields.IsActive, CategoryFields.ParentId, CategoryFields.Level},
		SearchFields:     []admin.Field[Category]{CategoryFields.Name, CategoryFields.Slug, CategoryFields.Description},
		ReadOnlyFields:   []admin.Field[Category]{CategoryFields.Level, CategoryFields.CreatedAt, CategoryFields.UpdatedAt},
		Ordering:         []admin.Field[Category]{CategoryFields.SortOrder, CategoryFields.Name},
		Fieldsets: []admin.Fieldset[Category]{
			{
				Name:   "Basic Information",
				Fields: []admin.Field[Category]{CategoryFields.Name, CategoryFields.Slug, CategoryFields.Description, CategoryFields.ImageUrl},
			},
			{
				Name:   "Hierarchy",
				Fields: []admin.Field[Category]{CategoryFields.ParentId, CategoryFields.Level, CategoryFields.SortOrder},
			},
			{
				Name:   "Status",
				Fields: []admin.Field[Category]{CategoryFields.IsActive, CategoryFields.CreatedAt, CategoryFields.UpdatedAt},
			},
		},
		InlineRelations: map[string]admin.InlineRelationConfig{
			"children": {
				Type:         admin.InlineTypeOneToMany,
				Label:        "Subcategories",
				RelatedModel: "Category",
				RelatedField: "parent_id",
				InlineConfig: admin.InlineConfig{
					ListDisplay: []string{"name", "slug", "is_active", "sort_order"},
				},
			},
		},
		HistoryManager: &admin.HistoryManager{
			TrackFields: []string{"name", "slug", "is_active", "parent_id"},
		},
		Actions: []admin.Action[Category]{
			{
				Name:         "activate",
				Label:        "Activate Categories",
				Confirmation: "Are you sure you want to activate the selected categories?",
				Handler: func(ctx context.Context, objs []*Category) error {
					for _, c := range objs {
						if err := catAdmin.Manager().UpdateFields(ctx, c.Id, orm.UpdateMap{"is_active": true}); err != nil {
							return err
						}
					}
					return nil
				},
			},
			{
				Name:         "deactivate",
				Label:        "Deactivate Categories",
				Confirmation: "Are you sure you want to deactivate the selected categories?",
				Handler: func(ctx context.Context, objs []*Category) error {
					for _, c := range objs {
						if err := catAdmin.Manager().UpdateFields(ctx, c.Id, orm.UpdateMap{"is_active": false}); err != nil {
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

	if _, err := admin.RegisterWithSite(site, &admin.Config[Tag]{
		Group:        "Catalog",
		ListDisplay:  []admin.Field[Tag]{TagFields.Id, TagFields.Name, TagFields.Slug, TagFields.Color},
		SearchFields: []admin.Field[Tag]{TagFields.Name, TagFields.Slug},
	}); err != nil {
		return err
	}

	if _, err := admin.RegisterWithSite(site, &admin.Config[ProductTag]{
		Group:       "Catalog",
		ListDisplay: []admin.Field[ProductTag]{ProductTagFields.Id, ProductTagFields.ProductId, ProductTagFields.TagId},
	}); err != nil {
		return err
	}

	var productAdmin *admin.Admin[Product]
	productAdmin, err = admin.RegisterWithSite(site, &admin.Config[Product]{
		Group: "Catalog",
		ListDisplay: []admin.Field[Product]{
			ProductFields.Id,
			ProductFields.Sku,
			ProductFields.Name,
			admin.Computed[Product]("slug"),
			ProductFields.CategoryId,
			ProductFields.Price,
			ProductFields.StockQuantity,
			ProductFields.IsActive,
			ProductFields.IsFeatured,
			ProductFields.RatingAverage,
		},
		ListDisplayLinks: []admin.Field[Product]{ProductFields.Id, ProductFields.Name},
		ListFilter: []admin.Field[Product]{
			ProductFields.CategoryId,
			ProductFields.IsActive,
			ProductFields.Price,
		},
		SearchFields: []admin.Field[Product]{ProductFields.Name, ProductFields.Sku, ProductFields.Slug},
		Ordering:     []admin.Field[Product]{admin.Desc(ProductFields.IsFeatured), admin.Desc(admin.Computed[Product]("created_at"))},
		SortableBy:   []admin.Field[Product]{ProductFields.Name, ProductFields.Price, ProductFields.CreatedAt, ProductFields.StockQuantity},
		ListPerPage:  25,
		ReadOnlyFields: []admin.Field[Product]{
			ProductFields.ViewCount,
			ProductFields.RatingAverage,
			ProductFields.RatingCount,
			ProductFields.CreatedAt,
			ProductFields.UpdatedAt,
		},
		RawIDFields: []admin.Field[Product]{ProductFields.CategoryId},
		Fieldsets: []admin.Fieldset[Product]{
			{Name: "Catalog Info", Fields: []admin.Field[Product]{
				ProductFields.CategoryId,
				ProductFields.Name,
				ProductFields.Slug,
				ProductFields.Sku,
				ProductFields.ShortDescription,
				ProductFields.Description,
				ProductFields.ImageUrl,
			}},
			{Name: "Pricing & Stock", Fields: []admin.Field[Product]{
				ProductFields.Price,
				ProductFields.CompareAtPrice,
				ProductFields.StockQuantity,
			}},
			{Name: "Visibility & Ratings", Fields: []admin.Field[Product]{
				ProductFields.IsActive,
				ProductFields.IsFeatured,
				ProductFields.RatingAverage,
				ProductFields.RatingCount,
			}, Collapsed: true, Description: "Visibility flags and computed rating metrics."},
			{Name: "Audit", Fields: []admin.Field[Product]{
				ProductFields.ViewCount,
				ProductFields.CreatedAt,
				ProductFields.UpdatedAt,
			}, Collapsed: true, Description: "System-managed timestamps and counters."},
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
			admin.NewAction[Product]("deactivate_products", "Deactivate selected products", func(ctx context.Context, objs []*Product) error {
				for _, p := range objs {
					if err := productAdmin.Manager().UpdateFields(ctx, p.Id, orm.UpdateMap{"is_active": false}); err != nil {
						return err
					}
				}
				return nil
			}).WithPermissions("catalog.change_product").WithConfirmation("Deactivate selected products? They will no longer be active in the catalog."),
		},
	})
	if err != nil {
		return err
	}

	if _, err := admin.RegisterWithSite(site, &admin.Config[ProductVariant]{
		Group: "Catalog",
		ListDisplay: []admin.Field[ProductVariant]{
			ProductVariantFields.Id,
			ProductVariantFields.ProductId,
			ProductVariantFields.Sku,
			ProductVariantFields.Name,
			ProductVariantFields.StockQuantity,
			ProductVariantFields.IsDefault,
			ProductVariantFields.IsActive,
		},
		ListFilter:   []admin.Field[ProductVariant]{ProductVariantFields.IsActive, ProductVariantFields.IsDefault},
		SearchFields: []admin.Field[ProductVariant]{ProductVariantFields.Sku, ProductVariantFields.Name},
	}); err != nil {
		return err
	}

	var reviewAdmin *admin.Admin[ProductReview]
	reviewAdmin, err = admin.RegisterWithSite(site, &admin.Config[ProductReview]{
		Group: "Catalog",
		ListDisplay: []admin.Field[ProductReview]{
			ProductReviewFields.Id,
			ProductReviewFields.ProductId,
			ProductReviewFields.CustomerId,
			ProductReviewFields.Rating,
			ProductReviewFields.Title,
			ProductReviewFields.IsVerifiedPurchase,
			ProductReviewFields.Status,
			ProductReviewFields.CreatedAt,
		},
		ListFilter:     []admin.Field[ProductReview]{ProductReviewFields.Status, ProductReviewFields.Rating, ProductReviewFields.IsVerifiedPurchase},
		SearchFields:   []admin.Field[ProductReview]{ProductReviewFields.Title, ProductReviewFields.Body},
		ReadOnlyFields: []admin.Field[ProductReview]{ProductReviewFields.IsVerifiedPurchase, ProductReviewFields.CreatedAt},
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
