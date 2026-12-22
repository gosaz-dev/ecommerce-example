package payments

import (
	"context"

	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/admin/core"
)

// RegisterAdmin registers immutable financial Payment and Refund models under Sales & Orders.
func RegisterAdmin(site *admin.Site) error {
	if _, err := admin.RegisterWithSite(site, &admin.Config[Payment]{
		Group:              "Sales & Orders",
		VerboseName:        "Payment",
		VerboseNamePlural:  "Payments",
		Description:        "Order payment attempts, authorizations, and captures.",
		Icon:               "credit-card",
		ListDisplay:        []admin.Field[Payment]{PaymentFields.Id, PaymentFields.OrderId, PaymentFields.Provider, PaymentFields.Method, PaymentFields.Status, PaymentFields.AmountCents, PaymentFields.Currency, PaymentFields.CapturedAt},
		ListFilter:         []admin.Field[Payment]{PaymentFields.Status, PaymentFields.Provider, PaymentFields.Method},
		SearchFields:       []admin.Field[Payment]{PaymentFields.ProviderReference, PaymentFields.IdempotencyKey},
		AutocompleteFields: []admin.Field[Payment]{PaymentFields.OrderId},
		ReadOnlyFields:     []admin.Field[Payment]{PaymentFields.AmountCents, PaymentFields.Status, PaymentFields.CapturedAt, PaymentFields.CreatedAt, PaymentFields.UpdatedAt},
		HasDeletePermission: func(context.Context, *core.Admin[Payment], interface{}, *Payment) bool {
			return false
		},
	}); err != nil {
		return err
	}

	_, err := admin.RegisterWithSite(site, &admin.Config[Refund]{
		Group:              "Sales & Orders",
		VerboseName:        "Refund",
		VerboseNamePlural:  "Refunds",
		Description:        "Partial or full refunds issued against captured payments.",
		Icon:               "receipt",
		ListDisplay:        []admin.Field[Refund]{RefundFields.Id, RefundFields.OrderId, RefundFields.PaymentId, RefundFields.AmountCents, RefundFields.Currency, RefundFields.Status, RefundFields.Reason},
		ListFilter:         []admin.Field[Refund]{RefundFields.Status},
		SearchFields:       []admin.Field[Refund]{RefundFields.Reason, RefundFields.ProviderReference},
		AutocompleteFields: []admin.Field[Refund]{RefundFields.OrderId, RefundFields.PaymentId},
		ReadOnlyFields:     []admin.Field[Refund]{RefundFields.AmountCents, RefundFields.Status, RefundFields.CreatedAt, RefundFields.UpdatedAt},
		HasDeletePermission: func(context.Context, *core.Admin[Refund], interface{}, *Refund) bool {
			return false
		},
	})
	return err
}
