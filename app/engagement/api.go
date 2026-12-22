package engagement

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/api/authentication"
	"github.com/gosaz-dev/gosaz/api/permissions"
	"github.com/gosaz-dev/gosaz/identity/principal"
	"github.com/gosaz-dev/gosaz/orm"
	gosazhttp "github.com/gosaz-dev/gosaz/server"
)

func extractCaller(r *http.Request) (uid int64, isStaff bool, ok bool) {
	u, exists := authentication.GetUserFromRequest(r)
	if !exists || u == nil {
		return 0, false, false
	}
	var p principal.Principal
	switch v := u.(type) {
	case principal.Principal:
		p = v
	case *principal.Principal:
		if v == nil {
			return 0, false, false
		}
		p = *v
	default:
		return 0, false, false
	}
	uid, _ = strconv.ParseInt(p.ID, 10, 64)
	for _, role := range p.Roles() {
		if role == "staff" || role == "superuser" {
			isStaff = true
		}
	}
	return uid, isStaff, true
}

// NewReviewViewSet allows public read of published reviews and authenticated creation
// with automatic verified-purchase linking against delivered order_items.
func NewReviewViewSet() *api.ConfigurableViewSet[Review] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[Review]{
		Model:                      &Review{},
		Queryset:                   ReviewObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[Review]{ReviewFields.ProductId, ReviewFields.Rating, ReviewFields.Status},
		Ordering:                   []api.Field[Review]{ReviewFields.CreatedAt, ReviewFields.Rating},
		ReadOnlyRequestFields:      []api.Field[Review]{ReviewFields.Id, ReviewFields.UserId, ReviewFields.OrderItemId, ReviewFields.Status, ReviewFields.CreatedAt, ReviewFields.UpdatedAt},
		Permissions:                []permissions.Permission{permissions.NewIsAuthenticatedOrReadOnly()},
		RejectUnknownRequestFields: true,
		PerformCreate: func(r *http.Request, instance interface{}) error {
			uid, _, ok := extractCaller(r)
			if !ok || uid <= 0 {
				return fmt.Errorf("authentication required")
			}
			rev, ok := instance.(*Review)
			if !ok {
				return fmt.Errorf("unexpected instance type %T", instance)
			}
			rev.UserId = uid
			rev.Status = "published"

			if database := orm.DefaultDB(); database != nil {
				var orderItemID int64
				err := database.QueryRowContext(r.Context(), `
					SELECT oi.id
					FROM order_items oi
					JOIN orders o ON o.id = oi.order_id
					JOIN product_variants pv ON pv.id = oi.variant_id
					WHERE o.user_id = $1 AND pv.product_id = $2 AND o.status IN ('delivered', 'completed')
					ORDER BY oi.id DESC LIMIT 1
				`, uid, rev.ProductId).Scan(&orderItemID)
				if err == nil && orderItemID > 0 {
					rev.OrderItemId = orderItemID
				}
			}
			return ReviewObjects.Create(r.Context(), rev)
		},
	})
}

// NewWishlistItemViewSet provides owner-scoped wishlist management.
func NewWishlistItemViewSet() *api.ConfigurableViewSet[WishlistItem] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[WishlistItem]{
		Model:                      &WishlistItem{},
		Queryset:                   WishlistItemObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[WishlistItem]{WishlistItemFields.VariantId},
		Ordering:                   []api.Field[WishlistItem]{WishlistItemFields.CreatedAt},
		ReadOnlyRequestFields:      []api.Field[WishlistItem]{WishlistItemFields.Id, WishlistItemFields.UserId, WishlistItemFields.CreatedAt},
		Permissions:                []permissions.Permission{permissions.NewIsAuthenticated()},
		RejectUnknownRequestFields: true,
		GetQueryset: func(r *http.Request, base interface{}) (interface{}, error) {
			uid, isStaff, ok := extractCaller(r)
			if !ok {
				return nil, fmt.Errorf("authentication required")
			}
			if isStaff {
				return base, nil
			}
			return WishlistItemObjects.Filter(WishlistItemFields.UserId.Eq(uid))
		},
		PerformCreate: func(r *http.Request, instance interface{}) error {
			uid, _, ok := extractCaller(r)
			if !ok || uid <= 0 {
				return fmt.Errorf("authentication required")
			}
			item, ok := instance.(*WishlistItem)
			if !ok {
				return fmt.Errorf("unexpected instance type %T", instance)
			}
			item.UserId = uid
			return WishlistItemObjects.Create(r.Context(), item)
		},
	})
}

// RegisterAPIRoutesOn registers all engagement REST ViewSets onto an existing api.Router.
func RegisterAPIRoutesOn(apiRouter *api.Router) {
	apiRouter.Register("reviews", NewReviewViewSet())
	apiRouter.Register("wishlists", NewWishlistItemViewSet())
}

// RegisterAPIRoutes registers all engagement REST endpoints on a server.Router.
func RegisterAPIRoutes(router *gosazhttp.Router) {
	apiRouter := api.NewRouter("/api/v1")
	RegisterAPIRoutesOn(apiRouter)
	apiRouter.RegisterRoutes(router)
}
