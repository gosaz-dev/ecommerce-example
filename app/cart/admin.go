package cart

import "github.com/gosaz-dev/gosaz/admin"

// RegisterAdmin registers shopping cart models under the Customers group.
func RegisterAdmin(site *admin.Site) error {
	if _, err := admin.RegisterWithSite(site, &admin.Config[Cart]{
		Group:             "Customers",
		VerboseName:       "Shopping Cart",
		VerboseNamePlural: "Active & Abandoned Carts",
		Description:       "Customer and guest shopping carts for abandoned-cart monitoring.",
		Icon:              "shopping-cart",
		ListDisplay:       []admin.Field[Cart]{CartFields.Id, CartFields.UserId, CartFields.Status, CartFields.Currency, CartFields.CouponId, CartFields.UpdatedAt},
		ListFilter:        []admin.Field[Cart]{CartFields.Status, CartFields.Currency},
		ReadOnlyFields:    []admin.Field[Cart]{CartFields.CreatedAt, CartFields.UpdatedAt},
	}); err != nil {
		return err
	}

	_, err := admin.RegisterWithSite(site, &admin.Config[CartItem]{
		Group:             "Customers",
		VerboseName:       "Cart Item",
		VerboseNamePlural: "Cart Items",
		Description:       "Line items currently sitting in customer carts.",
		Icon:              "package-plus",
		ListDisplay:       []admin.Field[CartItem]{CartItemFields.Id, CartItemFields.CartId, CartItemFields.VariantId, CartItemFields.Quantity, CartItemFields.UnitPriceSnapshotCents},
		ReadOnlyFields:    []admin.Field[CartItem]{CartItemFields.CreatedAt, CartItemFields.UpdatedAt},
	})
	return err
}
