package operations

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/operation"
)

func tierForPoints(points int64) string {
	switch {
	case points >= 5000:
		return "vip"
	case points >= 2000:
		return "gold"
	case points >= 500:
		return "silver"
	default:
		return "standard"
	}
}

func tierRank(tier string) int {
	switch tier {
	case "vip":
		return 3
	case "gold":
		return 2
	case "silver":
		return 1
	default:
		return 0
	}
}

// awardLoyaltyInTx calculates earned points using active loyalty_rules, updates user balance
// and auto-promotes customer_tier when thresholds are crossed, and appends a LoyaltyTransaction.
func awardLoyaltyInTx(ctx context.Context, tx *db.Tx, userID, orderID, totalCents int64, now time.Time) (int64, error) {
	if userID <= 0 || totalCents < 100 {
		return 0, nil
	}
	var currentPoints int64
	var currentTier string
	if err := tx.QueryRowContext(ctx,
		`SELECT loyalty_points, customer_tier FROM users WHERE id = $1 FOR UPDATE`,
		userID,
	).Scan(&currentPoints, &currentTier); err != nil {
		return 0, err
	}

	pointsPerDollar := int32(1)
	bonusPercent := int32(0)
	rows, err := tx.QueryContext(ctx, `
		SELECT min_tier, points_per_dollar, bonus_percent
		FROM loyalty_rules
		WHERE is_active = TRUE
		  AND (starts_at IS NULL OR starts_at <= $1)
		  AND (ends_at IS NULL OR ends_at >= $1)
	`, now)
	if err == nil {
		userRank := tierRank(currentTier)
		for rows.Next() {
			var minTier string
			var ppd, bonus int32
			if err := rows.Scan(&minTier, &ppd, &bonus); err == nil {
				if userRank >= tierRank(minTier) {
					if ppd > pointsPerDollar {
						pointsPerDollar = ppd
					}
					if bonus > bonusPercent {
						bonusPercent = bonus
					}
				}
			}
		}
		_ = rows.Close()
	}

	base := (totalCents / 100) * int64(pointsPerDollar)
	earned := base + (base*int64(bonusPercent))/100
	if earned <= 0 {
		return 0, nil
	}

	newPoints := currentPoints + earned
	newTier := currentTier
	if candidate := tierForPoints(newPoints); tierRank(candidate) > tierRank(currentTier) {
		newTier = candidate
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE users SET loyalty_points = $1, customer_tier = $2 WHERE id = $3
	`, newPoints, newTier, userID); err != nil {
		return 0, err
	}

	var orderPtr *int64
	if orderID > 0 {
		orderPtr = &orderID
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO loyalty_transactions (user_id, tx_type, points_delta, balance_after, order_id, reason, created_at)
		VALUES ($1, 'earn', $2, $3, $4, $5, $6)
	`, userID, earned, newPoints, orderPtr, fmt.Sprintf("Order payment (%dx, +%d%% tier bonus)", pointsPerDollar, bonusPercent), now); err != nil {
		return 0, err
	}

	return earned, nil
}

// RedeemLoyaltyPointsInput converts customer loyalty points into a store-credit GiftCard (100 pts = $1.00).
type RedeemLoyaltyPointsInput struct {
	Points int64 `json:"points"` // Must be a positive multiple of 100
}

// RedeemLoyaltyPointsOutput reports the newly issued store-credit GiftCard and remaining points.
type RedeemLoyaltyPointsOutput struct {
	GiftCardID       int64  `json:"gift_card_id"`
	GiftCardCode     string `json:"gift_card_code"`
	CreditCents      int64  `json:"credit_cents"`
	PointsRedeemed   int64  `json:"points_redeemed"`
	RemainingPoints  int64  `json:"remaining_points"`
}

