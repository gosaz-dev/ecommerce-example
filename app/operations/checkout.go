package operations

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gosaz-dev/gosaz/operation"
)

// CheckoutLineItem specifies a variant and quantity to purchase.
type CheckoutLineItem struct {
	VariantID int64 `json:"variant_id"`
	Quantity  int32 `json:"quantity"`
}

// AddressSnapshot is stored immutably as JSONB on orders.
type AddressSnapshot struct {
	RecipientName string `json:"recipient_name"`
	Phone         string `json:"phone,omitempty"`
	Line1         string `json:"line1"`
	Line2         string `json:"line2,omitempty"`
	City          string `json:"city"`
	State         string `json:"state,omitempty"`
	PostalCode    string `json:"postal_code"`
	CountryCode   string `json:"country_code"`
}

// PlaceOrderInput is the input payload for PlaceOrderOp.
type PlaceOrderInput struct {
	CartID          int64              `json:"cart_id,omitempty"`
	UserID          *int64             `json:"user_id,omitempty"`
	GuestEmail      string             `json:"guest_email,omitempty"`
	Items           []CheckoutLineItem `json:"items"`
	CouponCode      string             `json:"coupon_code,omitempty"`
	ShippingAddress AddressSnapshot    `json:"shipping_address"`
	BillingAddress  *AddressSnapshot   `json:"billing_address,omitempty"`
	CustomerNotes   string             `json:"customer_notes,omitempty"`
	PaymentMethod   string             `json:"payment_method,omitempty"`
	IdempotencyKey  string             `json:"idempotency_key,omitempty"`
}

// PlaceOrderOutput is returned on successful checkout.
type PlaceOrderOutput struct {
	OrderID       int64  `json:"order_id"`
	OrderNumber   string `json:"order_number"`
	PaymentID     int64  `json:"payment_id"`
	Status        string `json:"status"`
	PaymentStatus string `json:"payment_status"`
	Currency      string `json:"currency"`
	SubtotalCents int64  `json:"subtotal_cents"`
	DiscountCents int64  `json:"discount_cents"`
	ShippingCents int64  `json:"shipping_cents"`
	TaxCents      int64  `json:"tax_cents"`
	TotalCents    int64  `json:"total_cents"`
}

const (
	freeShippingThresholdCents int64 = 10000 // $100.00
	flatShippingCents          int64 = 999   // $9.99
	taxRateBasisPoints         int64 = 800   // 8.00%
)

// PlaceOrderOp atomically validates catalog prices & coupons, locks multi-warehouse
// stock_items in deterministic order to prevent deadlocks and overselling, creates
// immutable order/item snapshots, records stock reservations & movements, and opens
// a pending payment.
var PlaceOrderOp = operation.Operation[PlaceOrderInput, PlaceOrderOutput]{
	Name:       "orders.place",
	Permission: PermCheckout,
	Audit: operation.AuditDetails{
		Model:  "orders.Order",
		Source: "commerce",
	},
	Run: runPlaceOrder,
}

