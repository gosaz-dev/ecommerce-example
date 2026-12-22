package inventory

import (
	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/api/permissions"
	gosazhttp "github.com/gosaz-dev/gosaz/server"
)

func staffOnly() []permissions.Permission {
	return []permissions.Permission{permissions.NewIsStaffUser()}
}

// NewWarehouseViewSet returns a staff-protected REST ViewSet for Warehouse.
func NewWarehouseViewSet() *api.ConfigurableViewSet[Warehouse] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[Warehouse]{
		Model:                      &Warehouse{},
		Queryset:                   WarehouseObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[Warehouse]{WarehouseFields.Code, WarehouseFields.CountryCode, WarehouseFields.IsActive},
		Searchable:                 []api.Field[Warehouse]{WarehouseFields.Code, WarehouseFields.Name, WarehouseFields.City},
		Ordering:                   []api.Field[Warehouse]{WarehouseFields.Priority, WarehouseFields.Code},
		Permissions:                staffOnly(),
		RejectUnknownRequestFields: true,
	})
}

// NewStockItemViewSet returns a staff-protected REST ViewSet for StockItem.
// on_hand, reserved, and version are OperationOnly so direct PATCH cannot bypass the ledger.
func NewStockItemViewSet() *api.ConfigurableViewSet[StockItem] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[StockItem]{
		Model:                      &StockItem{},
		Queryset:                   StockItemObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[StockItem]{StockItemFields.WarehouseId, StockItemFields.VariantId},
		Ordering:                   []api.Field[StockItem]{StockItemFields.OnHand, StockItemFields.UpdatedAt},
		OperationOnlyFields:        []api.Field[StockItem]{StockItemFields.OnHand, StockItemFields.Reserved, StockItemFields.Version},
		Permissions:                staffOnly(),
		RejectUnknownRequestFields: true,
	})
}

// NewStockMovementViewSet returns a staff-protected read-only ledger ViewSet for StockMovement.
func NewStockMovementViewSet() *api.ConfigurableViewSet[StockMovement] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[StockMovement]{
		Model:                      &StockMovement{},
		Queryset:                   StockMovementObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[StockMovement]{StockMovementFields.StockItemId, StockMovementFields.MovementType, StockMovementFields.ReferenceType},
		Ordering:                   []api.Field[StockMovement]{StockMovementFields.CreatedAt},
		Permissions:                staffOnly(),
		ReadOnly:                   true,
		RejectUnknownRequestFields: true,
	})
}

// RegisterAPIRoutesOn registers all inventory REST ViewSets onto an existing api.Router.
func RegisterAPIRoutesOn(apiRouter *api.Router) {
	apiRouter.Register("warehouses", NewWarehouseViewSet())
	apiRouter.Register("stock-items", NewStockItemViewSet())
	apiRouter.Register("stock-movements", NewStockMovementViewSet())
}

// RegisterAPIRoutes registers all inventory REST endpoints on a server.Router.
func RegisterAPIRoutes(router *gosazhttp.Router) {
	apiRouter := api.NewRouter("/api/v1")
	RegisterAPIRoutesOn(apiRouter)
	apiRouter.RegisterRoutes(router)
}
