package tests

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/operations"
)

func (e *testEnv) adminLogin(t *testing.T, username, password string) string {
	t.Helper()
	resp, body := e.doJSON(t, http.MethodPost, "/admin/api/login", map[string]string{
		"username": username,
		"password": password,
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin login %s failed (%d): %s", username, resp.StatusCode, string(body))
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode admin login: %v", err)
	}
	tok, _ := payload["token"].(string)
	if tok == "" {
		t.Fatalf("admin login missing token: %s", string(body))
	}
	return tok
}

func TestGosazV07SchemaJSONNativeSerialization(t *testing.T) {
	env := newTestEnv(t)

	// 1. Public REST products: attributes must serialize as a native JSON object, NOT a base64 string.
	resp, body := env.doJSON(t, http.MethodGet, "/api/v1/products/?page_size=5", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/products/ failed (%d): %s", resp.StatusCode, string(body))
	}
	var prodList struct {
		Results []map[string]any `json:"results"`
	}
	if err := json.Unmarshal(body, &prodList); err != nil || len(prodList.Results) == 0 {
		t.Fatalf("decode products list: err=%v len=%d", err, len(prodList.Results))
	}
	attrs, ok := prodList.Results[0]["attributes"].(map[string]any)
	if !ok {
		t.Fatalf("expected product.attributes to be native JSON object, got %T (%v)", prodList.Results[0]["attributes"], prodList.Results[0]["attributes"])
	}
	if len(attrs) == 0 {
		t.Fatalf("expected non-empty product.attributes JSON object")
	}

	// 2. Authenticated REST orders: shipping_address and billing_address must be native JSON objects.
	aliceToken := env.login(t, "alice@example.com", "CustomerPass123!")
	respOrd, bodyOrd := env.doJSON(t, http.MethodGet, "/api/v1/orders/", nil, map[string]string{"Authorization": "Bearer " + aliceToken})
	if respOrd.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/orders/ failed (%d): %s", respOrd.StatusCode, string(bodyOrd))
	}
	var ordList struct {
		Results []map[string]any `json:"results"`
	}
	if err := json.Unmarshal(bodyOrd, &ordList); err != nil || len(ordList.Results) == 0 {
		t.Fatalf("decode orders list: err=%v len=%d", err, len(ordList.Results))
	}
	shipAddr, ok := ordList.Results[0]["shipping_address"].(map[string]any)
	if !ok || shipAddr["city"] == nil {
		t.Fatalf("expected order.shipping_address to be native JSON object with city, got %T (%v)", ordList.Results[0]["shipping_address"], ordList.Results[0]["shipping_address"])
	}

	// 3. Admin record detail returns native JSON objects (no base64).
	adminTok := env.adminLogin(t, "admin", "AdminPass1234!")
	respAdmOrd, bodyAdmOrd := env.doJSON(t, http.MethodGet, "/admin/api/orders/1", nil, map[string]string{"Authorization": "Bearer " + adminTok})
	if respAdmOrd.StatusCode != http.StatusOK {
		t.Fatalf("admin order detail failed (%d): %s", respAdmOrd.StatusCode, string(bodyAdmOrd))
	}
	var admOrd map[string]any
	if err := json.Unmarshal(bodyAdmOrd, &admOrd); err != nil {
		t.Fatalf("decode admin order: %v", err)
	}
	if _, ok := admOrd["shipping_address"].(map[string]any); !ok {
		t.Fatalf("expected admin order.shipping_address as native JSON object, got %T (%v)", admOrd["shipping_address"], admOrd["shipping_address"])
	}
}

