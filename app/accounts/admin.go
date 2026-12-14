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
		Group: "Customers",
		ListDisplay: []admin.Field[CustomerProfile]{
			CustomerProfileFields.Id,
			CustomerProfileFields.FullName,
			CustomerProfileFields.LoyaltyTier,
			CustomerProfileFields.TotalOrders,
			CustomerProfileFields.TotalSpent,
			CustomerProfileFields.AcceptsMarketing,
			CustomerProfileFields.CreatedAt,
		},
		ListDisplayLinks: []admin.Field[CustomerProfile]{
			CustomerProfileFields.Id,
			CustomerProfileFields.FullName,
		},
		ListFilter: []admin.Field[CustomerProfile]{
			CustomerProfileFields.LoyaltyTier,
			CustomerProfileFields.AcceptsMarketing,
		},
		SearchFields: []admin.Field[CustomerProfile]{
			CustomerProfileFields.FullName,
			CustomerProfileFields.Phone,
		},
		ReadOnlyFields: []admin.Field[CustomerProfile]{
			CustomerProfileFields.TotalOrders,
			CustomerProfileFields.TotalSpent,
			CustomerProfileFields.CreatedAt,
			CustomerProfileFields.UpdatedAt,
		},
		Ordering: []admin.Field[CustomerProfile]{admin.Desc(CustomerProfileFields.CreatedAt)},
		Fieldsets: []admin.Fieldset[CustomerProfile]{
			{Name: "Customer", Fields: []admin.Field[CustomerProfile]{
				CustomerProfileFields.UserId,
				CustomerProfileFields.FullName,
				CustomerProfileFields.Phone,
				CustomerProfileFields.DefaultCurrency,
				CustomerProfileFields.AcceptsMarketing,
			}},
			{Name: "Loyalty & Spend", Fields: []admin.Field[CustomerProfile]{
				CustomerProfileFields.LoyaltyTier,
				CustomerProfileFields.TotalOrders,
				CustomerProfileFields.TotalSpent,
			}},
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
		Group: "Customers",
		ListDisplay: []admin.Field[Address]{
			AddressFields.Id,
			AddressFields.CustomerId,
			AddressFields.Label,
			AddressFields.RecipientName,
			AddressFields.City,
			AddressFields.CountryCode,
			AddressFields.IsDefaultShipping,
		},
		ListFilter: []admin.Field[Address]{
			AddressFields.CountryCode,
			AddressFields.IsDefaultShipping,
		},
		SearchFields: []admin.Field[Address]{
			AddressFields.RecipientName,
			AddressFields.Line1,
			AddressFields.City,
		},
		ReadOnlyFields: []admin.Field[Address]{
			AddressFields.CreatedAt,
			AddressFields.UpdatedAt,
		},
	}); err != nil {
		return err
	}

	return nil
}
