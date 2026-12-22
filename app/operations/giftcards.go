package operations

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gosaz-dev/gosaz/operation"
)

// IssueGiftCardInput creates a prepaid digital gift card with an initial ledger entry.
type IssueGiftCardInput struct {
	Code                string         `json:"code,omitempty"`
	InitialBalanceCents int64          `json:"initial_balance_cents"`
	Currency            string         `json:"currency,omitempty"`
	IssuedToUserID      *int64         `json:"issued_to_user_id,omitempty"`
	RecipientEmail      string         `json:"recipient_email,omitempty"`
	Note                string         `json:"note,omitempty"`
	ExpiresInDays       int            `json:"expires_in_days,omitempty"`
	Metadata            map[string]any `json:"metadata,omitempty"`
}

// IssueGiftCardOutput summarizes the newly issued gift card.
type IssueGiftCardOutput struct {
	GiftCardID   int64  `json:"gift_card_id"`
	Code         string `json:"code"`
	BalanceCents int64  `json:"balance_cents"`
	Currency     string `json:"currency"`
	Status       string `json:"status"`
}

// IssueGiftCardOp creates a GiftCard and its immutable 'issue' GiftCardTransaction atomically.
var IssueGiftCardOp = operation.Operation[IssueGiftCardInput, IssueGiftCardOutput]{
	Name:       "giftcards.issue",
	Permission: PermGiftCardIssue,
	Audit: operation.AuditDetails{
		Model:  "giftcards.GiftCard",
		Source: "commerce",
	},
	Run: func(ctx context.Context, rawTx operation.Transaction, actor operation.Actor, in IssueGiftCardInput) (IssueGiftCardOutput, []operation.Effect, error) {
		var out IssueGiftCardOutput
		tx, err := sqlTx(rawTx)
		if err != nil {
			return out, nil, err
		}
		if in.InitialBalanceCents <= 0 {
			return out, nil, fmt.Errorf("initial_balance_cents must be positive")
		}
		code := strings.ToUpper(strings.TrimSpace(in.Code))
		if code == "" {
			var b [4]byte
			_, _ = rand.Read(b[:])
			code = "GC-" + strings.ToUpper(hex.EncodeToString(b[:]))
		}
		currency := strings.ToUpper(strings.TrimSpace(in.Currency))
		if currency == "" {
			currency = "USD"
		}
		metaJSON := "{}"
		if len(in.Metadata) > 0 {
			if raw, err := json.Marshal(in.Metadata); err == nil {
				metaJSON = string(raw)
			}
		}

		now := time.Now().UTC()
		var expiresAt *time.Time
		if in.ExpiresInDays > 0 {
			t := now.Add(time.Duration(in.ExpiresInDays) * 24 * time.Hour)
			expiresAt = &t
		}

		var cardID int64
		err = tx.QueryRowContext(ctx, `
			INSERT INTO gift_cards (
				code, initial_balance_cents, balance_cents, currency, status,
				issued_to_user_id, recipient_email, note, expires_at, metadata, created_at, updated_at
			) VALUES ($1, $2, $2, $3, 'active', $4, NULLIF($5, ''), NULLIF($6, ''), $7, $8::jsonb, $9, $9)
			RETURNING id
		`, code, in.InitialBalanceCents, currency, in.IssuedToUserID, strings.TrimSpace(in.RecipientEmail), strings.TrimSpace(in.Note), expiresAt, metaJSON, now).Scan(&cardID)
		if err != nil {
			return out, nil, fmt.Errorf("create gift_card: %w", err)
		}

		var actorIDPtr *int64
		if aid := ActorUserID(actor); aid > 0 {
			actorIDPtr = &aid
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO gift_card_transactions (
				gift_card_id, tx_type, amount_delta_cents, balance_after_cents, actor_id, reason, created_at
			) VALUES ($1, 'issue', $2, $2, $3, $4, $5)
		`, cardID, in.InitialBalanceCents, actorIDPtr, "Initial gift card issuance", now); err != nil {
			return out, nil, err
		}

		out = IssueGiftCardOutput{
			GiftCardID:   cardID,
			Code:         code,
			BalanceCents: in.InitialBalanceCents,
			Currency:     currency,
			Status:       "active",
		}
		effects := []operation.Effect{
			NewWebhookOutboxEffect("giftcard.issued", fmt.Sprintf("giftcard.issued:%d", cardID), map[string]any{
				"gift_card_id":  cardID,
				"code":          code,
				"balance_cents": in.InitialBalanceCents,
			}),
		}
		return out, effects, nil
	},
}

// RedeemGiftCardInput applies a gift card balance toward a pending_payment order.
type RedeemGiftCardInput struct {
	Code    string `json:"code"`
	OrderID int64  `json:"order_id"`
}

// RedeemGiftCardOutput reports the redeemed amount and resulting card/order states.
type RedeemGiftCardOutput struct {
	GiftCardID       int64  `json:"gift_card_id"`
	OrderID          int64  `json:"order_id"`
	RedeemedCents    int64  `json:"redeemed_cents"`
	RemainingBalance int64  `json:"remaining_balance_cents"`
	OrderStatus      string `json:"order_status"`
	LoyaltyEarned    int64  `json:"loyalty_earned"`
}

// RedeemGiftCardOp atomically locks both the GiftCard and Order, debits up to the order total,
// appends a 'redeem' GiftCardTransaction, records a captured gift_card Payment, and marks the
// order paid when fully covered.
var RedeemGiftCardOp = operation.Operation[RedeemGiftCardInput, RedeemGiftCardOutput]{
	Name:       "giftcards.redeem",
	Permission: PermGiftCardRedeem,
	Audit: operation.AuditDetails{
		Model:  "giftcards.GiftCard",
		Source: "commerce",
	},
	Run: func(ctx context.Context, rawTx operation.Transaction, actor operation.Actor, in RedeemGiftCardInput) (RedeemGiftCardOutput, []operation.Effect, error) {
		var out RedeemGiftCardOutput
		tx, err := sqlTx(rawTx)
		if err != nil {
			return out, nil, err
		}
		code := strings.ToUpper(strings.TrimSpace(in.Code))
		if code == "" || in.OrderID <= 0 {
			return out, nil, fmt.Errorf("code and order_id are required")
		}
		now := time.Now().UTC()

		var orderUserID sql.NullInt64
		var orderStatus, orderNumber, currency string
		var totalCents int64
		err = tx.QueryRowContext(ctx, `
			SELECT user_id, order_number, status, currency, total_cents
			FROM orders WHERE id = $1 FOR UPDATE
		`, in.OrderID).Scan(&orderUserID, &orderNumber, &orderStatus, &currency, &totalCents)
		if errors.Is(err, sql.ErrNoRows) {
			return out, nil, fmt.Errorf("order %d not found", in.OrderID)
		}
		if err != nil {
			return out, nil, err
		}
		if !IsStaffActor(actor) && (!orderUserID.Valid || orderUserID.Int64 != ActorUserID(actor)) {
			return out, nil, operation.ErrDenied
		}
		if orderStatus != "pending_payment" {
			return out, nil, fmt.Errorf("%w: order %s in status %q cannot be paid by gift card", operation.ErrConflict, orderNumber, orderStatus)
		}

		var cardID, balance int64
		var cardStatus string
		var expiresAt sql.NullTime
		err = tx.QueryRowContext(ctx, `
			SELECT id, balance_cents, status, expires_at
			FROM gift_cards WHERE code = $1 FOR UPDATE
		`, code).Scan(&cardID, &balance, &cardStatus, &expiresAt)
		if errors.Is(err, sql.ErrNoRows) {
			return out, nil, fmt.Errorf("gift card %q not found", code)
		}
		if err != nil {
			return out, nil, err
		}
		if cardStatus != "active" || balance <= 0 {
			return out, nil, fmt.Errorf("%w: gift card %s is not active or has zero balance", operation.ErrConflict, code)
		}
		if expiresAt.Valid && now.After(expiresAt.Time) {
			return out, nil, fmt.Errorf("%w: gift card %s has expired", operation.ErrConflict, code)
		}

		// Compute remaining due after any already captured payments on this order.
		var alreadyPaid int64
		_ = tx.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(amount_cents), 0) FROM payments WHERE order_id = $1 AND status = 'captured'
		`, in.OrderID).Scan(&alreadyPaid)
		remainingDue := totalCents - alreadyPaid
		if remainingDue <= 0 {
			return out, nil, fmt.Errorf("%w: order %s is already paid in full", operation.ErrConflict, orderNumber)
		}

		redeem := remainingDue
		if redeem > balance {
			redeem = balance
		}
		newBalance := balance - redeem
		newCardStatus := "active"
		if newBalance == 0 {
			newCardStatus = "depleted"
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE gift_cards SET balance_cents = $1, status = $2, updated_at = $3 WHERE id = $4
		`, newBalance, newCardStatus, now, cardID); err != nil {
			return out, nil, err
		}

		var actorIDPtr *int64
		if aid := ActorUserID(actor); aid > 0 {
			actorIDPtr = &aid
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO gift_card_transactions (
				gift_card_id, tx_type, amount_delta_cents, balance_after_cents, order_id, actor_id, reason, created_at
			) VALUES ($1, 'redeem', $2, $3, $4, $5, $6, $7)
		`, cardID, -redeem, newBalance, in.OrderID, actorIDPtr, "Redeemed on "+orderNumber, now); err != nil {
			return out, nil, err
		}

		// Record captured gift card payment.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO payments (
				order_id, provider, provider_reference, method, status, amount_cents, currency, captured_at, created_at, updated_at
			) VALUES ($1, 'gift_card', $2, 'gift_card', 'captured', $3, $4, $5, $5, $5)
		`, in.OrderID, fmt.Sprintf("GC-%s-%d", code, now.Unix()), redeem, currency, now); err != nil {
			return out, nil, err
		}

		newOrderStatus := orderStatus
		var loyaltyEarned int64
		if alreadyPaid+redeem >= totalCents {
			newOrderStatus = "paid"
			if _, err := tx.ExecContext(ctx, `
				UPDATE orders SET status = 'paid', payment_status = 'paid', updated_at = $1 WHERE id = $2
			`, now, in.OrderID); err != nil {
				return out, nil, err
			}
			// Void any leftover pending card payment row for this order.
			_, _ = tx.ExecContext(ctx, `
				UPDATE payments SET status = 'voided', updated_at = $1
				WHERE order_id = $2 AND status = 'pending' AND method <> 'gift_card'
			`, now, in.OrderID)
			if orderUserID.Valid {
				earned, err := awardLoyaltyInTx(ctx, tx, orderUserID.Int64, in.OrderID, totalCents, now)
				if err != nil {
					return out, nil, err
				}
				loyaltyEarned = earned
			}
		}

		out = RedeemGiftCardOutput{
			GiftCardID:       cardID,
			OrderID:          in.OrderID,
			RedeemedCents:    redeem,
			RemainingBalance: newBalance,
			OrderStatus:      newOrderStatus,
			LoyaltyEarned:    loyaltyEarned,
		}
		effects := []operation.Effect{
			NewWebhookOutboxEffect("giftcard.redeemed", fmt.Sprintf("giftcard.redeemed:%d:%d", cardID, in.OrderID), map[string]any{
				"gift_card_id":            cardID,
				"order_id":                in.OrderID,
				"redeemed_cents":          redeem,
				"remaining_balance_cents": newBalance,
				"order_status":            newOrderStatus,
			}),
		}
		return out, effects, nil
	},
}
