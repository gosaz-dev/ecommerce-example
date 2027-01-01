package commerce

import (
	"crypto/rand"
	"database/sql"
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
	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/api/docs"
	apierrors "github.com/gosaz-dev/gosaz/api/errors"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/identity"
	gosazlog "github.com/gosaz-dev/gosaz/log"
	"github.com/gosaz-dev/gosaz/operation"
	"github.com/gosaz-dev/gosaz/server"
	"go.uber.org/zap"
)

// Service wires transactional commerce endpoints, cart management, and OpenAPI 3.0 docs.
type Service struct {
	DB       *db.DB
	Runner   *operation.Runner
	Auth     *IdentityAuthenticator
	IdSys    *identity.IdentitySystem
	IdemMW   func(http.Handler) http.Handler
}

// NewService constructs the commerce HTTP service with database-backed idempotency.
func NewService(database *db.DB, runner *operation.Runner, idSys *identity.IdentitySystem, auth *IdentityAuthenticator) (*Service, error) {
	store, err := apierrors.NewDatabaseStore(database, "idempotency_keys")
	if err != nil {
		return nil, fmt.Errorf("idempotency store: %w", err)
	}
	idem := apierrors.IdempotencyMiddleware(store, "Idempotency-Key", 24*time.Hour, 10)
	return &Service{
		DB:     database,
		Runner: runner,
		Auth:   auth,
		IdSys:  idSys,
		IdemMW: idem,
	}, nil
}

// RegisterRoutes mounts all custom commerce endpoints and OpenAPI 3.0 spec on router.
func (s *Service) RegisterRoutes(router *server.Router, apiRouter *api.Router) {
	// OpenAPI 3.0 specification built live from apiRouter.DocsRoutes().
	router.Get("/api/openapi.json", func(w http.ResponseWriter, r *http.Request) {
		baseURL := "http://" + r.Host
		if r.TLS != nil {
			baseURL = "https://" + r.Host
		}
		gen := docs.NewOpenAPIGenerator("Gosaz Shop Enterprise Commerce API", "2.0.0").
			WithRoutes(apiRouter.DocsRoutes())
		gen.Description = "Enterprise B2C/B2B e-commerce platform built on Gosaz v0.7.1 and PostgreSQL."
		gen.BaseURL = baseURL
		gen.Handler().ServeHTTP(w, r)
	})

	router.Route("/api/v1/storefront", func(sub *server.Router) {
		sub.Get("/catalog", s.handleStorefrontCatalog)
		sub.Get("/products/{slug}", s.handleStorefrontProductDetail)
	})

	router.Route("/api/v1/cart", func(sub *server.Router) {
		sub.Get("/", s.handleGetCart)
		sub.Post("/items", s.handleUpsertCartItem)
		sub.Delete("/items/{variant_id}", s.handleDeleteCartItem)
		sub.Post("/coupon", s.handleApplyCartCoupon)
	})

	// Checkout protected by DatabaseStore Idempotency-Key middleware.
	router.Post("/api/v1/checkout", func(w http.ResponseWriter, r *http.Request) {
		s.IdemMW(http.HandlerFunc(s.handleCheckout)).ServeHTTP(w, r)
	})

	router.Get("/api/v1/orders/{id}/summary", s.handleOrderSummary)
	router.Post("/api/v1/orders/{id}/pay", func(w http.ResponseWriter, r *http.Request) {
		s.IdemMW(http.HandlerFunc(s.handlePayOrder)).ServeHTTP(w, r)
	})
	router.Post("/api/v1/orders/{id}/cancel", s.handleCancelOrder)

	router.Post("/api/v1/inventory/adjust", s.handleAdjustStock)
	router.Post("/api/v1/fulfillment/ship", s.handleCreateShipment)
	router.Post("/api/v1/fulfillment/shipments/{id}/deliver", s.handleDeliverShipment)

	router.Post("/api/v1/returns/request", s.handleRequestReturn)
	router.Post("/api/v1/returns/{id}/process", s.handleProcessReturn)

	s.registerEnterpriseRoutes(router)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeProblem(w http.ResponseWriter, r *http.Request, status int, code, detail string) {
	errType := apierrors.ErrorTypeValidation
	switch status {
	case http.StatusUnauthorized:
		errType = apierrors.ErrorTypeAuthentication
	case http.StatusForbidden:
		errType = apierrors.ErrorTypeAuthorization
	case http.StatusNotFound:
		errType = apierrors.ErrorTypeNotFound
	case http.StatusConflict:
		errType = apierrors.ErrorTypeConflict
	default:
		if status >= http.StatusInternalServerError {
			errType = apierrors.ErrorTypeInternal
		}
	}
	apierrors.WriteError(w, r, apierrors.NewProblem(errType, code, status, http.StatusText(status), detail))
}

func writeInternalProblem(w http.ResponseWriter, r *http.Request, code string, err error) {
	if logger := gosazlog.FromContext(r.Context()); logger != nil {
		logger.Error("internal commerce handler error", zap.String("code", code), zap.Error(err))
	}
	writeProblem(w, r, http.StatusInternalServerError, code, "An internal error occurred; check logs with request_id")
}

func writeOpError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, operation.ErrDenied):
		writeProblem(w, r, http.StatusForbidden, "FORBIDDEN", "not authorized to perform this operation")
	case errors.Is(err, operation.ErrConflict):
		writeProblem(w, r, http.StatusConflict, "CONFLICT", err.Error())
	default:
		writeProblem(w, r, http.StatusBadRequest, "BAD_REQUEST", err.Error())
	}
}

