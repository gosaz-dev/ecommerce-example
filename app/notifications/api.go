package notifications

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

// NewWebhookEndpointViewSet provides staff CRUD for webhook subscriptions.
// The HMAC signing secret is WriteOnly and excluded from all API responses.
func NewWebhookEndpointViewSet() *api.ConfigurableViewSet[WebhookEndpoint] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[WebhookEndpoint]{
		Model:                      &WebhookEndpoint{},
		Queryset:                   WebhookEndpointObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[WebhookEndpoint]{WebhookEndpointFields.IsActive},
		Searchable:                 []api.Field[WebhookEndpoint]{WebhookEndpointFields.Name, WebhookEndpointFields.Url},
		Ordering:                   []api.Field[WebhookEndpoint]{WebhookEndpointFields.Name, WebhookEndpointFields.CreatedAt},
		ExcludeResponseFields:      []api.Field[WebhookEndpoint]{WebhookEndpointFields.Secret},
		OperationOnlyFields:        []api.Field[WebhookEndpoint]{WebhookEndpointFields.FailureCount, WebhookEndpointFields.LastDeliveredAt},
		Permissions:                []permissions.Permission{permissions.NewIsStaffUser()},
		RejectUnknownRequestFields: true,
	})
}

// NewWebhookDeliveryViewSet provides staff read-only inspection of outbox webhook deliveries.
func NewWebhookDeliveryViewSet() *api.ConfigurableViewSet[WebhookDelivery] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[WebhookDelivery]{
		Model:                      &WebhookDelivery{},
		Queryset:                   WebhookDeliveryObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[WebhookDelivery]{WebhookDeliveryFields.EndpointId, WebhookDeliveryFields.EventType, WebhookDeliveryFields.Status},
		Searchable:                 []api.Field[WebhookDelivery]{WebhookDeliveryFields.EventType, WebhookDeliveryFields.IdempotencyKey},
		Ordering:                   []api.Field[WebhookDelivery]{WebhookDeliveryFields.CreatedAt},
		Pagination:                 api.PaginationAuto,
		Permissions:                []permissions.Permission{permissions.NewIsStaffUser()},
		ReadOnly:                   true,
		RejectUnknownRequestFields: true,
	})
}

// NewBackInStockAlertViewSet allows authenticated users to subscribe to SKU restock notifications.
func NewBackInStockAlertViewSet() *api.ConfigurableViewSet[BackInStockAlert] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[BackInStockAlert]{
		Model:                      &BackInStockAlert{},
		Queryset:                   BackInStockAlertObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[BackInStockAlert]{BackInStockAlertFields.VariantId, BackInStockAlertFields.Status},
		Ordering:                   []api.Field[BackInStockAlert]{BackInStockAlertFields.CreatedAt},
		ReadOnlyRequestFields:      []api.Field[BackInStockAlert]{BackInStockAlertFields.Id, BackInStockAlertFields.UserId, BackInStockAlertFields.Status, BackInStockAlertFields.NotifiedAt, BackInStockAlertFields.CreatedAt, BackInStockAlertFields.UpdatedAt},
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
			return BackInStockAlertObjects.Filter(BackInStockAlertFields.UserId.Eq(uid))
		},
		PerformCreate: func(r *http.Request, instance interface{}) error {
			uid, _, ok := extractCaller(r)
			if !ok || uid <= 0 {
				return fmt.Errorf("authentication required")
			}
			alert, ok := instance.(*BackInStockAlert)
			if !ok {
				return fmt.Errorf("unexpected instance type %T", instance)
			}
			alert.UserId = uid
			alert.Status = "subscribed"
			return BackInStockAlertObjects.Create(r.Context(), alert)
		},
	})
}

// RegisterAPIRoutesOn registers all notifications REST ViewSets onto an existing api.Router.
func RegisterAPIRoutesOn(apiRouter *api.Router) {
	apiRouter.Register("webhook-endpoints", NewWebhookEndpointViewSet())
	apiRouter.Register("webhook-deliveries", NewWebhookDeliveryViewSet())
	apiRouter.Register("back-in-stock-alerts", NewBackInStockAlertViewSet())
}

// RegisterAPIRoutes registers all notifications REST endpoints on a server.Router.
func RegisterAPIRoutes(router *gosazhttp.Router) {
	apiRouter := api.NewRouter("/api/v1")
	RegisterAPIRoutesOn(apiRouter)
	apiRouter.RegisterRoutes(router)
}
