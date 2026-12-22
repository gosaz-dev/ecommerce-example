package payments

import (
	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/api/permissions"
	gosazhttp "github.com/gosaz-dev/gosaz/server"
)

func staffOnly() []permissions.Permission {
	return []permissions.Permission{permissions.NewIsStaffUser()}
}

// NewPaymentViewSet returns a staff-only read-only ViewSet for Payment.
func NewPaymentViewSet() *api.ConfigurableViewSet[Payment] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[Payment]{
		Model:                      &Payment{},
		Queryset:                   PaymentObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[Payment]{PaymentFields.OrderId, PaymentFields.Status, PaymentFields.Provider},
		Ordering:                   []api.Field[Payment]{PaymentFields.CreatedAt, PaymentFields.AmountCents},
		Permissions:                staffOnly(),
		ReadOnly:                   true,
		RejectUnknownRequestFields: true,
	})
}

// NewRefundViewSet returns a staff-only read-only ViewSet for Refund.
func NewRefundViewSet() *api.ConfigurableViewSet[Refund] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[Refund]{
		Model:                      &Refund{},
		Queryset:                   RefundObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[Refund]{RefundFields.OrderId, RefundFields.PaymentId, RefundFields.Status},
		Ordering:                   []api.Field[Refund]{RefundFields.CreatedAt, RefundFields.AmountCents},
		Permissions:                staffOnly(),
		ReadOnly:                   true,
		RejectUnknownRequestFields: true,
	})
}

// RegisterAPIRoutesOn registers all payments REST ViewSets onto an existing api.Router.
func RegisterAPIRoutesOn(apiRouter *api.Router) {
	apiRouter.Register("payments", NewPaymentViewSet())
	apiRouter.Register("refunds", NewRefundViewSet())
}

// RegisterAPIRoutes registers all payments REST endpoints on a server.Router.
func RegisterAPIRoutes(router *gosazhttp.Router) {
	apiRouter := api.NewRouter("/api/v1")
	RegisterAPIRoutesOn(apiRouter)
	apiRouter.RegisterRoutes(router)
}
