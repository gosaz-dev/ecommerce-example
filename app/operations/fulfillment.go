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

	"github.com/gosaz-dev/gosaz/operation"
)

// AdjustStockInput adjusts on-hand stock at a warehouse and writes a stock_movement row.
type AdjustStockInput struct {
	StockItemID  int64  `json:"stock_item_id"`
	Delta        int32  `json:"delta"`
	MovementType string `json:"movement_type"` // receive or adjust
	Reason       string `json:"reason"`
}

// AdjustStockOutput returns the updated stock counters.
type AdjustStockOutput struct {
	StockItemID int64 `json:"stock_item_id"`
	OnHand      int32 `json:"on_hand"`
	Reserved    int32 `json:"reserved"`
	Available   int32 `json:"available"`
}

// AdjustStockOp safely adjusts on_hand inventory under row lock and logs an immutable movement.
var AdjustStockOp = operation.Operation[AdjustStockInput, AdjustStockOutput]{
	Name:       "inventory.adjust",
	Permission: PermInventoryAdjust,
	Audit: operation.AuditDetails{
		Model:  "inventory.StockItem",
		Source: "commerce",
	},
	Run: func(ctx context.Context, rawTx operation.Transaction, actor operation.Actor, in AdjustStockInput) (AdjustStockOutput, []operation.Effect, error) {
		var out AdjustStockOutput
		tx, err := sqlTx(rawTx)
		if err != nil {
			return out, nil, err
		}
		if in.Delta == 0 {
			return out, nil, fmt.Errorf("delta must be non-zero")
		}
		mtype := in.MovementType
		if mtype == "" {
			if in.Delta > 0 {
				mtype = "receive"
			} else {
				mtype = "adjust"
			}
		}
		now := time.Now().UTC()

		var variantID int64
		var onHand, reserved int32
		var version int64
		err = tx.QueryRowContext(ctx,
			`SELECT variant_id, on_hand, reserved, version FROM stock_items WHERE id = $1 FOR UPDATE`,
			in.StockItemID,
		).Scan(&variantID, &onHand, &reserved, &version)
		if errors.Is(err, sql.ErrNoRows) {
			return out, nil, fmt.Errorf("stock_item %d not found", in.StockItemID)
		}
		if err != nil {
			return out, nil, err
		}
		newOnHand := onHand + in.Delta
		if newOnHand < reserved {
			return out, nil, fmt.Errorf("%w: on_hand (%d) cannot drop below reserved (%d)", operation.ErrConflict, newOnHand, reserved)
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE stock_items SET on_hand = $1, version = $2, updated_at = $3 WHERE id = $4`,
			newOnHand, version+1, now, in.StockItemID,
		); err != nil {
			return out, nil, err
		}

		var actorIDPtr *int64
		if aid := ActorUserID(actor); aid > 0 {
			actorIDPtr = &aid
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO stock_movements (
				stock_item_id, movement_type, quantity_delta, on_hand_after, reserved_after,
				reference_type, reference_id, reason, actor_id, created_at
			) VALUES ($1, $2, $3, $4, $5, 'stock_item', $1, $6, $7, $8)
		`, in.StockItemID, mtype, in.Delta, newOnHand, reserved, in.Reason, actorIDPtr, now); err != nil {
			return out, nil, err
		}

		out = AdjustStockOutput{
			StockItemID: in.StockItemID,
			OnHand:      newOnHand,
			Reserved:    reserved,
			Available:   newOnHand - reserved,
		}
		var effects []operation.Effect
		if in.Delta > 0 {
			effects = append(effects, NewBackInStockNotifyEffect(variantID))
		}
		return out, effects, nil
	},
}

// ShipmentLineInput specifies an order item and quantity to ship.
type ShipmentLineInput struct {
	OrderItemID int64 `json:"order_item_id"`
	Quantity    int32 `json:"quantity"`
}

// CreateShipmentInput dispatches a shipment from a warehouse for a paid order.
type CreateShipmentInput struct {
	OrderID        int64               `json:"order_id"`
	WarehouseID    int64               `json:"warehouse_id"`
	Carrier        string              `json:"carrier"`
	TrackingNumber string              `json:"tracking_number,omitempty"`
	Items          []ShipmentLineInput `json:"items"`
}