func TestGosazV07IdempotencyPayloadMismatch422AndReplay(t *testing.T) {
	env := newTestEnv(t)

	aliceToken := env.login(t, "alice@example.com", "CustomerPass123!")
	var1 := env.variantIDBySKU(t, "LUM-BAR-BLK")
	var2 := env.variantIDBySKU(t, "LUM-BAR-SLV")

	payloadA := map[string]any{
		"items": []map[string]any{{"variant_id": var1, "quantity": 1}},
		"shipping_address": map[string]any{
			"recipient_name": "Alice Chen", "line1": "742 Evergreen", "city": "SF", "postal_code": "94107", "country_code": "US",
		},
	}
	payloadB := map[string]any{
		"items": []map[string]any{{"variant_id": var2, "quantity": 2}},
		"shipping_address": map[string]any{
			"recipient_name": "Alice Chen", "line1": "742 Evergreen", "city": "SF", "postal_code": "94107", "country_code": "US",
		},
	}
	hdrs := map[string]string{
		"Authorization":   "Bearer " + aliceToken,
		"Idempotency-Key": "v07-mismatch-key-001",
	}

	// 1. Initial checkout succeeds (201).
	resp1, body1 := env.doJSON(t, http.MethodPost, "/api/v1/checkout", payloadA, hdrs)
	if resp1.StatusCode != http.StatusCreated {
		t.Fatalf("initial checkout failed (%d): %s", resp1.StatusCode, string(body1))
	}

	// 2. Identical replay returns cached 201 with same order_number.
	resp2, body2 := env.doJSON(t, http.MethodPost, "/api/v1/checkout", payloadA, hdrs)
	if resp2.StatusCode != http.StatusCreated {
		t.Fatalf("identical replay failed (%d): %s", resp2.StatusCode, string(body2))
	}
	var out1, out2 operations.PlaceOrderOutput
	_ = json.Unmarshal(body1, &out1)
	_ = json.Unmarshal(body2, &out2)
	if out1.OrderID != out2.OrderID {
		t.Fatalf("replay order mismatch: %d vs %d", out1.OrderID, out2.OrderID)
	}

	// 3. Reusing the same Idempotency-Key with a DIFFERENT payload MUST return 422 Unprocessable Entity (Gosaz v0.7.0 #725).
	resp3, body3 := env.doJSON(t, http.MethodPost, "/api/v1/checkout", payloadB, hdrs)
	if resp3.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 Unprocessable Entity on idempotency payload mismatch, got %d: %s", resp3.StatusCode, string(body3))
	}
	if !strings.Contains(string(body3), "IDEMPOTENCY_CONFLICT") {
		t.Fatalf("expected IDEMPOTENCY_CONFLICT problem code, got: %s", string(body3))
	}
}

