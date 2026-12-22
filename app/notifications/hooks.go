package notifications

import (
	"context"
	"strings"
)

// BeforeSave lowercases alert subscriber emails for consistent deduplication.
func (a *BackInStockAlert) BeforeSave(_ context.Context) error {
	a.Email = strings.ToLower(strings.TrimSpace(a.Email))
	return nil
}
