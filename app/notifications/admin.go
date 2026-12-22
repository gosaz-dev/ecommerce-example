package notifications

import (
	"context"

	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/admin/core"
)

// RegisterAdmin registers Webhooks, Outbox Deliveries, and BackInStockAlerts under Platform & Integrations.
func RegisterAdmin(site *admin.Site) error {
	markDelivered := admin.NewAction[WebhookDelivery]("mark_webhook_delivered", "Mark selected outbox deliveries delivered", func(ctx context.Context, items []*WebhookDelivery) error {
		for _, d := range items {
			if d.Status == "delivered" {
				continue
			}
			d.Status = "delivered"
			d.ResponseStatus = 200
			d.Attempts++
			if err := WebhookDeliveryObjects.Update(ctx, d); err != nil {
				return err
			}
		}
		return nil
	}).WithDescription("Simulate outbox worker dispatch and mark selected pending webhooks delivered.").WithIcon("send")

	regs := []func() error{
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[WebhookEndpoint]{
				Group:             "Platform & Integrations",
				VerboseName:       "Webhook Endpoint",
				VerboseNamePlural: "Webhook Endpoints",
				Description:       "Outbound event subscriptions with write-only HMAC signing secrets.",
				Icon:              "webhook",
				ListDisplay:       []admin.Field[WebhookEndpoint]{WebhookEndpointFields.Name, WebhookEndpointFields.Url, WebhookEndpointFields.IsActive, WebhookEndpointFields.FailureCount, WebhookEndpointFields.LastDeliveredAt},
				ListDisplayLinks:  []admin.Field[WebhookEndpoint]{WebhookEndpointFields.Name},
				ListFilter:        []admin.Field[WebhookEndpoint]{WebhookEndpointFields.IsActive},
				SearchFields:      []admin.Field[WebhookEndpoint]{WebhookEndpointFields.Name, WebhookEndpointFields.Url},
				ReadOnlyFields:    []admin.Field[WebhookEndpoint]{WebhookEndpointFields.CreatedAt, WebhookEndpointFields.UpdatedAt},
				Fieldsets: []admin.Fieldset[WebhookEndpoint]{
					admin.NewFieldset[WebhookEndpoint]("Endpoint Configuration", WebhookEndpointFields.Name, WebhookEndpointFields.Url, WebhookEndpointFields.Secret, WebhookEndpointFields.SubscribedEvents, WebhookEndpointFields.IsActive),
					admin.NewFieldset[WebhookEndpoint]("Delivery Health", WebhookEndpointFields.FailureCount, WebhookEndpointFields.LastDeliveredAt),
				},
				InlineRelations: map[string]core.InlineRelationConfig{
					"deliveries": {
						Type:         "one_to_many",
						Label:        "Recent Outbox Deliveries",
						RelatedModel: "WebhookDelivery",
						RelatedField: "endpoint_id",
						Fields:       []string{"event_type", "status", "response_status", "attempts"},
					},
				},
			})
			return err
		},
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[WebhookDelivery]{
				Group:            "Platform & Integrations",
				VerboseName:      "Webhook Delivery",
				VerboseNamePlural: "Webhook Outbox",
				Description:      "Post-commit operation.Effect event outbox records with structured JSON payloads.",
				Icon:             "mail-check",
				Ordering:         []admin.Field[WebhookDelivery]{admin.Desc(WebhookDeliveryFields.CreatedAt)},
				ListDisplay:      []admin.Field[WebhookDelivery]{WebhookDeliveryFields.Id, WebhookDeliveryFields.EndpointId, WebhookDeliveryFields.EventType, WebhookDeliveryFields.Status, WebhookDeliveryFields.ResponseStatus, WebhookDeliveryFields.Attempts, WebhookDeliveryFields.CreatedAt},
				ListFilter:       []admin.Field[WebhookDelivery]{WebhookDeliveryFields.Status, WebhookDeliveryFields.EventType, WebhookDeliveryFields.EndpointId},
				SearchFields:     []admin.Field[WebhookDelivery]{WebhookDeliveryFields.EventType, WebhookDeliveryFields.IdempotencyKey},
				ReadOnlyFields:   []admin.Field[WebhookDelivery]{WebhookDeliveryFields.CreatedAt, WebhookDeliveryFields.UpdatedAt},
				Actions:          []admin.Action[WebhookDelivery]{markDelivered},
				HasAddPermission: func(context.Context, *core.Admin[WebhookDelivery], interface{}) bool {
					return false
				},
				HasDeletePermission: func(context.Context, *core.Admin[WebhookDelivery], interface{}, *WebhookDelivery) bool {
					return false
				},
			})
			return err
		},
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[BackInStockAlert]{
				Group:              "Platform & Integrations",
				VerboseName:        "Back-in-Stock Alert",
				VerboseNamePlural:  "Back-in-Stock Alerts",
				Description:        "Customer waitlist subscriptions automatically triggered when warehouse stock is received.",
				Icon:               "bell-ring",
				Ordering:           []admin.Field[BackInStockAlert]{admin.Desc(BackInStockAlertFields.CreatedAt)},
				ListDisplay:        []admin.Field[BackInStockAlert]{BackInStockAlertFields.Id, BackInStockAlertFields.Email, BackInStockAlertFields.VariantId, BackInStockAlertFields.Status, BackInStockAlertFields.NotifiedAt, BackInStockAlertFields.CreatedAt},
				ListFilter:         []admin.Field[BackInStockAlert]{BackInStockAlertFields.Status, BackInStockAlertFields.VariantId},
				SearchFields:       []admin.Field[BackInStockAlert]{BackInStockAlertFields.Email},
				AutocompleteFields: []admin.Field[BackInStockAlert]{BackInStockAlertFields.UserId, BackInStockAlertFields.VariantId},
				ReadOnlyFields:     []admin.Field[BackInStockAlert]{BackInStockAlertFields.CreatedAt, BackInStockAlertFields.UpdatedAt},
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
