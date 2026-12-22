package operations

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	gosazlog "github.com/gosaz-dev/gosaz/log"
	"github.com/gosaz-dev/gosaz/operation"
	"github.com/gosaz-dev/gosaz/orm"
	"go.uber.org/zap"
)

// NewWebhookOutboxEffect creates a post-commit operation.Effect that fans out an event
// into webhook_deliveries for every active webhook_endpoint subscribed to eventType or "*".
// Because it runs as an operation.Effect, rows are written only after the business transaction commits.
func NewWebhookOutboxEffect(eventType, idempotencyKey string, payload map[string]any) operation.Effect {
	return func(ctx context.Context) error {
		database := orm.DefaultDB()
		if database == nil {
			return nil
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("marshal webhook payload: %w", err)
		}
		rows, err := database.QueryContext(ctx, `
			SELECT id, subscribed_events::text
			FROM webhook_endpoints
			WHERE is_active = TRUE
		`)
		if err != nil {
			return fmt.Errorf("query webhook_endpoints: %w", err)
		}
		type ep struct {
			id     int64
			events []string
		}
		var targets []ep
		for rows.Next() {
			var id int64
			var rawEvents string
			if err := rows.Scan(&id, &rawEvents); err != nil {
				_ = rows.Close()
				return err
			}
			var evs []string
			_ = json.Unmarshal([]byte(rawEvents), &evs)
			for _, e := range evs {
				if e == "*" || e == eventType {
					targets = append(targets, ep{id: id, events: evs})
					break
				}
			}
		}
		if err := rows.Close(); err != nil {
			return err
		}

		now := time.Now().UTC()
		for _, target := range targets {
			key := fmt.Sprintf("%s:ep-%d", idempotencyKey, target.id)
			if _, err := database.ExecContext(ctx, `
				INSERT INTO webhook_deliveries (
					endpoint_id, event_type, idempotency_key, payload, status, attempts, created_at, updated_at
				) VALUES ($1, $2, $3, $4::jsonb, 'pending', 0, $5, $5)
				ON CONFLICT (idempotency_key) DO NOTHING
			`, target.id, eventType, key, string(raw), now); err != nil {
				return fmt.Errorf("insert webhook_delivery: %w", err)
			}
		}

		if logger := gosazlog.FromContext(ctx); logger != nil {
			logger.Info("enqueued webhook outbox event",
				zap.String("event_type", eventType),
				zap.String("idempotency_key", idempotencyKey),
				zap.Int("endpoints", len(targets)),
			)
		}
		return nil
	}
}

// NewBackInStockNotifyEffect creates a post-commit operation.Effect that marks subscribed
// back_in_stock_alerts for variantID as notified whenever aggregate sellable stock is positive,
// and enqueues a back_in_stock webhook outbox event.
func NewBackInStockNotifyEffect(variantID int64) operation.Effect {
	return func(ctx context.Context) error {
		database := orm.DefaultDB()
		if database == nil || variantID <= 0 {
			return nil
		}
		var avail int32
		if err := database.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(CASE WHEN w.is_active THEN GREATEST(si.on_hand - si.reserved, 0) ELSE 0 END), 0)::int
			FROM stock_items si
			JOIN warehouses w ON w.id = si.warehouse_id
			WHERE si.variant_id = $1
		`, variantID).Scan(&avail); err != nil || avail <= 0 {
			return err
		}

		now := time.Now().UTC()
		res, err := database.ExecContext(ctx, `
			UPDATE back_in_stock_alerts
			SET status = 'notified', notified_at = $1, updated_at = $1
			WHERE variant_id = $2 AND status = 'subscribed'
		`, now, variantID)
		if err != nil {
			return fmt.Errorf("notify back_in_stock_alerts: %w", err)
		}
		affected, _ := res.RowsAffected()
		if affected > 0 {
			key := fmt.Sprintf("inventory.back_in_stock:v%d:%d", variantID, now.UnixNano())
			return NewWebhookOutboxEffect("inventory.back_in_stock", key, map[string]any{
				"variant_id":     variantID,
				"available":      avail,
				"notified_count": affected,
			})(ctx)
		}
		return nil
	}
}
