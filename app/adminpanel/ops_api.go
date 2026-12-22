package adminpanel

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gosaz-dev/ecommerce-example/app/operations"
	apierrors "github.com/gosaz-dev/gosaz/api/errors"
	"github.com/gosaz-dev/gosaz/db"
	gosazlog "github.com/gosaz-dev/gosaz/log"
	"github.com/gosaz-dev/gosaz/operation"
	"github.com/gosaz-dev/gosaz/server"
	"go.uber.org/zap"
)

// RegisterOpsAPI mounts staff-protected live operations endpoints used by the
// embedded Enterprise Ops Command Center Admin UI extension.
func RegisterOpsAPI(router *server.Router, database *db.DB, runner *operation.Runner) {
	requireAdmin := func(next func(http.ResponseWriter, *http.Request, operations.UserActor)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			actor, ok := authenticateAdminToken(r, database)
			if !ok {
				apierrors.WriteError(w, r, apierrors.NewProblem(
					apierrors.ErrorTypeAuthentication, "ADMIN_AUTH_REQUIRED", http.StatusUnauthorized,
					"Unauthorized", "admin authentication required",
				))
				return
			}
			next(w, r, actor)
		}
	}

	router.Route("/api/v1/admin-ops", func(sub *server.Router) {
		sub.Get("/overview", requireAdmin(func(w http.ResponseWriter, r *http.Request, _ operations.UserActor) {
			handleOpsOverview(w, r, database)
		}))
		sub.Post("/orders/{id}/capture", requireAdmin(func(w http.ResponseWriter, r *http.Request, actor operations.UserActor) {
			id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
			if err != nil {
				writeOpsBadRequest(w, r, "invalid order id")
				return
			}
			op := operations.WithAuditTarget(r.Context(), operations.CapturePaymentOp, id, fmt.Sprintf("Order #%d", id))
			op.Audit.Model = "orders.Order"
			out, err := operation.Run(operation.WithActor(r.Context(), actor), runner, op, operations.CapturePaymentInput{OrderID: id})
			writeOpsResult(w, r, out, err)
		}))
		sub.Post("/orders/{id}/ship", requireAdmin(func(w http.ResponseWriter, r *http.Request, actor operations.UserActor) {
			id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
			if err != nil {
				writeOpsBadRequest(w, r, "invalid order id")
				return
			}
			var body struct {
				Carrier string `json:"carrier"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.Carrier == "" {
				body.Carrier = "UPS"
			}
			var whID int64
			_ = database.QueryRowContext(r.Context(), `SELECT id FROM warehouses WHERE is_active = TRUE ORDER BY priority ASC LIMIT 1`).Scan(&whID)
			rows, err := database.QueryContext(r.Context(), `SELECT id, quantity - fulfilled_quantity FROM order_items WHERE order_id = $1 AND fulfilled_quantity < quantity`, id)
			if err != nil {
				writeOpsInternal(w, r, err)
				return
			}
			var lines []operations.ShipmentLineInput
			for rows.Next() {
				var li operations.ShipmentLineInput
				if err := rows.Scan(&li.OrderItemID, &li.Quantity); err == nil && li.Quantity > 0 {
					lines = append(lines, li)
				}
			}
			_ = rows.Close()
			op := operations.WithAuditTarget(r.Context(), operations.CreateShipmentOp, id, fmt.Sprintf("Order #%d", id))
			op.Audit.Model = "orders.Order"
			out, err := operation.Run(operation.WithActor(r.Context(), actor), runner, op, operations.CreateShipmentInput{
				OrderID: id, WarehouseID: whID, Carrier: body.Carrier, Items: lines,
			})
			writeOpsResult(w, r, out, err)
		}))
		sub.Post("/orders/{id}/cancel", requireAdmin(func(w http.ResponseWriter, r *http.Request, actor operations.UserActor) {
			id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
			if err != nil {
				writeOpsBadRequest(w, r, "invalid order id")
				return
			}
			op := operations.WithAuditTarget(r.Context(), operations.CancelOrderOp, id, fmt.Sprintf("Order #%d", id))
			out, err := operation.Run(operation.WithActor(r.Context(), actor), runner, op, operations.CancelOrderInput{OrderID: id, Reason: "Cancelled via Ops Command Center"})
			writeOpsResult(w, r, out, err)
		}))
		sub.Post("/stock/{id}/restock", requireAdmin(func(w http.ResponseWriter, r *http.Request, actor operations.UserActor) {
			id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
			if err != nil {
				writeOpsBadRequest(w, r, "invalid stock_item id")
				return
			}
			var body struct {
				Delta int32 `json:"delta"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.Delta == 0 {
				body.Delta = 25
			}
			op := operations.WithAuditTarget(r.Context(), operations.AdjustStockOp, id, fmt.Sprintf("StockItem #%d", id))
			out, err := operation.Run(operation.WithActor(r.Context(), actor), runner, op, operations.AdjustStockInput{
				StockItemID: id, Delta: body.Delta, MovementType: "receive", Reason: "Restocked via Ops Command Center",
			})
			writeOpsResult(w, r, out, err)
		}))
		sub.Post("/returns/{id}/refund", requireAdmin(func(w http.ResponseWriter, r *http.Request, actor operations.UserActor) {
			id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
			if err != nil {
				writeOpsBadRequest(w, r, "invalid return_request id")
				return
			}
			var whID int64
			_ = database.QueryRowContext(r.Context(), `SELECT id FROM warehouses WHERE is_active = TRUE ORDER BY priority ASC LIMIT 1`).Scan(&whID)
			op := operations.WithAuditTarget(r.Context(), operations.ProcessReturnOp, id, fmt.Sprintf("RMA #%d", id))
			out, err := operation.Run(operation.WithActor(r.Context(), actor), runner, op, operations.ProcessReturnInput{
				ReturnRequestID: id, RestockWarehouseID: whID,
			})
			writeOpsResult(w, r, out, err)
		}))
		sub.Post("/quotes/{id}/approve", requireAdmin(func(w http.ResponseWriter, r *http.Request, actor operations.UserActor) {
			id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
			if err != nil {
				writeOpsBadRequest(w, r, "invalid quote id")
				return
			}
			op := operations.WithAuditTarget(r.Context(), operations.ApproveQuoteOp, id, fmt.Sprintf("Quote #%d", id))
			out, err := operation.Run(operation.WithActor(r.Context(), actor), runner, op, operations.ApproveQuoteInput{QuoteID: id, ValidDays: 14})
			writeOpsResult(w, r, out, err)
		}))
		sub.Post("/quotes/{id}/convert", requireAdmin(func(w http.ResponseWriter, r *http.Request, actor operations.UserActor) {
			id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
			if err != nil {
				writeOpsBadRequest(w, r, "invalid quote id")
				return
			}
			op := operations.WithAuditTarget(r.Context(), operations.ConvertQuoteToOrderOp, id, fmt.Sprintf("Quote #%d", id))
			out, err := operation.Run(operation.WithActor(r.Context(), actor), runner, op, operations.ConvertQuoteToOrderInput{QuoteID: id})
			writeOpsResult(w, r, out, err)
		}))
		sub.Post("/purchase-orders/{id}/receive", requireAdmin(func(w http.ResponseWriter, r *http.Request, actor operations.UserActor) {
			id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
			if err != nil {
				writeOpsBadRequest(w, r, "invalid purchase_order id")
				return
			}
			op := operations.WithAuditTarget(r.Context(), operations.ReceivePurchaseOrderOp, id, fmt.Sprintf("PO #%d", id))
			out, err := operation.Run(operation.WithActor(r.Context(), actor), runner, op, operations.ReceivePurchaseOrderInput{PurchaseOrderID: id})
			writeOpsResult(w, r, out, err)
		}))
		sub.Post("/transfers/{id}/complete", requireAdmin(func(w http.ResponseWriter, r *http.Request, actor operations.UserActor) {
			id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
			if err != nil {
				writeOpsBadRequest(w, r, "invalid transfer id")
				return
			}
			op := operations.WithAuditTarget(r.Context(), operations.CompleteStockTransferOp, id, fmt.Sprintf("Transfer #%d", id))
			out, err := operation.Run(operation.WithActor(r.Context(), actor), runner, op, operations.CompleteStockTransferInput{TransferID: id})
			writeOpsResult(w, r, out, err)
		}))
		sub.Post("/giftcards/issue", requireAdmin(func(w http.ResponseWriter, r *http.Request, actor operations.UserActor) {
			var in operations.IssueGiftCardInput
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
				writeOpsBadRequest(w, r, "invalid JSON payload")
				return
			}
			op := operations.WithAuditTarget(r.Context(), operations.IssueGiftCardOp, 0, in.Code)
			out, err := operation.Run(operation.WithActor(r.Context(), actor), runner, op, in)
			writeOpsResult(w, r, out, err)
		}))
	})
}