func parseIDParam(r *http.Request, name string) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, name), 10, 64)
}

// handleStorefrontCatalog returns enriched active products with variants, images,
// aggregate multi-warehouse stock availability, and review summaries.
func (s *Service) handleStorefrontCatalog(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	search := strings.TrimSpace(r.URL.Query().Get("q"))
	categorySlug := strings.TrimSpace(r.URL.Query().Get("category"))

	query := `
		SELECT p.id, p.title, p.slug, COALESCE(p.subtitle, ''), COALESCE(p.description, ''),
		       c.name, c.slug, COALESCE(b.name, ''),
		       COALESCE((SELECT pi.url FROM product_images pi WHERE pi.product_id = p.id ORDER BY pi.is_primary DESC, pi.position ASC LIMIT 1), ''),
		       COALESCE((SELECT ROUND(AVG(rv.rating)::numeric, 1)::float8 FROM reviews rv WHERE rv.product_id = p.id AND rv.status = 'published'), 0),
		       (SELECT count(*) FROM reviews rv WHERE rv.product_id = p.id AND rv.status = 'published')
		FROM products p
		JOIN categories c ON c.id = p.category_id
		LEFT JOIN brands b ON b.id = p.brand_id
		WHERE p.status = 'active'
	`
	var args []any
	argIdx := 1
	if search != "" {
		query += fmt.Sprintf(" AND (p.title ILIKE $%d OR COALESCE(p.subtitle, '') ILIKE $%d OR COALESCE(b.name, '') ILIKE $%d)", argIdx, argIdx, argIdx)
		args = append(args, "%"+search+"%")
		argIdx++
	}
	if categorySlug != "" {
		query += fmt.Sprintf(" AND c.slug = $%d", argIdx)
		args = append(args, categorySlug)
		argIdx++
	}
	query += " ORDER BY p.published_at DESC NULLS LAST, p.id DESC"

	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		writeInternalProblem(w, r, "DB_ERROR", err)
		return
	}
	defer rows.Close()

	type variantDTO struct {
		ID             int64           `json:"id"`
		SKU            string          `json:"sku"`
		Title          string          `json:"title"`
		PriceCents     int64           `json:"price_cents"`
		CompareAtCents *int64          `json:"compare_at_cents,omitempty"`
		Currency       string          `json:"currency"`
		Options        json.RawMessage `json:"options"`
		Available      int32           `json:"available"`
	}
	type productDTO struct {
		ID           int64        `json:"id"`
		Title        string       `json:"title"`
		Slug         string       `json:"slug"`
		Subtitle     string       `json:"subtitle"`
		Description  string       `json:"description"`
		Category     string       `json:"category"`
		CategorySlug string       `json:"category_slug"`
		Brand        string       `json:"brand"`
		ImageURL     string       `json:"image_url"`
		AvgRating    float64      `json:"avg_rating"`
		ReviewCount  int          `json:"review_count"`
		Variants     []variantDTO `json:"variants"`
	}

	var products []productDTO
	productIdx := make(map[int64]int)
	for rows.Next() {
		var p productDTO
		if err := rows.Scan(
			&p.ID, &p.Title, &p.Slug, &p.Subtitle, &p.Description,
			&p.Category, &p.CategorySlug, &p.Brand, &p.ImageURL,
			&p.AvgRating, &p.ReviewCount,
		); err != nil {
			writeInternalProblem(w, r, "SCAN_ERROR", err)
			return
		}
		p.Variants = []variantDTO{}
		productIdx[p.ID] = len(products)
		products = append(products, p)
	}
	if err := rows.Err(); err != nil {
		writeInternalProblem(w, r, "DB_ERROR", err)
		return
	}

	// Load variants + aggregate available stock across active warehouses.
	vRows, err := s.DB.QueryContext(ctx, `
		SELECT pv.id, pv.product_id, pv.sku, pv.title, pv.price_cents, pv.compare_at_cents,
		       pv.currency, pv.options::text,
		       COALESCE(SUM(CASE WHEN w.is_active THEN GREATEST(si.on_hand - si.reserved, 0) ELSE 0 END), 0)::int
		FROM product_variants pv
		LEFT JOIN stock_items si ON si.variant_id = pv.id
		LEFT JOIN warehouses w ON w.id = si.warehouse_id
		WHERE pv.is_active = TRUE
		GROUP BY pv.id
		ORDER BY pv.position ASC, pv.id ASC
	`)
	if err != nil {
		writeInternalProblem(w, r, "DB_ERROR", err)
		return
	}
	defer vRows.Close()

	for vRows.Next() {
		var v variantDTO
		var prodID int64
		var cmp sql.NullInt64
		var optText string
		if err := vRows.Scan(&v.ID, &prodID, &v.SKU, &v.Title, &v.PriceCents, &cmp, &v.Currency, &optText, &v.Available); err != nil {
			writeInternalProblem(w, r, "SCAN_ERROR", err)
			return
		}
		if cmp.Valid {
			val := cmp.Int64
			v.CompareAtCents = &val
		}
		v.Options = json.RawMessage(optText)
		if idx, ok := productIdx[prodID]; ok {
			products[idx].Variants = append(products[idx].Variants, v)
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"products": products})
}

