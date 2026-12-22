package giftcards

import "fmt"

// FormattedBalance renders remaining/initial gift card balance for Admin ListDisplay.
func (g GiftCard) FormattedBalance() string {
	return fmt.Sprintf("$%.2f / $%.2f %s", float64(g.BalanceCents)/100.0, float64(g.InitialBalanceCents)/100.0, g.Currency)
}
