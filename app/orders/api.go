package orders

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/api/authentication"
	"github.com/gosaz-dev/gosaz/api/permissions"
	"github.com/gosaz-dev/gosaz/identity/principal"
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

// NewOrderViewSet returns a read-only, owner-scoped REST ViewSet for Order.
// All order mutations go through authorized operations (PlaceOrderOp, CancelOrderOp, etc.).
func NewOrderViewSet() *api.ConfigurableViewSet[Order] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[Order]{
		Model:                      &Order{},
		Queryset:                   OrderObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[Order]{OrderFields.OrderNumber, OrderFields.Status, OrderFields.PaymentStatus, OrderFields.FulfillmentStatus},
		Searchable:                 []api.Field[Order]{OrderFields.OrderNumber},
		Ordering:                   []api.Field[Order]{OrderFields.PlacedAt, OrderFields.TotalCents},
		Pagination:                 api.PaginationAuto,
		Permissions:                []permissions.Permission{permissions.NewIsAuthenticated()},
		ReadOnly:                   true,
		RejectUnknownRequestFields: true,
		GetQueryset: func(r *http.Request, base interface{}) (interface{}, error) {
			uid, isStaff, ok := extractCaller(r)
			if !ok {
				return nil, fmt.Errorf("authentication required")
			}
			if isStaff {
				return base, nil
			}
			return OrderObjects.Filter(OrderFields.UserId.Eq(uid))
		},
	})
}

// RegisterAPIRoutesOn registers all orders REST ViewSets onto an existing api.Router.
func RegisterAPIRoutesOn(apiRouter *api.Router) {
	apiRouter.Register("orders", NewOrderViewSet())
}

// RegisterAPIRoutes registers all orders REST endpoints on a server.Router.
func RegisterAPIRoutes(router *gosazhttp.Router) {
	apiRouter := api.NewRouter("/api/v1")
	RegisterAPIRoutesOn(apiRouter)
	apiRouter.RegisterRoutes(router)
}
