package commerce

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gosaz-dev/ecommerce-example/app/operations"
	"github.com/gosaz-dev/gosaz/operation"
	"github.com/gosaz-dev/gosaz/server"
)

func (s *Service) registerEnterpriseRoutes(router *server.Router) {
	// B2B Accounts, Contract Pricing & Quotes (RFQs).
	router.Route("/api/v1/b2b", func(sub *server.Router) {
		sub.Get("/my-accounts", s.handleMyB2BAccounts)
		sub.Post("/companies/{id}/approve", s.handleApproveCompany)
		sub.Post("/quotes/submit", s.handleSubmitQuote)
		sub.Post("/quotes/{id}/approve", s.handleApproveQuote)
		sub.Post("/quotes/{id}/convert", func(w http.ResponseWriter, r *http.Request) {
			s.IdemMW(http.HandlerFunc(s.handleConvertQuote)).ServeHTTP(w, r)
		})
	})

	// Digital Gift Cards & Store Credit Wallet.
	router.Route("/api/v1/giftcards", func(sub *server.Router) {
		sub.Get("/lookup", s.handleLookupGiftCard)
		sub.Post("/issue", s.handleIssueGiftCard)
		sub.Post("/redeem", func(w http.ResponseWriter, r *http.Request) {
			s.IdemMW(http.HandlerFunc(s.handleRedeemGiftCard)).ServeHTTP(w, r)
		})
	})

	// Procurement Purchase Orders & Inter-Warehouse Stock Transfers.
	router.Route("/api/v1/procurement", func(sub *server.Router) {
		sub.Post("/purchase-orders", s.handleCreatePurchaseOrder)
		sub.Post("/purchase-orders/{id}/receive", s.handleReceivePurchaseOrder)
	})
	router.Post("/api/v1/inventory/transfers/dispatch", s.handleDispatchTransfer)
	router.Post("/api/v1/inventory/transfers/{id}/complete", s.handleCompleteTransfer)

	// Customer Loyalty Program & Redemption.
	router.Route("/api/v1/loyalty", func(sub *server.Router) {
		sub.Get("/summary", s.handleLoyaltySummary)
		sub.Post("/redeem", func(w http.ResponseWriter, r *http.Request) {
			s.IdemMW(http.HandlerFunc(s.handleRedeemLoyalty)).ServeHTTP(w, r)
		})
	})
}

