package b2b

import (
	"context"
	"fmt"
	"strings"
)

// BeforeSave normalizes organization slugs and price list codes.
func (c *CompanyAccount) BeforeSave(_ context.Context) error {
	c.Slug = strings.ToLower(strings.TrimSpace(c.Slug))
	c.BillingEmail = strings.ToLower(strings.TrimSpace(c.BillingEmail))
	return nil
}

// BeforeSave normalizes price list codes to uppercase.
func (p *PriceList) BeforeSave(_ context.Context) error {
	p.Code = strings.ToUpper(strings.TrimSpace(p.Code))
	return nil
}

// Clean ensures PriceList date windows are chronologically valid.
func (p *PriceList) Clean() error {
	if p.StartsAt != nil && p.EndsAt != nil && p.EndsAt.Before(*p.StartsAt) {
		return fmt.Errorf("price list ends_at must be after starts_at")
	}
	return nil
}
