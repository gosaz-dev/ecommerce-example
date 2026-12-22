package operations

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gosaz-dev/gosaz/operation"
)

// PurchaseOrderLineInput specifies a SKU replenishment line on a supplier PO.
type PurchaseOrderLineInput struct {
	VariantID       int64 `json:"variant_id"`
	QuantityOrdered int32 `json:"quantity_ordered"`
	UnitCostCents   int64 `json:"unit_cost_cents"`
}

// CreatePurchaseOrderInput creates an inbound replenishment purchase order.
type CreatePurchaseOrderInput struct {
	SupplierID             int64                    `json:"supplier_id"`
	DestinationWarehouseID int64                    `json:"destination_warehouse_id"`
	ExpectedInDays         int                      `json:"expected_in_days,omitempty"`
	Notes                  string                   `json:"notes,omitempty"`
	Items                  []PurchaseOrderLineInput `json:"items"`
}

// CreatePurchaseOrderOutput summarizes the created PO.
type CreatePurchaseOrderOutput struct {
	PurchaseOrderID int64  `json:"purchase_order_id"`
	PONumber        string `json:"po_number"`
	Status          string `json:"status"`
	TotalCostCents  int64  `json:"total_cost_cents"`
}

// CreatePurchaseOrderOp atomically creates a PurchaseOrder and its PurchaseOrderItems.
var CreatePurchaseOrderOp = operation.Operation[CreatePurchaseOrderInput, CreatePurchaseOrderOutput]{
	Name:       "procurement.po.create",
	Permission: PermProcurementCreatePO,
	Audit: operation.AuditDetails{
		Model:  "suppliers.PurchaseOrder",
		Source: "procurement",
	},
	Run: func(ctx context.Context, rawTx operation.Transaction, actor operation.Actor, in CreatePurchaseOrderInput) (CreatePurchaseOrderOutput, []operation.Effect, error) {
		var out CreatePurchaseOrderOutput
		tx, err := sqlTx(rawTx)
		if err != nil {
			return out, nil, err
		}
		if in.SupplierID <= 0 || in.DestinationWarehouseID <= 0 || len(in.Items) == 0 {
			return out, nil, fmt.Errorf("supplier_id, destination_warehouse_id, and items are required")
		}
		var leadDays int
		var currency string
		if err := tx.QueryRowContext(ctx, `SELECT lead_time_days, currency FROM suppliers WHERE id = $1 AND status = 'active'`, in.SupplierID).Scan(&leadDays, &currency); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return out, nil, fmt.Errorf("active supplier %d not found", in.SupplierID)
			}
			return out, nil, err
		}

		var totalCost int64
		for _, li := range in.Items {
			if li.VariantID <= 0 || li.QuantityOrdered <= 0 || li.UnitCostCents < 0 {
				return out, nil, fmt.Errorf("invalid PO line item variant=%d qty=%d cost=%d", li.VariantID, li.QuantityOrdered, li.UnitCostCents)
			}
			totalCost += li.UnitCostCents * int64(li.QuantityOrdered)
		}

		now := time.Now().UTC()
		days := in.ExpectedInDays
		if days <= 0 {
			days = leadDays
		}
		if days <= 0 {
			days = 14
		}
		expectedAt := now.Add(time.Duration(days) * 24 * time.Hour)

		var seq int64
		_ = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) + 1 FROM purchase_orders`).Scan(&seq)
		poNumber := formatPONumber(seq, now.Year())

		var actorIDPtr *int64
		if aid := ActorUserID(actor); aid > 0 {
			actorIDPtr = &aid
		}

		var poID int64
		err = tx.QueryRowContext(ctx, `
			INSERT INTO purchase_orders (
				po_number, supplier_id, destination_warehouse_id, status, total_cost_cents,
				currency, expected_at, notes, created_by_id, created_at, updated_at
			) VALUES ($1, $2, $3, 'submitted', $4, $5, $6, NULLIF($7, ''), $8, $9, $9)
			RETURNING id
		`, poNumber, in.SupplierID, in.DestinationWarehouseID, totalCost, currency, expectedAt, strings.TrimSpace(in.Notes), actorIDPtr, now).Scan(&poID)
		if err != nil {
			return out, nil, fmt.Errorf("insert purchase_order: %w", err)
		}

		for _, li := range in.Items {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO purchase_order_items (
					purchase_order_id, variant_id, quantity_ordered, quantity_received, unit_cost_cents, created_at, updated_at
				) VALUES ($1, $2, $3, 0, $4, $5, $5)
			`, poID, li.VariantID, li.QuantityOrdered, li.UnitCostCents, now); err != nil {
				return out, nil, fmt.Errorf("insert purchase_order_item: %w", err)
			}
		}

		out = CreatePurchaseOrderOutput{
			PurchaseOrderID: poID,
			PONumber:        poNumber,
			Status:          "submitted",
			TotalCostCents:  totalCost,
		}
		effects := []operation.Effect{
			NewWebhookOutboxEffect("procurement.po.created", fmt.Sprintf("procurement.po.created:%d", poID), map[string]any{
				"purchase_order_id": poID,
				"po_number":         poNumber,
				"total_cost_cents":  totalCost,
			}),
		}
		return out, effects, nil
	},
}

