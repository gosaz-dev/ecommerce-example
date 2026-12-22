package suppliers

import (
	"context"

	"github.com/gosaz-dev/ecommerce-example/app/operations"
	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/admin/core"
	"github.com/gosaz-dev/gosaz/audit"
	"github.com/gosaz-dev/gosaz/operation"
)

func adminStaffCtx(ctx context.Context) context.Context {
	return operation.WithActor(ctx, operations.UserActor{
		Username:    "admin",
		IsStaff:     true,
		IsSuperuser: true,
		System:      true,
	})
}

// RegisterAdmin registers Suppliers, PurchaseOrders, PurchaseOrderItems, and StockTransfers
// under the Inventory & Fulfillment sidebar group.
func RegisterAdmin(site *admin.Site, runner *operation.Runner) error {
	receivePOs := admin.NewAction[PurchaseOrder]("receive_purchase_orders", "Receive full PO into destination warehouse", func(ctx context.Context, items []*PurchaseOrder) error {
		opCtx := adminStaffCtx(ctx)
		for _, po := range items {
			if po.Status != "submitted" && po.Status != "partially_received" {
				continue
			}
			op := operations.WithAuditTarget(ctx, operations.ReceivePurchaseOrderOp, po.Id, po.PoNumber)
			if _, err := operation.Run(opCtx, runner, op, operations.ReceivePurchaseOrderInput{
				PurchaseOrderID: po.Id,
			}); err != nil {
				return err
			}
		}
		return nil
	}).WithDescription("Receive all remaining PO lines into warehouse stock, log receive movements, and notify back-in-stock alerts.").WithIcon("package-check").WithConfirmation("Receive all remaining items for the selected purchase orders?")

	completeTransfers := admin.NewAction[StockTransfer]("complete_transfers", "Complete in-transit stock transfers", func(ctx context.Context, items []*StockTransfer) error {
		opCtx := adminStaffCtx(ctx)
		for _, tr := range items {
			if tr.Status != "in_transit" {
				continue
			}
			op := operations.WithAuditTarget(ctx, operations.CompleteStockTransferOp, tr.Id, tr.TransferNumber)
			if _, err := operation.Run(opCtx, runner, op, operations.CompleteStockTransferInput{
				TransferID: tr.Id,
			}); err != nil {
				return err
			}
		}
		return nil
	}).WithDescription("Book incoming transfer units into destination warehouse stock_items.").WithIcon("arrow-right-left").WithConfirmation("Complete receipt for selected in-transit transfers?")

	regs := []func() error{
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[Supplier]{
				Group:             "Inventory & Fulfillment",
				VerboseName:       "Supplier",
				VerboseNamePlural: "Suppliers & Vendors",
				Description:       "Upstream vendors and manufacturers with lead times and EDI metadata.",
				Icon:              "factory",
				ListDisplay:       []admin.Field[Supplier]{SupplierFields.Code, SupplierFields.Name, SupplierFields.Status, SupplierFields.LeadTimeDays, SupplierFields.PaymentTerms, SupplierFields.ContactEmail},
				ListDisplayLinks:  []admin.Field[Supplier]{SupplierFields.Code},
				ListFilter:        []admin.Field[Supplier]{SupplierFields.Status, SupplierFields.PaymentTerms},
				SearchFields:      []admin.Field[Supplier]{SupplierFields.Code, SupplierFields.Name, SupplierFields.ContactEmail},
				ReadOnlyFields:    []admin.Field[Supplier]{SupplierFields.CreatedAt, SupplierFields.UpdatedAt},
				InlineRelations: map[string]core.InlineRelationConfig{
					"purchase_orders": {
						Type:         "one_to_many",
						Label:        "Purchase Orders",
						RelatedModel: "PurchaseOrder",
						RelatedField: "supplier_id",
						Fields:       []string{"po_number", "destination_warehouse_id", "status", "total_cost_cents", "expected_at"},
					},
				},
			})
			return err
		},
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[PurchaseOrder]{
				Group:              "Inventory & Fulfillment",
				VerboseName:        "Purchase Order",
				VerboseNamePlural:  "Purchase Orders",
				Description:        "Inbound supplier replenishment orders with one-click warehouse receiving.",
				Icon:               "clipboard-list",
				AuditPolicy:        audit.FailClosed,
				Ordering:           []admin.Field[PurchaseOrder]{admin.Desc(PurchaseOrderFields.CreatedAt)},
				ListDisplay:        []admin.Field[PurchaseOrder]{PurchaseOrderFields.PoNumber, PurchaseOrderFields.SupplierId, PurchaseOrderFields.DestinationWarehouseId, PurchaseOrderFields.Status, admin.Computed[PurchaseOrder]("FormattedTotalCost"), PurchaseOrderFields.ExpectedAt},
				ListDisplayLinks:   []admin.Field[PurchaseOrder]{PurchaseOrderFields.PoNumber},
				ListFilter:         []admin.Field[PurchaseOrder]{PurchaseOrderFields.Status, PurchaseOrderFields.SupplierId, PurchaseOrderFields.DestinationWarehouseId, PurchaseOrderFields.ExpectedAt},
				SearchFields:       []admin.Field[PurchaseOrder]{PurchaseOrderFields.PoNumber, PurchaseOrderFields.Notes},
				AutocompleteFields: []admin.Field[PurchaseOrder]{PurchaseOrderFields.SupplierId, PurchaseOrderFields.DestinationWarehouseId},
				ReadOnlyFields:     []admin.Field[PurchaseOrder]{PurchaseOrderFields.PoNumber, PurchaseOrderFields.CreatedAt, PurchaseOrderFields.UpdatedAt},
				Fieldsets: []admin.Fieldset[PurchaseOrder]{
					admin.NewFieldset[PurchaseOrder]("Replenishment Details", PurchaseOrderFields.PoNumber, PurchaseOrderFields.SupplierId, PurchaseOrderFields.DestinationWarehouseId, PurchaseOrderFields.Status, PurchaseOrderFields.TotalCostCents, PurchaseOrderFields.Currency, PurchaseOrderFields.ExpectedAt, PurchaseOrderFields.ReceivedAt),
					admin.NewFieldset[PurchaseOrder]("Notes", PurchaseOrderFields.Notes),
				},
				InlineRelations: map[string]core.InlineRelationConfig{
					"items": {
						Type:         "one_to_many",
						Label:        "Ordered SKUs",
						RelatedModel: "PurchaseOrderItem",
						RelatedField: "purchase_order_id",
						Fields:       []string{"variant_id", "quantity_ordered", "quantity_received", "unit_cost_cents"},
					},
				},
				Actions: []admin.Action[PurchaseOrder]{receivePOs},
				HasDeletePermission: func(context.Context, *core.Admin[PurchaseOrder], interface{}, *PurchaseOrder) bool {
					return false
				},
			})
			return err
		},
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[PurchaseOrderItem]{
				Group:              "Inventory & Fulfillment",
				VerboseName:        "PO Line Item",
				VerboseNamePlural:  "Purchase Order Items",
				Description:        "Ordered vs received SKU quantities on supplier purchase orders.",
				Icon:               "list",
				ListDisplay:        []admin.Field[PurchaseOrderItem]{PurchaseOrderItemFields.Id, PurchaseOrderItemFields.PurchaseOrderId, PurchaseOrderItemFields.VariantId, PurchaseOrderItemFields.QuantityOrdered, PurchaseOrderItemFields.QuantityReceived, PurchaseOrderItemFields.UnitCostCents},
				AutocompleteFields: []admin.Field[PurchaseOrderItem]{PurchaseOrderItemFields.PurchaseOrderId, PurchaseOrderItemFields.VariantId},
				ReadOnlyFields:     []admin.Field[PurchaseOrderItem]{PurchaseOrderItemFields.CreatedAt, PurchaseOrderItemFields.UpdatedAt},
			})
			return err
		},
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[StockTransfer]{
				Group:              "Inventory & Fulfillment",
				VerboseName:        "Stock Transfer",
				VerboseNamePlural:  "Stock Transfers",
				Description:        "Inter-warehouse inventory balancing transfers with two-step transit tracking.",
				Icon:               "arrow-right-left",
				AuditPolicy:        audit.FailClosed,
				Ordering:           []admin.Field[StockTransfer]{admin.Desc(StockTransferFields.CreatedAt)},
				ListDisplay:        []admin.Field[StockTransfer]{StockTransferFields.TransferNumber, StockTransferFields.FromWarehouseId, StockTransferFields.ToWarehouseId, StockTransferFields.VariantId, StockTransferFields.Quantity, StockTransferFields.Status, StockTransferFields.ShippedAt, StockTransferFields.ReceivedAt},
				ListDisplayLinks:   []admin.Field[StockTransfer]{StockTransferFields.TransferNumber},
				ListFilter:         []admin.Field[StockTransfer]{StockTransferFields.Status, StockTransferFields.FromWarehouseId, StockTransferFields.ToWarehouseId},
				SearchFields:       []admin.Field[StockTransfer]{StockTransferFields.TransferNumber, StockTransferFields.Notes},
				AutocompleteFields: []admin.Field[StockTransfer]{StockTransferFields.FromWarehouseId, StockTransferFields.ToWarehouseId, StockTransferFields.VariantId},
				ReadOnlyFields:     []admin.Field[StockTransfer]{StockTransferFields.TransferNumber, StockTransferFields.CreatedAt, StockTransferFields.UpdatedAt},
				Fieldsets: []admin.Fieldset[StockTransfer]{
					admin.NewFieldset[StockTransfer]("Transfer Route & Status", StockTransferFields.TransferNumber, StockTransferFields.FromWarehouseId, StockTransferFields.ToWarehouseId, StockTransferFields.VariantId, StockTransferFields.Quantity, StockTransferFields.Status, StockTransferFields.ShippedAt, StockTransferFields.ReceivedAt),
					admin.NewFieldset[StockTransfer]("Notes", StockTransferFields.Notes),
				},
				Actions: []admin.Action[StockTransfer]{completeTransfers},
				HasAddPermission: func(context.Context, *core.Admin[StockTransfer], interface{}) bool {
					return false
				},
				HasDeletePermission: func(context.Context, *core.Admin[StockTransfer], interface{}, *StockTransfer) bool {
					return false
				},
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
