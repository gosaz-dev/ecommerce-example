package operations

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gosaz-dev/gosaz/operation"
)

// ApproveCompanyAccountInput updates a B2B company account's approval status.
type ApproveCompanyAccountInput struct {
	CompanyID        int64  `json:"company_id"`
	Status           string `json:"status"` // approved | suspended
	CreditLimitCents *int64 `json:"credit_limit_cents,omitempty"`
}

// ApproveCompanyAccountOutput reports the updated company account state.
type ApproveCompanyAccountOutput struct {
	CompanyID        int64  `json:"company_id"`
	Status           string `json:"status"`
	CreditLimitCents int64  `json:"credit_limit_cents"`
}

// ApproveCompanyAccountOp transitions a B2B CompanyAccount status and optional credit limit.
var ApproveCompanyAccountOp = operation.Operation[ApproveCompanyAccountInput, ApproveCompanyAccountOutput]{
	Name:       "b2b.company.approve",
	Permission: PermB2BCompanyApprove,
	Audit: operation.AuditDetails{
		Model:  "b2b.CompanyAccount",
		Source: "b2b",
	},
	Run: func(ctx context.Context, rawTx operation.Transaction, _ operation.Actor, in ApproveCompanyAccountInput) (ApproveCompanyAccountOutput, []operation.Effect, error) {
		var out ApproveCompanyAccountOutput
		tx, err := sqlTx(rawTx)
		if err != nil {
			return out, nil, err
		}
		if in.Status == "" {
			in.Status = "approved"
		}
		if in.Status != "approved" && in.Status != "suspended" {
			return out, nil, fmt.Errorf("status must be approved or suspended")
		}

		var creditLimit, creditUsed int64
		err = tx.QueryRowContext(ctx,
			`SELECT credit_limit_cents, credit_used_cents FROM company_accounts WHERE id = $1 FOR UPDATE`,
			in.CompanyID,
		).Scan(&creditLimit, &creditUsed)
		if errors.Is(err, sql.ErrNoRows) {
			return out, nil, fmt.Errorf("company account %d not found", in.CompanyID)
		}
		if err != nil {
			return out, nil, err
		}
		if in.CreditLimitCents != nil {
			if *in.CreditLimitCents < creditUsed {
				return out, nil, fmt.Errorf("%w: credit limit cannot be below used credit (%d)", operation.ErrConflict, creditUsed)
			}
			creditLimit = *in.CreditLimitCents
		}

		now := time.Now().UTC()
		if _, err := tx.ExecContext(ctx, `
			UPDATE company_accounts
			SET status = $1, credit_limit_cents = $2, updated_at = $3
			WHERE id = $4
		`, in.Status, creditLimit, now, in.CompanyID); err != nil {
			return out, nil, err
		}

		out = ApproveCompanyAccountOutput{
			CompanyID:        in.CompanyID,
			Status:           in.Status,
			CreditLimitCents: creditLimit,
		}
		effects := []operation.Effect{
			NewWebhookOutboxEffect("b2b.company.status_changed", fmt.Sprintf("b2b.company:%d:%s:%d", in.CompanyID, in.Status, now.UnixNano()), map[string]any{
				"company_id":         in.CompanyID,
				"status":             in.Status,
				"credit_limit_cents": creditLimit,
			}),
		}
		return out, effects, nil
	},
}

// QuoteItemRequest specifies a variant and quantity requested in an RFQ.
type QuoteItemRequest struct {
	VariantID int64 `json:"variant_id"`
	Quantity  int32 `json:"quantity"`
}

// PricedQuoteItem is stored inside QuoteRequest.requested_items JSONB.
type PricedQuoteItem struct {
	VariantID      int64  `json:"variant_id"`
	SKU            string `json:"sku"`
	Title          string `json:"title"`
	Quantity       int32  `json:"quantity"`
	UnitPriceCents int64  `json:"unit_price_cents"`
	LineTotalCents int64  `json:"line_total_cents"`
	PriceSource    string `json:"price_source"`
}

// SubmitQuoteInput creates a B2B Request for Quote priced against contract price lists.
type SubmitQuoteInput struct {
	CompanyID int64              `json:"company_id"`
	Items     []QuoteItemRequest `json:"items"`
	Notes     string             `json:"notes,omitempty"`
}