// CreateShipmentOutput summarizes the dispatched shipment.
type CreateShipmentOutput struct {
	ShipmentID        int64  `json:"shipment_id"`
	OrderID           int64  `json:"order_id"`
	OrderStatus       string `json:"order_status"`
	FulfillmentStatus string `json:"fulfillment_status"`
}

// CreateShipmentOp packs & ships order items from a warehouse, commits reserved stock,
// and updates order fulfillment status.
var CreateShipmentOp = operation.Operation[CreateShipmentInput, CreateShipmentOutput]{
	Name:       "fulfillment.ship",
	Permission: PermFulfillmentShip,
	Audit: operation.AuditDetails{
		Model:  "fulfillment.Shipment",
		Source: "commerce",
	},
	Run: runCreateShipment,
}

func runCreateShipment(ctx context.Context, rawTx operation.Transaction, actor operation.Actor, in CreateShipmentInput) (CreateShipmentOutput, []operation.Effect, error) {
	var out CreateShipmentOutput
	tx, err := sqlTx(rawTx)
	if err != nil {
		return out, nil, err
	}
	if len(in.Items) == 0 {
		return out, nil, fmt.Errorf("shipment requires at least one item")
	}
	now := time.Now().UTC()

	var orderStatus string
	err = tx.QueryRowContext(ctx, `SELECT status FROM orders WHERE id = $1 FOR UPDATE`, in.OrderID).Scan(&orderStatus)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil, fmt.Errorf("order %d not found", in.OrderID)
	}
	if err != nil {
		return out, nil, err
	}
	switch orderStatus {
	case "paid", "processing", "partially_shipped":
	default:
		return out, nil, fmt.Errorf("%w: order status %q cannot be shipped", operation.ErrConflict, orderStatus)
	}

	carrier := strings.TrimSpace(in.Carrier)
	if carrier == "" {
		carrier = "UPS"
	}
	tracking := strings.TrimSpace(in.TrackingNumber)
	if tracking == "" {
		var b [4]byte
		_, _ = rand.Read(b[:])
		tracking = "TRK-" + strings.ToUpper(hex.EncodeToString(b[:]))
	}

	var shipmentID int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO shipments (order_id, warehouse_id, carrier, tracking_number, status, shipped_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'shipped', $5, $5, $5)
		RETURNING id
	`, in.OrderID, in.WarehouseID, carrier, tracking, now).Scan(&shipmentID)
	if err != nil {
		return out, nil, fmt.Errorf("insert shipment: %w", err)
	}

	var actorIDPtr *int64
	if aid := ActorUserID(actor); aid > 0 {
		actorIDPtr = &aid
	}

	for _, li := range in.Items {
		if li.Quantity <= 0 {
			return out, nil, fmt.Errorf("shipment quantity must be positive")
		}
		var variantID sql.NullInt64
		var orderedQty, fulfilledQty int32
		err := tx.QueryRowContext(ctx, `
			SELECT variant_id, quantity, fulfilled_quantity
			FROM order_items WHERE id = $1 AND order_id = $2 FOR UPDATE
		`, li.OrderItemID, in.OrderID).Scan(&variantID, &orderedQty, &fulfilledQty)
		if errors.Is(err, sql.ErrNoRows) {
			return out, nil, fmt.Errorf("order item %d not found on order %d", li.OrderItemID, in.OrderID)
		}
		if err != nil {
			return out, nil, err
		}
		if fulfilledQty+li.Quantity > orderedQty {
			return out, nil, fmt.Errorf("%w: cannot ship %d units of order_item %d (remaining %d)",
				operation.ErrConflict, li.Quantity, li.OrderItemID, orderedQty-fulfilledQty)
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO shipment_items (shipment_id, order_item_id, quantity, created_at)
			VALUES ($1, $2, $3, $4)
		`, shipmentID, li.OrderItemID, li.Quantity, now); err != nil {
			return out, nil, err
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE order_items SET fulfilled_quantity = fulfilled_quantity + $1, updated_at = $2 WHERE id = $3
		`, li.Quantity, now, li.OrderItemID); err != nil {
			return out, nil, err
		}

		// Commit warehouse stock (decrement on_hand and reserved).
		if variantID.Valid {
			var siID int64
			var onHand, reserved int32
			var version int64
			err := tx.QueryRowContext(ctx, `
				SELECT id, on_hand, reserved, version
				FROM stock_items
				WHERE warehouse_id = $1 AND variant_id = $2
				FOR UPDATE
			`, in.WarehouseID, variantID.Int64).Scan(&siID, &onHand, &reserved, &version)
			if err == nil {
				newOnHand := onHand - li.Quantity
				newRes := reserved - li.Quantity
				if newRes < 0 {
					newRes = 0
				}
				if newOnHand < newRes {
					return out, nil, fmt.Errorf("%w: warehouse %d lacks stock for variant %d", operation.ErrConflict, in.WarehouseID, variantID.Int64)
				}
				if _, err := tx.ExecContext(ctx, `
					UPDATE stock_items SET on_hand = $1, reserved = $2, version = $3, updated_at = $4 WHERE id = $5
				`, newOnHand, newRes, version+1, now, siID); err != nil {
					return out, nil, err
				}
				_, _ = tx.ExecContext(ctx, `
					UPDATE stock_reservations SET status = 'committed', updated_at = $1
					WHERE order_id = $2 AND stock_item_id = $3 AND status = 'active'
				`, now, in.OrderID, siID)
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO stock_movements (
						stock_item_id, movement_type, quantity_delta, on_hand_after, reserved_after,
						reference_type, reference_id, reason, actor_id, created_at
					) VALUES ($1, 'commit', $2, $3, $4, 'shipment', $5, 'Dispatched shipment', $6, $7)
				`, siID, -li.Quantity, newOnHand, newRes, shipmentID, actorIDPtr, now); err != nil {
					return out, nil, err
				}
			}
		}
	}

	// Recompute order fulfillment status.
	var unfulfilledCount int
	if err := tx.QueryRowContext(ctx, `
		SELECT count(*) FROM order_items WHERE order_id = $1 AND fulfilled_quantity < quantity
	`, in.OrderID).Scan(&unfulfilledCount); err != nil {
		return out, nil, err
	}
	newFulfillment := "fulfilled"
	newOrderStatus := "shipped"
	if unfulfilledCount > 0 {
		newFulfillment = "partially_fulfilled"
		newOrderStatus = "partially_shipped"
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE orders SET status = $1, fulfillment_status = $2, updated_at = $3 WHERE id = $4
	`, newOrderStatus, newFulfillment, now, in.OrderID); err != nil {
		return out, nil, err
	}

	out = CreateShipmentOutput{
		ShipmentID:        shipmentID,
		OrderID:           in.OrderID,
		OrderStatus:       newOrderStatus,
		FulfillmentStatus: newFulfillment,
	}
	return out, nil, nil
}

// MarkShipmentDeliveredInput marks a shipment delivered.
type MarkShipmentDeliveredInput struct {
	ShipmentID int64 `json:"shipment_id"`
}

// MarkShipmentDeliveredOp marks a shipment delivered and advances the order to delivered
// when all shipments are delivered and all items are fulfilled.
var MarkShipmentDeliveredOp = operation.Operation[MarkShipmentDeliveredInput, CreateShipmentOutput]{
	Name:       "fulfillment.deliver",
	Permission: PermFulfillmentDeliver,
	Audit: operation.AuditDetails{
		Model:  "fulfillment.Shipment",
		Source: "commerce",
	},
	Run: func(ctx context.Context, rawTx operation.Transaction, _ operation.Actor, in MarkShipmentDeliveredInput) (CreateShipmentOutput, []operation.Effect, error) {
		var out CreateShipmentOutput
		tx, err := sqlTx(rawTx)
		if err != nil {
			return out, nil, err
		}
		now := time.Now().UTC()

		var orderID int64
		var shipStatus string
		err = tx.QueryRowContext(ctx, `SELECT order_id, status FROM shipments WHERE id = $1 FOR UPDATE`, in.ShipmentID).Scan(&orderID, &shipStatus)
		if errors.Is(err, sql.ErrNoRows) {
			return out, nil, fmt.Errorf("shipment %d not found", in.ShipmentID)
		}
		if err != nil {
			return out, nil, err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE shipments SET status = 'delivered', delivered_at = $1, updated_at = $1 WHERE id = $2
		`, now, in.ShipmentID); err != nil {
			return out, nil, err
		}

		var pendingShipments, unfulfilledItems int
		_ = tx.QueryRowContext(ctx, `SELECT count(*) FROM shipments WHERE order_id = $1 AND status <> 'delivered'`, orderID).Scan(&pendingShipments)
		_ = tx.QueryRowContext(ctx, `SELECT count(*) FROM order_items WHERE order_id = $1 AND fulfilled_quantity < quantity`, orderID).Scan(&unfulfilledItems)

		orderStatus := "shipped"
		if pendingShipments == 0 && unfulfilledItems == 0 {
			orderStatus = "delivered"
			if _, err := tx.ExecContext(ctx, `UPDATE orders SET status = 'delivered', updated_at = $1 WHERE id = $2`, now, orderID); err != nil {
				return out, nil, err
			}
		}

		out = CreateShipmentOutput{
			ShipmentID:        in.ShipmentID,
			OrderID:           orderID,
			OrderStatus:       orderStatus,
			FulfillmentStatus: "fulfilled",
		}
		return out, nil, nil
	},
}

