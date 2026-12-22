package catalog

import (
	"encoding/json"
	"net/http"

	"github.com/gosaz-dev/gosaz/api"
	apierrors "github.com/gosaz-dev/gosaz/api/errors"
	"github.com/gosaz-dev/gosaz/api/permissions"
	"github.com/gosaz-dev/gosaz/api/throttling"
	gosazlog "github.com/gosaz-dev/gosaz/log"
	gosazhttp "github.com/gosaz-dev/gosaz/server"
	"go.uber.org/zap"
)

func newBaseSerializer() api.Serializer {
	return api.NewBaseSerializer(nil)
}

func publicReadOnly() []permissions.Permission {
	return []permissions.Permission{permissions.NewAllowAny()}
}

// NewBrandViewSet returns a public read-only catalog ViewSet for Brand.
func NewBrandViewSet() *api.ConfigurableViewSet[Brand] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[Brand]{
		Model:                      &Brand{},
		Queryset:                   BrandObjects,
		Serializer:                 newBaseSerializer(),
		Filterable:                 []api.Field[Brand]{BrandFields.Slug, BrandFields.IsActive},
		Searchable:                 []api.Field[Brand]{BrandFields.Name, BrandFields.Slug},
		Ordering:                   []api.Field[Brand]{BrandFields.Name, BrandFields.CreatedAt},
		Pagination:                 api.PaginationLimitOffset,
		Permissions:                publicReadOnly(),
		ReadOnly:                   true,
		RejectUnknownRequestFields: true,
	})
}

// NewCategoryViewSet returns a public read-only catalog ViewSet for Category.
func NewCategoryViewSet() *api.ConfigurableViewSet[Category] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[Category]{
		Model:                      &Category{},
		Queryset:                   CategoryObjects,
		Serializer:                 newBaseSerializer(),
		Filterable:                 []api.Field[Category]{CategoryFields.ParentId, CategoryFields.Slug, CategoryFields.IsActive},
		Searchable:                 []api.Field[Category]{CategoryFields.Name, CategoryFields.Slug},
		Ordering:                   []api.Field[Category]{CategoryFields.Position, CategoryFields.Name},
		Permissions:                publicReadOnly(),
		ReadOnly:                   true,
		RejectUnknownRequestFields: true,
	})
}

// NewProductViewSet returns a public read-only catalog ViewSet for Product.
func NewProductViewSet() *api.ConfigurableViewSet[Product] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[Product]{
		Model:                      &Product{},
		Queryset:                   ProductObjects,
		Serializer:                 newBaseSerializer(),
		Filterable:                 []api.Field[Product]{ProductFields.BrandId, ProductFields.CategoryId, ProductFields.Status, ProductFields.Slug},
		Searchable:                 []api.Field[Product]{ProductFields.Title, ProductFields.Subtitle, ProductFields.Slug},
		Ordering:                   []api.Field[Product]{ProductFields.Title, ProductFields.PublishedAt, ProductFields.CreatedAt},
		Pagination:                 api.PaginationAuto,
		Throttles:                  []throttling.Throttle{throttling.NewAnonRateThrottle("120/min"), throttling.NewUserRateThrottle("600/min")},
		Permissions:                publicReadOnly(),
		ReadOnly:                   true,
		RejectUnknownRequestFields: true,
	})
}

// NewProductVariantViewSet returns a public read-only catalog ViewSet for ProductVariant (SKUs).
func NewProductVariantViewSet() *api.ConfigurableViewSet[ProductVariant] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[ProductVariant]{
		Model:                      &ProductVariant{},
		Queryset:                   ProductVariantObjects,
		Serializer:                 newBaseSerializer(),
		Filterable:                 []api.Field[ProductVariant]{ProductVariantFields.ProductId, ProductVariantFields.Sku, ProductVariantFields.IsActive, ProductVariantFields.PriceCents},
		Searchable:                 []api.Field[ProductVariant]{ProductVariantFields.Sku, ProductVariantFields.Title},
		Ordering:                   []api.Field[ProductVariant]{ProductVariantFields.PriceCents, ProductVariantFields.Position},
		ExcludeResponseFields:      []api.Field[ProductVariant]{ProductVariantFields.CostCents},
		Permissions:                publicReadOnly(),
		ReadOnly:                   true,
		RejectUnknownRequestFields: true,
	})
}

