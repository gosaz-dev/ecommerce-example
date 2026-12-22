package loyalty

import (
	"context"
	"strings"
)

// BeforeSave normalizes loyalty rule codes to uppercase.
func (r *LoyaltyRule) BeforeSave(_ context.Context) error {
	r.Code = strings.ToUpper(strings.TrimSpace(r.Code))
	return nil
}
