package fulfillment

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

// NewShipmentViewSet returns a staff-only read-only ViewSet for Shipment.
func NewShipmentViewSet() *api.ConfigurableViewSet[Shipment] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[Shipment]{
		Model:                      &Shipment{},
		Queryset:                   ShipmentObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[Shipment]{ShipmentFields.OrderId, ShipmentFields.WarehouseId, ShipmentFields.Status, ShipmentFields.TrackingNumber},
		Ordering:                   []api.Field[Shipment]{ShipmentFields.CreatedAt, ShipmentFields.ShippedAt},
		Permissions:                []permissions.Permission{permissions.NewIsStaffUser()},
		ReadOnly:                   true,
		RejectUnknownRequestFields: true,
	})
}

// NewReturnRequestViewSet returns an owner-scoped read-only ViewSet for ReturnRequest (RMA).
func NewReturnRequestViewSet() *api.ConfigurableViewSet[ReturnRequest] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[ReturnRequest]{
		Model:                      &ReturnRequest{},
		Queryset:                   ReturnRequestObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[ReturnRequest]{ReturnRequestFields.OrderId, ReturnRequestFields.Status, ReturnRequestFields.RmaNumber},
		Ordering:                   []api.Field[ReturnRequest]{ReturnRequestFields.CreatedAt},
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
			return ReturnRequestObjects.Filter(ReturnRequestFields.UserId.Eq(uid))
		},
	})
}

// RegisterAPIRoutesOn registers all fulfillment REST ViewSets onto an existing api.Router.
func RegisterAPIRoutesOn(apiRouter *api.Router) {
	apiRouter.Register("shipments", NewShipmentViewSet())
	apiRouter.Register("returns", NewReturnRequestViewSet())
}

// RegisterAPIRoutes registers all fulfillment REST endpoints on a server.Router.
func RegisterAPIRoutes(router *gosazhttp.Router) {
	apiRouter := api.NewRouter("/api/v1")
	RegisterAPIRoutesOn(apiRouter)
	apiRouter.RegisterRoutes(router)
}
