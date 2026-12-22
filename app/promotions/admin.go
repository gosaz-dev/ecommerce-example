package promotions

import (
	"context"
	"strings"

	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/admin/core"
)

// RegisterAdmin registers Coupon and CouponRedemption under the Marketing group
// with auto-uppercase code normalization and bulk toggle actions.
func RegisterAdmin(site *admin.Site) error {
	activateCoupons := admin.NewAction[Coupon]("activate_coupons", "Activate selected coupons", func(ctx context.Context, items []*Coupon) error {
		for _, c := range items {
			c.IsActive = true
			if err := CouponObjects.Update(ctx, c); err != nil {
				return err
			}
		}
		return nil
	})

	deactivateCoupons := admin.NewAction[Coupon]("deactivate_coupons", "Deactivate selected coupons", func(ctx context.Context, items []*Coupon) error {
		for _, c := range items {
			c.IsActive = false
			if err := CouponObjects.Update(ctx, c); err != nil {
				return err
			}
		}
		return nil
	})

	if _, err := admin.RegisterWithSite(site, &admin.Config[Coupon]{
		Group:             "Marketing",
		VerboseName:       "Coupon",
		VerboseNamePlural: "Coupons & Promo Codes",
		Description:       "Percentage, fixed-amount, and free-shipping discount codes with usage limits.",
		Icon:              "ticket",
		ListDisplay:       []admin.Field[Coupon]{CouponFields.Id, CouponFields.Code, CouponFields.Name, CouponFields.DiscountType, CouponFields.DiscountValue, CouponFields.MinOrderCents, CouponFields.UsageCount, CouponFields.IsActive},
		ListFilter:        []admin.Field[Coupon]{CouponFields.DiscountType, CouponFields.IsActive},
		SearchFields:      []admin.Field[Coupon]{CouponFields.Code, CouponFields.Name},
		ReadOnlyFields:    []admin.Field[Coupon]{CouponFields.UsageCount, CouponFields.CreatedAt, CouponFields.UpdatedAt},
		SaveModel: func(ctx context.Context, _ *core.Admin[Coupon], instance *Coupon, isNew bool) error {
			instance.Code = strings.ToUpper(strings.TrimSpace(instance.Code))
			if isNew {
				return CouponObjects.Create(ctx, instance)
			}
			return CouponObjects.Update(ctx, instance)
		},
		Actions: []admin.Action[Coupon]{activateCoupons, deactivateCoupons},
	}); err != nil {
		return err
	}

	_, err := admin.RegisterWithSite(site, &admin.Config[CouponRedemption]{
		Group:             "Marketing",
		VerboseName:       "Coupon Redemption",
		VerboseNamePlural: "Coupon Redemptions",
		Description:       "Per-order audit log of redeemed promo codes and discount amounts.",
		Icon:              "percent",
		ListDisplay:       []admin.Field[CouponRedemption]{CouponRedemptionFields.Id, CouponRedemptionFields.CouponId, CouponRedemptionFields.OrderId, CouponRedemptionFields.UserId, CouponRedemptionFields.DiscountAppliedCents, CouponRedemptionFields.CreatedAt},
		ListFilter:        []admin.Field[CouponRedemption]{CouponRedemptionFields.CouponId},
		HasAddPermission: func(context.Context, *core.Admin[CouponRedemption], interface{}) bool {
			return false
		},
		HasDeletePermission: func(context.Context, *core.Admin[CouponRedemption], interface{}, *CouponRedemption) bool {
			return false
		},
	})
	return err
}
