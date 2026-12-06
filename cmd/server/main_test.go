package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/bootstrap"
	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/ecommerce-example/app/seeder"
	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/identity"
	gosazlog "github.com/gosaz-dev/gosaz/log"
	"github.com/gosaz-dev/gosaz/orm"
)

func setupTestServer(t *testing.T) (*httptest.Server, *db.DB, *identity.IdentitySystem) {
	t.Helper()
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test.sqlite")
	cfg := config.NewConfig()
	cfg.Set("database.driver", "sqlite3")
	cfg.Set("database.name", dbPath)
	cfg.Set("security.csrf_exempt_paths", []string{"/admin/api", "/api"})
	database, err := db.NewDBFromConfig(cfg)
	if err != nil {
		t.Fatalf("open sqlite db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	settings := config.LoadSettings(cfg)
	settings.Admin.Enabled = true
	settings.Admin.Path = "/admin"
	logger, _ := gosazlog.NewLogger(true)

	migrationsRoot := filepath.Join("..", "..", "migrations")
	srv, err := bootstrap.BuildServer(context.Background(), cfg, settings, logger, database, migrationsRoot)
	if err != nil {
		t.Fatalf("bootstrap.BuildServer: %v", err)
	}
	idSys, err := identity.SetupIdentitySystem(database, nil)
	if err != nil {
		t.Fatalf("identity setup: %v", err)
	}
	ts := httptest.NewServer(srv.Handler)
	t.Cleanup(ts.Close)
	return ts, database, idSys
}

func doJSON(t *testing.T, method, url, token string, body interface{}, extraHeaders map[string]string) (*http.Response, map[string]interface{}) {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req, err := http.NewRequest(method, url, &buf)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s failed: %v", method, url, err)
	}
	defer resp.Body.Close()
	var parsed map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&parsed)
	return resp, parsed
}