func runPlaceOrder(ctx context.Context, rawTx operation.Transaction, actor operation.Actor, in PlaceOrderInput) (PlaceOrderOutput, []operation.Effect, error) {
	var out PlaceOrderOutput
	tx, err := sqlTx(rawTx)
	if err != nil {
		return out, nil, err
	}
	now := time.Now().UTC()

	// Resolve user ID from input or actor.
	var userID *int64
	if in.UserID != nil && *in.UserID > 0 {
		v := *in.UserID
		userID = &v
	} else if aid := ActorUserID(actor); aid > 0 {
		userID = &aid
	}
	if userID == nil && strings.TrimSpace(in.GuestEmail) == "" {
		return out, nil, fmt.Errorf("guest_email is required for guest checkout")
	}

	// If CartID is provided and Items is empty, load line items from cart_items.
	items := in.Items
	if len(items) == 0 && in.CartID > 0 {
		rows, err := tx.QueryContext(ctx,
			`SELECT variant_id, quantity FROM cart_items WHERE cart_id = $1 ORDER BY variant_id ASC`,
			in.CartID,
		)
		if err != nil {
			return out, nil, fmt.Errorf("load cart items: %w", err)
		}
		for rows.Next() {
			var li CheckoutLineItem
			if err := rows.Scan(&li.VariantID, &li.Quantity); err != nil {
				_ = rows.Close()
				return out, nil, fmt.Errorf("scan cart item: %w", err)
			}
			items = append(items, li)
		}
		if err := rows.Close(); err != nil {
			return out, nil, err
		}
	}
	if len(items) == 0 {
		return out, nil, fmt.Errorf("checkout requires at least one item")
	}

	// Merge duplicate variant IDs and sort ascending for deterministic locking.
	qtyByVariant := make(map[int64]int32, len(items))
	for _, li := range items {
		if li.VariantID <= 0 || li.Quantity <= 0 {
			return out, nil, fmt.Errorf("invalid line item variant_id=%d quantity=%d", li.VariantID, li.Quantity)
		}
		qtyByVariant[li.VariantID] += li.Quantity
	}
	variantIDs := make([]int64, 0, len(qtyByVariant))
	for vid := range qtyByVariant {
		variantIDs = append(variantIDs, vid)
	}
	sort.Slice(variantIDs, func(i, j int) bool { return variantIDs[i] < variantIDs[j] })

	// Validate shipping address.
	if strings.TrimSpace(in.ShippingAddress.RecipientName) == "" ||
		strings.TrimSpace(in.ShippingAddress.Line1) == "" ||
		strings.TrimSpace(in.ShippingAddress.City) == "" ||
		strings.TrimSpace(in.ShippingAddress.PostalCode) == "" ||
		len(strings.TrimSpace(in.ShippingAddress.CountryCode)) != 2 {
		return out, nil, fmt.Errorf("incomplete shipping address")
	}
	billing := in.ShippingAddress
	if in.BillingAddress != nil {
		billing = *in.BillingAddress
	}

	// Load authoritative variant & product metadata.
	type resolvedLine struct {
		variantID      int64
		sku            string
		productTitle   string
		variantTitle   string
		variantOptions string
		unitPriceCents int64
		currency       string
		quantity       int32
		lineTotalCents int64
	}
	resolved := make([]resolvedLine, 0, len(variantIDs))
	var subtotalCents int64
	currency := "USD"

	for _, vid := range variantIDs {
		var rl resolvedLine
		rl.variantID = vid
		rl.quantity = qtyByVariant[vid]
		var productStatus string
		var variantActive bool
		err := tx.QueryRowContext(ctx, `
			SELECT pv.sku, p.title, pv.title, pv.options::text, pv.price_cents, pv.currency, p.status, pv.is_active
			FROM product_variants pv
			JOIN products p ON p.id = pv.product_id
			WHERE pv.id = $1
		`, vid).Scan(
			&rl.sku, &rl.productTitle, &rl.variantTitle, &rl.variantOptions,
			&rl.unitPriceCents, &rl.currency, &productStatus, &variantActive,
		)
		if errors.Is(err, sql.ErrNoRows) {
			return out, nil, fmt.Errorf("variant %d not found", vid)
		}
		if err != nil {
			return out, nil, fmt.Errorf("load variant %d: %w", vid, err)
		}
		if productStatus != "active" || !variantActive {
			return out, nil, fmt.Errorf("%w: variant %s is not available for purchase", operation.ErrConflict, rl.sku)
		}
		currency = rl.currency
		rl.lineTotalCents = rl.unitPriceCents * int64(rl.quantity)
		subtotalCents += rl.lineTotalCents
		resolved = append(resolved, rl)
	}

	// Lock & allocate stock across active warehouses in deterministic order.
	type stockAllocation struct {
		stockItemID  int64
		warehouseID  int64
		quantity     int32
		onHandAfter  int32
		reservedNew  int32
		versionAfter int64
	}
	var allocations []stockAllocation

	for _, rl := range resolved {
		rows, err := tx.QueryContext(ctx, `
			SELECT si.id, si.warehouse_id, si.on_hand, si.reserved, si.version
			FROM stock_items si
			JOIN warehouses w ON w.id = si.warehouse_id
			WHERE si.variant_id = $1 AND w.is_active = TRUE
			ORDER BY w.priority ASC, si.id ASC
			FOR UPDATE OF si
		`, rl.variantID)
		if err != nil {
			return out, nil, fmt.Errorf("lock stock for variant %d: %w", rl.variantID, err)
		}
		type candidate struct {
			id, warehouseID int64
			onHand, res     int32
			version         int64
		}
		var candidates []candidate
		for rows.Next() {
			var c candidate
			if err := rows.Scan(&c.id, &c.warehouseID, &c.onHand, &c.res, &c.version); err != nil {
				_ = rows.Close()
				return out, nil, err
			}
			candidates = append(candidates, c)
		}
		if err := rows.Close(); err != nil {
			return out, nil, err
		}

		remaining := rl.quantity
		for _, c := range candidates {
			if remaining == 0 {
				break
			}
			avail := c.onHand - c.res
			if avail <= 0 {
				continue
			}
			take := remaining
			if avail < take {
				take = avail
			}
			allocations = append(allocations, stockAllocation{
				stockItemID:  c.id,
				warehouseID:  c.warehouseID,
				quantity:     take,
				onHandAfter:  c.onHand,
				reservedNew:  c.res + take,
				versionAfter: c.version + 1,
			})
			remaining -= take
		}
		if remaining > 0 {
			return out, nil, fmt.Errorf("%w: insufficient stock for SKU %s (short by %d)", operation.ErrConflict, rl.sku, remaining)
		}
	}

	// Evaluate optional coupon code.
	var couponID *int64
	var couponCodeSnap *string
	var discountCents int64
	freeShipping := false

	code := strings.ToUpper(strings.TrimSpace(in.CouponCode))
	if code != "" {
		var cid int64
		var discountType string
		var discountValue, minOrderCents int64
		var maxDiscountCents sql.NullInt64
		var usageLimit sql.NullInt32
		var perUserLimit, usageCount int32
		var startsAt, endsAt sql.NullTime
		var isActive bool

		err := tx.QueryRowContext(ctx, `
			SELECT id, discount_type, discount_value, min_order_cents, max_discount_cents,
			       usage_limit, per_user_limit, usage_count, starts_at, ends_at, is_active
			FROM coupons
			WHERE code = $1
			FOR UPDATE
		`, code).Scan(
			&cid, &discountType, &discountValue, &minOrderCents, &maxDiscountCents,
			&usageLimit, &perUserLimit, &usageCount, &startsAt, &endsAt, &isActive,
		)
		if errors.Is(err, sql.ErrNoRows) {
			return out, nil, fmt.Errorf("coupon %q not found", code)
		}
		if err != nil {
			return out, nil, fmt.Errorf("load coupon: %w", err)
		}
		if !isActive {
			return out, nil, fmt.Errorf("%w: coupon %q is inactive", operation.ErrConflict, code)
		}
		if startsAt.Valid && now.Before(startsAt.Time) {
			return out, nil, fmt.Errorf("%w: coupon %q is not yet active", operation.ErrConflict, code)
		}
		if endsAt.Valid && now.After(endsAt.Time) {
			return out, nil, fmt.Errorf("%w: coupon %q has expired", operation.ErrConflict, code)
		}
		if subtotalCents < minOrderCents {
			return out, nil, fmt.Errorf("%w: coupon %q requires minimum order of %d cents", operation.ErrConflict, code, minOrderCents)
		}
		if usageLimit.Valid && usageCount >= usageLimit.Int32 {
			return out, nil, fmt.Errorf("%w: coupon %q usage limit reached", operation.ErrConflict, code)
		}
		if userID != nil {
			var userUses int32
			if err := tx.QueryRowContext(ctx,
				`SELECT count(*) FROM coupon_redemptions WHERE coupon_id = $1 AND user_id = $2`,
				cid, *userID,
			).Scan(&userUses); err != nil {
				return out, nil, err
			}
			if userUses >= perUserLimit {
				return out, nil, fmt.Errorf("%w: coupon %q per-user limit reached", operation.ErrConflict, code)
			}
		}

		switch discountType {
		case "percentage":
			discountCents = (subtotalCents * discountValue) / 100
		case "fixed_amount":
			discountCents = discountValue
		case "free_shipping":
			freeShipping = true
		}
		if maxDiscountCents.Valid && discountCents > maxDiscountCents.Int64 {
			discountCents = maxDiscountCents.Int64
		}
		if discountCents > subtotalCents {
			discountCents = subtotalCents
		}
		couponID = &cid
		couponCodeSnap = &code
	}

	shippingCents := flatShippingCents
	if freeShipping || subtotalCents >= freeShippingThresholdCents {
		shippingCents = 0
	}
	taxableCents := subtotalCents - discountCents
	taxCents := (taxableCents * taxRateBasisPoints) / 10000
	totalCents := taxableCents + shippingCents + taxCents

	shipJSON, err := json.Marshal(in.ShippingAddress)
	if err != nil {
		return out, nil, err
	}
	billJSON, err := json.Marshal(billing)
	if err != nil {
		return out, nil, err
	}

	// Generate unique human-readable order number.
	var randBytes [3]byte
	_, _ = rand.Read(randBytes[:])
	orderNumber := fmt.Sprintf("ORD-%d-%s", now.Year(), strings.ToUpper(hex.EncodeToString(randBytes[:])))

	var guestEmailPtr *string
	if ge := strings.TrimSpace(in.GuestEmail); ge != "" {
		guestEmailPtr = &ge
	}
	var notesPtr *string
	if n := strings.TrimSpace(in.CustomerNotes); n != "" {
		notesPtr = &n
	}

	var orderID int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO orders (
			order_number, user_id, guest_email, status, payment_status, fulfillment_status,
			currency, subtotal_cents, discount_cents, shipping_cents, tax_cents, total_cents,
			coupon_code_snapshot, shipping_address, billing_address, customer_notes,
			placed_at, created_at, updated_at
		) VALUES (
			$1, $2, $3, 'pending_payment', 'unpaid', 'unfulfilled',
			$4, $5, $6, $7, $8, $9,
			$10, $11::jsonb, $12::jsonb, $13,
			$14, $14, $14
		) RETURNING id
	`,
		orderNumber, userID, guestEmailPtr,
		currency, subtotalCents, discountCents, shippingCents, taxCents, totalCents,
		couponCodeSnap, string(shipJSON), string(billJSON), notesPtr,
		now,
	).Scan(&orderID)
	if err != nil {
		return out, nil, fmt.Errorf("insert order: %w", err)
	}

	for _, rl := range resolved {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO order_items (
				order_id, variant_id, sku_snapshot, product_title_snapshot, variant_title_snapshot,
				variant_options_snapshot, quantity, fulfilled_quantity, refunded_quantity,
				unit_price_cents, discount_cents, tax_cents, line_total_cents,
				created_at, updated_at
			) VALUES (
				$1, $2, $3, $4, $5,
				$6::jsonb, $7, 0, 0,
				$8, 0, 0, $9,
				$10, $10
			)
		`,
			orderID, rl.variantID, rl.sku, rl.productTitle, rl.variantTitle,
			rl.variantOptions, rl.quantity,
			rl.unitPriceCents, rl.lineTotalCents,
			now,
		)
		if err != nil {
			return out, nil, fmt.Errorf("insert order item %s: %w", rl.sku, err)
		}
	}

	// Commit stock reservations & write immutable stock_movements.
	var actorIDPtr *int64
	if aid := ActorUserID(actor); aid > 0 {
		actorIDPtr = &aid
	}
	expiresAt := now.Add(30 * time.Minute)
	var cartIDPtr *int64
	if in.CartID > 0 {
		cid := in.CartID
		cartIDPtr = &cid
	}

	for _, alloc := range allocations {
		if _, err := tx.ExecContext(ctx, `
			UPDATE stock_items
			SET reserved = $1, version = $2, updated_at = $3
			WHERE id = $4
		`, alloc.reservedNew, alloc.versionAfter, now, alloc.stockItemID); err != nil {
			return out, nil, fmt.Errorf("update stock_item %d: %w", alloc.stockItemID, err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO stock_reservations (
				stock_item_id, order_id, cart_id, quantity, status, expires_at, created_at, updated_at
			) VALUES ($1, $2, $3, $4, 'active', $5, $6, $6)
		`, alloc.stockItemID, orderID, cartIDPtr, alloc.quantity, expiresAt, now); err != nil {
			return out, nil, fmt.Errorf("insert stock reservation: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO stock_movements (
				stock_item_id, movement_type, quantity_delta, on_hand_after, reserved_after,
				reference_type, reference_id, reason, actor_id, created_at
			) VALUES ($1, 'reserve', $2, $3, $4, 'order', $5, $6, $7, $8)
		`, alloc.stockItemID, alloc.quantity, alloc.onHandAfter, alloc.reservedNew,
			orderID, "Reserved for "+orderNumber, actorIDPtr, now); err != nil {
			return out, nil, fmt.Errorf("insert stock movement: %w", err)
		}
	}

	// Record coupon redemption if used.
	if couponID != nil {
		if _, err := tx.ExecContext(ctx, `
			UPDATE coupons SET usage_count = usage_count + 1, updated_at = $1 WHERE id = $2
		`, now, *couponID); err != nil {
			return out, nil, fmt.Errorf("increment coupon usage: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO coupon_redemptions (coupon_id, user_id, order_id, discount_applied_cents, created_at)
			VALUES ($1, $2, $3, $4, $5)
		`, *couponID, userID, orderID, discountCents, now); err != nil {
			return out, nil, fmt.Errorf("insert coupon redemption: %w", err)
		}
	}

	// Mark source cart converted if provided.
	if in.CartID > 0 {
		if _, err := tx.ExecContext(ctx, `
			UPDATE carts SET status = 'converted', updated_at = $1 WHERE id = $2
		`, now, in.CartID); err != nil {
			return out, nil, fmt.Errorf("mark cart converted: %w", err)
		}
	}

	// Create pending payment record.
	method := strings.TrimSpace(in.PaymentMethod)
	if method == "" {
		method = "card"
	}
	var idemPtr *string
	if k := strings.TrimSpace(in.IdempotencyKey); k != "" {
		idemPtr = &k
	}
	var paymentID int64
	if totalCents > 0 {
		err = tx.QueryRowContext(ctx, `
			INSERT INTO payments (
				order_id, provider, method, status, amount_cents, currency, idempotency_key,
				created_at, updated_at
			) VALUES ($1, 'simulated', $2, 'pending', $3, $4, $5, $6, $6)
			RETURNING id
		`, orderID, method, totalCents, currency, idemPtr, now).Scan(&paymentID)
		if err != nil {
			return out, nil, fmt.Errorf("insert payment: %w", err)
		}
	}

	out = PlaceOrderOutput{
		OrderID:       orderID,
		OrderNumber:   orderNumber,
		PaymentID:     paymentID,
		Status:        "pending_payment",
		PaymentStatus: "unpaid",
		Currency:      currency,
		SubtotalCents: subtotalCents,
		DiscountCents: discountCents,
		ShippingCents: shippingCents,
		TaxCents:      taxCents,
		TotalCents:    totalCents,
	}
	effects := []operation.Effect{
		NewWebhookOutboxEffect("order.placed", fmt.Sprintf("order.placed:%d", orderID), map[string]any{
			"order_id":     orderID,
			"order_number": orderNumber,
			"total_cents":  totalCents,
			"currency":     currency,
		}),
	}
	return out, effects, nil
}
