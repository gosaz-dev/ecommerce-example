package suppliers

import "fmt"

// FormattedTotalCost renders TotalCostCents as currency for Admin ListDisplay.
func (p PurchaseOrder) FormattedTotalCost() string {
	return fmt.Sprintf("$%.2f %s", float64(p.TotalCostCents)/100.0, p.Currency)
}
