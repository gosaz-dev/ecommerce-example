package orders

import (
	"context"
	"time"

	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/orm"
)

// RegisterAdmin registers Order, OrderItem, and Payment with the given Gosaz admin site.
func RegisterAdmin(site *admin.Site) error {
	var orderAdmin *admin.Admin[Order]
	var err error
	orderAdmin, err = admin.RegisterWithSite(site, &admin.Config[Order]{
		Group: "Sales",
		ListDisplay: []admin.Field{
			OrderFieldsInstance.Id,
			OrderFieldsInstance.OrderNumber,
			OrderFieldsInstance.CustomerEmail,
			OrderFieldsInstance.Status,
			OrderFieldsInstance.PaymentStatus,
			OrderFieldsInstance.Total,
			OrderFieldsInstance.CreatedAt,
		},
		ListDisplayLinks: []admin.Field{OrderFieldsInstance.Id, OrderFieldsInstance.OrderNumber},
		ListFilter:       []admin.Field{OrderFieldsInstance.Status, OrderFieldsInstance.PaymentStatus},
		SearchFields:     []admin.Field{OrderFieldsInstance.OrderNumber, OrderFieldsInstance.CustomerEmail, OrderFieldsInstance.TrackingNumber},
		ReadOnlyFields:   []string{"public_id", "order_number", "subtotal", "discount_amount", "tax_amount", "shipping_amount", "total", "created_at", "updated_at"},
		Ordering:         []admin.Field{OrderFieldsInstance.CreatedAt.Desc()},
		HasDeletePermission: func(ctx context.Context, _ *admin.Admin[Order], user interface{}, obj *Order) bool {
			// Orders are financial records; only pending orders may be deleted.
			return obj != nil && obj.Status == "pending"
		},
		HasChangePermission: func(ctx context.Context, _ *admin.Admin[Order], user interface{}, obj *Order) bool {
			return user != nil
		},
		Actions: []admin.Action[Order]{
			{
				Name:  "mark_shipped",
				Label: "Mark selected orders as shipped",
				Handler: func(ctx context.Context, objs []*Order) error {
					now := time.Now().UTC()
					for _, o := range objs {
						if o.Status == "cancelled" || o.Status == "refunded" {
							continue
						}
						if err := orderAdmin.Manager().UpdateFields(ctx, o.Id, orm.UpdateMap{
							"status":     "shipped",
							"shipped_at": now,
						}); err != nil {
							return err
						}
					}
					return nil
				},
			},
			{
				Name:  "mark_delivered",
				Label: "Mark selected orders as delivered",
				Handler: func(ctx context.Context, objs []*Order) error {
					now := time.Now().UTC()
					for _, o := range objs {
						if err := orderAdmin.Manager().UpdateFields(ctx, o.Id, orm.UpdateMap{
							"status":       "delivered",
							"delivered_at": now,
						}); err != nil {
							return err
						}
					}
					return nil
				},
			},
		},
	})
	if err != nil {
		return err
	}

	if _, err := admin.RegisterWithSite(site, &admin.Config[OrderItem]{
		ListDisplay: []admin.Field{
			OrderItemFieldsInstance.Id,
			OrderItemFieldsInstance.OrderId,
			OrderItemFieldsInstance.Sku,
			OrderItemFieldsInstance.ProductName,
			OrderItemFieldsInstance.Quantity,
			OrderItemFieldsInstance.UnitPrice,
			OrderItemFieldsInstance.LineTotal,
		},
		SearchFields: []admin.Field{OrderItemFieldsInstance.Sku, OrderItemFieldsInstance.ProductName},
	}); err != nil {
		return err
	}

	if _, err := admin.RegisterWithSite(site, &admin.Config[Payment]{
		ListDisplay: []admin.Field{
			PaymentFieldsInstance.Id,
			PaymentFieldsInstance.OrderId,
			PaymentFieldsInstance.TransactionId,
			PaymentFieldsInstance.Provider,
			PaymentFieldsInstance.Amount,
			PaymentFieldsInstance.Status,
			PaymentFieldsInstance.PaidAt,
		},
		ListFilter:   []admin.Field{PaymentFieldsInstance.Status, PaymentFieldsInstance.Provider},
		SearchFields: []admin.Field{PaymentFieldsInstance.TransactionId},
		HasDeletePermission: func(ctx context.Context, _ *admin.Admin[Payment], user interface{}, obj *Payment) bool {
			return false
		},
	}); err != nil {
		return err
	}

	return nil
}