// RedeemLoyaltyPointsOp atomically debits customer loyalty_points, writes a loyalty_transactions
// ledger row, and issues an active store-credit GiftCard with its initial gift_card_transactions row.
var RedeemLoyaltyPointsOp = operation.Operation[RedeemLoyaltyPointsInput, RedeemLoyaltyPointsOutput]{
	Name:       "loyalty.redeem_to_giftcard",
	Permission: PermLoyaltyRedeem,
	Audit: operation.AuditDetails{
		Model:  "loyalty.LoyaltyTransaction",
		Source: "loyalty",
	},
	Run: func(ctx context.Context, rawTx operation.Transaction, actor operation.Actor, in RedeemLoyaltyPointsInput) (RedeemLoyaltyPointsOutput, []operation.Effect, error) {
		var out RedeemLoyaltyPointsOutput
		tx, err := sqlTx(rawTx)
		if err != nil {
			return out, nil, err
		}
		uid := ActorUserID(actor)
		if uid <= 0 {
			return out, nil, operation.ErrDenied
		}
		if in.Points < 100 || in.Points%100 != 0 {
			return out, nil, fmt.Errorf("points must be a multiple of 100 (minimum 100)")
		}

		var currentPoints int64
		var email string
		err = tx.QueryRowContext(ctx, `SELECT loyalty_points, email FROM users WHERE id = $1 FOR UPDATE`, uid).Scan(&currentPoints, &email)
		if errors.Is(err, sql.ErrNoRows) {
			return out, nil, fmt.Errorf("user %d not found", uid)
		}
		if err != nil {
			return out, nil, err
		}
		if currentPoints < in.Points {
			return out, nil, fmt.Errorf("%w: insufficient loyalty points (balance=%d, requested=%d)", operation.ErrConflict, currentPoints, in.Points)
		}

		now := time.Now().UTC()
		newPoints := currentPoints - in.Points
		creditCents := in.Points // 100 points = 100 cents ($1.00)

		if _, err := tx.ExecContext(ctx, `UPDATE users SET loyalty_points = $1 WHERE id = $2`, newPoints, uid); err != nil {
			return out, nil, err
		}

		var b [4]byte
		_, _ = rand.Read(b[:])
		code := "LOY-" + strings.ToUpper(hex.EncodeToString(b[:]))

		var cardID int64
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO gift_cards (
				code, initial_balance_cents, balance_cents, currency, status,
				issued_to_user_id, recipient_email, note, metadata, created_at, updated_at
			) VALUES ($1, $2, $2, 'USD', 'active', $3, $4, 'Redeemed from loyalty points', '{"source":"loyalty_redemption"}'::jsonb, $5, $5)
			RETURNING id
		`, code, creditCents, uid, email, now).Scan(&cardID); err != nil {
			return out, nil, err
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO gift_card_transactions (
				gift_card_id, tx_type, amount_delta_cents, balance_after_cents, actor_id, reason, created_at
			) VALUES ($1, 'issue', $2, $2, $3, 'Loyalty points redemption', $4)
		`, cardID, creditCents, uid, now); err != nil {
			return out, nil, err
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO loyalty_transactions (user_id, tx_type, points_delta, balance_after, reason, created_at)
			VALUES ($1, 'redeem', $2, $3, $4, $5)
		`, uid, -in.Points, newPoints, "Converted to gift card "+code, now); err != nil {
			return out, nil, err
		}

		out = RedeemLoyaltyPointsOutput{
			GiftCardID:      cardID,
			GiftCardCode:    code,
			CreditCents:     creditCents,
			PointsRedeemed:  in.Points,
			RemainingPoints: newPoints,
		}
		effects := []operation.Effect{
			NewWebhookOutboxEffect("loyalty.points_redeemed", fmt.Sprintf("loyalty.redeemed:%d:%d", uid, cardID), map[string]any{
				"user_id":       uid,
				"gift_card_id":  cardID,
				"code":          code,
				"credit_cents":  creditCents,
				"points_spent":  in.Points,
			}),
		}
		return out, effects, nil
	},
}
