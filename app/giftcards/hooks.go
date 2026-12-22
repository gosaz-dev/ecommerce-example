package giftcards

import (
	"context"
	"fmt"
	"strings"
)

// BeforeSave normalizes gift card codes to trimmed uppercase.
func (g *GiftCard) BeforeSave(_ context.Context) error {
	g.Code = strings.ToUpper(strings.TrimSpace(g.Code))
	return nil
}

// Clean enforces valid positive initial balance and non-negative remaining balance.
func (g *GiftCard) Clean() error {
	if g.InitialBalanceCents <= 0 {
		return fmt.Errorf("initial_balance_cents must be positive")
	}
	if g.BalanceCents < 0 || g.BalanceCents > g.InitialBalanceCents {
		return fmt.Errorf("balance_cents (%d) must be between 0 and initial_balance_cents (%d)", g.BalanceCents, g.InitialBalanceCents)
	}
	return nil
}