func (s *Service) handleStorefrontProductDetail(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	slug := strings.TrimSpace(chi.URLParam(r, "slug"))
	if slug == "" {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_SLUG", "product slug is required")
		return
	}

	var id int64
	var title, subtitle, desc, status, taxClass, attrsText, catName, catSlug, brandName string
	err := s.DB.QueryRowContext(ctx, `
		SELECT p.id, p.title, COALESCE(p.subtitle, ''), COALESCE(p.description, ''), p.status, p.tax_class,
		       p.attributes::text, c.name, c.slug, COALESCE(b.name, '')
		FROM products p
		JOIN categories c ON c.id = p.category_id
		LEFT JOIN brands b ON b.id = p.brand_id
		WHERE p.slug = $1 AND p.status = 'active'
	`, slug).Scan(&id, &title, &subtitle, &desc, &status, &taxClass, &attrsText, &catName, &catSlug, &brandName)
	if errors.Is(err, sql.ErrNoRows) {
		writeProblem(w, r, http.StatusNotFound, "NOT_FOUND", "product not found")
		return
	}
	if err != nil {
		writeInternalProblem(w, r, "DB_ERROR", err)
		return
	}

	// Load images.
	images := []map[string]any{}
	if rows, err := s.DB.QueryContext(ctx, `SELECT id, url, COALESCE(alt_text, ''), is_primary FROM product_images WHERE product_id = $1 ORDER BY is_primary DESC, position ASC`, id); err == nil {
		for rows.Next() {
			var imgID int64
			var url, alt string
			var primary bool
			if err := rows.Scan(&imgID, &url, &alt, &primary); err == nil {
				images = append(images, map[string]any{"id": imgID, "url": url, "alt_text": alt, "is_primary": primary})
			}
		}
		_ = rows.Close()
	}

	// Load variants + aggregate availability + volume pricing tiers.
	variants := []map[string]any{}
	if rows, err := s.DB.QueryContext(ctx, `
		SELECT pv.id, pv.sku, pv.title, pv.price_cents, pv.compare_at_cents, pv.currency, pv.weight_grams, pv.options::text,
		       COALESCE(SUM(CASE WHEN w.is_active THEN GREATEST(si.on_hand - si.reserved, 0) ELSE 0 END), 0)::int
		FROM product_variants pv
		LEFT JOIN stock_items si ON si.variant_id = pv.id
		LEFT JOIN warehouses w ON w.id = si.warehouse_id
		WHERE pv.product_id = $1 AND pv.is_active = TRUE
		GROUP BY pv.id
		ORDER BY pv.position ASC, pv.id ASC
	`, id); err == nil {
		for rows.Next() {
			var vid, price int64
			var cmp sql.NullInt64
			var sku, vtitle, currency, optText string
			var weight, avail int32
			if err := rows.Scan(&vid, &sku, &vtitle, &price, &cmp, &currency, &weight, &optText, &avail); err == nil {
				vMap := map[string]any{
					"id": vid, "sku": sku, "title": vtitle, "price_cents": price,
					"currency": currency, "weight_grams": weight, "options": json.RawMessage(optText),
					"available": avail,
				}
				if cmp.Valid {
					vMap["compare_at_cents"] = cmp.Int64
				}
				variants = append(variants, vMap)
			}
		}
		_ = rows.Close()
	}

	// Load published reviews with verified-purchase badge.
	reviews := []map[string]any{}
	if rows, err := s.DB.QueryContext(ctx, `
		SELECT rv.id, rv.rating, rv.title, rv.body, (rv.order_item_id IS NOT NULL) AS verified,
		       COALESCE(NULLIF(u.display_name, ''), u.username) AS author, rv.created_at
		FROM reviews rv
		JOIN users u ON u.id = rv.user_id
		WHERE rv.product_id = $1 AND rv.status = 'published'
		ORDER BY rv.created_at DESC
		LIMIT 25
	`, id); err == nil {
		for rows.Next() {
			var rid int64
			var rating int32
			var rtitle, rbody, author string
			var verified bool
			var createdAt time.Time
			if err := rows.Scan(&rid, &rating, &rtitle, &rbody, &verified, &author, &createdAt); err == nil {
				reviews = append(reviews, map[string]any{
					"id": rid, "rating": rating, "title": rtitle, "body": rbody,
					"verified_purchase": verified, "author": author, "created_at": createdAt,
				})
			}
		}
		_ = rows.Close()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"id": id, "title": title, "slug": slug, "subtitle": subtitle, "description": desc,
		"status": status, "tax_class": taxClass, "attributes": json.RawMessage(attrsText),
		"category": catName, "category_slug": catSlug, "brand": brandName,
		"images": images, "variants": variants, "reviews": reviews,
	})
}

