package promotions

import (
	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/api/permissions"
	gosazhttp "github.com/gosaz-dev/gosaz/server"
)

// NewCouponViewSet returns a staff-protected REST ViewSet for Coupon management.
func NewCouponViewSet() *api.ConfigurableViewSet[Coupon] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[Coupon]{
		Model:                      &Coupon{},
		Queryset:                   CouponObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[Coupon]{CouponFields.Code, CouponFields.DiscountType, CouponFields.IsActive},
		Searchable:                 []api.Field[Coupon]{CouponFields.Code, CouponFields.Name},
		Ordering:                   []api.Field[Coupon]{CouponFields.CreatedAt, CouponFields.Code},
		OperationOnlyFields:        []api.Field[Coupon]{CouponFields.UsageCount},
		Permissions:                []permissions.Permission{permissions.NewIsStaffUser()},
		RejectUnknownRequestFields: true,
	})
}

// RegisterAPIRoutesOn registers all promotions REST ViewSets onto an existing api.Router.
func RegisterAPIRoutesOn(apiRouter *api.Router) {
	apiRouter.Register("coupons", NewCouponViewSet())
}

// RegisterAPIRoutes registers all promotions REST endpoints on a server.Router.
func RegisterAPIRoutes(router *gosazhttp.Router) {
	apiRouter := api.NewRouter("/api/v1")
	RegisterAPIRoutesOn(apiRouter)
	apiRouter.RegisterRoutes(router)
}
