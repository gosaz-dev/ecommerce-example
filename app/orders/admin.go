package orders

import (
	"context"
	"time"

	"github.com/gosaz-dev/gosaz/admin"
	identitymodels "github.com/gosaz-dev/gosaz/identity/models"
	"github.com/gosaz-dev/gosaz/orm"
)

func isSuperuser(user interface{}) bool {
	if u, ok := user.(*identitymodels.User); ok && u != nil {
		return u.IsSuperuser
	}
	if u, ok := user.(identitymodels.User); ok {
		return u.IsSuperuser
	}
	return false
}

// RegisterAdmin registers Order, OrderItem, and Payment with the given Gosaz admin site.
func RegisterAdmin(site *admin.Site) error {
	var orderAdmin *admin.Admin[Order]
	var err error
	orderAdmin, err = admin.RegisterWithSite(site, &admin.Config[Order]{
		Group: "Sales",
		ListDisplay: []admin.Field[Order]{
			OrderFields.Id,
			OrderFields.OrderNumber,
			OrderFields.CustomerEmail,
			OrderFields.Status,
			OrderFields.PaymentStatus,
			OrderFields.Total,
			OrderFields.CreatedAt,
		},
		ListDisplayLinks: []admin.Field[Order]{OrderFields.Id, OrderFields.OrderNumber},
		ListFilter:       []admin.Field[Order]{OrderFields.Status, OrderFields.PaymentStatus},
		SearchFields:     []admin.Field[Order]{OrderFields.OrderNumber, OrderFields.CustomerEmail, OrderFields.TrackingNumber},
		ReadOnlyFields: []admin.Field[Order]{
			OrderFields.PublicId,
			OrderFields.OrderNumber,
			OrderFields.Subtotal,
			OrderFields.DiscountAmount,
			OrderFields.TaxAmount,
			OrderFields.ShippingAmount,
			OrderFields.Total,
			OrderFields.CreatedAt,
			OrderFields.UpdatedAt,
		},
		Ordering: []admin.Field[Order]{admin.Desc(OrderFields.CreatedAt)},
		HasDeletePermission: func(ctx context.Context, _ *admin.Admin[Order], user interface{}, obj *Order) bool {
			// Orders are financial records; only pending orders may be deleted by superusers.
			return isSuperuser(user) && obj != nil && obj.Status == "pending"
		},
		HasChangePermission: func(ctx context.Context, _ *admin.Admin[Order], user interface{}, obj *Order) bool {
			return isSuperuser(user)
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
		Group: "Sales",
		ListDisplay: []admin.Field[OrderItem]{
			OrderItemFields.Id,
			OrderItemFields.OrderId,
			OrderItemFields.Sku,
			OrderItemFields.ProductName,
			OrderItemFields.Quantity,
			OrderItemFields.UnitPrice,
			OrderItemFields.LineTotal,
		},
		SearchFields: []admin.Field[OrderItem]{OrderItemFields.Sku, OrderItemFields.ProductName},
	}); err != nil {
		return err
	}

	if _, err := admin.RegisterWithSite(site, &admin.Config[Payment]{
		Group: "Sales",
		ListDisplay: []admin.Field[Payment]{
			PaymentFields.Id,
			PaymentFields.OrderId,
			PaymentFields.TransactionId,
			PaymentFields.Provider,
			PaymentFields.Amount,
			PaymentFields.Status,
			PaymentFields.PaidAt,
		},
		ListFilter:   []admin.Field[Payment]{PaymentFields.Status, PaymentFields.Provider},
		SearchFields: []admin.Field[Payment]{PaymentFields.TransactionId},
		HasDeletePermission: func(ctx context.Context, _ *admin.Admin[Payment], user interface{}, obj *Payment) bool {
			return false
		},
	}); err != nil {
		return err
	}

	return nil
}
