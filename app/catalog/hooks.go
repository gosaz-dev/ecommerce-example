package catalog

import (
	"context"
	"strings"
	"time"
)

// BeforeSave normalizes slugs and auto-stamps PublishedAt when a product becomes active.
func (p *Product) BeforeSave(_ context.Context) error {
	p.Slug = strings.ToLower(strings.TrimSpace(p.Slug))
	if p.Status == "active" && p.PublishedAt == nil {
		now := time.Now().UTC()
		p.PublishedAt = &now
	}
	return nil
}