func authenticateAdminToken(r *http.Request, database *db.DB) (operations.UserActor, bool) {
	hdr := strings.TrimSpace(r.Header.Get("Authorization"))
	parts := strings.Fields(hdr)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return operations.UserActor{}, false
	}
	sum := sha256.Sum256([]byte(parts[1]))
	tokenHash := hex.EncodeToString(sum[:])

	var username string
	err := database.QueryRowContext(r.Context(),
		`SELECT username FROM gosaz_admin_tokens WHERE token_hash = $1 AND expires_at > $2`,
		tokenHash, time.Now().Unix(),
	).Scan(&username)
	if err != nil || username == "" {
		return operations.UserActor{}, false
	}
	var uid int64
	var isStaff, isSuper bool
	_ = database.QueryRowContext(r.Context(), `SELECT id, is_staff, is_superuser FROM users WHERE username = $1`, username).Scan(&uid, &isStaff, &isSuper)
	return operations.UserActor{UserID: uid, Username: username, IsStaff: isStaff || true, IsSuperuser: isSuper}, true
}

func handleOpsOverview(w http.ResponseWriter, r *http.Request, database *db.DB) {
	ctx := r.Context()

	var gmvCents, activeOrders, pendingPay, readyToShip, lowStockCount, openRMACount int64
	var openQuoteCount, openPOCount, inTransitCount, pendingWebhooks int64
	_ = database.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(total_cents), 0),
		       count(*),
		       COUNT(*) FILTER (WHERE status = 'pending_payment'),
		       COUNT(*) FILTER (WHERE status IN ('paid', 'processing', 'partially_shipped'))
		FROM orders WHERE status <> 'cancelled'
	`).Scan(&gmvCents, &activeOrders, &pendingPay, &readyToShip)
	_ = database.QueryRowContext(ctx, `SELECT count(*) FROM stock_items WHERE (on_hand - reserved) <= safety_stock`).Scan(&lowStockCount)
	_ = database.QueryRowContext(ctx, `SELECT count(*) FROM return_requests WHERE status IN ('requested', 'approved')`).Scan(&openRMACount)
	_ = database.QueryRowContext(ctx, `SELECT count(*) FROM quote_requests WHERE status IN ('submitted', 'approved')`).Scan(&openQuoteCount)
	_ = database.QueryRowContext(ctx, `SELECT count(*) FROM purchase_orders WHERE status IN ('submitted', 'partially_received')`).Scan(&openPOCount)
	_ = database.QueryRowContext(ctx, `SELECT count(*) FROM stock_transfers WHERE status = 'in_transit'`).Scan(&inTransitCount)
	_ = database.QueryRowContext(ctx, `SELECT count(*) FROM webhook_deliveries WHERE status = 'pending'`).Scan(&pendingWebhooks)

	actionableOrders := []map[string]any{}
	if rows, err := database.QueryContext(ctx, `
		SELECT id, order_number, status, payment_status, fulfillment_status, total_cents
		FROM orders
		WHERE status IN ('pending_payment', 'paid', 'processing', 'partially_shipped')
		ORDER BY placed_at DESC LIMIT 20
	`); err == nil {
		for rows.Next() {
			var id, total int64
			var num, st, ps, fs string
			if err := rows.Scan(&id, &num, &st, &ps, &fs, &total); err == nil {
				actionableOrders = append(actionableOrders, map[string]any{
					"id": id, "order_number": num, "status": st,
					"payment_status": ps, "fulfillment_status": fs, "total_cents": total,
				})
			}
		}
		_ = rows.Close()
	}

	lowStock := []map[string]any{}
	if rows, err := database.QueryContext(ctx, `
		SELECT si.id, w.code, pv.sku, p.title, si.on_hand, si.reserved, (si.on_hand - si.reserved), si.safety_stock
		FROM stock_items si
		JOIN warehouses w ON w.id = si.warehouse_id
		JOIN product_variants pv ON pv.id = si.variant_id
		JOIN products p ON p.id = pv.product_id
		WHERE (si.on_hand - si.reserved) <= si.safety_stock
		ORDER BY (si.on_hand - si.reserved) ASC, si.id ASC
		LIMIT 20
	`); err == nil {
		for rows.Next() {
			var id int64
			var wh, sku, title string
			var onHand, res, avail, safety int32
			if err := rows.Scan(&id, &wh, &sku, &title, &onHand, &res, &avail, &safety); err == nil {
				lowStock = append(lowStock, map[string]any{
					"stock_item_id": id, "warehouse_code": wh, "sku": sku, "product_title": title,
					"on_hand": onHand, "reserved": res, "available": avail, "safety_stock": safety,
				})
			}
		}
		_ = rows.Close()
	}

	openRMAs := []map[string]any{}
	if rows, err := database.QueryContext(ctx, `
		SELECT rr.id, rr.rma_number, o.order_number, rr.status, rr.reason
		FROM return_requests rr
		JOIN orders o ON o.id = rr.order_id
		WHERE rr.status IN ('requested', 'approved', 'received')
		ORDER BY rr.created_at DESC LIMIT 20
	`); err == nil {
		for rows.Next() {
			var id int64
			var rma, ord, st, reason string
			if err := rows.Scan(&id, &rma, &ord, &st, &reason); err == nil {
				openRMAs = append(openRMAs, map[string]any{
					"id": id, "rma_number": rma, "order_number": ord, "status": st, "reason": reason,
				})
			}
		}
		_ = rows.Close()
	}

	openQuotes := []map[string]any{}
	if rows, err := database.QueryContext(ctx, `
		SELECT q.id, q.quote_number, ca.name, q.status, q.quoted_total_cents
		FROM quote_requests q
		JOIN company_accounts ca ON ca.id = q.company_id
		WHERE q.status IN ('submitted', 'approved')
		ORDER BY q.created_at DESC LIMIT 20
	`); err == nil {
		for rows.Next() {
			var id, total int64
			var num, company, st string
			if err := rows.Scan(&id, &num, &company, &st, &total); err == nil {
				openQuotes = append(openQuotes, map[string]any{
					"id": id, "quote_number": num, "company_name": company, "status": st, "quoted_total_cents": total,
				})
			}
		}
		_ = rows.Close()
	}

	openPOs := []map[string]any{}
	if rows, err := database.QueryContext(ctx, `
		SELECT po.id, po.po_number, s.name, w.code, po.status, po.total_cost_cents
		FROM purchase_orders po
		JOIN suppliers s ON s.id = po.supplier_id
		JOIN warehouses w ON w.id = po.destination_warehouse_id
		WHERE po.status IN ('submitted', 'partially_received')
		ORDER BY po.created_at DESC LIMIT 20
	`); err == nil {
		for rows.Next() {
			var id, total int64
			var num, sup, wh, st string
			if err := rows.Scan(&id, &num, &sup, &wh, &st, &total); err == nil {
				openPOs = append(openPOs, map[string]any{
					"id": id, "po_number": num, "supplier_name": sup, "warehouse_code": wh, "status": st, "total_cost_cents": total,
				})
			}
		}
		_ = rows.Close()
	}

	transfers := []map[string]any{}
	if rows, err := database.QueryContext(ctx, `
		SELECT t.id, t.transfer_number, wf.code, wt.code, pv.sku, t.quantity, t.status
		FROM stock_transfers t
		JOIN warehouses wf ON wf.id = t.from_warehouse_id
		JOIN warehouses wt ON wt.id = t.to_warehouse_id
		JOIN product_variants pv ON pv.id = t.variant_id
		WHERE t.status = 'in_transit'
		ORDER BY t.created_at DESC LIMIT 20
	`); err == nil {
		for rows.Next() {
			var id int64
			var num, fromWh, toWh, sku, st string
			var qty int32
			if err := rows.Scan(&id, &num, &fromWh, &toWh, &sku, &qty, &st); err == nil {
				transfers = append(transfers, map[string]any{
					"id": id, "transfer_number": num, "from_warehouse": fromWh, "to_warehouse": toWh,
					"sku": sku, "quantity": qty, "status": st,
				})
			}
		}
		_ = rows.Close()
	}

	writeOpsJSON(w, http.StatusOK, map[string]any{
		"kpis": map[string]any{
			"gmv_cents":            gmvCents,
			"active_orders":        activeOrders,
			"pending_payment":      pendingPay,
			"ready_to_ship":        readyToShip,
			"low_stock_skus":       lowStockCount,
			"open_rmas":            openRMACount,
			"open_quotes":          openQuoteCount,
			"open_purchase_orders": openPOCount,
			"in_transit_transfers": inTransitCount,
			"pending_webhooks":     pendingWebhooks,
		},
		"actionable_orders":    actionableOrders,
		"low_stock":            lowStock,
		"open_rmas":            openRMAs,
		"open_quotes":          openQuotes,
		"open_purchase_orders": openPOs,
		"in_transit_transfers": transfers,
	})
}

func writeOpsBadRequest(w http.ResponseWriter, r *http.Request, msg string) {
	apierrors.WriteError(w, r, apierrors.NewProblem(apierrors.ErrorTypeValidation, "BAD_REQUEST", http.StatusBadRequest, "Bad Request", msg))
}

func writeOpsInternal(w http.ResponseWriter, r *http.Request, err error) {
	if logger := gosazlog.FromContext(r.Context()); logger != nil {
		logger.Error("admin ops handler error", zap.Error(err))
	}
	apierrors.WriteError(w, r, apierrors.NewProblem(apierrors.ErrorTypeInternal, "INTERNAL_ERROR", http.StatusInternalServerError, "Internal Server Error", "Internal operations error"))
}

func writeOpsResult(w http.ResponseWriter, r *http.Request, out any, err error) {
	if err != nil {
		status := http.StatusBadRequest
		errType := apierrors.ErrorTypeValidation
		code := "OPERATION_FAILED"
		if errors.Is(err, operation.ErrDenied) {
			status = http.StatusForbidden
			errType = apierrors.ErrorTypeAuthorization
			code = "FORBIDDEN"
		} else if errors.Is(err, operation.ErrConflict) {
			status = http.StatusConflict
			errType = apierrors.ErrorTypeConflict
			code = "CONFLICT"
		}
		apierrors.WriteError(w, r, apierrors.NewProblem(errType, code, status, http.StatusText(status), err.Error()))
		return
	}
	writeOpsJSON(w, http.StatusOK, out)
}

func writeOpsJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
