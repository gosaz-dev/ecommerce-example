package tests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/auth"
	"github.com/gosaz-dev/ecommerce-example/app/operations"
	"github.com/gosaz-dev/gosaz/operation"
)

func TestExtendedUserAndPostgresConstraints(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	aliceID := env.userIDByUsername(t, "alice")
	u, err := auth.UserObjects.Get(ctx, aliceID)
	if err != nil {
		t.Fatalf("UserObjects.Get(alice): %v", err)
	}
	if u.CustomerTier != "vip" || u.DisplayName != "Alice C." {
		t.Fatalf("unexpected extended user fields: tier=%q display=%q", u.CustomerTier, u.DisplayName)
	}

	// CHECK constraint must reject invalid customer_tier.
	if _, err := env.DB.ExecContext(ctx, `UPDATE users SET customer_tier = 'platinum' WHERE id = $1`, aliceID); err == nil {
		t.Fatal("expected CHECK constraint failure for invalid customer_tier")
	}

	// Partial unique index uidx_addresses_default_per_user_type must reject a second default shipping address.
	_, err = env.DB.ExecContext(ctx, `
		INSERT INTO addresses (user_id, label, address_type, recipient_name, line1, city, postal_code, country_code, is_default, created_at, updated_at)
		VALUES ($1, 'Second Home', 'shipping', 'Alice', '99 Market St', 'SF', '94105', 'US', TRUE, NOW(), NOW())
	`, aliceID)
	if err == nil {
		t.Fatal("expected partial unique index violation for second default shipping address")
	}

	// A default billing address for the same user MUST succeed.
	_, err = env.DB.ExecContext(ctx, `
		INSERT INTO addresses (user_id, label, address_type, recipient_name, line1, city, postal_code, country_code, is_default, created_at, updated_at)
		VALUES ($1, 'Work Billing', 'billing', 'Alice', '99 Market St', 'SF', '94105', 'US', TRUE, NOW(), NOW())
	`, aliceID)
	if err != nil {
		t.Fatalf("expected default billing address to succeed: %v", err)
	}
}

func TestMultiWarehouseCheckoutConcurrencyAndOversell(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	aliceID := env.userIDByUsername(t, "alice")
	// NRD-RSR-STD has 12 in US-EAST + 8 in US-WEST = 20 total units.
	variantID := env.variantIDBySKU(t, "NRD-RSR-STD")

	const goroutines = 10
	const qtyPerOrder int32 = 5 // Only 4 orders (20 units) can succeed; 6 must conflict.

	var succeeded atomic.Int32
	var conflicted atomic.Int32
	var otherErrs atomic.Int32

	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := 0; i < goroutines; i++ {
		go func(idx int) {
			defer wg.Done()
			actor := operations.UserActor{UserID: aliceID, Username: "alice"}
			_, err := operation.Run(operation.WithActor(ctx, actor), env.Runtime.Runner, operations.PlaceOrderOp, operations.PlaceOrderInput{
				Items: []operations.CheckoutLineItem{{VariantID: variantID, Quantity: qtyPerOrder}},
				ShippingAddress: operations.AddressSnapshot{
					RecipientName: "Alice Chen", Line1: "742 Evergreen", City: "SF", PostalCode: "94107", CountryCode: "US",
				},
			})
			switch {
			case err == nil:
				succeeded.Add(1)
			case errors.Is(err, operation.ErrConflict):
				conflicted.Add(1)
			default:
				t.Errorf("goroutine %d unexpected error: %v", idx, err)
				otherErrs.Add(1)
			}
		}(i)
	}
	wg.Wait()

	if otherErrs.Load() != 0 {
		t.Fatalf("unexpected non-conflict errors: %d", otherErrs.Load())
	}
	if succeeded.Load() != 4 || conflicted.Load() != 6 {
		t.Fatalf("concurrency result: succeeded=%d conflicted=%d (want 4 succeeded, 6 conflicted)",
			succeeded.Load(), conflicted.Load())
	}

	var totalOnHand, totalReserved int32
	if err := env.DB.QueryRowContext(ctx,
		`SELECT SUM(on_hand), SUM(reserved) FROM stock_items WHERE variant_id = $1`, variantID,
	).Scan(&totalOnHand, &totalReserved); err != nil {
		t.Fatalf("sum stock_items: %v", err)
	}
	if totalOnHand != 20 || totalReserved != 20 {
		t.Fatalf("post-concurrency stock mismatch: on_hand=%d reserved=%d (want 20, 20)", totalOnHand, totalReserved)
	}
}