func TestGosazV07AdminDashboardProviderActivityAuditAndOperationOnlyFieldsets(t *testing.T) {
	env := newTestEnv(t)

	adminTok := env.adminLogin(t, "admin", "AdminPass1234!")
	adminHdrs := map[string]string{"Authorization": "Bearer " + adminTok}
	aliceToken := env.login(t, "alice@example.com", "CustomerPass123!")

	// 1. Capture live dashboard before placing a new order.
	respCfg1, bodyCfg1 := env.doJSON(t, http.MethodGet, "/admin/api/config", nil, adminHdrs)
	if respCfg1.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/api/config #1 failed (%d): %s", respCfg1.StatusCode, string(bodyCfg1))
	}

	// 2. Place an order and capture payment with a deterministic X-Request-ID.
	variantID := env.variantIDBySKU(t, "TER-BTL-SLG")
	respChk, bodyChk := env.doJSON(t, http.MethodPost, "/api/v1/checkout", map[string]any{
		"items": []map[string]any{{"variant_id": variantID, "quantity": 2}},
		"shipping_address": map[string]any{
			"recipient_name": "Alice Chen", "line1": "742 Evergreen", "city": "SF", "postal_code": "94107", "country_code": "US",
		},
	}, map[string]string{
		"Authorization":   "Bearer " + aliceToken,
		"Idempotency-Key": "dash-live-001",
		"X-Request-ID":    "corr-checkout-001",
	})
	if respChk.StatusCode != http.StatusCreated {
		t.Fatalf("checkout failed (%d): %s", respChk.StatusCode, string(bodyChk))
	}
	var placed operations.PlaceOrderOutput
	_ = json.Unmarshal(bodyChk, &placed)

	respPay, bodyPay := env.doJSON(t, http.MethodPost, fmt.Sprintf("/api/v1/orders/%d/pay", placed.OrderID), map[string]any{}, map[string]string{
		"Authorization":   "Bearer " + aliceToken,
		"Idempotency-Key": "dash-pay-001",
		"X-Request-ID":    "corr-pay-001",
	})
	if respPay.StatusCode != http.StatusOK {
		t.Fatalf("pay order failed (%d): %s", respPay.StatusCode, string(bodyPay))
	}

	// 3. Re-fetch /admin/api/config: core.SetDashboardFunc MUST reflect live updated GMV/order count!
	respCfg2, bodyCfg2 := env.doJSON(t, http.MethodGet, "/admin/api/config", nil, adminHdrs)
	if respCfg2.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/api/config #2 failed (%d)", respCfg2.StatusCode)
	}
	if string(bodyCfg1) == string(bodyCfg2) {
		t.Fatalf("expected per-request SetDashboardFunc output to update after new order, but responses were identical")
	}

	// 4. Verify operation audit events from gosaz_audit_events are merged into /admin/api/activity and /admin/api/orders/{id}/history!
	respAct, bodyAct := env.doJSON(t, http.MethodGet, "/admin/api/activity?limit=25", nil, adminHdrs)
	if respAct.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/api/activity failed (%d): %s", respAct.StatusCode, string(bodyAct))
	}
	if !strings.Contains(string(bodyAct), "payments.capture") {
		t.Fatalf("expected merged operation audit event payments.capture in /admin/api/activity, got: %s", string(bodyAct))
	}

	respHist, bodyHist := env.doJSON(t, http.MethodGet, fmt.Sprintf("/admin/api/orders/%d/history", placed.OrderID), nil, adminHdrs)
	if respHist.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/api/orders/%d/history failed (%d): %s", placed.OrderID, respHist.StatusCode, string(bodyHist))
	}
	if !strings.Contains(string(bodyHist), "payments.capture") || !strings.Contains(string(bodyHist), "corr-pay-001") {
		t.Fatalf("expected payments.capture and correlation_id corr-pay-001 in order record history, got: %s", string(bodyHist))
	}

	// 5. Verify OperationOnlyFields remain in declared Fieldsets as read_only: true, required: false (Gosaz v0.7.0 #723)
	// and choice filters are emitted for StringField Choices (Gosaz v0.7.0 #721).
	respMeta, bodyMeta := env.doJSON(t, http.MethodGet, "/admin/api/meta/orders", nil, adminHdrs)
	if respMeta.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/api/meta/orders failed (%d): %s", respMeta.StatusCode, string(bodyMeta))
	}
	var meta struct {
		Fields []struct {
			Name     string `json:"name"`
			ReadOnly bool   `json:"read_only"`
			Required bool   `json:"required"`
		} `json:"fields"`
		Fieldsets []struct {
			Name   string   `json:"name"`
			Fields []string `json:"fields"`
		} `json:"fieldsets"`
		Filters []struct {
			Name string `json:"name"`
			Type string `json:"type"`
		} `json:"filters"`
	}
	if err := json.Unmarshal(bodyMeta, &meta); err != nil {
		t.Fatalf("decode orders metadata: %v", err)
	}
	foundStatusInFieldset := false
	for _, fs := range meta.Fieldsets {
		if fs.Name == "Order Lifecycle" {
			for _, f := range fs.Fields {
				if f == "status" {
					foundStatusInFieldset = true
				}
			}
		}
	}
	if !foundStatusInFieldset {
		t.Fatalf("expected OperationOnly field 'status' to stay in 'Order Lifecycle' fieldset, got %+v", meta.Fieldsets)
	}
	for _, f := range meta.Fields {
		if f.Name == "status" && (!f.ReadOnly || f.Required) {
			t.Fatalf("expected OperationOnly field 'status' to have ReadOnly=true, Required=false, got %+v", f)
		}
	}
	foundChoiceFilter := false
	for _, flt := range meta.Filters {
		if flt.Name == "status" && flt.Type == "choice" {
			foundChoiceFilter = true
		}
	}
	if !foundChoiceFilter {
		t.Fatalf("expected choice filter for orders.status, got %+v", meta.Filters)
	}

	// 6. Verify computed ListDisplay columns evaluate on Admin list endpoints (Gosaz v0.7.0 #721).
	for _, check := range []struct{ path, col string }{
		{"/admin/api/orders/", "FormattedTotal"},
		{"/admin/api/company_accounts/", "AvailableCredit"},
		{"/admin/api/gift_cards/", "FormattedBalance"},
		{"/admin/api/purchase_orders/", "FormattedTotalCost"},
	} {
		r, b := env.doJSON(t, http.MethodGet, check.path, nil, adminHdrs)
		if r.StatusCode != http.StatusOK || !strings.Contains(string(b), check.col) || !strings.Contains(string(b), "$") {
			t.Fatalf("expected computed column %s on %s, got (%d): %s", check.col, check.path, r.StatusCode, string(b))
		}
	}

	// 7. Verify Admin UI Extension SPA fallback for direct navigation /admin/ext/commerce-ops/ops-center (Gosaz v0.7.0 #721).
	reqExt, _ := http.NewRequest(http.MethodGet, env.Server.URL+"/admin/ext/commerce-ops/ops-center", nil)
	reqExt.Header.Set("Accept", "text/html")
	respExt, err := http.DefaultClient.Do(reqExt)
	if err != nil {
		t.Fatalf("GET /admin/ext/commerce-ops/ops-center: %v", err)
	}
	_ = respExt.Body.Close()
	if respExt.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 SPA fallback for /admin/ext/commerce-ops/ops-center, got %d", respExt.StatusCode)
	}
	respMissing, _ := env.doJSON(t, http.MethodGet, "/admin/ext/commerce-ops/does-not-exist.js", nil, nil)
	if respMissing.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for missing extension asset, got %d", respMissing.StatusCode)
	}
}

