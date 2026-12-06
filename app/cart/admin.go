package cart

import (
	"context"

	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/orm"
)

// RegisterAdmin registers Coupon, Cart, and CartItem with the given Gosaz admin site.
func RegisterAdmin(site *admin.Site) error {
	var couponAdmin *admin.Admin[Coupon]
	var err error
	couponAdmin, err = admin.RegisterWithSite(site, &admin.Config[Coupon]{
		ListDisplay: []admin.Field{
			CouponFieldsInstance.Id,
			CouponFieldsInstance.Code,
			CouponFieldsInstance.Name,
			CouponFieldsInstance.DiscountType,
			CouponFieldsInstance.DiscountValue,
			CouponFieldsInstance.UsageCount,
			CouponFieldsInstance.UsageLimit,
			CouponFieldsInstance.IsActive,
		},
		ListDisplayLinks: []admin.Field{CouponFieldsInstance.Id, CouponFieldsInstance.Code},
		ListFilter:       []admin.Field{CouponFieldsInstance.DiscountType, CouponFieldsInstance.IsActive},
		SearchFields:     []admin.Field{CouponFieldsInstance.Code, CouponFieldsInstance.Name},
		ReadOnlyFields:   []string{"usage_count"},
		HasDeletePermission: func(ctx context.Context, _ *admin.Admin[Coupon], user interface{}, obj *Coupon) bool {
			return obj == nil || obj.UsageCount == 0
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

	if _, err := admin.RegisterWithSite(site, &admin.Config[Cart]{
		ListDisplay: []admin.Field{
			CartFieldsInstance.Id,
			CartFieldsInstance.CustomerId,
			CartFieldsInstance.Status,
			CartFieldsInstance.Subtotal,
			CartFieldsInstance.DiscountAmount,
			CartFieldsInstance.Total,
			CartFieldsInstance.UpdatedAt,
		},
		ListFilter:     []admin.Field{CartFieldsInstance.Status},
		ReadOnlyFields: []string{"subtotal", "discount_amount", "tax_amount", "shipping_amount", "total", "created_at", "updated_at"},
	}); err != nil {
		return err
	}

	if _, err := admin.RegisterWithSite(site, &admin.Config[CartItem]{
		ListDisplay: []admin.Field{
			CartItemFieldsInstance.Id,
			CartItemFieldsInstance.CartId,
			CartItemFieldsInstance.ProductId,
			CartItemFieldsInstance.Quantity,
			CartItemFieldsInstance.UnitPrice,
			CartItemFieldsInstance.LineTotal,
		},
	}); err != nil {
		return err
	}

	return nil
}