func TestFullOrderLifecyclePayShipDeliverReturnRefund(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	aliceID := env.userIDByUsername(t, "alice")
	adminID := env.userIDByUsername(t, "admin")
	variantID := env.variantIDBySKU(t, "AETH-ANC-BLK") // $279.00, 18 in US-EAST
	whEast := env.warehouseIDByCode(t, "US-EAST")

	customerCtx := operation.WithActor(ctx, operations.UserActor{UserID: aliceID, Username: "alice"})
	staffCtx := operation.WithActor(ctx, operations.UserActor{UserID: adminID, Username: "admin", IsStaff: true, IsSuperuser: true})

	// 1. Place order with GOSAZ20 (20% off $279 = $55.80 discount -> $223.20 taxable -> $17.85 tax -> $241.05 total, free shipping).
	placed, err := operation.Run(customerCtx, env.Runtime.Runner, operations.PlaceOrderOp, operations.PlaceOrderInput{
		Items:      []operations.CheckoutLineItem{{VariantID: variantID, Quantity: 1}},
		CouponCode: "GOSAZ20",
		ShippingAddress: operations.AddressSnapshot{
			RecipientName: "Alice Chen", Line1: "742 Evergreen", City: "SF", PostalCode: "94107", CountryCode: "US",
		},
	})
	if err != nil {
		t.Fatalf("PlaceOrderOp: %v", err)
	}
	if placed.SubtotalCents != 27900 || placed.DiscountCents != 5580 || placed.ShippingCents != 0 {
		t.Fatalf("unexpected totals: %+v", placed)
	}

	// 2. Capture payment -> order becomes paid and loyalty points awarded.
	paid, err := operation.Run(customerCtx, env.Runtime.Runner, operations.CapturePaymentOp, operations.CapturePaymentInput{
		OrderID: placed.OrderID,
	})
	if err != nil {
		t.Fatalf("CapturePaymentOp: %v", err)
	}
	if paid.OrderStatus != "paid" || paid.LoyaltyEarned == 0 {
		t.Fatalf("unexpected payment result: %+v", paid)
	}

	// Lookup order_item_id for shipment & RMA.
	var orderItemID int64
	if err := env.DB.QueryRowContext(ctx, `SELECT id FROM order_items WHERE order_id = $1 LIMIT 1`, placed.OrderID).Scan(&orderItemID); err != nil {
		t.Fatalf("lookup order_item: %v", err)
	}

	// 3. Ship order from US-EAST (staff only).
	shipped, err := operation.Run(staffCtx, env.Runtime.Runner, operations.CreateShipmentOp, operations.CreateShipmentInput{
		OrderID:     placed.OrderID,
		WarehouseID: whEast,
		Carrier:     "FedEx",
		Items:       []operations.ShipmentLineInput{{OrderItemID: orderItemID, Quantity: 1}},
	})
	if err != nil {
		t.Fatalf("CreateShipmentOp: %v", err)
	}
	if shipped.OrderStatus != "shipped" || shipped.FulfillmentStatus != "fulfilled" {
		t.Fatalf("unexpected shipment output: %+v", shipped)
	}

	// 4. Mark shipment delivered.
	delivered, err := operation.Run(staffCtx, env.Runtime.Runner, operations.MarkShipmentDeliveredOp, operations.MarkShipmentDeliveredInput{
		ShipmentID: shipped.ShipmentID,
	})
	if err != nil {
		t.Fatalf("MarkShipmentDeliveredOp: %v", err)
	}
	if delivered.OrderStatus != "delivered" {
		t.Fatalf("expected delivered, got %q", delivered.OrderStatus)
	}

	// 5. Customer requests return (RMA).
	rma, err := operation.Run(customerCtx, env.Runtime.Runner, operations.RequestReturnOp, operations.RequestReturnInput{
		OrderID: placed.OrderID,
		Reason:  "Changed color preference",
		Items:   []operations.ReturnLineInput{{OrderItemID: orderItemID, Quantity: 1, Condition: "unopened"}},
	})
	if err != nil {
		t.Fatalf("RequestReturnOp: %v", err)
	}

	// 6. Staff processes return -> restocks into US-EAST + issues refund.
	processed, err := operation.Run(staffCtx, env.Runtime.Runner, operations.ProcessReturnOp, operations.ProcessReturnInput{
		ReturnRequestID:    rma.ReturnRequestID,
		RestockWarehouseID: whEast,
	})
	if err != nil {
		t.Fatalf("ProcessReturnOp: %v", err)
	}
	if processed.Status != "refunded" || processed.RefundID == 0 || processed.RefundCents != 27900 {
		t.Fatalf("unexpected return process output: %+v", processed)
	}

	// Verify stock_item in US-EAST returned to original on_hand=18, reserved=0.
	var onHand, reserved int32
	if err := env.DB.QueryRowContext(ctx,
		`SELECT on_hand, reserved FROM stock_items WHERE warehouse_id = $1 AND variant_id = $2`,
		whEast, variantID,
	).Scan(&onHand, &reserved); err != nil {
		t.Fatalf("query stock_item: %v", err)
	}
	if onHand != 18 || reserved != 0 {
		t.Fatalf("expected restocked US-EAST stock (18, 0), got (%d, %d)", onHand, reserved)
	}
}