func TestGosazV07BearerLogoutRevokesSession(t *testing.T) {
	env := newTestEnv(t)

	tok := env.login(t, "bob@example.com", "CustomerPass123!")
	hdrs := map[string]string{"Authorization": "Bearer " + tok}

	respMe1, _ := env.doJSON(t, http.MethodGet, "/api/auth/me", nil, hdrs)
	if respMe1.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/auth/me before logout = %d, want 200", respMe1.StatusCode)
	}

	// Gosaz v0.7.0 #719: POST /api/auth/logout supports Authorization: Bearer token!
	respLogout, bodyLogout := env.doJSON(t, http.MethodPost, "/api/auth/logout", nil, hdrs)
	if respLogout.StatusCode != http.StatusOK && respLogout.StatusCode != http.StatusNoContent {
		t.Fatalf("POST /api/auth/logout with Bearer failed (%d): %s", respLogout.StatusCode, string(bodyLogout))
	}

	respMe2, _ := env.doJSON(t, http.MethodGet, "/api/auth/me", nil, hdrs)
	if respMe2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after Bearer logout, got %d", respMe2.StatusCode)
	}
}

func TestEnterpriseB2BQuotesCreditLimitAndWebhookOutbox(t *testing.T) {
	env := newTestEnv(t)

	aliceToken := env.login(t, "alice@example.com", "CustomerPass123!")
	adminToken := env.login(t, "admin@gosaz-shop.local", "AdminPass1234!")
	aliceHdrs := map[string]string{"Authorization": "Bearer " + aliceToken}
	adminHdrs := map[string]string{"Authorization": "Bearer " + adminToken}

	// 1. Alice lists her B2B accounts -> Acme Design Studio.
	respAcc, bodyAcc := env.doJSON(t, http.MethodGet, "/api/v1/b2b/my-accounts", nil, aliceHdrs)
	if respAcc.StatusCode != http.StatusOK || !strings.Contains(string(bodyAcc), "Acme Design Studio") {
		t.Fatalf("GET /api/v1/b2b/my-accounts failed (%d): %s", respAcc.StatusCode, string(bodyAcc))
	}
	var accResp struct {
		Accounts []struct {
			ID int64 `json:"id"`
		} `json:"accounts"`
	}
	_ = json.Unmarshal(bodyAcc, &accResp)
	acmeID := accResp.Accounts[0].ID

	// 2. Submit RFQ for 5x AETH-ANC-BLK -> volume price list ACME-CONTRACT-2026 applies ($229.00/unit = $1,145.00).
	varID := env.variantIDBySKU(t, "AETH-ANC-BLK")
	respSub, bodySub := env.doJSON(t, http.MethodPost, "/api/v1/b2b/quotes/submit", map[string]any{
		"company_id": acmeID,
		"items":      []map[string]any{{"variant_id": varID, "quantity": 5}},
		"notes":      "Audio lab bulk refresh",
	}, aliceHdrs)
	if respSub.StatusCode != http.StatusCreated {
		t.Fatalf("submit quote failed (%d): %s", respSub.StatusCode, string(bodySub))
	}
	var subOut operations.SubmitQuoteOutput
	_ = json.Unmarshal(bodySub, &subOut)
	if subOut.QuotedTotalCents != 5*22900 {
		t.Fatalf("expected contract volume total %d, got %d (%+v)", 5*22900, subOut.QuotedTotalCents, subOut)
	}

	// 3. Staff approves RFQ.
	respApp, bodyApp := env.doJSON(t, http.MethodPost, fmt.Sprintf("/api/v1/b2b/quotes/%d/approve", subOut.QuoteID), map[string]any{"valid_days": 30}, adminHdrs)
	if respApp.StatusCode != http.StatusOK {
		t.Fatalf("approve quote failed (%d): %s", respApp.StatusCode, string(bodyApp))
	}

	// 4. Buyer converts approved RFQ into live B2B order (idempotency-protected).
	convHdrs := map[string]string{
		"Authorization":   "Bearer " + aliceToken,
		"Idempotency-Key": "b2b-conv-001",
	}
	respConv, bodyConv := env.doJSON(t, http.MethodPost, fmt.Sprintf("/api/v1/b2b/quotes/%d/convert", subOut.QuoteID), map[string]any{}, convHdrs)
	if respConv.StatusCode != http.StatusCreated {
		t.Fatalf("convert quote failed (%d): %s", respConv.StatusCode, string(bodyConv))
	}
	var convOut operations.ConvertQuoteToOrderOutput
	_ = json.Unmarshal(bodyConv, &convOut)
	if convOut.OrderID == 0 || convOut.CreditUsedCents != 120000+5*22900 {
		t.Fatalf("unexpected B2B conversion output: %+v", convOut)
	}

	// 5. Post-commit operation.Effect must have enqueued webhook_deliveries for b2b.quote.converted!
	var outboxCount int
	if err := env.DB.QueryRow(`SELECT count(*) FROM webhook_deliveries WHERE event_type = 'b2b.quote.converted'`).Scan(&outboxCount); err != nil {
		t.Fatalf("query webhook_deliveries: %v", err)
	}
	if outboxCount < 1 {
		t.Fatalf("expected post-commit webhook_deliveries for b2b.quote.converted, got %d", outboxCount)
	}
}