func (s *Service) resolveOrCreateCart(w http.ResponseWriter, r *http.Request) (int64, string, error) {
	ctx := r.Context()
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil {
		return 0, "", err
	}

	if authed && actor.UserID > 0 {
		var cartID int64
		err := s.DB.QueryRowContext(ctx,
			`SELECT id FROM carts WHERE user_id = $1 AND status = 'active' LIMIT 1`,
			actor.UserID,
		).Scan(&cartID)
		if err == nil {
			return cartID, "", nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return 0, "", err
		}
		err = s.DB.QueryRowContext(ctx, `
			INSERT INTO carts (user_id, currency, status, created_at, updated_at)
			VALUES ($1, 'USD', 'active', NOW(), NOW())
			RETURNING id
		`, actor.UserID).Scan(&cartID)
		return cartID, "", err
	}

	token := strings.TrimSpace(r.Header.Get("X-Cart-Token"))
	if token == "" {
		if c, err := r.Cookie("cart_token"); err == nil {
			token = c.Value
		}
	}
	if token != "" {
		var cartID int64
		err := s.DB.QueryRowContext(ctx,
			`SELECT id FROM carts WHERE session_token = $1 AND status = 'active' LIMIT 1`,
			token,
		).Scan(&cartID)
		if err == nil {
			return cartID, token, nil
		}
	}

	var b [16]byte
	_, _ = rand.Read(b[:])
	token = hex.EncodeToString(b[:])
	var cartID int64
	err = s.DB.QueryRowContext(ctx, `
		INSERT INTO carts (session_token, currency, status, expires_at, created_at, updated_at)
		VALUES ($1, 'USD', 'active', NOW() + INTERVAL '7 days', NOW(), NOW())
		RETURNING id
	`, token).Scan(&cartID)
	if err != nil {
		return 0, "", err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "cart_token",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   7 * 24 * 3600,
	})
	return cartID, token, nil
}

