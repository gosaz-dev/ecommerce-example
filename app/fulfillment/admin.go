package fulfillment

import (
	"context"

	"github.com/gosaz-dev/ecommerce-example/app/operations"
	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/admin/core"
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

// RegisterAdmin registers Shipment and ReturnRequest (RMA) under Inventory & Fulfillment
// with choice/date filters and confirmed/dangerous operational bulk actions.
func RegisterAdmin(site *admin.Site, runner *operation.Runner) error {
	markDelivered := admin.NewAction[Shipment]("mark_delivered", "Mark selected shipments delivered", func(ctx context.Context, items []*Shipment) error {
		opCtx := adminStaffCtx(ctx)
		for _, s := range items {
			if s.Status == "delivered" {
				continue
			}
			op := operations.WithAuditTarget(ctx, operations.MarkShipmentDeliveredOp, s.Id, s.TrackingNumber)
			if _, err := operation.Run(opCtx, runner, op, operations.MarkShipmentDeliveredInput{
				ShipmentID: s.Id,
			}); err != nil {
				return err
			}
		}
		return nil
	}).
		WithDescription("Mark parcels delivered and advance parent orders to delivered when all items arrive.").
		WithIcon("check-circle").
		WithConfirmation("Mark the selected shipments as delivered?")

	approveRMAs := admin.NewAction[ReturnRequest]("approve_rmas", "Approve selected RMAs", func(ctx context.Context, items []*ReturnRequest) error {
		for _, r := range items {
			if r.Status != "requested" {
				continue
			}
			r.Status = "approved"
			if err := ReturnRequestObjects.Update(ctx, r); err != nil {
				return err
			}
		}
		return nil
	}).
		WithDescription("Approve requested RMAs so return labels can be issued.").
		WithIcon("check")

	rejectRMAs := admin.NewAction[ReturnRequest]("reject_rmas", "Reject selected RMAs", func(ctx context.Context, items []*ReturnRequest) error {
		for _, r := range items {
			if r.Status != "requested" {
				continue
			}
			r.Status = "rejected"
			if err := ReturnRequestObjects.Update(ctx, r); err != nil {
				return err
			}
		}
		return nil
	}).
		WithDescription("Reject requested RMAs that fall outside return policy.").
		WithIcon("x-circle").
		WithConfirmation("Reject the selected return requests?").
		WithDangerous(true)

	processAndRefundRMAs := admin.NewAction[ReturnRequest]("process_and_refund_rmas", "Restock & issue refund for selected RMAs", func(ctx context.Context, items []*ReturnRequest) error {
		opCtx := adminStaffCtx(ctx)
		var defaultWarehouseID int64
		if database := orm.DefaultDB(); database != nil {
			_ = database.QueryRowContext(ctx, `SELECT id FROM warehouses WHERE is_active = TRUE ORDER BY priority ASC LIMIT 1`).Scan(&defaultWarehouseID)
		}
		for _, r := range items {
			if r.Status == "refunded" || r.Status == "rejected" {
				continue
			}
			whID := r.RestockWarehouseId
			if whID == 0 {
				whID = defaultWarehouseID
			}
			op := operations.WithAuditTarget(ctx, operations.ProcessReturnOp, r.Id, r.RmaNumber)
			if _, err := operation.Run(opCtx, runner, op, operations.ProcessReturnInput{
				ReturnRequestID:    r.Id,
				RestockWarehouseID: whID,
			}); err != nil {
				return err
			}
		}
		return nil
	}).
		WithDescription("Restock unopened items into the primary warehouse, create a Refund, and mark the order refunded.").
		WithIcon("rotate-ccw").
		WithConfirmation("Restock returned items and issue refunds for the selected RMAs?").
		WithDangerous(true)

	if _, err := admin.RegisterWithSite(site, &admin.Config[Shipment]{
		Group:              "Inventory & Fulfillment",
		VerboseName:        "Shipment",
		VerboseNamePlural:  "Shipments",
		Description:        "Warehouse dispatches and carrier tracking numbers.",
		Icon:               "truck",
		Ordering:           []admin.Field[Shipment]{admin.Desc(ShipmentFields.ShippedAt)},
		ListDisplay:        []admin.Field[Shipment]{ShipmentFields.TrackingNumber, ShipmentFields.OrderId, ShipmentFields.WarehouseId, ShipmentFields.Carrier, ShipmentFields.Status, ShipmentFields.ShippedAt, ShipmentFields.DeliveredAt},
		ListDisplayLinks:   []admin.Field[Shipment]{ShipmentFields.TrackingNumber},
		ListFilter:         []admin.Field[Shipment]{ShipmentFields.Status, ShipmentFields.Carrier, ShipmentFields.WarehouseId, ShipmentFields.ShippedAt},
		SearchFields:       []admin.Field[Shipment]{ShipmentFields.TrackingNumber, ShipmentFields.Carrier},
		AutocompleteFields: []admin.Field[Shipment]{ShipmentFields.OrderId, ShipmentFields.WarehouseId},
		ReadOnlyFields:     []admin.Field[Shipment]{ShipmentFields.CreatedAt, ShipmentFields.UpdatedAt},
		Actions:            []admin.Action[Shipment]{markDelivered},
		HasDeletePermission: func(context.Context, *core.Admin[Shipment], interface{}, *Shipment) bool {
			return false
		},
	}); err != nil {
		return err
	}

	_, err := admin.RegisterWithSite(site, &admin.Config[ReturnRequest]{
		Group:              "Inventory & Fulfillment",
		VerboseName:        "Return Request (RMA)",
		VerboseNamePlural:  "Returns (RMA)",
		Description:        "Customer return authorizations with one-click approval, warehouse restock, and refund workflows.",
		Icon:               "rotate-ccw",
		Ordering:           []admin.Field[ReturnRequest]{admin.Desc(ReturnRequestFields.CreatedAt)},
		ListDisplay:        []admin.Field[ReturnRequest]{ReturnRequestFields.RmaNumber, ReturnRequestFields.OrderId, ReturnRequestFields.UserId, ReturnRequestFields.Status, ReturnRequestFields.Reason, ReturnRequestFields.RefundId},
		ListDisplayLinks:   []admin.Field[ReturnRequest]{ReturnRequestFields.RmaNumber},
		ListFilter:         []admin.Field[ReturnRequest]{ReturnRequestFields.Status, ReturnRequestFields.CreatedAt},
		SearchFields:       []admin.Field[ReturnRequest]{ReturnRequestFields.RmaNumber, ReturnRequestFields.Reason},
		AutocompleteFields: []admin.Field[ReturnRequest]{ReturnRequestFields.OrderId, ReturnRequestFields.UserId},
		ReadOnlyFields:     []admin.Field[ReturnRequest]{ReturnRequestFields.RmaNumber, ReturnRequestFields.RefundId, ReturnRequestFields.CreatedAt, ReturnRequestFields.UpdatedAt},
		Actions:            []admin.Action[ReturnRequest]{approveRMAs, processAndRefundRMAs, rejectRMAs},
		HasDeletePermission: func(context.Context, *core.Admin[ReturnRequest], interface{}, *ReturnRequest) bool {
			return false
		},
	})
	return err
}