// ReturnLineInput specifies an order item to return.
type ReturnLineInput struct {
	OrderItemID int64  `json:"order_item_id"`
	Quantity    int32  `json:"quantity"`
	Condition   string `json:"condition,omitempty"`
}

// RequestReturnInput opens an RMA for a delivered order.
type RequestReturnInput struct {
	OrderID       int64             `json:"order_id"`
	Reason        string            `json:"reason"`
	CustomerNotes string            `json:"customer_notes,omitempty"`
	Items         []ReturnLineInput `json:"items"`
}

// RequestReturnOutput summarizes the created RMA.
type RequestReturnOutput struct {
	ReturnRequestID int64  `json:"return_request_id"`
	RMANumber       string `json:"rma_number"`
	Status          string `json:"status"`
}

// RequestReturnOp creates a customer return request (RMA) for delivered order items.
var RequestReturnOp = operation.Operation[RequestReturnInput, RequestReturnOutput]{
	Name:       "returns.request",
	Permission: PermReturnRequest,
	Audit: operation.AuditDetails{
		Model:  "fulfillment.ReturnRequest",
		Source: "commerce",
	},
	Run: func(ctx context.Context, rawTx operation.Transaction, actor operation.Actor, in RequestReturnInput) (RequestReturnOutput, []operation.Effect, error) {
		var out RequestReturnOutput
		tx, err := sqlTx(rawTx)
		if err != nil {
			return out, nil, err
		}
		if len(in.Items) == 0 {
			return out, nil, fmt.Errorf("return request requires at least one item")
		}
		now := time.Now().UTC()

		var orderUserID sql.NullInt64
		var orderStatus string
		err = tx.QueryRowContext(ctx, `SELECT user_id, status FROM orders WHERE id = $1 FOR UPDATE`, in.OrderID).Scan(&orderUserID, &orderStatus)
		if errors.Is(err, sql.ErrNoRows) {
			return out, nil, fmt.Errorf("order %d not found", in.OrderID)
		}
		if err != nil {
			return out, nil, err
		}
		if !IsStaffActor(actor) && (!orderUserID.Valid || orderUserID.Int64 != ActorUserID(actor)) {
			return out, nil, operation.ErrDenied
		}
		if orderStatus != "delivered" && orderStatus != "completed" {
			return out, nil, fmt.Errorf("%w: returns are only allowed for delivered orders (current: %s)", operation.ErrConflict, orderStatus)
		}

		var b [3]byte
		_, _ = rand.Read(b[:])
		rmaNumber := fmt.Sprintf("RMA-%d-%s", now.Year(), strings.ToUpper(hex.EncodeToString(b[:])))

		var userIDPtr *int64
		if orderUserID.Valid {
			v := orderUserID.Int64
			userIDPtr = &v
		}
		var notesPtr *string
		if s := strings.TrimSpace(in.CustomerNotes); s != "" {
			notesPtr = &s
		}

		var rmaID int64
		err = tx.QueryRowContext(ctx, `
			INSERT INTO return_requests (rma_number, order_id, user_id, status, reason, customer_notes, created_at, updated_at)
			VALUES ($1, $2, $3, 'requested', $4, $5, $6, $6)
			RETURNING id
		`, rmaNumber, in.OrderID, userIDPtr, in.Reason, notesPtr, now).Scan(&rmaID)
		if err != nil {
			return out, nil, err
		}

		for _, li := range in.Items {
			cond := li.Condition
			if cond == "" {
				cond = "unopened"
			}
			var qty, refundedQty int32
			if err := tx.QueryRowContext(ctx, `
				SELECT quantity, refunded_quantity FROM order_items WHERE id = $1 AND order_id = $2 FOR UPDATE
			`, li.OrderItemID, in.OrderID).Scan(&qty, &refundedQty); err != nil {
				return out, nil, err
			}
			if li.Quantity <= 0 || refundedQty+li.Quantity > qty {
				return out, nil, fmt.Errorf("%w: invalid return quantity for order_item %d", operation.ErrConflict, li.OrderItemID)
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO return_items (return_request_id, order_item_id, quantity, condition, created_at)
				VALUES ($1, $2, $3, $4, $5)
			`, rmaID, li.OrderItemID, li.Quantity, cond, now); err != nil {
				return out, nil, err
			}
		}

		out = RequestReturnOutput{
			ReturnRequestID: rmaID,
			RMANumber:       rmaNumber,
			Status:          "requested",
		}
		return out, nil, nil
	},
}

// ProcessReturnInput approves, restocks, and refunds a customer RMA.
type ProcessReturnInput struct {
	ReturnRequestID    int64 `json:"return_request_id"`
	RestockWarehouseID int64 `json:"restock_warehouse_id,omitempty"`
}

// ProcessReturnOutput summarizes the refunded RMA.
type ProcessReturnOutput struct {
	ReturnRequestID int64  `json:"return_request_id"`
	RefundID        int64  `json:"refund_id"`
	RefundCents     int64  `json:"refund_cents"`
	Status          string `json:"status"`
}

// ProcessReturnOp receives an RMA, optionally restocks unopened items into a warehouse,
// creates a succeeded Refund against the order's captured payment, and updates order_items & order status.
var ProcessReturnOp = operation.Operation[ProcessReturnInput, ProcessReturnOutput]{
	Name:       "returns.process",
	Permission: PermReturnProcess,
	Audit: operation.AuditDetails{
		Model:  "fulfillment.ReturnRequest",
		Source: "commerce",
	},
	Run: func(ctx context.Context, rawTx operation.Transaction, actor operation.Actor, in ProcessReturnInput) (ProcessReturnOutput, []operation.Effect, error) {
		var out ProcessReturnOutput
		tx, err := sqlTx(rawTx)
		if err != nil {
			return out, nil, err
		}
		now := time.Now().UTC()

		var orderID int64
		var rmaStatus, reason string
		err = tx.QueryRowContext(ctx, `
			SELECT order_id, status, reason FROM return_requests WHERE id = $1 FOR UPDATE
		`, in.ReturnRequestID).Scan(&orderID, &rmaStatus, &reason)
		if errors.Is(err, sql.ErrNoRows) {
			return out, nil, fmt.Errorf("return request %d not found", in.ReturnRequestID)
		}
		if err != nil {
			return out, nil, err
		}
		if rmaStatus != "requested" && rmaStatus != "approved" && rmaStatus != "received" {
			return out, nil, fmt.Errorf("%w: return request status %q cannot be processed", operation.ErrConflict, rmaStatus)
		}

		rows, err := tx.QueryContext(ctx, `
			SELECT ri.order_item_id, ri.quantity, ri.condition, oi.variant_id, oi.unit_price_cents
			FROM return_items ri
			JOIN order_items oi ON oi.id = ri.order_item_id
			WHERE ri.return_request_id = $1
		`, in.ReturnRequestID)
		if err != nil {
			return out, nil, err
		}
		type itemRow struct {
			orderItemID int64
			qty         int32
			cond        string
			variantID   sql.NullInt64
			unitPrice   int64
		}
		var items []itemRow
		for rows.Next() {
			var r itemRow
			if err := rows.Scan(&r.orderItemID, &r.qty, &r.cond, &r.variantID, &r.unitPrice); err != nil {
				_ = rows.Close()
				return out, nil, err
			}
			items = append(items, r)
		}
		if err := rows.Close(); err != nil {
			return out, nil, err
		}

		var actorIDPtr *int64
		if aid := ActorUserID(actor); aid > 0 {
			actorIDPtr = &aid
		}

		var refundCents int64
		for _, it := range items {
			refundCents += it.unitPrice * int64(it.qty)
			if _, err := tx.ExecContext(ctx, `
				UPDATE order_items SET refunded_quantity = refunded_quantity + $1, updated_at = $2 WHERE id = $3
			`, it.qty, now, it.orderItemID); err != nil {
				return out, nil, err
			}
			if in.RestockWarehouseID > 0 && it.variantID.Valid && it.cond != "damaged" {
				var siID int64
				var onHand, reserved int32
				var version int64
				err := tx.QueryRowContext(ctx, `
					SELECT id, on_hand, reserved, version
					FROM stock_items WHERE warehouse_id = $1 AND variant_id = $2 FOR UPDATE
				`, in.RestockWarehouseID, it.variantID.Int64).Scan(&siID, &onHand, &reserved, &version)
				if err == nil {
					newOnHand := onHand + it.qty
					_, _ = tx.ExecContext(ctx, `
						UPDATE stock_items SET on_hand = $1, version = $2, updated_at = $3 WHERE id = $4
					`, newOnHand, version+1, now, siID)
					_, _ = tx.ExecContext(ctx, `
						INSERT INTO stock_movements (
							stock_item_id, movement_type, quantity_delta, on_hand_after, reserved_after,
							reference_type, reference_id, reason, actor_id, created_at
						) VALUES ($1, 'return_restock', $2, $3, $4, 'return_request', $5, 'Restocked returned item', $6, $7)
					`, siID, it.qty, newOnHand, reserved, in.ReturnRequestID, actorIDPtr, now)
				}
			}
		}

		var paymentID int64
		var currency string
		err = tx.QueryRowContext(ctx, `
			SELECT id, currency FROM payments WHERE order_id = $1 AND status = 'captured' ORDER BY id DESC LIMIT 1 FOR UPDATE
		`, orderID).Scan(&paymentID, &currency)
		if err != nil {
			return out, nil, fmt.Errorf("%w: no captured payment found for order %d", operation.ErrConflict, orderID)
		}

		var refundID int64
		err = tx.QueryRowContext(ctx, `
			INSERT INTO refunds (payment_id, order_id, amount_cents, currency, reason, status, provider_reference, created_by_id, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, 'succeeded', $6, $7, $8, $8)
			RETURNING id
		`, paymentID, orderID, refundCents, currency, reason, fmt.Sprintf("SIM-REF-%d", now.Unix()), actorIDPtr, now).Scan(&refundID)
		if err != nil {
			return out, nil, err
		}

		var restockPtr *int64
		if in.RestockWarehouseID > 0 {
			v := in.RestockWarehouseID
			restockPtr = &v
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE return_requests SET status = 'refunded', refund_id = $1, restock_warehouse_id = $2, updated_at = $3 WHERE id = $4
		`, refundID, restockPtr, now, in.ReturnRequestID); err != nil {
			return out, nil, err
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE orders SET status = 'refunded', payment_status = 'refunded', fulfillment_status = 'returned', updated_at = $1 WHERE id = $2
		`, now, orderID); err != nil {
			return out, nil, err
		}

		out = ProcessReturnOutput{
			ReturnRequestID: in.ReturnRequestID,
			RefundID:        refundID,
			RefundCents:     refundCents,
			Status:          "refunded",
		}
		effects := []operation.Effect{
			NewWebhookOutboxEffect("return.refunded", fmt.Sprintf("return.refunded:%d", in.ReturnRequestID), map[string]any{
				"return_request_id": in.ReturnRequestID,
				"order_id":          orderID,
				"refund_id":         refundID,
				"refund_cents":      refundCents,
			}),
		}
		return out, effects, nil
	},
}
