package inventory

import (
	"context"

	"github.com/gosaz-dev/gosaz/admin"
)

// RegisterAdmin registers InventoryLog as an immutable audit trail in admin.
func RegisterAdmin(site *admin.Site) error {
	if _, err := admin.RegisterWithSite(site, &admin.Config[InventoryLog]{
		ListDisplay: []admin.Field{
			InventoryLogFieldsInstance.Id,
			InventoryLogFieldsInstance.ProductId,
			InventoryLogFieldsInstance.VariantId,
			InventoryLogFieldsInstance.ChangeType,
			InventoryLogFieldsInstance.Delta,
			InventoryLogFieldsInstance.QuantityBefore,
			InventoryLogFieldsInstance.QuantityAfter,
			InventoryLogFieldsInstance.ReferenceType,
			InventoryLogFieldsInstance.CreatedAt,
		},
		ListFilter:     []admin.Field{InventoryLogFieldsInstance.ChangeType, InventoryLogFieldsInstance.ReferenceType},
		SearchFields:   []admin.Field{InventoryLogFieldsInstance.Note},
		ReadOnlyFields: []string{"quantity_after", "created_at"},
		Ordering:       []admin.Field{InventoryLogFieldsInstance.CreatedAt.Desc()},
		HasDeletePermission: func(ctx context.Context, _ *admin.Admin[InventoryLog], user interface{}, obj *InventoryLog) bool {
			return false
		},
	}); err != nil {
		return err
	}
	return nil
}