// NewProductImageViewSet returns a public read-only catalog ViewSet for ProductImage.
func NewProductImageViewSet() *api.ConfigurableViewSet[ProductImage] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[ProductImage]{
		Model:                      &ProductImage{},
		Queryset:                   ProductImageObjects,
		Serializer:                 newBaseSerializer(),
		Filterable:                 []api.Field[ProductImage]{ProductImageFields.ProductId, ProductImageFields.VariantId, ProductImageFields.IsPrimary},
		Ordering:                   []api.Field[ProductImage]{ProductImageFields.Position},
		Permissions:                publicReadOnly(),
		ReadOnly:                   true,
		RejectUnknownRequestFields: true,
	})
}

// NewTagViewSet returns a public read-only catalog ViewSet for Tag.
func NewTagViewSet() *api.ConfigurableViewSet[Tag] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[Tag]{
		Model:                      &Tag{},
		Queryset:                   TagObjects,
		Serializer:                 newBaseSerializer(),
		Filterable:                 []api.Field[Tag]{TagFields.Slug},
		Searchable:                 []api.Field[Tag]{TagFields.Name},
		Ordering:                   []api.Field[Tag]{TagFields.Name},
		Permissions:                publicReadOnly(),
		ReadOnly:                   true,
		RejectUnknownRequestFields: true,
	})
}

// NewCollectionViewSet returns a public read-only catalog ViewSet for Collection.
func NewCollectionViewSet() *api.ConfigurableViewSet[Collection] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[Collection]{
		Model:                      &Collection{},
		Queryset:                   CollectionObjects,
		Serializer:                 newBaseSerializer(),
		Filterable:                 []api.Field[Collection]{CollectionFields.Slug, CollectionFields.IsActive},
		Searchable:                 []api.Field[Collection]{CollectionFields.Title},
		Ordering:                   []api.Field[Collection]{CollectionFields.Title},
		Permissions:                publicReadOnly(),
		ReadOnly:                   true,
		RejectUnknownRequestFields: true,
	})
}

// RegisterAPIRoutesOn registers all catalog REST ViewSets and custom actions onto an existing api.Router.
func RegisterAPIRoutesOn(apiRouter *api.Router) {
	apiRouter.Register("brands", NewBrandViewSet())
	apiRouter.Register("categories", NewCategoryViewSet())
	apiRouter.Register("products", NewProductViewSet())
	apiRouter.Action("products", "featured", api.ActionConfig{
		Methods: []string{http.MethodGet},
		Detail:  false,
	}, func(w http.ResponseWriter, r *http.Request) {
		qs, err := ProductObjects.Filter(ProductFields.Status.Eq("active"))
		if err != nil {
			if logger := gosazlog.FromContext(r.Context()); logger != nil {
				logger.Error("featured products filter failed", zap.Error(err))
			}
			apierrors.WriteError(w, r, apierrors.NewProblem(apierrors.ErrorTypeInternal, "INTERNAL_ERROR", http.StatusInternalServerError, "Internal Server Error", "failed to query featured products"))
			return
		}
		items, err := qs.Limit(5).All(r.Context())
		if err != nil {
			if logger := gosazlog.FromContext(r.Context()); logger != nil {
				logger.Error("featured products query failed", zap.Error(err))
			}
			apierrors.WriteError(w, r, apierrors.NewProblem(apierrors.ErrorTypeInternal, "INTERNAL_ERROR", http.StatusInternalServerError, "Internal Server Error", "failed to load featured products"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"featured": items, "count": len(items)})
	})
	apiRouter.Register("variants", NewProductVariantViewSet())
	apiRouter.Register("product-images", NewProductImageViewSet())
	apiRouter.Register("tags", NewTagViewSet())
	apiRouter.Register("collections", NewCollectionViewSet())
}

// RegisterAPIRoutes registers all catalog REST endpoints on a server.Router.
func RegisterAPIRoutes(router *gosazhttp.Router) {
	apiRouter := api.NewRouter("/api/v1")
	RegisterAPIRoutesOn(apiRouter)
	apiRouter.RegisterRoutes(router)
}
