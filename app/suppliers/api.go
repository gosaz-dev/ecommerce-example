package suppliers

import (
	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/api/permissions"
	gosazhttp "github.com/gosaz-dev/gosaz/server"
)

func staffOnly() []permissions.Permission {
	return []permissions.Permission{permissions.NewIsStaffUser()}
}

// NewSupplierViewSet provides staff CRUD for upstream vendors.
func NewSupplierViewSet() *api.ConfigurableViewSet[Supplier] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[Supplier]{
		Model:                      &Supplier{},
		Queryset:                   SupplierObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[Supplier]{SupplierFields.Code, SupplierFields.Status, SupplierFields.PaymentTerms},
		Searchable:                 []api.Field[Supplier]{SupplierFields.Code, SupplierFields.Name, SupplierFields.ContactEmail},
		Ordering:                   []api.Field[Supplier]{SupplierFields.Name, SupplierFields.LeadTimeDays},
		Pagination:                 api.PaginationAuto,
		Permissions:                staffOnly(),
		RejectUnknownRequestFields: true,
	})
}

// NewPurchaseOrderViewSet provides staff read-only listing of inbound purchase orders.
// PO creation and receiving run through operation.Runner to synchronize warehouse stock.
func NewPurchaseOrderViewSet() *api.ConfigurableViewSet[PurchaseOrder] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[PurchaseOrder]{
		Model:                      &PurchaseOrder{},
		Queryset:                   PurchaseOrderObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[PurchaseOrder]{PurchaseOrderFields.PoNumber, PurchaseOrderFields.SupplierId, PurchaseOrderFields.DestinationWarehouseId, PurchaseOrderFields.Status},
		Searchable:                 []api.Field[PurchaseOrder]{PurchaseOrderFields.PoNumber},
		Ordering:                   []api.Field[PurchaseOrder]{PurchaseOrderFields.CreatedAt, PurchaseOrderFields.ExpectedAt},
		Pagination:                 api.PaginationAuto,
		Permissions:                staffOnly(),
		ReadOnly:                   true,
		RejectUnknownRequestFields: true,
	})
}

// NewStockTransferViewSet provides staff read-only visibility into inter-warehouse stock transfers.
func NewStockTransferViewSet() *api.ConfigurableViewSet[StockTransfer] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[StockTransfer]{
		Model:                      &StockTransfer{},
		Queryset:                   StockTransferObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[StockTransfer]{StockTransferFields.TransferNumber, StockTransferFields.FromWarehouseId, StockTransferFields.ToWarehouseId, StockTransferFields.Status},
		Searchable:                 []api.Field[StockTransfer]{StockTransferFields.TransferNumber},
		Ordering:                   []api.Field[StockTransfer]{StockTransferFields.CreatedAt},
		Permissions:                staffOnly(),
		ReadOnly:                   true,
		RejectUnknownRequestFields: true,
	})
}

// RegisterAPIRoutesOn registers all suppliers REST ViewSets onto an existing api.Router.
func RegisterAPIRoutesOn(apiRouter *api.Router) {
	apiRouter.Register("suppliers", NewSupplierViewSet())
	apiRouter.Register("purchase-orders", NewPurchaseOrderViewSet())
	apiRouter.Register("stock-transfers", NewStockTransferViewSet())
}

// RegisterAPIRoutes registers all suppliers REST endpoints on a server.Router.
func RegisterAPIRoutes(router *gosazhttp.Router) {
	apiRouter := api.NewRouter("/api/v1")
	RegisterAPIRoutesOn(apiRouter)
	apiRouter.RegisterRoutes(router)
}