func TestCheckoutIdempotencyRESTSecurityAndOpenAPI(t *testing.T) {
	env := newTestEnv(t)

	aliceToken := env.login(t, "alice@example.com", "CustomerPass123!")
	bobToken := env.login(t, "bob@example.com", "CustomerPass123!")
	variantID := env.variantIDBySKU(t, "LUM-BAR-BLK")

	// 1. Idempotent checkout: same Idempotency-Key returns same order without double-reserving.
	checkoutReq := map[string]any{
		"items": []map[string]any{{"variant_id": variantID, "quantity": 2}},
		"shipping_address": map[string]any{
			"recipient_name": "Alice Chen", "line1": "742 Evergreen", "city": "SF", "postal_code": "94107", "country_code": "US",
		},
	}
	hdrs := map[string]string{
		"Authorization":   "Bearer " + aliceToken,
		"Idempotency-Key": "test-idem-key-001",
	}
	resp1, body1 := env.doJSON(t, http.MethodPost, "/api/v1/checkout", checkoutReq, hdrs)
	if resp1.StatusCode != http.StatusCreated {
		t.Fatalf("checkout #1 failed (%d): %s", resp1.StatusCode, string(body1))
	}
	resp2, body2 := env.doJSON(t, http.MethodPost, "/api/v1/checkout", checkoutReq, hdrs)
	if resp2.StatusCode != http.StatusCreated {
		t.Fatalf("checkout #2 (idempotent replay) failed (%d): %s", resp2.StatusCode, string(body2))
	}
	var out1, out2 operations.PlaceOrderOutput
	_ = json.Unmarshal(body1, &out1)
	_ = json.Unmarshal(body2, &out2)
	if out1.OrderID != out2.OrderID || out1.OrderNumber != out2.OrderNumber {
		t.Fatalf("idempotency failed: first=%+v second=%+v", out1, out2)
	}

	// 2. Owner scoping: Bob cannot see Alice's order in GET /api/v1/orders/.
	respBob, bodyBob := env.doJSON(t, http.MethodGet, "/api/v1/orders/", nil, map[string]string{"Authorization": "Bearer " + bobToken})
	if respBob.StatusCode != http.StatusOK {
		t.Fatalf("bob list orders failed (%d): %s", respBob.StatusCode, string(bodyBob))
	}
	if strings.Contains(string(bodyBob), out1.OrderNumber) {
		t.Fatalf("owner scoping broken: bob saw alice's order %s", out1.OrderNumber)
	}

	// 3. ReadOnly ViewSet: POST /api/v1/orders/ must return 405 Method Not Allowed.
	respPostOrder, _ := env.doJSON(t, http.MethodPost, "/api/v1/orders/", map[string]any{"order_number": "FAKE"}, map[string]string{"Authorization": "Bearer " + aliceToken})
	if respPostOrder.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on ReadOnly orders viewset, got %d", respPostOrder.StatusCode)
	}

	// 4. OperationOnly field protection: staff cannot PATCH stock_items.on_hand directly.
	adminToken := env.login(t, "admin@gosaz-shop.local", "AdminPass1234!")
	var stockItemID int64
	_ = env.DB.QueryRow(`SELECT id FROM stock_items LIMIT 1`).Scan(&stockItemID)
	respPatch, bodyPatch := env.doJSON(t, http.MethodPatch, fmt.Sprintf("/api/v1/stock-items/%d", stockItemID),
		map[string]any{"on_hand": 9999}, map[string]string{"Authorization": "Bearer " + adminToken})
	if respPatch.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for OperationOnly field on_hand, got %d: %s", respPatch.StatusCode, string(bodyPatch))
	}

	// 5. OpenAPI 3.0 spec & Storefront & Health.
	respSpec, bodySpec := env.doJSON(t, http.MethodGet, "/api/openapi.json", nil, nil)
	if respSpec.StatusCode != http.StatusOK {
		t.Fatalf("openapi.json failed (%d)", respSpec.StatusCode)
	}
	var spec map[string]any
	if err := json.Unmarshal(bodySpec, &spec); err != nil {
		t.Fatalf("invalid openapi json: %v", err)
	}
	if spec["openapi"] != "3.0.3" && !strings.HasPrefix(fmt.Sprint(spec["openapi"]), "3.0") {
		t.Fatalf("unexpected openapi version: %v", spec["openapi"])
	}
	paths, _ := spec["paths"].(map[string]any)
	if _, ok := paths["/api/v1/products/"]; !ok {
		t.Fatalf("openapi spec missing /api/v1/products/ path")
	}

	respHome, bodyHome := env.doJSON(t, http.MethodGet, "/", nil, nil)
	if respHome.StatusCode != http.StatusOK || !strings.Contains(string(bodyHome), "GOSAZ") {
		t.Fatalf("storefront home failed (%d)", respHome.StatusCode)
	}
	respHealth, _ := env.doJSON(t, http.MethodGet, "/health/ready", nil, nil)
	if respHealth.StatusCode != http.StatusOK {
		t.Fatalf("health/ready failed (%d)", respHealth.StatusCode)
	}
}

func TestAdminStaffLoginAndNonStaffRejection(t *testing.T) {
	env := newTestEnv(t)

	// Staff login must succeed with Bearer token.
	resp, body := env.doJSON(t, http.MethodPost, "/admin/api/login", map[string]string{
		"username": "admin",
		"password": "AdminPass1234!",
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin staff login failed (%d): %s", resp.StatusCode, string(body))
	}

	// Non-staff customer must be rejected by admin login.
	respCust, _ := env.doJSON(t, http.MethodPost, "/admin/api/login", map[string]string{
		"username": "alice",
		"password": "CustomerPass123!",
	}, nil)
	if respCust.StatusCode != http.StatusUnauthorized && respCust.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 401/403 for non-staff admin login, got %d", respCust.StatusCode)
	}
}
