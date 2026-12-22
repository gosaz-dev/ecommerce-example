package orders

import (
	"context"

	"github.com/gosaz-dev/ecommerce-example/app/operations"
	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/admin/core"
	"github.com/gosaz-dev/gosaz/audit"
	"github.com/gosaz-dev/gosaz/operation"
	"github.com/gosaz-dev/gosaz/orm"
)

func adminStaffCtx(ctx context.Context) context.Context {
	return operation.WithActor(ctx, operations.UserActor{
		Username:    "admin",
		IsStaff:     true,
		IsSuperuser: true,
		System:      true,
	})
}

// RegisterAdmin registers Order and OrderItem under the Sales & Orders group with
// computed currency display, choice/number/date_range filters, custom ORM filters,
// inline relations, confirmed/dangerous bulk actions, and create/delete guards.
func RegisterAdmin(site *admin.Site, runner *operation.Runner) error {
	capturePayments := admin.NewAction[Order]("capture_payments", "Capture pending payment", func(ctx context.Context, items []*Order) error {
		opCtx := adminStaffCtx(ctx)
		for _, o := range items {
			if o.Status != "pending_payment" {
				continue
			}
			op := operations.WithAuditTarget(ctx, operations.CapturePaymentOp, o.Id, o.OrderNumber)
			op.Audit.Model = "orders.Order"
			if _, err := operation.Run(opCtx, runner, op, operations.CapturePaymentInput{
				OrderID: o.Id,
			}); err != nil {
				return err
			}
		}
		return nil
	}).
		WithDescription("Capture authorized or pending payments and award customer loyalty points.").
		WithIcon("credit-card").
		WithConfirmation("Capture pending payments for the selected orders?")

	shipPrimary := admin.NewAction[Order]("ship_primary_warehouse", "Dispatch full shipment (primary warehouse)", func(ctx context.Context, items []*Order) error {
		database := orm.DefaultDB()
		if database == nil {
			return nil
		}
		var whID int64
		_ = database.QueryRowContext(ctx, `SELECT id FROM warehouses WHERE is_active = TRUE ORDER BY priority ASC LIMIT 1`).Scan(&whID)
		opCtx := adminStaffCtx(ctx)
		for _, o := range items {
			if o.Status != "paid" && o.Status != "processing" && o.Status != "partially_shipped" {
				continue
			}
			rows, err := database.QueryContext(ctx, `SELECT id, quantity - fulfilled_quantity FROM order_items WHERE order_id = $1 AND fulfilled_quantity < quantity`, o.Id)
			if err != nil {
				return err
			}
			var lines []operations.ShipmentLineInput
			for rows.Next() {
				var li operations.ShipmentLineInput
				if err := rows.Scan(&li.OrderItemID, &li.Quantity); err == nil && li.Quantity > 0 {
					lines = append(lines, li)
				}
			}
			_ = rows.Close()
			if len(lines) == 0 {
				continue
			}
			op := operations.WithAuditTarget(ctx, operations.CreateShipmentOp, o.Id, o.OrderNumber)
			op.Audit.Model = "orders.Order"
			if _, err := operation.Run(opCtx, runner, op, operations.CreateShipmentInput{
				OrderID:     o.Id,
				WarehouseID: whID,
				Carrier:     "UPS",
				Items:       lines,
			}); err != nil {
				return err
			}
		}
		return nil
	}).
		WithDescription("Create UPS shipment from the highest-priority warehouse and commit reserved stock.").
		WithIcon("truck").
		WithConfirmation("Dispatch full UPS shipments for the selected paid orders?")

	cancelOrders := admin.NewAction[Order]("cancel_orders", "Cancel orders (release stock & refund)", func(ctx context.Context, items []*Order) error {
		opCtx := adminStaffCtx(ctx)
		for _, o := range items {
			op := operations.WithAuditTarget(ctx, operations.CancelOrderOp, o.Id, o.OrderNumber)
			if _, err := operation.Run(opCtx, runner, op, operations.CancelOrderInput{
				OrderID: o.Id,
				Reason:  "Cancelled from Admin Panel",
			}); err != nil {
				return err
			}
		}
		return nil
	}).
		WithDescription("Cancel unshipped orders, release reserved warehouse stock, and void/refund payments.").
		WithIcon("x-circle").
		WithConfirmation("Cancel the selected orders, release stock reservations, and void/refund payments?").
		WithDangerous(true)

	completeOrders := admin.NewAction[Order]("complete_orders", "Mark delivered orders completed", func(ctx context.Context, items []*Order) error {
		for _, o := range items {
			if o.Status != "delivered" {
				continue
			}
			o.Status = "completed"
			if err := OrderObjects.Update(ctx, o); err != nil {
				return err
			}
		}
		return nil
	}).
		WithDescription("Finalize delivered orders as completed.").
		WithIcon("check-circle")

	if _, err := admin.RegisterWithSite(site, &admin.Config[Order]{
		Group:             "Sales & Orders",
		VerboseName:       "Order",
		VerboseNamePlural: "Orders",
		Description:       "Customer orders with immutable financial totals, inline items, payments, shipments, and audited lifecycle actions.",
		Icon:              "shopping-bag",
		AuditPolicy:       audit.FailClosed,
		ListPerPage:       25,
		Ordering:          []admin.Field[Order]{admin.Desc(OrderFields.PlacedAt)},
		ListDisplay:       []admin.Field[Order]{OrderFields.OrderNumber, OrderFields.Status, OrderFields.PaymentStatus, OrderFields.FulfillmentStatus, admin.Computed[Order]("FormattedTotal"), OrderFields.CouponCodeSnapshot, OrderFields.PlacedAt},
		ListDisplayLinks:  []admin.Field[Order]{OrderFields.OrderNumber},
		ListFilter:        []admin.Field[Order]{OrderFields.Status, OrderFields.PaymentStatus, OrderFields.FulfillmentStatus, OrderFields.TotalCents, OrderFields.PlacedAt},
		SearchFields:      []admin.Field[Order]{OrderFields.OrderNumber, OrderFields.GuestEmail, OrderFields.CouponCodeSnapshot},
		ReadOnlyFields:    []admin.Field[Order]{OrderFields.OrderNumber, OrderFields.SubtotalCents, OrderFields.DiscountCents, OrderFields.ShippingCents, OrderFields.TaxCents, OrderFields.TotalCents, OrderFields.PlacedAt, OrderFields.CreatedAt, OrderFields.UpdatedAt},
		Filters: []admin.Filter[Order]{
			{
				Name: "high_value",
				Handler: func(_ context.Context, qs orm.QuerySet[Order], value interface{}) orm.QuerySet[Order] {
					if value == "true" {
						return qs.Filter(OrderFields.TotalCents.Gte(20000))
					}
					return qs
				},
			},
		},
		Fieldsets: []admin.Fieldset[Order]{
			admin.NewFieldset[Order]("Order Lifecycle", OrderFields.OrderNumber, OrderFields.UserId, OrderFields.GuestEmail, OrderFields.Status, OrderFields.PaymentStatus, OrderFields.FulfillmentStatus, OrderFields.PlacedAt, OrderFields.CancelledAt),
			admin.NewFieldset[Order]("Financial Summary (Minor Units)", OrderFields.Currency, OrderFields.SubtotalCents, OrderFields.DiscountCents, OrderFields.ShippingCents, OrderFields.TaxCents, OrderFields.TotalCents, OrderFields.CouponCodeSnapshot),
			{
				Name:        "Address Snapshots & Notes",
				Collapsed:   true,
				Description: "Immutable shipping and billing address snapshots captured at checkout.",
				Fields:      []admin.Field[Order]{OrderFields.ShippingAddress, OrderFields.BillingAddress, OrderFields.CustomerNotes},
			},
		},
		InlineRelations: map[string]core.InlineRelationConfig{
			"items": {
				Type:         "one_to_many",
				Label:        "Order Line Items",
				RelatedModel: "OrderItem",
				RelatedField: "order_id",
				Fields:       []string{"sku_snapshot", "product_title_snapshot", "quantity", "fulfilled_quantity", "refunded_quantity", "line_total_cents"},
			},
			"payments": {
				Type:         "one_to_many",
				Label:        "Payments",
				RelatedModel: "Payment",
				RelatedField: "order_id",
				Fields:       []string{"provider", "status", "amount_cents", "captured_at"},
			},
			"shipments": {
				Type:         "one_to_many",
				Label:        "Shipments",
				RelatedModel: "Shipment",
				RelatedField: "order_id",
				Fields:       []string{"warehouse_id", "carrier", "tracking_number", "status", "shipped_at"},
			},
			"return_requests": {
				Type:         "one_to_many",
				Label:        "Return Requests (RMA)",
				RelatedModel: "ReturnRequest",
				RelatedField: "order_id",
				Fields:       []string{"rma_number", "status", "reason", "refund_id"},
			},
		},
		Actions: []admin.Action[Order]{capturePayments, shipPrimary, cancelOrders, completeOrders},
		HasAddPermission: func(context.Context, *core.Admin[Order], interface{}) bool {
			return false
		},
		HasDeletePermission: func(context.Context, *core.Admin[Order], interface{}, *Order) bool {
			return false
		},
	}); err != nil {
		return err
	}

	_, err := admin.RegisterWithSite(site, &admin.Config[OrderItem]{
		Group:             "Sales & Orders",
		VerboseName:       "Order Item",
		VerboseNamePlural: "Order Line Items",
		Description:       "Immutable product/SKU line items captured on customer orders.",
		Icon:              "list-ordered",
		ListDisplay:       []admin.Field[OrderItem]{OrderItemFields.Id, OrderItemFields.OrderId, OrderItemFields.SkuSnapshot, OrderItemFields.ProductTitleSnapshot, OrderItemFields.Quantity, OrderItemFields.FulfilledQuantity, OrderItemFields.RefundedQuantity, OrderItemFields.LineTotalCents},
		SearchFields:      []admin.Field[OrderItem]{OrderItemFields.SkuSnapshot, OrderItemFields.ProductTitleSnapshot, OrderItemFields.VariantTitleSnapshot},
		ReadOnlyFields:    []admin.Field[OrderItem]{OrderItemFields.CreatedAt, OrderItemFields.UpdatedAt},
		HasAddPermission: func(context.Context, *core.Admin[OrderItem], interface{}) bool {
			return false
		},
		HasDeletePermission: func(context.Context, *core.Admin[OrderItem], interface{}, *OrderItem) bool {
			return false
		},
	})
	return err
}