func TestEnterpriseGiftCardLoyaltyAndWriteOnlyWebhookSecrets(t *testing.T) {
	env := newTestEnv(t)

	aliceToken := env.login(t, "alice@example.com", "CustomerPass123!")
	adminToken := env.login(t, "admin@gosaz-shop.local", "AdminPass1234!")
	aliceHdrs := map[string]string{"Authorization": "Bearer " + aliceToken}
	adminHdrs := map[string]string{"Authorization": "Bearer " + adminToken}

	// 1. Loyalty summary + redeem 500 points into a $5.00 store-credit GiftCard.
	respLoy, bodyLoy := env.doJSON(t, http.MethodGet, "/api/v1/loyalty/summary", nil, aliceHdrs)
	if respLoy.StatusCode != http.StatusOK || !strings.Contains(string(bodyLoy), `"vip"`) {
		t.Fatalf("GET /api/v1/loyalty/summary failed (%d): %s", respLoy.StatusCode, string(bodyLoy))
	}
	respRedeemPts, bodyRedeemPts := env.doJSON(t, http.MethodPost, "/api/v1/loyalty/redeem", map[string]any{"points": 500}, map[string]string{
		"Authorization":   "Bearer " + aliceToken,
		"Idempotency-Key": "loy-redeem-001",
	})
	if respRedeemPts.StatusCode != http.StatusCreated {
		t.Fatalf("redeem loyalty points failed (%d): %s", respRedeemPts.StatusCode, string(bodyRedeemPts))
	}
	var loyOut operations.RedeemLoyaltyPointsOutput
	_ = json.Unmarshal(bodyRedeemPts, &loyOut)
	if loyOut.CreditCents != 500 || !strings.HasPrefix(loyOut.GiftCardCode, "LOY-") {
		t.Fatalf("unexpected loyalty redemption output: %+v", loyOut)
	}

	// 2. Lookup seeded GIFT-VIP-100 ($100.00) and pay a new order with it.
	respLookup, bodyLookup := env.doJSON(t, http.MethodGet, "/api/v1/giftcards/lookup?code=GIFT-VIP-100", nil, nil)
	if respLookup.StatusCode != http.StatusOK || !strings.Contains(string(bodyLookup), `"balance_cents":10000`) {
		t.Fatalf("gift card lookup failed (%d): %s", respLookup.StatusCode, string(bodyLookup))
	}

	varID := env.variantIDBySKU(t, "TER-BTL-SLG") // $38.00
	respChk, bodyChk := env.doJSON(t, http.MethodPost, "/api/v1/checkout", map[string]any{
		"items": []map[string]any{{"variant_id": varID, "quantity": 1}},
		"shipping_address": map[string]any{
			"recipient_name": "Alice Chen", "line1": "742 Evergreen", "city": "SF", "postal_code": "94107", "country_code": "US",
		},
	}, map[string]string{
		"Authorization":   "Bearer " + aliceToken,
		"Idempotency-Key": "gc-order-001",
	})
	if respChk.StatusCode != http.StatusCreated {
		t.Fatalf("checkout for gift card payment failed (%d): %s", respChk.StatusCode, string(bodyChk))
	}
	var placed operations.PlaceOrderOutput
	_ = json.Unmarshal(bodyChk, &placed)

	respGC, bodyGC := env.doJSON(t, http.MethodPost, "/api/v1/giftcards/redeem", map[string]any{
		"code":     "GIFT-VIP-100",
		"order_id": placed.OrderID,
	}, map[string]string{
		"Authorization":   "Bearer " + aliceToken,
		"Idempotency-Key": "gc-pay-001",
	})
	if respGC.StatusCode != http.StatusOK {
		t.Fatalf("gift card redeem failed (%d): %s", respGC.StatusCode, string(bodyGC))
	}
	var gcOut operations.RedeemGiftCardOutput
	_ = json.Unmarshal(bodyGC, &gcOut)
	if gcOut.OrderStatus != "paid" || gcOut.RemainingBalance != 10000-placed.TotalCents || gcOut.LoyaltyEarned <= 0 {
		t.Fatalf("unexpected gift card redeem output: %+v (order total=%d)", gcOut, placed.TotalCents)
	}

	// 3. Verify WebhookEndpoint.secret (schema.WriteOnly) is NEVER leaked in REST responses!
	respEP, bodyEP := env.doJSON(t, http.MethodGet, "/api/v1/webhook-endpoints/", nil, adminHdrs)
	if respEP.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/webhook-endpoints/ failed (%d): %s", respEP.StatusCode, string(bodyEP))
	}
	if strings.Contains(string(bodyEP), "whsec_demo") {
		t.Fatalf("security failure: write-only webhook secret leaked in REST response: %s", string(bodyEP))
	}
}

