package orders

import "fmt"

// FormattedTotal formats TotalCents as a human-readable currency string for Admin ListDisplay.
func (o Order) FormattedTotal() string {
	return fmt.Sprintf("$%.2f %s", float64(o.TotalCents)/100.0, o.Currency)
}