// SubmitQuoteOutput summarizes the created RFQ.
type SubmitQuoteOutput struct {
	QuoteID          int64             `json:"quote_id"`
	QuoteNumber      string            `json:"quote_number"`
	Status           string            `json:"status"`
	QuotedTotalCents int64             `json:"quoted_total_cents"`
	Items            []PricedQuoteItem `json:"items"`
}

// SubmitQuoteOp validates company membership, resolves volume-tiered B2B price list rates,
// and creates a submitted QuoteRequest.
var SubmitQuoteOp = operation.Operation[SubmitQuoteInput, SubmitQuoteOutput]{
	Name:       "b2b.quote.submit",
	Permission: PermB2BQuoteSubmit,
	Audit: operation.AuditDetails{
		Model:  "b2b.QuoteRequest",
		Source: "b2b",
	},
	Run: func(ctx context.Context, rawTx operation.Transaction, actor operation.Actor, in SubmitQuoteInput) (SubmitQuoteOutput, []operation.Effect, error) {
		var out SubmitQuoteOutput
		tx, err := sqlTx(rawTx)
		if err != nil {
			return out, nil, err
		}
		if in.CompanyID <= 0 || len(in.Items) == 0 {
			return out, nil, fmt.Errorf("company_id and at least one item are required")
		}

		uid := ActorUserID(actor)
		var companyStatus, currency string
		if err := tx.QueryRowContext(ctx, `SELECT status, currency FROM company_accounts WHERE id = $1`, in.CompanyID).Scan(&companyStatus, &currency); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return out, nil, fmt.Errorf("company account %d not found", in.CompanyID)
			}
			return out, nil, err
		}
		if companyStatus != "approved" {
			return out, nil, fmt.Errorf("%w: company account status %q is not approved for RFQs", operation.ErrConflict, companyStatus)
		}

		if !IsStaffActor(actor) {
			var memberExists bool
			_ = tx.QueryRowContext(ctx,
				`SELECT EXISTS(SELECT 1 FROM company_members WHERE company_id = $1 AND user_id = $2 AND is_active = TRUE)`,
				in.CompanyID, uid,
			).Scan(&memberExists)
			if !memberExists {
				return out, nil, operation.ErrDenied
			}
		}

		now := time.Now().UTC()
		priced := make([]PricedQuoteItem, 0, len(in.Items))
		var totalCents int64

		for _, reqItem := range in.Items {
			if reqItem.VariantID <= 0 || reqItem.Quantity <= 0 {
				return out, nil, fmt.Errorf("invalid quote item variant_id=%d quantity=%d", reqItem.VariantID, reqItem.Quantity)
			}
			var sku, title string
			var basePrice int64
			err := tx.QueryRowContext(ctx, `
				SELECT pv.sku, pv.title, pv.price_cents
				FROM product_variants pv
				JOIN products p ON p.id = pv.product_id
				WHERE pv.id = $1 AND pv.is_active = TRUE AND p.status = 'active'
			`, reqItem.VariantID).Scan(&sku, &title, &basePrice)
			if errors.Is(err, sql.ErrNoRows) {
				return out, nil, fmt.Errorf("variant %d not found or inactive", reqItem.VariantID)
			}
			if err != nil {
				return out, nil, err
			}

			// Resolve best applicable contract price list entry (lowest priority, highest matching min_quantity).
			unitPrice := basePrice
			priceSource := "catalog"
			var plPrice int64
			var plCode string
			err = tx.QueryRowContext(ctx, `
				SELECT ple.unit_price_cents, pl.code
				FROM price_list_entries ple
				JOIN price_lists pl ON pl.id = ple.price_list_id
				WHERE ple.variant_id = $1
				  AND ple.min_quantity <= $2
				  AND pl.is_active = TRUE
				  AND (pl.company_id = $3 OR pl.company_id IS NULL)
				  AND (pl.starts_at IS NULL OR pl.starts_at <= $4)
				  AND (pl.ends_at IS NULL OR pl.ends_at >= $4)
				ORDER BY (CASE WHEN pl.company_id = $3 THEN 0 ELSE 1 END) ASC,
				         pl.priority ASC,
				         ple.min_quantity DESC
				LIMIT 1
			`, reqItem.VariantID, reqItem.Quantity, in.CompanyID, now).Scan(&plPrice, &plCode)
			if err == nil {
				unitPrice = plPrice
				priceSource = "price_list:" + plCode
			}

			lineTotal := unitPrice * int64(reqItem.Quantity)
			totalCents += lineTotal
			priced = append(priced, PricedQuoteItem{
				VariantID:      reqItem.VariantID,
				SKU:            sku,
				Title:          title,
				Quantity:       reqItem.Quantity,
				UnitPriceCents: unitPrice,
				LineTotalCents: lineTotal,
				PriceSource:    priceSource,
			})
		}

		itemsJSON, err := json.Marshal(priced)
		if err != nil {
			return out, nil, err
		}
		expiresAt := now.Add(14 * 24 * time.Hour)

		var seq int64
		_ = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) + 1 FROM quote_requests`).Scan(&seq)
		quoteNumber := formatQuoteNumber(seq, now.Year())

		reqBy := uid
		if reqBy <= 0 {
			_ = tx.QueryRowContext(ctx, `SELECT user_id FROM company_members WHERE company_id = $1 ORDER BY id ASC LIMIT 1`, in.CompanyID).Scan(&reqBy)
		}

		var quoteID int64
		err = tx.QueryRowContext(ctx, `
			INSERT INTO quote_requests (
				quote_number, company_id, requested_by_id, status, requested_items,
				quoted_total_cents, currency, notes, expires_at, created_at, updated_at
			) VALUES ($1, $2, $3, 'submitted', $4::jsonb, $5, $6, $7, $8, $9, $9)
			RETURNING id
		`, quoteNumber, in.CompanyID, reqBy, string(itemsJSON), totalCents, currency, strings.TrimSpace(in.Notes), expiresAt, now).Scan(&quoteID)
		if err != nil {
			return out, nil, fmt.Errorf("insert quote_request: %w", err)
		}

		out = SubmitQuoteOutput{
			QuoteID:          quoteID,
			QuoteNumber:      quoteNumber,
			Status:           "submitted",
			QuotedTotalCents: totalCents,
			Items:            priced,
		}
		effects := []operation.Effect{
			NewWebhookOutboxEffect("b2b.quote.submitted", fmt.Sprintf("b2b.quote.submitted:%d", quoteID), map[string]any{
				"quote_id":           quoteID,
				"quote_number":       quoteNumber,
				"company_id":         in.CompanyID,
				"quoted_total_cents": totalCents,
			}),
		}
		return out, effects, nil
	},
}

// ApproveQuoteInput approves or overrides pricing on a submitted B2B quote.
type ApproveQuoteInput struct {
	QuoteID          int64  `json:"quote_id"`
	QuotedTotalCents *int64 `json:"quoted_total_cents,omitempty"`
	ValidDays        int    `json:"valid_days,omitempty"`
}

// ApproveQuoteOutput reports the approved quote.
type ApproveQuoteOutput struct {
	QuoteID          int64  `json:"quote_id"`
	QuoteNumber      string `json:"quote_number"`
	Status           string `json:"status"`
	QuotedTotalCents int64  `json:"quoted_total_cents"`
}

// ApproveQuoteOp transitions a submitted RFQ to approved.
var ApproveQuoteOp = operation.Operation[ApproveQuoteInput, ApproveQuoteOutput]{
	Name:       "b2b.quote.approve",
	Permission: PermB2BQuoteApprove,
	Audit: operation.AuditDetails{
		Model:  "b2b.QuoteRequest",
		Source: "b2b",
	},
	Run: func(ctx context.Context, rawTx operation.Transaction, _ operation.Actor, in ApproveQuoteInput) (ApproveQuoteOutput, []operation.Effect, error) {
		var out ApproveQuoteOutput
		tx, err := sqlTx(rawTx)
		if err != nil {
			return out, nil, err
		}
		var quoteNum, status string
		var totalCents int64
		err = tx.QueryRowContext(ctx,
			`SELECT quote_number, status, quoted_total_cents FROM quote_requests WHERE id = $1 FOR UPDATE`,
			in.QuoteID,
		).Scan(&quoteNum, &status, &totalCents)
		if errors.Is(err, sql.ErrNoRows) {
			return out, nil, fmt.Errorf("quote %d not found", in.QuoteID)
		}
		if err != nil {
			return out, nil, err
		}
		if status != "submitted" && status != "draft" {
			return out, nil, fmt.Errorf("%w: quote %s in status %q cannot be approved", operation.ErrConflict, quoteNum, status)
		}
		if in.QuotedTotalCents != nil && *in.QuotedTotalCents >= 0 {
			totalCents = *in.QuotedTotalCents
		}
		validDays := in.ValidDays
		if validDays <= 0 {
			validDays = 14
		}
		now := time.Now().UTC()
		expiresAt := now.Add(time.Duration(validDays) * 24 * time.Hour)

		if _, err := tx.ExecContext(ctx, `
			UPDATE quote_requests
			SET status = 'approved', quoted_total_cents = $1, expires_at = $2, updated_at = $3
			WHERE id = $4
		`, totalCents, expiresAt, now, in.QuoteID); err != nil {
			return out, nil, err
		}

		out = ApproveQuoteOutput{
			QuoteID:          in.QuoteID,
			QuoteNumber:      quoteNum,
			Status:           "approved",
			QuotedTotalCents: totalCents,
		}
		effects := []operation.Effect{
			NewWebhookOutboxEffect("b2b.quote.approved", fmt.Sprintf("b2b.quote.approved:%d", in.QuoteID), map[string]any{
				"quote_id":           in.QuoteID,
				"quote_number":       quoteNum,
				"quoted_total_cents": totalCents,
			}),
		}
		return out, effects, nil
	},
}

// ConvertQuoteToOrderInput converts an approved B2B quote into a live order backed by company credit.
type ConvertQuoteToOrderInput struct {
	QuoteID         int64           `json:"quote_id"`
	ShippingAddress AddressSnapshot `json:"shipping_address"`
}

// ConvertQuoteToOrderOutput reports the newly created B2B order.
type ConvertQuoteToOrderOutput struct {
	QuoteID         int64  `json:"quote_id"`
	OrderID         int64  `json:"order_id"`
	OrderNumber     string `json:"order_number"`
	TotalCents      int64  `json:"total_cents"`
	CreditUsedCents int64  `json:"credit_used_cents"`
}

// ConvertQuoteToOrderOp atomically validates B2B credit limit, allocates multi-warehouse stock,
// creates the Order + OrderItems + B2B Net Terms Payment, updates company credit exposure,
// and marks the QuoteRequest converted.
var ConvertQuoteToOrderOp = operation.Operation[ConvertQuoteToOrderInput, ConvertQuoteToOrderOutput]{
	Name:       "b2b.quote.convert",
	Permission: PermB2BQuoteConvert,
	Audit: operation.AuditDetails{
		Model:  "b2b.QuoteRequest",
		Source: "b2b",
	},
	Run: func(ctx context.Context, rawTx operation.Transaction, actor operation.Actor, in ConvertQuoteToOrderInput) (ConvertQuoteToOrderOutput, []operation.Effect, error) {
		var out ConvertQuoteToOrderOutput
		tx, err := sqlTx(rawTx)
		if err != nil {
			return out, nil, err
		}
		now := time.Now().UTC()

		var quoteNum, status, currency, itemsText string
		var companyID, requestedByID, quotedTotal int64
		var expiresAt sql.NullTime
		err = tx.QueryRowContext(ctx, `
			SELECT quote_number, company_id, requested_by_id, status, currency, requested_items::text, quoted_total_cents, expires_at
			FROM quote_requests WHERE id = $1 FOR UPDATE
		`, in.QuoteID).Scan(&quoteNum, &companyID, &requestedByID, &status, &currency, &itemsText, &quotedTotal, &expiresAt)
		if errors.Is(err, sql.ErrNoRows) {
			return out, nil, fmt.Errorf("quote %d not found", in.QuoteID)
		}
		if err != nil {
			return out, nil, err
		}
		if status != "approved" {
			return out, nil, fmt.Errorf("%w: quote %s must be approved before conversion (current=%q)", operation.ErrConflict, quoteNum, status)
		}
		if expiresAt.Valid && now.After(expiresAt.Time) {
			return out, nil, fmt.Errorf("%w: quote %s has expired", operation.ErrConflict, quoteNum)
		}
		if !IsStaffActor(actor) && ActorUserID(actor) != requestedByID {
			var memberExists bool
			_ = tx.QueryRowContext(ctx,
				`SELECT EXISTS(SELECT 1 FROM company_members WHERE company_id = $1 AND user_id = $2 AND is_active = TRUE)`,
				companyID, ActorUserID(actor),
			).Scan(&memberExists)
			if !memberExists {
				return out, nil, operation.ErrDenied
			}
		}

		// Lock company account & verify credit limit.
		var companyStatus string
		var creditLimit, creditUsed int64
		if err := tx.QueryRowContext(ctx,
			`SELECT status, credit_limit_cents, credit_used_cents FROM company_accounts WHERE id = $1 FOR UPDATE`,
			companyID,
		).Scan(&companyStatus, &creditLimit, &creditUsed); err != nil {
			return out, nil, err
		}
		if companyStatus != "approved" {
			return out, nil, fmt.Errorf("%w: company account is not approved", operation.ErrConflict)
		}
		if creditUsed+quotedTotal > creditLimit {
			return out, nil, fmt.Errorf("%w: B2B credit limit exceeded (available=%d, needed=%d)", operation.ErrConflict, creditLimit-creditUsed, quotedTotal)
		}

		var items []PricedQuoteItem
		if err := json.Unmarshal([]byte(itemsText), &items); err != nil || len(items) == 0 {
			return out, nil, fmt.Errorf("invalid quote requested_items")
		}

		// Sort variant IDs ascending for deadlock-free multi-warehouse allocation.
		sort.Slice(items, func(i, j int) bool { return items[i].VariantID < items[j].VariantID })

		shipAddr := in.ShippingAddress
		if strings.TrimSpace(shipAddr.RecipientName) == "" {
			shipAddr = AddressSnapshot{
				RecipientName: "B2B Receiving Dock",
				Line1:         "100 Enterprise Way",
				City:          "San Francisco",
				PostalCode:    "94107",
				CountryCode:   "US",
			}
		}
		addrJSON, _ := json.Marshal(shipAddr)

		var seq int64
		_ = tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(id), 0) + 1 FROM orders`).Scan(&seq)
		orderNumber := formatOrderNumber(seq, now.Year())

		var orderID int64
		err = tx.QueryRowContext(ctx, `
			INSERT INTO orders (
				order_number, user_id, status, payment_status, fulfillment_status, currency,
				subtotal_cents, discount_cents, shipping_cents, tax_cents, total_cents,
				shipping_address, billing_address, customer_notes, placed_at, created_at, updated_at
			) VALUES ($1, $2, 'paid', 'authorized', 'unfulfilled', $3, $4, 0, 0, 0, $4, $5::jsonb, $5::jsonb, $6, $7, $7, $7)
			RETURNING id
		`, orderNumber, requestedByID, currency, quotedTotal, string(addrJSON), "Converted from B2B "+quoteNum, now).Scan(&orderID)
		if err != nil {
			return out, nil, fmt.Errorf("create b2b order: %w", err)
		}

		var actorIDPtr *int64
		if aid := ActorUserID(actor); aid > 0 {
			actorIDPtr = &aid
		}

		for _, it := range items {
			var pTitle, vOptions string
			_ = tx.QueryRowContext(ctx, `
				SELECT p.title, pv.options::text
				FROM product_variants pv JOIN products p ON p.id = pv.product_id
				WHERE pv.id = $1
			`, it.VariantID).Scan(&pTitle, &vOptions)
			if pTitle == "" {
				pTitle = it.Title
			}
			if vOptions == "" {
				vOptions = "{}"
			}

			// Allocate stock across active warehouses in priority order.
			rows, err := tx.QueryContext(ctx, `
				SELECT si.id, si.on_hand, si.reserved, si.version
				FROM stock_items si
				JOIN warehouses w ON w.id = si.warehouse_id
				WHERE si.variant_id = $1 AND w.is_active = TRUE
				ORDER BY w.priority ASC, si.id ASC
				FOR UPDATE OF si
			`, it.VariantID)
			if err != nil {
				return out, nil, err
			}
			type slot struct {
				id               int64
				onHand, reserved int32
				version          int64
			}
			var slots []slot
			for rows.Next() {
				var s slot
				if err := rows.Scan(&s.id, &s.onHand, &s.reserved, &s.version); err != nil {
					_ = rows.Close()
					return out, nil, err
				}
				slots = append(slots, s)
			}
			if err := rows.Close(); err != nil {
				return out, nil, err
			}

			remaining := it.Quantity
			for _, s := range slots {
				if remaining == 0 {
					break
				}
				avail := s.onHand - s.reserved
				if avail <= 0 {
					continue
				}
				take := avail
				if take > remaining {
					take = remaining
				}
				newRes := s.reserved + take
				if _, err := tx.ExecContext(ctx,
					`UPDATE stock_items SET reserved = $1, version = $2, updated_at = $3 WHERE id = $4`,
					newRes, s.version+1, now, s.id,
				); err != nil {
					return out, nil, err
				}
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO stock_reservations (stock_item_id, order_id, quantity, status, expires_at, created_at, updated_at)
					VALUES ($1, $2, $3, 'active', $4, $5, $5)
				`, s.id, orderID, take, now.Add(72*time.Hour), now); err != nil {
					return out, nil, err
				}
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO stock_movements (
						stock_item_id, movement_type, quantity_delta, on_hand_after, reserved_after,
						reference_type, reference_id, reason, actor_id, created_at
					) VALUES ($1, 'reserve', $2, $3, $4, 'order', $5, $6, $7, $8)
				`, s.id, take, s.onHand, newRes, orderID, "B2B "+quoteNum+" -> "+orderNumber, actorIDPtr, now); err != nil {
					return out, nil, err
				}
				remaining -= take
			}
			if remaining > 0 {
				return out, nil, fmt.Errorf("%w: insufficient stock for SKU %s (short %d units)", operation.ErrConflict, it.SKU, remaining)
			}

			if _, err := tx.ExecContext(ctx, `
				INSERT INTO order_items (
					order_id, variant_id, sku_snapshot, product_title_snapshot, variant_title_snapshot,
					variant_options_snapshot, quantity, fulfilled_quantity, refunded_quantity,
					unit_price_cents, discount_cents, tax_cents, line_total_cents, created_at, updated_at
				) VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7, 0, 0, $8, 0, 0, $9, $10, $10)
			`, orderID, it.VariantID, it.SKU, pTitle, it.Title, vOptions, it.Quantity, it.UnitPriceCents, it.LineTotalCents, now); err != nil {
				return out, nil, err
			}
		}

		// Record B2B Net Terms payment authorization & increment company credit exposure.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO payments (
				order_id, provider, provider_reference, method, status, amount_cents, currency, authorized_at, created_at, updated_at
			) VALUES ($1, 'b2b_net_terms', $2, 'b2b_credit', 'authorized', $3, $4, $5, $5, $5)
		`, orderID, "B2B-"+quoteNum, quotedTotal, currency, now); err != nil {
			return out, nil, err
		}

		newCreditUsed := creditUsed + quotedTotal
		if _, err := tx.ExecContext(ctx, `
			UPDATE company_accounts SET credit_used_cents = $1, updated_at = $2 WHERE id = $3
		`, newCreditUsed, now, companyID); err != nil {
			return out, nil, err
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE quote_requests SET status = 'converted', converted_order_id = $1, updated_at = $2 WHERE id = $3
		`, orderID, now, in.QuoteID); err != nil {
			return out, nil, err
		}

		out = ConvertQuoteToOrderOutput{
			QuoteID:         in.QuoteID,
			OrderID:         orderID,
			OrderNumber:     orderNumber,
			TotalCents:      quotedTotal,
			CreditUsedCents: newCreditUsed,
		}
		effects := []operation.Effect{
			NewWebhookOutboxEffect("b2b.quote.converted", fmt.Sprintf("b2b.quote.converted:%d", in.QuoteID), map[string]any{
				"quote_id":          in.QuoteID,
				"quote_number":      quoteNum,
				"order_id":          orderID,
				"order_number":      orderNumber,
				"total_cents":       quotedTotal,
				"credit_used_cents": newCreditUsed,
			}),
		}
		return out, effects, nil
	},
}
