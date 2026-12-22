package catalog

import (
	"context"
	"time"

	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/admin/core"
)

// RegisterAdmin registers all catalog models under the Catalog group with inline variants/images,
// computed currency display, choice/date/number/boolean filters, SaveModel hooks, and confirmed actions.
func RegisterAdmin(site *admin.Site) error {
	publishProducts := admin.NewAction[Product]("publish_products", "Publish selected products", func(ctx context.Context, items []*Product) error {
		now := time.Now().UTC()
		for _, p := range items {
			p.Status = "active"
			if p.PublishedAt == nil {
				p.PublishedAt = &now
			}
			if err := ProductObjects.Update(ctx, p); err != nil {
				return err
			}
		}
		return nil
	}).
		WithDescription("Set status to active and stamp published_at for selected products.").
		WithIcon("check-circle")

	archiveProducts := admin.NewAction[Product]("archive_products", "Archive selected products", func(ctx context.Context, items []*Product) error {
		for _, p := range items {
			p.Status = "archived"
			if err := ProductObjects.Update(ctx, p); err != nil {
				return err
			}
		}
		return nil
	}).
		WithDescription("Hide selected products from the storefront without deleting historical orders.").
		WithIcon("archive").
		WithConfirmation("Archive the selected products from the live storefront?").
		WithDangerous(true)

	activateVariants := admin.NewAction[ProductVariant]("activate_variants", "Activate selected SKUs", func(ctx context.Context, items []*ProductVariant) error {
		for _, v := range items {
			v.IsActive = true
			if err := ProductVariantObjects.Update(ctx, v); err != nil {
				return err
			}
		}
		return nil
	}).WithIcon("check")

	deactivateVariants := admin.NewAction[ProductVariant]("deactivate_variants", "Deactivate selected SKUs", func(ctx context.Context, items []*ProductVariant) error {
		for _, v := range items {
			v.IsActive = false
			if err := ProductVariantObjects.Update(ctx, v); err != nil {
				return err
			}
		}
		return nil
	}).WithIcon("ban").WithConfirmation("Deactivate the selected SKUs?").WithDangerous(true)

	regs := []func() error{
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[Product]{
				Group:              "Catalog",
				VerboseName:        "Product",
				VerboseNamePlural:  "Products",
				Description:        "Standard Product Units (SPUs) with inline SKU variants, media, and SEO settings.",
				Icon:               "package",
				ListPerPage:        25,
				Ordering:           []admin.Field[Product]{admin.Desc(ProductFields.PublishedAt)},
				ListDisplay:        []admin.Field[Product]{ProductFields.Title, ProductFields.Slug, ProductFields.Status, ProductFields.CategoryId, ProductFields.BrandId, ProductFields.PublishedAt},
				ListDisplayLinks:   []admin.Field[Product]{ProductFields.Title},
				ListFilter:         []admin.Field[Product]{ProductFields.Status, ProductFields.TaxClass, ProductFields.CategoryId, ProductFields.BrandId, ProductFields.PublishedAt},
				SearchFields:       []admin.Field[Product]{ProductFields.Title, ProductFields.Slug, ProductFields.Subtitle},
				AutocompleteFields: []admin.Field[Product]{ProductFields.BrandId, ProductFields.CategoryId},
				ReadOnlyFields:     []admin.Field[Product]{ProductFields.CreatedAt, ProductFields.UpdatedAt},
				Fieldsets: []admin.Fieldset[Product]{
					admin.NewFieldset[Product]("Product Details", ProductFields.Title, ProductFields.Slug, ProductFields.Subtitle, ProductFields.Description, ProductFields.BrandId, ProductFields.CategoryId),
					admin.NewFieldset[Product]("Merchandising & Pricing Class", ProductFields.Status, ProductFields.TaxClass, ProductFields.Attributes, ProductFields.PublishedAt),
					{
						Name:        "SEO Metadata",
						Collapsed:   true,
						Description: "Search engine title and description overrides.",
						Fields:      []admin.Field[Product]{ProductFields.SeoTitle, ProductFields.SeoDescription},
					},
				},
				InlineRelations: map[string]core.InlineRelationConfig{
					"variants": {
						Type:         "one_to_many",
						Label:        "Sellable SKUs (Variants)",
						RelatedModel: "ProductVariant",
						RelatedField: "product_id",
						Fields:       []string{"sku", "title", "price_cents", "compare_at_cents", "is_active"},
					},
					"images": {
						Type:         "one_to_many",
						Label:        "Product Media",
						RelatedModel: "ProductImage",
						RelatedField: "product_id",
						Fields:       []string{"url", "alt_text", "position", "is_primary"},
					},
				},
				SaveModel: func(ctx context.Context, _ *core.Admin[Product], instance *Product, isNew bool) error {
					if instance.Status == "active" && instance.PublishedAt == nil {
						now := time.Now().UTC()
						instance.PublishedAt = &now
					}
					if isNew {
						return ProductObjects.Create(ctx, instance)
					}
					return ProductObjects.Update(ctx, instance)
				},
				Actions: []admin.Action[Product]{publishProducts, archiveProducts},
			})
			return err
		},
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[ProductVariant]{
				Group:              "Catalog",
				VerboseName:        "SKU / Variant",
				VerboseNamePlural:  "Product Variants (SKUs)",
				Description:        "Sellable SKUs with integer minor-unit pricing, USD field editor, and option attributes.",
				Icon:               "tag",
				ListPerPage:        25,
				Ordering:           []admin.Field[ProductVariant]{ProductVariantFields.Sku},
				ListDisplay:        []admin.Field[ProductVariant]{ProductVariantFields.Sku, ProductVariantFields.Title, ProductVariantFields.ProductId, admin.Computed[ProductVariant]("FormattedPrice"), ProductVariantFields.PriceCents, ProductVariantFields.IsActive},
				ListDisplayLinks:   []admin.Field[ProductVariant]{ProductVariantFields.Sku},
				ListFilter:         []admin.Field[ProductVariant]{ProductVariantFields.IsActive, ProductVariantFields.PriceCents, ProductVariantFields.ProductId},
				SearchFields:       []admin.Field[ProductVariant]{ProductVariantFields.Sku, ProductVariantFields.Title, ProductVariantFields.Barcode},
				AutocompleteFields: []admin.Field[ProductVariant]{ProductVariantFields.ProductId},
				ReadOnlyFields:     []admin.Field[ProductVariant]{ProductVariantFields.CreatedAt, ProductVariantFields.UpdatedAt},
				Actions:            []admin.Action[ProductVariant]{activateVariants, deactivateVariants},
			})
			return err
		},
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[Category]{
				Group:              "Catalog",
				VerboseName:        "Category",
				VerboseNamePlural:  "Categories",
				Description:        "Hierarchical storefront navigation categories.",
				Icon:               "folder-tree",
				ListDisplay:        []admin.Field[Category]{CategoryFields.Id, CategoryFields.Name, CategoryFields.Slug, CategoryFields.ParentId, CategoryFields.Position, CategoryFields.IsActive},
				ListFilter:         []admin.Field[Category]{CategoryFields.IsActive},
				SearchFields:       []admin.Field[Category]{CategoryFields.Name, CategoryFields.Slug},
				AutocompleteFields: []admin.Field[Category]{CategoryFields.ParentId},
				ReadOnlyFields:     []admin.Field[Category]{CategoryFields.CreatedAt, CategoryFields.UpdatedAt},
			})
			return err
		},
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[Brand]{
				Group:             "Catalog",
				VerboseName:       "Brand",
				VerboseNamePlural: "Brands",
				Description:       "Product manufacturers and brands.",
				Icon:              "award",
				ListDisplay:       []admin.Field[Brand]{BrandFields.Id, BrandFields.Name, BrandFields.Slug, BrandFields.IsActive},
				ListFilter:        []admin.Field[Brand]{BrandFields.IsActive},
				SearchFields:      []admin.Field[Brand]{BrandFields.Name, BrandFields.Slug},
				ReadOnlyFields:    []admin.Field[Brand]{BrandFields.CreatedAt, BrandFields.UpdatedAt},
			})
			return err
		},
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[Collection]{
				Group:             "Catalog",
				VerboseName:       "Collection",
				VerboseNamePlural: "Collections",
				Description:       "Curated seasonal or campaign product collections.",
				Icon:              "layers",
				ListDisplay:       []admin.Field[Collection]{CollectionFields.Id, CollectionFields.Title, CollectionFields.Slug, CollectionFields.IsActive, CollectionFields.StartsAt, CollectionFields.EndsAt},
				ListFilter:        []admin.Field[Collection]{CollectionFields.IsActive, CollectionFields.StartsAt},
				SearchFields:      []admin.Field[Collection]{CollectionFields.Title, CollectionFields.Slug},
				ReadOnlyFields:    []admin.Field[Collection]{CollectionFields.CreatedAt, CollectionFields.UpdatedAt},
			})
			return err
		},
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[ProductImage]{
				Group:              "Catalog",
				VerboseName:        "Product Image",
				VerboseNamePlural:  "Product Media",
				Description:        "Ordered gallery images attached to products or specific SKUs.",
				Icon:               "image",
				ListDisplay:        []admin.Field[ProductImage]{ProductImageFields.Id, ProductImageFields.ProductId, ProductImageFields.VariantId, ProductImageFields.Url, ProductImageFields.IsPrimary, ProductImageFields.Position},
				ListFilter:         []admin.Field[ProductImage]{ProductImageFields.IsPrimary},
				AutocompleteFields: []admin.Field[ProductImage]{ProductImageFields.ProductId, ProductImageFields.VariantId},
				ReadOnlyFields:     []admin.Field[ProductImage]{ProductImageFields.CreatedAt, ProductImageFields.UpdatedAt},
			})
			return err
		},
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[Tag]{
				Group:             "Catalog",
				VerboseName:       "Tag",
				VerboseNamePlural: "Tags",
				Description:       "Discovery tags for storefront filtering.",
				Icon:              "hash",
				ListDisplay:       []admin.Field[Tag]{TagFields.Id, TagFields.Name, TagFields.Slug},
				SearchFields:      []admin.Field[Tag]{TagFields.Name, TagFields.Slug},
				ReadOnlyFields:    []admin.Field[Tag]{TagFields.CreatedAt, TagFields.UpdatedAt},
			})
			return err
		},
	}

	for _, fn := range regs {
		if err := fn(); err != nil {
			return err
		}
	}
	return nil
}