func TestEcommerceEndToEnd(t *testing.T) {
	ts, database, idSys := setupTestServer(t)

	// 1. Seeder idempotency
	if err := seeder.SeedIfEmpty(context.Background(), database, idSys); err != nil {
		t.Fatalf("second SeedIfEmpty failed: %v", err)
	}

	// 2. Health & Storefront
	resp, err := http.Get(ts.URL + "/health")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /health failed: err=%v status=%v", err, resp)
	}
	_ = resp.Body.Close()

	resp, err = http.Get(ts.URL + "/")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("GET / failed: err=%v status=%v", err, resp)
	}
	_ = resp.Body.Close()

	// 3. ReadOnly ViewSet enforcement on /api/v1/categories/
	r, _ := doJSON(t, http.MethodGet, ts.URL+"/api/v1/categories/", "", nil, nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/categories/ expected 200, got %d", r.StatusCode)
	}
	r, _ = doJSON(t, http.MethodPost, ts.URL+"/api/v1/categories/", "", map[string]string{"name": "Illegal"}, nil)
	if r.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/v1/categories/ expected 405, got %d", r.StatusCode)
	}

	// 4. FilterSet search & catalog stats
	r, searchData := doJSON(t, http.MethodGet, ts.URL+"/api/v1/catalog/search?q=GosazBook&in_stock=true", "", nil, nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/catalog/search expected 200, got %d", r.StatusCode)
	}
	if int(searchData["count"].(float64)) != 1 {
		t.Fatalf("expected 1 GosazBook result, got %v", searchData["count"])
	}
	r, statsData := doJSON(t, http.MethodGet, ts.URL+"/api/v1/catalog/stats", "", nil, nil)
	if r.StatusCode != http.StatusOK || int(statsData["active_products"].(float64)) != 8 {
		t.Fatalf("unexpected catalog stats: status=%d data=%v", r.StatusCode, statsData)
	}

	// 5. Customer login (Alice VIP)
	r, loginData := doJSON(t, http.MethodPost, ts.URL+"/api/auth/login", "", map[string]string{
		"username": "alice@example.com",
		"password": "Customer123!",
	}, nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("alice login failed: status=%d data=%v", r.StatusCode, loginData)
	}
	aliceToken, _ := loginData["session_key"].(string)
	if aliceToken == "" {
		t.Fatalf("expected session_key in login response, got %v", loginData)
	}

	// 6. Cart -> Coupon (GOSAZ20) -> Atomic Checkout -> Idempotency Replay -> Cancel & Stock Restore
	prodMgr, err := orm.NewManagerWithDB[catalog.Product]("products", database)
	if err != nil {
		t.Fatalf("init product manager: %v", err)
	}
	prodQS, _ := prodMgr.Filter(catalog.ProductFieldsInstance.Sku.Eq("MECH-75-PRO"))
	mech, err := prodQS.Get(context.Background())
	if err != nil {
		t.Fatalf("fetch mech product: %v", err)
	}
	initialStock := mech.StockQuantity

	r, addData := doJSON(t, http.MethodPost, ts.URL+"/api/v1/cart/items", aliceToken, map[string]interface{}{
		"product_id": mech.Id,
		"quantity":   2,
	}, nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("add cart item failed: %d data=%v", r.StatusCode, addData)
	}

	r, cartData := doJSON(t, http.MethodPost, ts.URL+"/api/v1/cart/apply-coupon", aliceToken, map[string]string{
		"code": "GOSAZ20",
	}, nil)
	if r.StatusCode != http.StatusOK || cartData["coupon_code"] != "GOSAZ20" {
		t.Fatalf("apply coupon failed: status=%d data=%v", r.StatusCode, cartData)
	}

	idemHeaders := map[string]string{"Idempotency-Key": "test-idem-1"}
	r, chkData := doJSON(t, http.MethodPost, ts.URL+"/api/v1/orders/checkout", aliceToken, map[string]string{
		"recipient_name": "Alice Walker",
		"line1":          "742 Market Street",
		"city":           "San Francisco",
		"postal_code":    "94103",
	}, idemHeaders)
	if r.StatusCode != http.StatusCreated {
		t.Fatalf("checkout failed: status=%d data=%v", r.StatusCode, chkData)
	}
	orderMap := chkData["order"].(map[string]interface{})
	orderID := int64(orderMap["id"].(float64))

	// Replay with same Idempotency-Key
	rReplay, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/orders/checkout", aliceToken, map[string]string{}, idemHeaders)
	if rReplay.StatusCode != http.StatusCreated || rReplay.Header.Get("X-Idempotent-Replay") != "true" {
		t.Fatalf("expected idempotent replay, got status=%d header=%q", rReplay.StatusCode, rReplay.Header.Get("X-Idempotent-Replay"))
	}

	// Verify stock decremented
	mechAfter, _ := prodQS.Get(context.Background())
	if mechAfter.StockQuantity != initialStock-2 {
		t.Fatalf("expected stock %d, got %d", initialStock-2, mechAfter.StockQuantity)
	}

	// Oversell check returns 409 Conflict
	rOversell, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/orders/checkout", aliceToken, map[string]interface{}{
		"items": []map[string]interface{}{{"product_id": mech.Id, "quantity": 9999}},
	}, nil)
	if rOversell.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 Conflict on oversell, got %d", rOversell.StatusCode)
	}

	// Cancel order and verify stock restored
	rCancel, _ := doJSON(t, http.MethodPost, fmt.Sprintf("%s/api/v1/orders/%d/cancel", ts.URL, orderID), aliceToken, nil, nil)
	if rCancel.StatusCode != http.StatusOK {
		t.Fatalf("cancel order failed: %d", rCancel.StatusCode)
	}
	mechRestored, _ := prodQS.Get(context.Background())
	if mechRestored.StockQuantity != initialStock {
		t.Fatalf("expected restored stock %d, got %d", initialStock, mechRestored.StockQuantity)
	}

	// 7. Submit review & verify rating rollup
	rRev, _ := doJSON(t, http.MethodPost, ts.URL+"/api/v1/reviews/submit", aliceToken, map[string]interface{}{
		"product_id": mech.Id,
		"rating":     5,
		"title":      "Crisp tactile feel",
		"body":       "Love the gasket mount and QMK support.",
	}, nil)
	if rRev.StatusCode != http.StatusCreated {
		t.Fatalf("submit review failed: %d", rRev.StatusCode)
	}
	mechRated, _ := prodQS.Get(context.Background())
	if mechRated.RatingCount != 1 || mechRated.RatingAverage != 5.0 {
		t.Fatalf("expected rating_count=1 rating_average=5, got %d / %v", mechRated.RatingCount, mechRated.RatingAverage)
	}

	// 8. Admin login: staff allowed, non-staff rejected
	rAdminOK, adminData := doJSON(t, http.MethodPost, ts.URL+"/admin/api/login", "", map[string]string{
		"username": "admin@gosaz-shop.local",
		"password": "Admin123!",
	}, nil)
	if rAdminOK.StatusCode != http.StatusOK || adminData["token"] == "" {
		t.Fatalf("admin login failed: status=%d data=%v", rAdminOK.StatusCode, adminData)
	}
	rAdminDenied, _ := doJSON(t, http.MethodPost, ts.URL+"/admin/api/login", "", map[string]string{
		"username": "alice@example.com",
		"password": "Customer123!",
	}, nil)
	if rAdminDenied.StatusCode == http.StatusOK {
		t.Fatalf("expected non-staff customer to be denied admin login")
	}
}
