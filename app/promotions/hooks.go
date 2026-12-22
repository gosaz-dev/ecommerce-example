package promotions

import (
	"context"
	"fmt"
	"strings"
)

// BeforeSave normalizes coupon codes to trimmed uppercase before persistence.
func (c *Coupon) BeforeSave(_ context.Context) error {
	c.Code = strings.ToUpper(strings.TrimSpace(c.Code))
	return nil
}

// Clean enforces domain invariants beyond basic column types.
func (c *Coupon) Clean() error {
	if c.DiscountType == "percentage" && (c.DiscountValue < 1 || c.DiscountValue > 100) {
		return fmt.Errorf("percentage discount_value must be between 1 and 100 (got %d)", c.DiscountValue)
	}
	if c.StartsAt != nil && c.EndsAt != nil && c.EndsAt.Before(*c.StartsAt) {
		return fmt.Errorf("ends_at must be after starts_at")
	}
	return nil
}
