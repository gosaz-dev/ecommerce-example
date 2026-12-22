package auth

import (
	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/admin/core"
	"github.com/gosaz-dev/gosaz/admin/useradmin"
)

// RegisterAdmin registers the extended User model and customer Address model
// under the Customers sidebar group with inline addresses & orders.
func RegisterAdmin(site *admin.Site) error {
	cfg := useradmin.Config[User]()
	cfg.Group = "Customers"
	cfg.VerboseName = "Customer / Staff User"
	cfg.VerboseNamePlural = "Users & Accounts"
	cfg.Description = "Manage storefront customers, VIP loyalty tiers, and staff permissions."
	cfg.Icon = "users"
	cfg.ListDisplay = append(cfg.ListDisplay, UserFields.DisplayName, UserFields.CustomerTier, UserFields.LoyaltyPoints)
	cfg.ListFilter = append(cfg.ListFilter, UserFields.CustomerTier, UserFields.MarketingOptIn)
	cfg.Fieldsets = append(cfg.Fieldsets, admin.NewFieldset[User](
		"Commerce Profile",
		UserFields.DisplayName,
		UserFields.Phone,
		UserFields.CustomerTier,
		UserFields.LoyaltyPoints,
		UserFields.MarketingOptIn,
		UserFields.DefaultCurrency,
	))
	cfg.InlineRelations = map[string]core.InlineRelationConfig{
		"addresses": {
			Type:         "one_to_many",
			Label:        "Saved Addresses",
			RelatedModel: "Address",
			RelatedField: "user_id",
			Fields:       []string{"label", "address_type", "recipient_name", "city", "country_code", "is_default"},
		},
		"orders": {
			Type:         "one_to_many",
			Label:        "Order History",
			RelatedModel: "Order",
			RelatedField: "user_id",
			Fields:       []string{"order_number", "status", "payment_status", "total_cents", "placed_at"},
		},
	}
	if _, err := admin.RegisterWithSite(site, cfg); err != nil {
		return err
	}

	_, err := admin.RegisterWithSite(site, &admin.Config[Address]{
		Group:              "Customers",
		VerboseName:        "Address",
		VerboseNamePlural:  "Customer Addresses",
		Description:        "Shipping and billing addresses saved by customers.",
		Icon:               "map-pin",
		ListDisplay:        []admin.Field[Address]{AddressFields.Id, AddressFields.UserId, AddressFields.Label, AddressFields.AddressType, AddressFields.RecipientName, AddressFields.City, AddressFields.CountryCode, AddressFields.IsDefault},
		ListFilter:         []admin.Field[Address]{AddressFields.AddressType, AddressFields.CountryCode, AddressFields.IsDefault},
		SearchFields:       []admin.Field[Address]{AddressFields.RecipientName, AddressFields.City, AddressFields.PostalCode, AddressFields.Line1},
		AutocompleteFields: []admin.Field[Address]{AddressFields.UserId},
		ReadOnlyFields:     []admin.Field[Address]{AddressFields.CreatedAt, AddressFields.UpdatedAt},
	})
	return err
}
