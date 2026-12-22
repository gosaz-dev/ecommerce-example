package b2b

import "fmt"

// AvailableCredit formats remaining B2B credit capacity for Admin ListDisplay.
func (c CompanyAccount) AvailableCredit() string {
	avail := c.CreditLimitCents - c.CreditUsedCents
	if avail < 0 {
		avail = 0
	}
	return fmt.Sprintf("$%.2f / $%.2f", float64(avail)/100.0, float64(c.CreditLimitCents)/100.0)
}

// FormattedQuotedTotal formats QuotedTotalCents as currency for Admin ListDisplay.
func (q QuoteRequest) FormattedQuotedTotal() string {
	return fmt.Sprintf("$%.2f %s", float64(q.QuotedTotalCents)/100.0, q.Currency)
}
