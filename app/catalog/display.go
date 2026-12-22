package catalog

import "fmt"

// FormattedPrice formats PriceCents as a human-readable currency string for Admin ListDisplay.
func (v ProductVariant) FormattedPrice() string {
	return fmt.Sprintf("$%.2f %s", float64(v.PriceCents)/100.0, v.Currency)
}