func TestEnterpriseProcurementPOReceivingTransfersAndBackInStockAlerts(t *testing.T) {
	env := newTestEnv(t)

	adminToken := env.login(t, "admin@gosaz-shop.local", "AdminPass1234!")
	adminHdrs := map[string]string{"Authorization": "Bearer " + adminToken}

	// 1. Receive seeded PO-2026-DEMO01 (+20 units of AETH-EAR-BLK at US-EAST) -> triggers BackInStockAlert!
	var poID int64
	if err := env.DB.QueryRow(`SELECT id FROM purchase_orders WHERE po_number = 'PO-2026-DEMO01'`).Scan(&poID); err != nil {
		t.Fatalf("lookup seeded PO: %v", err)
	}
	varID := env.variantIDBySKU(t, "AETH-TWS-BLK")
	whEast := env.warehouseIDByCode(t, "US-EAST")
	whWest := env.warehouseIDByCode(t, "US-WEST")

	var beforeOnHand int32
	_ = env.DB.QueryRow(`SELECT on_hand FROM stock_items WHERE warehouse_id = $1 AND variant_id = $2`, whEast, varID).Scan(&beforeOnHand)

	respRec, bodyRec := env.doJSON(t, http.MethodPost, fmt.Sprintf("/api/v1/procurement/purchase-orders/%d/receive", poID), map[string]any{}, adminHdrs)
	if respRec.StatusCode != http.StatusOK {
		t.Fatalf("receive PO failed (%d): %s", respRec.StatusCode, string(bodyRec))
	}
	var afterOnHand int32
	_ = env.DB.QueryRow(`SELECT on_hand FROM stock_items WHERE warehouse_id = $1 AND variant_id = $2`, whEast, varID).Scan(&afterOnHand)
	if afterOnHand != beforeOnHand+20 {
		t.Fatalf("expected US-EAST on_hand=%d after PO receipt, got %d", beforeOnHand+20, afterOnHand)
	}

	// Bob's BackInStockAlert for AETH-EAR-BLK must have been flipped to 'notified' by post-commit effect!
	var alertStatus string
	if err := env.DB.QueryRow(`SELECT status FROM back_in_stock_alerts WHERE email = 'bob@example.com' AND variant_id = $1`, varID).Scan(&alertStatus); err != nil {
		t.Fatalf("query back_in_stock_alerts: %v", err)
	}
	if alertStatus != "notified" {
		t.Fatalf("expected back-in-stock alert status 'notified', got %q", alertStatus)
	}

	// 2. Dispatch and complete an inter-warehouse StockTransfer (US-EAST -> US-WEST, 5 units).
	var westBefore int32
	_ = env.DB.QueryRow(`SELECT COALESCE(on_hand, 0) FROM stock_items WHERE warehouse_id = $1 AND variant_id = $2`, whWest, varID).Scan(&westBefore)

	respDisp, bodyDisp := env.doJSON(t, http.MethodPost, "/api/v1/inventory/transfers/dispatch", map[string]any{
		"from_warehouse_id": whEast,
		"to_warehouse_id":   whWest,
		"variant_id":        varID,
		"quantity":          5,
		"notes":             "West coast restock",
	}, adminHdrs)
	if respDisp.StatusCode != http.StatusCreated {
		t.Fatalf("dispatch transfer failed (%d): %s", respDisp.StatusCode, string(bodyDisp))
	}
	var dispOut operations.DispatchStockTransferOutput
	_ = json.Unmarshal(bodyDisp, &dispOut)

	respComp, bodyComp := env.doJSON(t, http.MethodPost, fmt.Sprintf("/api/v1/inventory/transfers/%d/complete", dispOut.TransferID), map[string]any{}, adminHdrs)
	if respComp.StatusCode != http.StatusOK {
		t.Fatalf("complete transfer failed (%d): %s", respComp.StatusCode, string(bodyComp))
	}

	var westAfter int32
	_ = env.DB.QueryRow(`SELECT on_hand FROM stock_items WHERE warehouse_id = $1 AND variant_id = $2`, whWest, varID).Scan(&westAfter)
	if westAfter != westBefore+5 {
		t.Fatalf("expected US-WEST on_hand=%d after transfer, got %d", westBefore+5, westAfter)
	}
}

