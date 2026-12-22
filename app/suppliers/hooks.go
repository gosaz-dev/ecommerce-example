package suppliers

import (
	"context"
	"strings"
)

// BeforeSave normalizes supplier codes to uppercase.
func (s *Supplier) BeforeSave(_ context.Context) error {
	s.Code = strings.ToUpper(strings.TrimSpace(s.Code))
	return nil
}