func (s *Service) renderCart(w http.ResponseWriter, r *http.Request, cartID int64, token string) {
	ctx := r.Context()
	type itemDTO struct {
		VariantID      int64  `json:"variant_id"`
		SKU            string `json:"sku"`
		ProductTitle   string `json:"product_title"`
		VariantTitle   string `json:"variant_title"`
		Quantity       int32  `json:"quantity"`
		UnitPriceCents int64  `json:"unit_price_cents"`
		LineTotalCents int64  `json:"line_total_cents"`
	}
	rows, err := s.DB.QueryContext(ctx, `
		SELECT ci.variant_id, pv.sku, p.title, pv.title, ci.quantity, pv.price_cents
		FROM cart_items ci
		JOIN product_variants pv ON pv.id = ci.variant_id
		JOIN products p ON p.id = pv.product_id
		WHERE ci.cart_id = $1
		ORDER BY ci.id ASC
	`, cartID)
	if err != nil {
		writeInternalProblem(w, r, "DB_ERROR", err)
		return
	}
	defer rows.Close()

	items := []itemDTO{}
	var subtotal int64
	for rows.Next() {
		var it itemDTO
		if err := rows.Scan(&it.VariantID, &it.SKU, &it.ProductTitle, &it.VariantTitle, &it.Quantity, &it.UnitPriceCents); err != nil {
			writeInternalProblem(w, r, "SCAN_ERROR", err)
			return
		}
		it.LineTotalCents = it.UnitPriceCents * int64(it.Quantity)
		subtotal += it.LineTotalCents
		items = append(items, it)
	}

	var couponCode string
	_ = s.DB.QueryRowContext(ctx, `
		SELECT COALESCE(c.code, '') FROM carts ct LEFT JOIN coupons c ON c.id = ct.coupon_id WHERE ct.id = $1
	`, cartID).Scan(&couponCode)

	resp := map[string]any{
		"cart_id":        cartID,
		"coupon_code":    couponCode,
		"items":          items,
		"subtotal_cents": subtotal,
		"currency":       "USD",
	}
	if token != "" {
		resp["cart_token"] = token
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Service) handleGetCart(w http.ResponseWriter, r *http.Request) {
	cartID, token, err := s.resolveOrCreateCart(w, r)
	if err != nil {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", err.Error())
		return
	}
	s.renderCart(w, r, cartID, token)
}

func (s *Service) handleUpsertCartItem(w http.ResponseWriter, r *http.Request) {
	cartID, token, err := s.resolveOrCreateCart(w, r)
	if err != nil {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", err.Error())
		return
	}
	var body struct {
		VariantID int64 `json:"variant_id"`
		Quantity  int32 `json:"quantity"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	if body.VariantID <= 0 || body.Quantity <= 0 {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_ITEM", "variant_id and positive quantity are required")
		return
	}
	var priceCents int64
	if err := s.DB.QueryRowContext(r.Context(), `SELECT price_cents FROM product_variants WHERE id = $1 AND is_active = TRUE`, body.VariantID).Scan(&priceCents); err != nil {
		writeProblem(w, r, http.StatusNotFound, "VARIANT_NOT_FOUND", "product variant not found")
		return
	}
	_, err = s.DB.ExecContext(r.Context(), `
		INSERT INTO cart_items (cart_id, variant_id, quantity, unit_price_snapshot_cents, created_at, updated_at)
		VALUES ($1, $2, $3, $4, NOW(), NOW())
		ON CONFLICT (cart_id, variant_id)
		DO UPDATE SET quantity = EXCLUDED.quantity, unit_price_snapshot_cents = EXCLUDED.unit_price_snapshot_cents, updated_at = NOW()
	`, cartID, body.VariantID, body.Quantity, priceCents)
	if err != nil {
		writeProblem(w, r, http.StatusBadRequest, "CART_UPDATE_FAILED", err.Error())
		return
	}
	s.renderCart(w, r, cartID, token)
}

func (s *Service) handleDeleteCartItem(w http.ResponseWriter, r *http.Request) {
	cartID, token, err := s.resolveOrCreateCart(w, r)
	if err != nil {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", err.Error())
		return
	}
	vid, err := parseIDParam(r, "variant_id")
	if err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_ID", "invalid variant_id")
		return
	}
	_, _ = s.DB.ExecContext(r.Context(), `DELETE FROM cart_items WHERE cart_id = $1 AND variant_id = $2`, cartID, vid)
	s.renderCart(w, r, cartID, token)
}

func (s *Service) handleApplyCartCoupon(w http.ResponseWriter, r *http.Request) {
	cartID, token, err := s.resolveOrCreateCart(w, r)
	if err != nil {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", err.Error())
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	code := strings.ToUpper(strings.TrimSpace(body.Code))
	if code == "" {
		_, _ = s.DB.ExecContext(r.Context(), `UPDATE carts SET coupon_id = NULL, updated_at = NOW() WHERE id = $1`, cartID)
		s.renderCart(w, r, cartID, token)
		return
	}
	var couponID, minOrderCents int64
	if err := s.DB.QueryRowContext(r.Context(), `SELECT id, min_order_cents FROM coupons WHERE code = $1 AND is_active = TRUE`, code).Scan(&couponID, &minOrderCents); err != nil {
		writeProblem(w, r, http.StatusNotFound, "COUPON_NOT_FOUND", "invalid or inactive coupon code")
		return
	}
	var subtotal int64
	_ = s.DB.QueryRowContext(r.Context(), `
		SELECT COALESCE(SUM(ci.quantity * pv.price_cents), 0)
		FROM cart_items ci JOIN product_variants pv ON pv.id = ci.variant_id
		WHERE ci.cart_id = $1
	`, cartID).Scan(&subtotal)
	if subtotal < minOrderCents {
		writeProblem(w, r, http.StatusBadRequest, "MIN_ORDER_NOT_MET", fmt.Sprintf("coupon %s requires a minimum order of $%.2f", code, float64(minOrderCents)/100.0))
		return
	}
	_, _ = s.DB.ExecContext(r.Context(), `UPDATE carts SET coupon_id = $1, updated_at = NOW() WHERE id = $2`, couponID, cartID)
	s.renderCart(w, r, cartID, token)
}

func (s *Service) handleCheckout(w http.ResponseWriter, r *http.Request) {
	actor, _, err := s.Auth.ResolveActor(r)
	if err != nil {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", err.Error())
		return
	}
	var in operations.PlaceOrderInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	if in.IdempotencyKey == "" {
		in.IdempotencyKey = strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	}
	ctx := operation.WithActor(r.Context(), actor)
	op := operations.WithAuditTarget(r.Context(), operations.PlaceOrderOp, 0, "Checkout")
	out, err := operation.Run(ctx, s.Runner, op, in)
	if err != nil {
		writeOpError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Service) handleOrderSummary(w http.ResponseWriter, r *http.Request) {
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil || !authed {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	orderID, err := parseIDParam(r, "id")
	if err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_ID", "invalid order id")
		return
	}
	ctx := r.Context()
	var ownerID sql.NullInt64
	var orderNumber, status, payStatus, fulfillStatus, currency string
	var subtotal, discount, shipping, tax, total int64
	var placedAt time.Time
	err = s.DB.QueryRowContext(ctx, `
		SELECT user_id, order_number, status, payment_status, fulfillment_status, currency,
		       subtotal_cents, discount_cents, shipping_cents, tax_cents, total_cents, placed_at
		FROM orders WHERE id = $1
	`, orderID).Scan(&ownerID, &orderNumber, &status, &payStatus, &fulfillStatus, &currency,
		&subtotal, &discount, &shipping, &tax, &total, &placedAt)
	if errors.Is(err, sql.ErrNoRows) {
		writeProblem(w, r, http.StatusNotFound, "NOT_FOUND", "order not found")
		return
	}
	if err != nil {
		writeInternalProblem(w, r, "DB_ERROR", err)
		return
	}
	if !operations.IsStaffActor(actor) && (!ownerID.Valid || ownerID.Int64 != actor.UserID) {
		writeProblem(w, r, http.StatusForbidden, "FORBIDDEN", "cannot view another user's order")
		return
	}

	rows, err := s.DB.QueryContext(ctx, `
		SELECT id, sku_snapshot, product_title_snapshot, variant_title_snapshot,
		       quantity, fulfilled_quantity, refunded_quantity, unit_price_cents, line_total_cents
		FROM order_items WHERE order_id = $1 ORDER BY id ASC
	`, orderID)
	if err != nil {
		writeInternalProblem(w, r, "DB_ERROR", err)
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id int64
		var sku, pTitle, vTitle string
		var qty, ful, ref int32
		var unit, line int64
		if err := rows.Scan(&id, &sku, &pTitle, &vTitle, &qty, &ful, &ref, &unit, &line); err != nil {
			writeInternalProblem(w, r, "SCAN_ERROR", err)
			return
		}
		items = append(items, map[string]any{
			"id": id, "sku": sku, "product_title": pTitle, "variant_title": vTitle,
			"quantity": qty, "fulfilled_quantity": ful, "refunded_quantity": ref,
			"unit_price_cents": unit, "line_total_cents": line,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": orderID, "order_number": orderNumber, "status": status,
		"payment_status": payStatus, "fulfillment_status": fulfillStatus, "currency": currency,
		"subtotal_cents": subtotal, "discount_cents": discount, "shipping_cents": shipping,
		"tax_cents": tax, "total_cents": total, "placed_at": placedAt, "items": items,
	})
}

func (s *Service) handlePayOrder(w http.ResponseWriter, r *http.Request) {
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil || !authed {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	orderID, err := parseIDParam(r, "id")
	if err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_ID", "invalid order id")
		return
	}
	var in operations.CapturePaymentInput
	_ = json.NewDecoder(r.Body).Decode(&in)
	in.OrderID = orderID
	op := operations.WithAuditTarget(r.Context(), operations.CapturePaymentOp, orderID, fmt.Sprintf("Order #%d", orderID))
	op.Audit.Model = "orders.Order"
	out, err := operation.Run(operation.WithActor(r.Context(), actor), s.Runner, op, in)
	if err != nil {
		writeOpError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) handleCancelOrder(w http.ResponseWriter, r *http.Request) {
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil || !authed {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	orderID, err := parseIDParam(r, "id")
	if err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_ID", "invalid order id")
		return
	}
	var in operations.CancelOrderInput
	_ = json.NewDecoder(r.Body).Decode(&in)
	in.OrderID = orderID
	op := operations.WithAuditTarget(r.Context(), operations.CancelOrderOp, orderID, fmt.Sprintf("Order #%d", orderID))
	out, err := operation.Run(operation.WithActor(r.Context(), actor), s.Runner, op, in)
	if err != nil {
		writeOpError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) handleAdjustStock(w http.ResponseWriter, r *http.Request) {
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil || !authed {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	var in operations.AdjustStockInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	op := operations.WithAuditTarget(r.Context(), operations.AdjustStockOp, in.StockItemID, fmt.Sprintf("StockItem #%d", in.StockItemID))
	out, err := operation.Run(operation.WithActor(r.Context(), actor), s.Runner, op, in)
	if err != nil {
		writeOpError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) handleCreateShipment(w http.ResponseWriter, r *http.Request) {
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil || !authed {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	var in operations.CreateShipmentInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	op := operations.WithAuditTarget(r.Context(), operations.CreateShipmentOp, in.OrderID, fmt.Sprintf("Order #%d Shipment", in.OrderID))
	out, err := operation.Run(operation.WithActor(r.Context(), actor), s.Runner, op, in)
	if err != nil {
		writeOpError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Service) handleDeliverShipment(w http.ResponseWriter, r *http.Request) {
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil || !authed {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	shipID, err := parseIDParam(r, "id")
	if err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_ID", "invalid shipment id")
		return
	}
	op := operations.WithAuditTarget(r.Context(), operations.MarkShipmentDeliveredOp, shipID, fmt.Sprintf("Shipment #%d", shipID))
	out, err := operation.Run(operation.WithActor(r.Context(), actor), s.Runner, op, operations.MarkShipmentDeliveredInput{ShipmentID: shipID})
	if err != nil {
		writeOpError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Service) handleRequestReturn(w http.ResponseWriter, r *http.Request) {
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil || !authed {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	var in operations.RequestReturnInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_JSON", err.Error())
		return
	}
	op := operations.WithAuditTarget(r.Context(), operations.RequestReturnOp, in.OrderID, fmt.Sprintf("Order #%d RMA", in.OrderID))
	out, err := operation.Run(operation.WithActor(r.Context(), actor), s.Runner, op, in)
	if err != nil {
		writeOpError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *Service) handleProcessReturn(w http.ResponseWriter, r *http.Request) {
	actor, authed, err := s.Auth.ResolveActor(r)
	if err != nil || !authed {
		writeProblem(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "authentication required")
		return
	}
	rmaID, err := parseIDParam(r, "id")
	if err != nil {
		writeProblem(w, r, http.StatusBadRequest, "INVALID_ID", "invalid return request id")
		return
	}
	var in operations.ProcessReturnInput
	_ = json.NewDecoder(r.Body).Decode(&in)
	in.ReturnRequestID = rmaID
	op := operations.WithAuditTarget(r.Context(), operations.ProcessReturnOp, rmaID, fmt.Sprintf("RMA #%d", rmaID))
	out, err := operation.Run(operation.WithActor(r.Context(), actor), s.Runner, op, in)
	if err != nil {
		writeOpError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
