package inventory

import (
	"context"

	"github.com/gosaz-dev/gosaz/admin"
)

// RegisterAdmin registers InventoryLog as an immutable audit trail in admin.
func RegisterAdmin(site *admin.Site) error {
	if _, err := admin.RegisterWithSite(site, &admin.Config[InventoryLog]{
		Group: "Inventory",
		ListDisplay: []admin.Field[InventoryLog]{
			InventoryLogFields.Id,
			InventoryLogFields.ProductId,
			InventoryLogFields.VariantId,
			InventoryLogFields.ChangeType,
			InventoryLogFields.Delta,
			InventoryLogFields.QuantityBefore,
			InventoryLogFields.QuantityAfter,
			InventoryLogFields.ReferenceType,
			InventoryLogFields.Note,
			InventoryLogFields.CreatedAt,
		},
		ListFilter:     []admin.Field[InventoryLog]{InventoryLogFields.ChangeType, InventoryLogFields.ReferenceType},
		SearchFields:   []admin.Field[InventoryLog]{InventoryLogFields.Note},
		ReadOnlyFields: []admin.Field[InventoryLog]{InventoryLogFields.QuantityAfter, InventoryLogFields.CreatedAt},
		Ordering:       []admin.Field[InventoryLog]{admin.Desc(InventoryLogFields.CreatedAt)},
		HasDeletePermission: func(ctx context.Context, _ *admin.Admin[InventoryLog], user interface{}, obj *InventoryLog) bool {
			return false
		},
	}); err != nil {
		return err
	}
	return nil
}