func TestIssue5FixesSavedViewsAndStorefrontContract(t *testing.T) {
	env := newTestEnv(t)

	// 1. All seeded saved views must use Admin table/route slugs (no Go struct PascalCase names).
	var badSlugs int
	if err := env.DB.QueryRow(`SELECT count(*) FROM gosaz_admin_saved_views WHERE model ~ '[A-Z]'`).Scan(&badSlugs); err != nil {
		t.Fatalf("query saved views: %v", err)
	}
	if badSlugs != 0 {
		t.Fatalf("found %d saved views with uppercase Go struct names instead of route slugs", badSlugs)
	}

	// 2. Storefront HTML must not reference external Unsplash images, must have h1, and high-contrast primary accent.
	respHome, bodyHome := env.doJSON(t, http.MethodGet, "/", nil, nil)
	if respHome.StatusCode != http.StatusOK {
		t.Fatalf("GET / failed (%d)", respHome.StatusCode)
	}
	htmlStr := string(bodyHome)
	if strings.Contains(htmlStr, "unsplash.com") {
		t.Fatalf("storefront HTML still contains external unsplash URL")
	}
	if !strings.Contains(htmlStr, "<h1>") || !strings.Contains(htmlStr, "#1d4ed8") {
		t.Fatalf("storefront HTML missing accessible h1 or WCAG AA accent color")
	}

	// 3. Storefront product detail endpoint returns native JSON attributes and published reviews.
	respDetail, bodyDetail := env.doJSON(t, http.MethodGet, "/api/v1/storefront/products/aether-studio-anc", nil, nil)
	if respDetail.StatusCode != http.StatusOK {
		t.Fatalf("GET product detail failed (%d): %s", respDetail.StatusCode, string(bodyDetail))
	}
	var detail map[string]any
	if err := json.Unmarshal(bodyDetail, &detail); err != nil {
		t.Fatalf("decode product detail: %v", err)
	}
	if _, ok := detail["attributes"].(map[string]any); !ok {
		t.Fatalf("expected native JSON object for detail.attributes, got %T", detail["attributes"])
	}
}