// ReceivePurchaseOrderInput receives all remaining (or specified) units on a PurchaseOrder.
type ReceivePurchaseOrderInput struct {
	PurchaseOrderID int64 `json:"purchase_order_id"`
}

// ReceivePurchaseOrderOutput summarizes received warehouse replenishment units.
type ReceivePurchaseOrderOutput struct {
	PurchaseOrderID int64  `json:"purchase_order_id"`
	PONumber        string `json:"po_number"`
	Status          string `json:"status"`
	UnitsReceived   int32  `json:"units_received"`
}

// ReceivePurchaseOrderOp atomically receives all pending PO lines into destination warehouse
// stock_items, writes receive stock_movements, and triggers post-commit BackInStock alerts.
var ReceivePurchaseOrderOp = operation.Operation[ReceivePurchaseOrderInput, ReceivePurchaseOrderOutput]{
	Name:       "procurement.po.receive",
	Permission: PermProcurementReceivePO,
	Audit: operation.AuditDetails{
		Model:  "suppliers.PurchaseOrder",
		Source: "procurement",
	},
	Run: func(ctx context.Context, rawTx operation.Transaction, actor operation.Actor, in ReceivePurchaseOrderInput) (ReceivePurchaseOrderOutput, []operation.Effect, error) {
		var out ReceivePurchaseOrderOutput
		tx, err := sqlTx(rawTx)
		if err != nil {
			return out, nil, err
		}
		now := time.Now().UTC()

		var poNumber, status string
		var whID int64
		err = tx.QueryRowContext(ctx, `
			SELECT po_number, status, destination_warehouse_id
			FROM purchase_orders WHERE id = $1 FOR UPDATE
		`, in.PurchaseOrderID).Scan(&poNumber, &status, &whID)
		if errors.Is(err, sql.ErrNoRows) {
			return out, nil, fmt.Errorf("purchase order %d not found", in.PurchaseOrderID)
		}
		if err != nil {
			return out, nil, err
		}
		if status != "submitted" && status != "partially_received" {
			return out, nil, fmt.Errorf("%w: purchase order %s in status %q cannot be received", operation.ErrConflict, poNumber, status)
		}

		rows, err := tx.QueryContext(ctx, `
			SELECT id, variant_id, quantity_ordered, quantity_received
			FROM purchase_order_items
			WHERE purchase_order_id = $1
			ORDER BY variant_id ASC
			FOR UPDATE
		`, in.PurchaseOrderID)
		if err != nil {
			return out, nil, err
		}
		type poLine struct {
			id, variantID int64
			ordered, rec  int32
		}
		var lines []poLine
		for rows.Next() {
			var l poLine
			if err := rows.Scan(&l.id, &l.variantID, &l.ordered, &l.rec); err != nil {
				_ = rows.Close()
				return out, nil, err
			}
			lines = append(lines, l)
		}
		if err := rows.Close(); err != nil {
			return out, nil, err
		}

		var actorIDPtr *int64
		if aid := ActorUserID(actor); aid > 0 {
			actorIDPtr = &aid
		}

		var totalReceived int32
		var effects []operation.Effect
		for _, l := range lines {
			delta := l.ordered - l.rec
			if delta <= 0 {
				continue
			}

			var stockItemID int64
			var onHand, reserved int32
			var version int64
			err := tx.QueryRowContext(ctx, `
				SELECT id, on_hand, reserved, version
				FROM stock_items
				WHERE warehouse_id = $1 AND variant_id = $2
				FOR UPDATE
			`, whID, l.variantID).Scan(&stockItemID, &onHand, &reserved, &version)
			if errors.Is(err, sql.ErrNoRows) {
				err = tx.QueryRowContext(ctx, `
					INSERT INTO stock_items (warehouse_id, variant_id, on_hand, reserved, safety_stock, version, created_at, updated_at)
					VALUES ($1, $2, $3, 0, 5, 1, $4, $4)
					RETURNING id
				`, whID, l.variantID, delta, now).Scan(&stockItemID)
				if err != nil {
					return out, nil, err
				}
				onHand = delta
				reserved = 0
			} else if err != nil {
				return out, nil, err
			} else {
				onHand += delta
				if _, err := tx.ExecContext(ctx, `
					UPDATE stock_items SET on_hand = $1, version = $2, updated_at = $3 WHERE id = $4
				`, onHand, version+1, now, stockItemID); err != nil {
					return out, nil, err
				}
			}

			if _, err := tx.ExecContext(ctx, `
				INSERT INTO stock_movements (
					stock_item_id, movement_type, quantity_delta, on_hand_after, reserved_after,
					reference_type, reference_id, reason, actor_id, created_at
				) VALUES ($1, 'receive', $2, $3, $4, 'purchase_order', $5, $6, $7, $8)
			`, stockItemID, delta, onHand, reserved, in.PurchaseOrderID, "Received "+poNumber, actorIDPtr, now); err != nil {
				return out, nil, err
			}

			if _, err := tx.ExecContext(ctx, `
				UPDATE purchase_order_items SET quantity_received = $1, updated_at = $2 WHERE id = $3
			`, l.ordered, now, l.id); err != nil {
				return out, nil, err
			}

			totalReceived += delta
			effects = append(effects, NewBackInStockNotifyEffect(l.variantID))
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE purchase_orders SET status = 'received', received_at = $1, updated_at = $1 WHERE id = $2
		`, now, in.PurchaseOrderID); err != nil {
			return out, nil, err
		}

		out = ReceivePurchaseOrderOutput{
			PurchaseOrderID: in.PurchaseOrderID,
			PONumber:        poNumber,
			Status:          "received",
			UnitsReceived:   totalReceived,
		}
		effects = append(effects, NewWebhookOutboxEffect("procurement.po.received", fmt.Sprintf("procurement.po.received:%d", in.PurchaseOrderID), map[string]any{
			"purchase_order_id": in.PurchaseOrderID,
			"po_number":         poNumber,
			"units_received":    totalReceived,
		}))
		return out, effects, nil
	},
}

// DispatchStockTransferInput moves sellable units out of a source warehouse into transit.
type DispatchStockTransferInput struct {
	FromWarehouseID int64  `json:"from_warehouse_id"`
	ToWarehouseID   int64  `json:"to_warehouse_id"`
	VariantID       int64  `json:"variant_id"`
	Quantity        int32  `json:"quantity"`
	Notes           string `json:"notes,omitempty"`
}

// DispatchStockTransferOutput summarizes the dispatched transfer.
type DispatchStockTransferOutput struct {
	TransferID     int64  `json:"transfer_id"`
	TransferNumber string `json:"transfer_number"`
	Status         string `json:"status"`
}

// DispatchStockTransferOp decrements source warehouse stock and opens an in_transit StockTransfer.
var DispatchStockTransferOp = operation.Operation[DispatchStockTransferInput, DispatchStockTransferOutput]{
	Name:       "inventory.transfer.dispatch",
	Permission: PermInventoryTransfer,
	Audit: operation.AuditDetails{
		Model:  "suppliers.StockTransfer",
		Source: "inventory",
	},
	Run: func(ctx context.Context, rawTx operation.Transaction, actor operation.Actor, in DispatchStockTransferInput) (DispatchStockTransferOutput, []operation.Effect, error) {
		var out DispatchStockTransferOutput
		tx, err := sqlTx(rawTx)
		if err != nil {
			return out, nil, err
		}
		if in.FromWarehouseID <= 0 || in.ToWarehouseID <= 0 || in.FromWarehouseID == in.ToWarehouseID || in.VariantID <= 0 || in.Quantity <= 0 {
			return out, nil, fmt.Errorf("distinct warehouses, valid variant_id, and positive quantity are required")
		}
		now := time.Now().UTC()

		var stockItemID int64
		var onHand, reserved int32
		var version int64
		err = tx.QueryRowContext(ctx, `
			SELECT id, on_hand, reserved, version
			FROM stock_items
			WHERE warehouse_id = $1 AND variant_id = $2
			FOR UPDATE
		`, in.FromWarehouseID, in.VariantID).Scan(&stockItemID, &onHand, &reserved, &version)
		if errors.Is(err, sql.ErrNoRows) {
			return out, nil, fmt.Errorf("%w: source warehouse has no stock item for variant %d", operation.ErrConflict, in.VariantID)
		}
		if err != nil {
			return out, nil, err
		}
		if onHand-reserved < in.Quantity {
			return out, nil, fmt.Errorf("%w: insufficient unreserved stock at source warehouse (avail=%d, need=%d)", operation.ErrConflict, onHand-reserved, in.Quantity)
		}

		newOnHand := onHand - in.Quantity
		if _, err := tx.ExecContext(ctx, `
			UPDATE stock_items SET on_hand = $1, version = $2, updated_at = $3 WHERE id = $4
		`, newOnHand, version+1, now, stockItemID); err != nil {
			return out, nil, err
		}

		var seq int64
		_ = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) + 1 FROM stock_transfers`).Scan(&seq)
		trfNum := formatTransferNumber(seq, now.Year())

		var actorIDPtr *int64
		if aid := ActorUserID(actor); aid > 0 {
			actorIDPtr = &aid
		}

		var transferID int64
		err = tx.QueryRowContext(ctx, `
			INSERT INTO stock_transfers (
				transfer_number, from_warehouse_id, to_warehouse_id, variant_id, quantity,
				status, notes, created_by_id, shipped_at, created_at, updated_at
			) VALUES ($1, $2, $3, $4, $5, 'in_transit', NULLIF($6, ''), $7, $8, $8, $8)
			RETURNING id
		`, trfNum, in.FromWarehouseID, in.ToWarehouseID, in.VariantID, in.Quantity, strings.TrimSpace(in.Notes), actorIDPtr, now).Scan(&transferID)
		if err != nil {
			return out, nil, fmt.Errorf("insert stock_transfer: %w", err)
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO stock_movements (
				stock_item_id, movement_type, quantity_delta, on_hand_after, reserved_after,
				reference_type, reference_id, reason, actor_id, created_at
			) VALUES ($1, 'transfer_out', $2, $3, $4, 'stock_transfer', $5, $6, $7, $8)
		`, stockItemID, -in.Quantity, newOnHand, reserved, transferID, "Outbound "+trfNum, actorIDPtr, now); err != nil {
			return out, nil, err
		}

		out = DispatchStockTransferOutput{
			TransferID:     transferID,
			TransferNumber: trfNum,
			Status:         "in_transit",
		}
		return out, nil, nil
	},
}

// CompleteStockTransferInput completes receipt of an in-transit inter-warehouse transfer.
type CompleteStockTransferInput struct {
	TransferID int64 `json:"transfer_id"`
}

// CompleteStockTransferOutput reports the completed transfer.
type CompleteStockTransferOutput struct {
	TransferID     int64  `json:"transfer_id"`
	TransferNumber string `json:"transfer_number"`
	Status         string `json:"status"`
}

// CompleteStockTransferOp receives an in_transit StockTransfer at its destination warehouse,
// writing transfer_in stock_movements and triggering back-in-stock notifications.
var CompleteStockTransferOp = operation.Operation[CompleteStockTransferInput, CompleteStockTransferOutput]{
	Name:       "inventory.transfer.complete",
	Permission: PermInventoryTransfer,
	Audit: operation.AuditDetails{
		Model:  "suppliers.StockTransfer",
		Source: "inventory",
	},
	Run: func(ctx context.Context, rawTx operation.Transaction, actor operation.Actor, in CompleteStockTransferInput) (CompleteStockTransferOutput, []operation.Effect, error) {
		var out CompleteStockTransferOutput
		tx, err := sqlTx(rawTx)
		if err != nil {
			return out, nil, err
		}
		now := time.Now().UTC()

		var trfNum, status string
		var toWhID, variantID int64
		var qty int32
		err = tx.QueryRowContext(ctx, `
			SELECT transfer_number, status, to_warehouse_id, variant_id, quantity
			FROM stock_transfers WHERE id = $1 FOR UPDATE
		`, in.TransferID).Scan(&trfNum, &status, &toWhID, &variantID, &qty)
		if errors.Is(err, sql.ErrNoRows) {
			return out, nil, fmt.Errorf("stock transfer %d not found", in.TransferID)
		}
		if err != nil {
			return out, nil, err
		}
		if status != "in_transit" {
			return out, nil, fmt.Errorf("%w: transfer %s in status %q cannot be completed", operation.ErrConflict, trfNum, status)
		}

		var stockItemID int64
		var onHand, reserved int32
		var version int64
		err = tx.QueryRowContext(ctx, `
			SELECT id, on_hand, reserved, version
			FROM stock_items
			WHERE warehouse_id = $1 AND variant_id = $2
			FOR UPDATE
		`, toWhID, variantID).Scan(&stockItemID, &onHand, &reserved, &version)
		if errors.Is(err, sql.ErrNoRows) {
			err = tx.QueryRowContext(ctx, `
				INSERT INTO stock_items (warehouse_id, variant_id, on_hand, reserved, safety_stock, version, created_at, updated_at)
				VALUES ($1, $2, $3, 0, 5, 1, $4, $4)
				RETURNING id
			`, toWhID, variantID, qty, now).Scan(&stockItemID)
			if err != nil {
				return out, nil, err
			}
			onHand = qty
			reserved = 0
		} else if err != nil {
			return out, nil, err
		} else {
			onHand += qty
			if _, err := tx.ExecContext(ctx, `
				UPDATE stock_items SET on_hand = $1, version = $2, updated_at = $3 WHERE id = $4
			`, onHand, version+1, now, stockItemID); err != nil {
				return out, nil, err
			}
		}

		var actorIDPtr *int64
		if aid := ActorUserID(actor); aid > 0 {
			actorIDPtr = &aid
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO stock_movements (
				stock_item_id, movement_type, quantity_delta, on_hand_after, reserved_after,
				reference_type, reference_id, reason, actor_id, created_at
			) VALUES ($1, 'transfer_in', $2, $3, $4, 'stock_transfer', $5, $6, $7, $8)
		`, stockItemID, qty, onHand, reserved, in.TransferID, "Inbound "+trfNum, actorIDPtr, now); err != nil {
			return out, nil, err
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE stock_transfers SET status = 'completed', received_at = $1, updated_at = $1 WHERE id = $2
		`, now, in.TransferID); err != nil {
			return out, nil, err
		}

		out = CompleteStockTransferOutput{
			TransferID:     in.TransferID,
			TransferNumber: trfNum,
			Status:         "completed",
		}
		effects := []operation.Effect{
			NewBackInStockNotifyEffect(variantID),
			NewWebhookOutboxEffect("inventory.transfer.completed", fmt.Sprintf("inventory.transfer.completed:%d", in.TransferID), map[string]any{
				"transfer_id":     in.TransferID,
				"transfer_number": trfNum,
				"to_warehouse_id": toWhID,
				"variant_id":      variantID,
				"quantity":        qty,
			}),
		}
		return out, effects, nil
	},
}
