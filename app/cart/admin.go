package cart

import (
	"context"

	"github.com/gosaz-dev/gosaz/admin"
	identitymodels "github.com/gosaz-dev/gosaz/identity/models"
	"github.com/gosaz-dev/gosaz/orm"
)

func isSuperuser(user interface{}) bool {
	if u, ok := user.(*identitymodels.User); ok && u != nil {
		return u.IsSuperuser
	}
	if u, ok := user.(identitymodels.User); ok {
		return u.IsSuperuser
	}
	return false
}

// RegisterAdmin registers Coupon, Cart, and CartItem with the given Gosaz admin site.
func RegisterAdmin(site *admin.Site) error {
	var couponAdmin *admin.Admin[Coupon]
	var err error
	couponAdmin, err = admin.RegisterWithSite(site, &admin.Config[Coupon]{
		Group: "Sales",
		ListDisplay: []admin.Field[Coupon]{
			CouponFields.Id,
			CouponFields.Code,
			CouponFields.Name,
			CouponFields.DiscountType,
			CouponFields.DiscountValue,
			CouponFields.UsageCount,
			CouponFields.UsageLimit,
			CouponFields.IsActive,
		},
		ListDisplayLinks: []admin.Field[Coupon]{CouponFields.Id, CouponFields.Code},
		ListFilter:       []admin.Field[Coupon]{CouponFields.DiscountType, CouponFields.IsActive},
		SearchFields:     []admin.Field[Coupon]{CouponFields.Code, CouponFields.Name},
		ReadOnlyFields:   []admin.Field[Coupon]{CouponFields.UsageCount},
		HasDeletePermission: func(ctx context.Context, _ *admin.Admin[Coupon], user interface{}, obj *Coupon) bool {
			return isSuperuser(user) && (obj == nil || obj.UsageCount == 0)
		},
		Actions: []admin.Action[Coupon]{
			{
				Name:  "deactivate_coupons",
				Label: "Deactivate selected coupons",
				Handler: func(ctx context.Context, objs []*Coupon) error {
					for _, c := range objs {
						if err := couponAdmin.Manager().UpdateFields(ctx, c.Id, orm.UpdateMap{"is_active": false}); err != nil {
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

	var cartAdmin *admin.Admin[Cart]
	cartAdmin, err = admin.RegisterWithSite(site, &admin.Config[Cart]{
		Group: "Sales",
		ListDisplay: []admin.Field[Cart]{
			CartFields.Id,
			CartFields.CustomerId,
			CartFields.SessionToken,
			CartFields.Status,
			CartFields.Subtotal,
			CartFields.DiscountAmount,
			CartFields.Total,
			CartFields.UpdatedAt,
		},
		ListFilter:   []admin.Field[Cart]{CartFields.Status},
		SearchFields: []admin.Field[Cart]{CartFields.SessionToken, CartFields.Status},
		ReadOnlyFields: []admin.Field[Cart]{
			CartFields.Subtotal,
			CartFields.DiscountAmount,
			CartFields.TaxAmount,
			CartFields.ShippingAmount,
			CartFields.Total,
			CartFields.CreatedAt,
			CartFields.UpdatedAt,
		},
		HasChangePermission: func(ctx context.Context, _ *admin.Admin[Cart], user interface{}, obj *Cart) bool {
			if !isSuperuser(user) {
				return false
			}
			if obj == nil {
				return true
			}
			// Converted carts are frozen once an order has been placed.
			return obj.Status != "converted"
		},
		Actions: []admin.Action[Cart]{
			{
				Name:  "activate",
				Label: "Activate Carts",
				Handler: func(ctx context.Context, objs []*Cart) error {
					for _, c := range objs {
						if err := cartAdmin.Manager().UpdateFields(ctx, c.Id, orm.UpdateMap{"status": "active"}); err != nil {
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

	if _, err := admin.RegisterWithSite(site, &admin.Config[CartItem]{
		Group: "Sales",
		ListDisplay: []admin.Field[CartItem]{
			CartItemFields.Id,
			CartItemFields.CartId,
			CartItemFields.ProductId,
			CartItemFields.Quantity,
			CartItemFields.UnitPrice,
			CartItemFields.LineTotal,
		},
	}); err != nil {
		return err
	}

	return nil
}
