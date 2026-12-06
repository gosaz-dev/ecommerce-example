package accounts

import (
	"context"

	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/orm"
)

// RegisterAdmin registers CustomerProfile and Address with the given Gosaz admin site.
func RegisterAdmin(site *admin.Site) error {
	var profileAdmin *admin.Admin[CustomerProfile]
	var err error
	profileAdmin, err = admin.RegisterWithSite(site, &admin.Config[CustomerProfile]{
		ListDisplay: []admin.Field{
			CustomerProfileFieldsInstance.Id,
			CustomerProfileFieldsInstance.FullName,
			CustomerProfileFieldsInstance.LoyaltyTier,
			CustomerProfileFieldsInstance.TotalOrders,
			CustomerProfileFieldsInstance.TotalSpent,
			CustomerProfileFieldsInstance.AcceptsMarketing,
			CustomerProfileFieldsInstance.CreatedAt,
		},
		ListDisplayLinks: []admin.Field{
			CustomerProfileFieldsInstance.Id,
			CustomerProfileFieldsInstance.FullName,
		},
		ListFilter: []admin.Field{
			CustomerProfileFieldsInstance.LoyaltyTier,
			CustomerProfileFieldsInstance.AcceptsMarketing,
		},
		SearchFields: []admin.Field{
			CustomerProfileFieldsInstance.FullName,
			CustomerProfileFieldsInstance.Phone,
		},
		ReadOnlyFields: []string{"total_orders", "total_spent", "created_at", "updated_at"},
		Ordering:       []admin.Field{CustomerProfileFieldsInstance.CreatedAt.Desc()},
		Fieldsets: []admin.Fieldset[CustomerProfile]{
			{Name: "Customer", Fields: []string{"user_id", "full_name", "phone", "default_currency", "accepts_marketing"}},
			{Name: "Loyalty & Spend", Fields: []string{"loyalty_tier", "total_orders", "total_spent"}},
		},
		Actions: []admin.Action[CustomerProfile]{
			{
				Name:  "upgrade_to_vip",
				Label: "Upgrade to VIP tier",
				Handler: func(ctx context.Context, objs []*CustomerProfile) error {
					for _, p := range objs {
						if err := profileAdmin.Manager().UpdateFields(ctx, p.Id, orm.UpdateMap{"loyalty_tier": "vip"}); err != nil {
							return err
						}
					}
					return nil
				},
			},
		},
	})
	if err != nil {
		return err
	}

	if _, err := admin.RegisterWithSite(site, &admin.Config[Address]{
		ListDisplay: []admin.Field{
			AddressFieldsInstance.Id,
			AddressFieldsInstance.CustomerId,
			AddressFieldsInstance.Label,
			AddressFieldsInstance.RecipientName,
			AddressFieldsInstance.City,
			AddressFieldsInstance.CountryCode,
			AddressFieldsInstance.IsDefaultShipping,
		},
		ListFilter: []admin.Field{
			AddressFieldsInstance.CountryCode,
			AddressFieldsInstance.IsDefaultShipping,
		},
		SearchFields: []admin.Field{
			AddressFieldsInstance.RecipientName,
			AddressFieldsInstance.Line1,
			AddressFieldsInstance.City,
		},
		ReadOnlyFields: []string{"created_at", "updated_at"},
	}); err != nil {
		return err
	}

	return nil
}
