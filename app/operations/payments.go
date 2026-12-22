package operations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/gosaz-dev/gosaz/operation"
)

// CapturePaymentInput captures a pending payment for an order.
type CapturePaymentInput struct {
	OrderID           int64  `json:"order_id"`
	ProviderReference string `json:"provider_reference,omitempty"`
}

// CapturePaymentOutput summarizes the captured payment.
type CapturePaymentOutput struct {
	PaymentID     int64  `json:"payment_id"`
	OrderID       int64  `json:"order_id"`
	Status        string `json:"status"`
	OrderStatus   string `json:"order_status"`
	AmountCents   int64  `json:"amount_cents"`
	LoyaltyEarned int64  `json:"loyalty_earned"`
}

// CapturePaymentOp transitions a pending/authorized payment to captured, marks the order paid,
// and awards customer loyalty points.
var CapturePaymentOp = operation.Operation[CapturePaymentInput, CapturePaymentOutput]{
	Name:       "payments.capture",
	Permission: PermPaymentCapture,
	Audit: operation.AuditDetails{
		Model:  "payments.Payment",
		Source: "commerce",
	},
	Run: runCapturePayment,
}

func runCapturePayment(ctx context.Context, rawTx operation.Transaction, actor operation.Actor, in CapturePaymentInput) (CapturePaymentOutput, []operation.Effect, error) {
	var out CapturePaymentOutput
	tx, err := sqlTx(rawTx)
	if err != nil {
		return out, nil, err
	}
	now := time.Now().UTC()

	var orderUserID sql.NullInt64
	var orderStatus string
	var totalCents int64
	err = tx.QueryRowContext(ctx, `
		SELECT user_id, status, total_cents FROM orders WHERE id = $1 FOR UPDATE
	`, in.OrderID).Scan(&orderUserID, &orderStatus, &totalCents)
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
		return out, nil, fmt.Errorf("%w: order status %q cannot be paid", operation.ErrConflict, orderStatus)
	}

	var paymentID int64
	var paymentStatus string
	var amountCents int64
	err = tx.QueryRowContext(ctx, `
		SELECT id, status, amount_cents
		FROM payments
		WHERE order_id = $1 AND status IN ('pending', 'authorized')
		ORDER BY id DESC LIMIT 1
		FOR UPDATE
	`, in.OrderID).Scan(&paymentID, &paymentStatus, &amountCents)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil, fmt.Errorf("%w: no pending payment for order %d", operation.ErrConflict, in.OrderID)
	}
	if err != nil {
		return out, nil, err
	}

	ref := in.ProviderReference
	if ref == "" {
		ref = fmt.Sprintf("SIM-CAP-%d-%d", paymentID, now.Unix())
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE payments
		SET status = 'captured', provider_reference = $1, captured_at = $2, updated_at = $2
		WHERE id = $3
	`, ref, now, paymentID); err != nil {
		return out, nil, err
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE orders
		SET status = 'paid', payment_status = 'paid', updated_at = $1
		WHERE id = $2
	`, now, in.OrderID); err != nil {
		return out, nil, err
	}

	var earned int64
	if orderUserID.Valid && totalCents >= 100 {
		earned, err = awardLoyaltyInTx(ctx, tx, orderUserID.Int64, in.OrderID, totalCents, now)
		if err != nil {
			return out, nil, err
		}
	}

	out = CapturePaymentOutput{
		PaymentID:     paymentID,
		OrderID:       in.OrderID,
		Status:        "captured",
		OrderStatus:   "paid",
		AmountCents:   amountCents,
		LoyaltyEarned: earned,
	}
	effects := []operation.Effect{
		NewWebhookOutboxEffect("payment.captured", fmt.Sprintf("payment.captured:%d", paymentID), map[string]any{
			"payment_id":     paymentID,
			"order_id":       in.OrderID,
			"amount_cents":   amountCents,
			"loyalty_earned": earned,
		}),
	}
	return out, effects, nil
}

// CancelOrderInput cancels an order and releases reserved inventory.
type CancelOrderInput struct {
	OrderID int64  `json:"order_id"`
	Reason  string `json:"reason,omitempty"`
}

// CancelOrderOutput summarizes order cancellation.
type CancelOrderOutput struct {
	OrderID          int64  `json:"order_id"`
	Status           string `json:"status"`
	ReleasedUnits    int32  `json:"released_units"`
	RefundedPayment  bool   `json:"refunded_payment"`
}

// CancelOrderOp cancels an unshipped order, releases all active stock reservations,
// writes release movements, and voids/refunds any payment.
var CancelOrderOp = operation.Operation[CancelOrderInput, CancelOrderOutput]{
	Name:       "orders.cancel",
	Permission: PermOrderCancel,
	Audit: operation.AuditDetails{
		Model:  "orders.Order",
		Source: "commerce",
	},
	Run: runCancelOrder,
}