func (s *Service) handleMyB2BAccounts(w http.ResponseWriter, r *http.Request) {
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil || !authed {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	ctx := r.Context()
	query := `
		SELECT ca.id, ca.name, ca.slug, ca.status, ca.payment_terms, ca.credit_limit_cents, ca.credit_used_cents,
		       ca.currency, cm.role
		FROM company_accounts ca
		JOIN company_members cm ON cm.company_id = ca.id
		WHERE cm.user_id = $1 AND cm.is_active = TRUE
		ORDER BY ca.name ASC
	`
	args := []any{actor.UserID}
	if operations.IsStaffActor(actor) {
		query = `
			SELECT ca.id, ca.name, ca.slug, ca.status, ca.payment_terms, ca.credit_limit_cents, ca.credit_used_cents,
			       ca.currency, 'staff'
			FROM company_accounts ca
			ORDER BY ca.name ASC
		`
		args = nil
	}
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		writeInternalProblem(w, r, "DB_ERROR", err)
		return
	}
	defer rows.Close()

	accounts := []map[string]any{}
	for rows.Next() {
		var id, limitCents, usedCents int64
		var name, slug, status, terms, currency, role string
		if err := rows.Scan(&id, &name, &slug, &status, &terms, &limitCents, &usedCents, &currency, &role); err == nil {
			accounts = append(accounts, map[string]any{
				"id": id, "name": name, "slug": slug, "status": status,
				"payment_terms": terms, "credit_limit_cents": limitCents, "credit_used_cents": usedCents,
				"available_credit_cents": limitCents - usedCents, "currency": currency, "role": role,
			})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": accounts})
}

func (s *Service) handleApproveCompany(w http.ResponseWriter, r *http.Request) {
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil || !authed {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_ID", "invalid company id")
		return
	}
	var in operations.ApproveCompanyAccountInput
	_ = json.NewDecoder(r.Body).Decode(&in)
	in.CompanyID = id
	op := operations.WithAuditTarget(r.Context(), operations.ApproveCompanyAccountOp, id, fmt.Sprintf("Company #%d", id))
	out, err := operation.Run(operation.WithActor(r.Context(), actor), s.Runner, op, in)
	if err != nil {
		writeOpError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) handleSubmitQuote(w http.ResponseWriter, r *http.Request) {
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil || !authed {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	var in operations.SubmitQuoteInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	op := operations.WithAuditTarget(r.Context(), operations.SubmitQuoteOp, 0, fmt.Sprintf("Company #%d RFQ", in.CompanyID))
	out, err := operation.Run(operation.WithActor(r.Context(), actor), s.Runner, op, in)
	if err != nil {
		writeOpError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Service) handleApproveQuote(w http.ResponseWriter, r *http.Request) {
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil || !authed {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_ID", "invalid quote id")
		return
	}
	var in operations.ApproveQuoteInput
	_ = json.NewDecoder(r.Body).Decode(&in)
	in.QuoteID = id
	op := operations.WithAuditTarget(r.Context(), operations.ApproveQuoteOp, id, fmt.Sprintf("Quote #%d", id))
	out, err := operation.Run(operation.WithActor(r.Context(), actor), s.Runner, op, in)
	if err != nil {
		writeOpError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) handleConvertQuote(w http.ResponseWriter, r *http.Request) {
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil || !authed {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_ID", "invalid quote id")
		return
	}
	var in operations.ConvertQuoteToOrderInput
	_ = json.NewDecoder(r.Body).Decode(&in)
	in.QuoteID = id
	op := operations.WithAuditTarget(r.Context(), operations.ConvertQuoteToOrderOp, id, fmt.Sprintf("Quote #%d", id))
	out, err := operation.Run(operation.WithActor(r.Context(), actor), s.Runner, op, in)
	if err != nil {
		writeOpError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Service) handleLookupGiftCard(w http.ResponseWriter, r *http.Request) {
	code := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("code")))
	if code == "" {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_CODE", "gift card code query parameter is required")
		return
	}
	var id, initial, balance int64
	var currency, status string
	var expiresAt sql.NullTime
	err := s.DB.QueryRowContext(r.Context(), `
		SELECT id, initial_balance_cents, balance_cents, currency, status, expires_at
		FROM gift_cards WHERE code = $1
	`, code).Scan(&id, &initial, &balance, &currency, &status, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		writeProblem(w, r, http.StatusNotFound, "GIFT_CARD_NOT_FOUND", "gift card not found")
		return
	}
	if err != nil {
		writeInternalProblem(w, r, "DB_ERROR", err)
		return
	}
	resp := map[string]any{
		"id": id, "code": code, "initial_balance_cents": initial,
		"balance_cents": balance, "currency": currency, "status": status,
	}
	if expiresAt.Valid {
		resp["expires_at"] = expiresAt.Time
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Service) handleIssueGiftCard(w http.ResponseWriter, r *http.Request) {
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil || !authed {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	var in operations.IssueGiftCardInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	op := operations.WithAuditTarget(r.Context(), operations.IssueGiftCardOp, 0, in.Code)
	out, err := operation.Run(operation.WithActor(r.Context(), actor), s.Runner, op, in)
	if err != nil {
		writeOpError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Service) handleRedeemGiftCard(w http.ResponseWriter, r *http.Request) {
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil || !authed {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	var in operations.RedeemGiftCardInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	var cardID int64
	_ = s.DB.QueryRowContext(r.Context(), `SELECT id FROM gift_cards WHERE code = $1`, strings.ToUpper(strings.TrimSpace(in.Code))).Scan(&cardID)
	op := operations.WithAuditTarget(r.Context(), operations.RedeemGiftCardOp, cardID, strings.ToUpper(strings.TrimSpace(in.Code)))
	out, err := operation.Run(operation.WithActor(r.Context(), actor), s.Runner, op, in)
	if err != nil {
		writeOpError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) handleCreatePurchaseOrder(w http.ResponseWriter, r *http.Request) {
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil || !authed {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	var in operations.CreatePurchaseOrderInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	op := operations.WithAuditTarget(r.Context(), operations.CreatePurchaseOrderOp, 0, fmt.Sprintf("Supplier #%d PO", in.SupplierID))
	out, err := operation.Run(operation.WithActor(r.Context(), actor), s.Runner, op, in)
	if err != nil {
		writeOpError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Service) handleReceivePurchaseOrder(w http.ResponseWriter, r *http.Request) {
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil || !authed {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_ID", "invalid purchase order id")
		return
	}
	op := operations.WithAuditTarget(r.Context(), operations.ReceivePurchaseOrderOp, id, fmt.Sprintf("PO #%d", id))
	out, err := operation.Run(operation.WithActor(r.Context(), actor), s.Runner, op, operations.ReceivePurchaseOrderInput{PurchaseOrderID: id})
	if err != nil {
		writeOpError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) handleDispatchTransfer(w http.ResponseWriter, r *http.Request) {
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil || !authed {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	var in operations.DispatchStockTransferInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	op := operations.WithAuditTarget(r.Context(), operations.DispatchStockTransferOp, 0, "Stock Transfer")
	out, err := operation.Run(operation.WithActor(r.Context(), actor), s.Runner, op, in)
	if err != nil {
		writeOpError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Service) handleCompleteTransfer(w http.ResponseWriter, r *http.Request) {
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil || !authed {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_ID", "invalid transfer id")
		return
	}
	op := operations.WithAuditTarget(r.Context(), operations.CompleteStockTransferOp, id, fmt.Sprintf("Transfer #%d", id))
	out, err := operation.Run(operation.WithActor(r.Context(), actor), s.Runner, op, operations.CompleteStockTransferInput{TransferID: id})
	if err != nil {
		writeOpError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) handleLoyaltySummary(w http.ResponseWriter, r *http.Request) {
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil || !authed {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	ctx := r.Context()
	var points int64
	var tier string
	if err := s.DB.QueryRowContext(ctx, `SELECT loyalty_points, customer_tier FROM users WHERE id = $1`, actor.UserID).Scan(&points, &tier); err != nil {
		writeInternalProblem(w, r, "DB_ERROR", err)
		return
	}

	txs := []map[string]any{}
	if rows, err := s.DB.QueryContext(ctx, `
		SELECT id, tx_type, points_delta, balance_after, reason, created_at
		FROM loyalty_transactions WHERE user_id = $1 ORDER BY created_at DESC LIMIT 20
	`, actor.UserID); err == nil {
		for rows.Next() {
			var id, delta, after int64
			var txType, reason string
			var createdAt time.Time
			if err := rows.Scan(&id, &txType, &delta, &after, &reason, &createdAt); err == nil {
				txs = append(txs, map[string]any{
					"id": id, "tx_type": txType, "points_delta": delta,
					"balance_after": after, "reason": reason, "created_at": createdAt,
				})
			}
		}
		_ = rows.Close()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"user_id":          actor.UserID,
		"customer_tier":    tier,
		"loyalty_points":   points,
		"redeemable_cents": (points / 100) * 100,
		"transactions":     txs,
	})
}

func (s *Service) handleRedeemLoyalty(w http.ResponseWriter, r *http.Request) {
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil || !authed {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	var in operations.RedeemLoyaltyPointsInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	op := operations.WithAuditTarget(r.Context(), operations.RedeemLoyaltyPointsOp, actor.UserID, actor.Username)
	out, err := operation.Run(operation.WithActor(r.Context(), actor), s.Runner, op, in)
	if err != nil {
		writeOpError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}
