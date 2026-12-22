package inventory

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

// RegisterAdmin registers multi-warehouse inventory models under Inventory & Fulfillment
// with computed Available column, custom ORM filter, confirmed restock actions, and immutable ledger.
func RegisterAdmin(site *admin.Site, runner *operation.Runner) error {
	restock10 := admin.NewAction[StockItem]("restock_10", "Receive +10 units (logged)", func(ctx context.Context, items []*StockItem) error {
		opCtx := adminStaffCtx(ctx)
		for _, si := range items {
			op := operations.WithAuditTarget(ctx, operations.AdjustStockOp, si.Id, "StockItem")
			if _, err := operation.Run(opCtx, runner, op, operations.AdjustStockInput{
				StockItemID:  si.Id,
				Delta:        10,
				MovementType: "receive",
				Reason:       "Admin quick restock (+10)",
			}); err != nil {
				return err
			}
		}
		return nil
	}).
		WithDescription("Receive 10 physical units and write a receive entry to the stock ledger.").
		WithIcon("package-plus").
		WithConfirmation("Receive +10 units for each selected stock item?")

	restock50 := admin.NewAction[StockItem]("restock_50", "Receive +50 units (logged)", func(ctx context.Context, items []*StockItem) error {
		opCtx := adminStaffCtx(ctx)
		for _, si := range items {
			op := operations.WithAuditTarget(ctx, operations.AdjustStockOp, si.Id, "StockItem")
			if _, err := operation.Run(opCtx, runner, op, operations.AdjustStockInput{
				StockItemID:  si.Id,
				Delta:        50,
				MovementType: "receive",
				Reason:       "Admin bulk restock (+50)",
			}); err != nil {
				return err
			}
		}
		return nil
	}).
		WithDescription("Receive 50 physical units and write a receive entry to the stock ledger.").
		WithIcon("boxes").
		WithConfirmation("Receive +50 units for each selected stock item?")

	regs := []func() error{
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[Warehouse]{
				Group:             "Inventory & Fulfillment",
				VerboseName:       "Warehouse",
				VerboseNamePlural: "Warehouses",
				Description:       "Fulfillment hubs ordered by allocation priority (lower allocates first).",
				Icon:              "warehouse",
				Ordering:          []admin.Field[Warehouse]{WarehouseFields.Priority},
				ListDisplay:       []admin.Field[Warehouse]{WarehouseFields.Code, WarehouseFields.Name, WarehouseFields.City, WarehouseFields.CountryCode, WarehouseFields.Priority, WarehouseFields.IsActive},
				ListDisplayLinks:  []admin.Field[Warehouse]{WarehouseFields.Code},
				ListFilter:        []admin.Field[Warehouse]{WarehouseFields.IsActive, WarehouseFields.CountryCode},
				SearchFields:      []admin.Field[Warehouse]{WarehouseFields.Code, WarehouseFields.Name, WarehouseFields.City},
				ReadOnlyFields:    []admin.Field[Warehouse]{WarehouseFields.CreatedAt, WarehouseFields.UpdatedAt},
				InlineRelations: map[string]core.InlineRelationConfig{
					"stock_items": {
						Type:         "one_to_many",
						Label:        "Warehouse Stock Levels",
						RelatedModel: "StockItem",
						RelatedField: "warehouse_id",
						Fields:       []string{"variant_id", "on_hand", "reserved", "safety_stock"},
					},
				},
			})
			return err
		},
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[StockItem]{
				Group:              "Inventory & Fulfillment",
				VerboseName:        "Stock Item",
				VerboseNamePlural:  "Stock Levels",
				Description:        "Per-warehouse SKU counters with computed sellable Available count and logged restock actions.",
				Icon:               "boxes",
				ListPerPage:        25,
				ListDisplay:        []admin.Field[StockItem]{StockItemFields.Id, StockItemFields.WarehouseId, StockItemFields.VariantId, StockItemFields.OnHand, StockItemFields.Reserved, admin.Computed[StockItem]("Available"), StockItemFields.SafetyStock},
				ListFilter:         []admin.Field[StockItem]{StockItemFields.WarehouseId, StockItemFields.VariantId, StockItemFields.OnHand, StockItemFields.Reserved},
				AutocompleteFields: []admin.Field[StockItem]{StockItemFields.WarehouseId, StockItemFields.VariantId},
				ReadOnlyFields:     []admin.Field[StockItem]{StockItemFields.OnHand, StockItemFields.Reserved, StockItemFields.Version, StockItemFields.CreatedAt, StockItemFields.UpdatedAt},
				Filters: []admin.Filter[StockItem]{
					{
						Name: "low_stock",
						Handler: func(_ context.Context, qs orm.QuerySet[StockItem], value interface{}) orm.QuerySet[StockItem] {
							if value == "true" {
								return qs.Filter(StockItemFields.OnHand.Lte(5))
							}
							return qs
						},
					},
				},
				Actions: []admin.Action[StockItem]{restock10, restock50},
			})
			return err
		},
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[StockReservation]{
				Group:             "Inventory & Fulfillment",
				VerboseName:       "Stock Reservation",
				VerboseNamePlural: "Stock Reservations",
				Description:       "Time-bounded checkout holds across warehouses.",
				Icon:              "lock",
				ListDisplay:       []admin.Field[StockReservation]{StockReservationFields.Id, StockReservationFields.StockItemId, StockReservationFields.OrderId, StockReservationFields.Quantity, StockReservationFields.Status, StockReservationFields.ExpiresAt},
				ListFilter:        []admin.Field[StockReservation]{StockReservationFields.Status, StockReservationFields.ExpiresAt},
				ReadOnlyFields:    []admin.Field[StockReservation]{StockReservationFields.CreatedAt, StockReservationFields.UpdatedAt},
			})
			return err
		},
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[StockMovement]{
				Group:             "Inventory & Fulfillment",
				VerboseName:       "Stock Movement",
				VerboseNamePlural: "Stock Movement Ledger",
				Description:       "Immutable append-only audit log of every stock receive, reserve, release, commit, and restock.",
				Icon:              "history",
				ListPerPage:       50,
				Ordering:          []admin.Field[StockMovement]{admin.Desc(StockMovementFields.CreatedAt)},
				ListDisplay:       []admin.Field[StockMovement]{StockMovementFields.Id, StockMovementFields.StockItemId, StockMovementFields.MovementType, StockMovementFields.QuantityDelta, StockMovementFields.OnHandAfter, StockMovementFields.ReservedAfter, StockMovementFields.Reason, StockMovementFields.CreatedAt},
				ListFilter:        []admin.Field[StockMovement]{StockMovementFields.MovementType, StockMovementFields.ReferenceType, StockMovementFields.CreatedAt},
				SearchFields:      []admin.Field[StockMovement]{StockMovementFields.Reason, StockMovementFields.ReferenceType},
				HasAddPermission: func(context.Context, *core.Admin[StockMovement], interface{}) bool {
					return false
				},
				HasChangePermission: func(context.Context, *core.Admin[StockMovement], interface{}, *StockMovement) bool {
					return false
				},
				HasDeletePermission: func(context.Context, *core.Admin[StockMovement], interface{}, *StockMovement) bool {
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