func runCancelOrder(ctx context.Context, rawTx operation.Transaction, actor operation.Actor, in CancelOrderInput) (CancelOrderOutput, []operation.Effect, error) {
	var out CancelOrderOutput
	tx, err := sqlTx(rawTx)
	if err != nil {
		return out, nil, err
	}
	now := time.Now().UTC()

	var orderNumber, orderStatus, paymentStatus string
	var orderUserID sql.NullInt64
	err = tx.QueryRowContext(ctx, `
		SELECT order_number, user_id, status, payment_status FROM orders WHERE id = $1 FOR UPDATE
	`, in.OrderID).Scan(&orderNumber, &orderUserID, &orderStatus, &paymentStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil, fmt.Errorf("order %d not found", in.OrderID)
	}
	if err != nil {
		return out, nil, err
	}
	if !IsStaffActor(actor) && (!orderUserID.Valid || orderUserID.Int64 != ActorUserID(actor)) {
		return out, nil, operation.ErrDenied
	}
	switch orderStatus {
	case "pending_payment", "paid", "processing":
	default:
		return out, nil, fmt.Errorf("%w: order in status %q cannot be cancelled", operation.ErrConflict, orderStatus)
	}

	// Release active reservations for this order.
	rows, err := tx.QueryContext(ctx, `
		SELECT id, stock_item_id, quantity
		FROM stock_reservations
		WHERE order_id = $1 AND status = 'active'
		ORDER BY stock_item_id ASC
		FOR UPDATE
	`, in.OrderID)
	if err != nil {
		return out, nil, err
	}
	type resRow struct {
		id, stockItemID int64
		qty             int32
	}
	var reservations []resRow
	for rows.Next() {
		var r resRow
		if err := rows.Scan(&r.id, &r.stockItemID, &r.qty); err != nil {
			_ = rows.Close()
			return out, nil, err
		}
		reservations = append(reservations, r)
	}
	if err := rows.Close(); err != nil {
		return out, nil, err
	}

	var actorIDPtr *int64
	if aid := ActorUserID(actor); aid > 0 {
		actorIDPtr = &aid
	}

	var releasedTotal int32
	for _, r := range reservations {
		var onHand, reserved int32
		var version int64
		if err := tx.QueryRowContext(ctx,
			`SELECT on_hand, reserved, version FROM stock_items WHERE id = $1 FOR UPDATE`,
			r.stockItemID,
		).Scan(&onHand, &reserved, &version); err != nil {
			return out, nil, err
		}
		newRes := reserved - r.qty
		if newRes < 0 {
			newRes = 0
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE stock_items SET reserved = $1, version = $2, updated_at = $3 WHERE id = $4`,
			newRes, version+1, now, r.stockItemID,
		); err != nil {
			return out, nil, err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE stock_reservations SET status = 'released', updated_at = $1 WHERE id = $2`,
			now, r.id,
		); err != nil {
			return out, nil, err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO stock_movements (
				stock_item_id, movement_type, quantity_delta, on_hand_after, reserved_after,
				reference_type, reference_id, reason, actor_id, created_at
			) VALUES ($1, 'release', $2, $3, $4, 'order', $5, $6, $7, $8)
		`, r.stockItemID, -r.qty, onHand, newRes, in.OrderID, "Cancelled "+orderNumber, actorIDPtr, now); err != nil {
			return out, nil, err
		}
		releasedTotal += r.qty
	}

	newPayStatus := "voided"
	refunded := false
	if paymentStatus == "paid" {
		newPayStatus = "refunded"
		refunded = true
		if _, err := tx.ExecContext(ctx, `
			UPDATE payments SET status = 'refunded', updated_at = $1
			WHERE order_id = $2 AND status = 'captured'
		`, now, in.OrderID); err != nil {
			return out, nil, err
		}
	} else {
		if _, err := tx.ExecContext(ctx, `
			UPDATE payments SET status = 'voided', updated_at = $1
			WHERE order_id = $2 AND status IN ('pending', 'authorized')
		`, now, in.OrderID); err != nil {
			return out, nil, err
		}
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE orders
		SET status = 'cancelled', payment_status = $1, cancelled_at = $2, updated_at = $2
		WHERE id = $3
	`, newPayStatus, now, in.OrderID); err != nil {
		return out, nil, err
	}

	out = CancelOrderOutput{
		OrderID:         in.OrderID,
		Status:          "cancelled",
		ReleasedUnits:   releasedTotal,
		RefundedPayment: refunded,
	}
	effects := []operation.Effect{
		NewWebhookOutboxEffect("order.cancelled", fmt.Sprintf("order.cancelled:%d", in.OrderID), map[string]any{
			"order_id":         in.OrderID,
			"order_number":     orderNumber,
			"released_units":   releasedTotal,
			"refunded_payment": refunded,
		}),
	}
	return out, effects, nil
}
