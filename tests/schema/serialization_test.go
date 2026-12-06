package schema_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
)

func decodeMap(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("decode json: %v body=%s", err, string(body))
	}
	return m
}

func decodeList(t *testing.T, body []byte) []map[string]any {
	t.Helper()
	// could be paginated envelope or plain list
	var env struct {
		Results []map[string]any `json:"results"`
	}
	if err := json.Unmarshal(body, &env); err == nil && env.Results != nil {
		return env.Results
	}
	var arr []map[string]any
	if err := json.Unmarshal(body, &arr); err != nil {
		t.Fatalf("decode list: %v body=%s", err, string(body))
	}
	return arr
}

func mapHasFloatValue(m map[string]any, want float64) (string, bool) {
	for k, v := range m {
		switch n := v.(type) {
		case float64:
			if n == want {
				return k, true
			}
		}
	}
	return "", false
}

// covers: F-schema-034
func TestSerialization_CostPriceNeverExposed(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()
	db := app.DB.DB
	rebind := app.DB.Rebind

	// List and pick a real product id (don't hard-code 1).
	resp, body := app.DoJSON(t, http.MethodGet, "/api/v1/products/", "", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/products/ status=%d body=%s", resp.StatusCode, string(body))
	}
	items := decodeList(t, body)
	if len(items) == 0 {
		t.Fatalf("expected products in list")
	}
	var pickedID int64
	var pickedIdx int = -1
	for i, it := range items {
		idv, ok := it["id"].(float64)
		if !ok {
			continue
		}
		pickedID = int64(idv)
		pickedIdx = i
		break
	}
	if pickedID == 0 {
		t.Fatalf("no numeric id found in product list: %s", string(body))
	}

	// Give the picked product a real cost_price so the field is non-null.
	const costPrice = 12.34
	if _, err := db.ExecContext(ctx, rebind("UPDATE products SET cost_price = $1 WHERE id = $2"), costPrice, pickedID); err != nil {
		t.Fatalf("update cost_price: %v", err)
	}
	var gotCost float64
	if err := db.QueryRowContext(ctx, rebind("SELECT cost_price FROM products WHERE id = $1"), pickedID).Scan(&gotCost); err != nil {
		t.Fatalf("select cost_price: %v", err)
	}
	if gotCost != costPrice {
		t.Fatalf("stored cost_price=%v, want %v", gotCost, costPrice)
	}

	// Re-fetch list and assert the picked product does not expose cost_price.
	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/products/", "", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/products/ status=%d body=%s", resp.StatusCode, string(body))
	}
	items = decodeList(t, body)
	var listItem map[string]any
	for _, it := range items {
		if idv, ok := it["id"].(float64); ok && int64(idv) == pickedID {
			listItem = it
			break
		}
	}
	if listItem == nil {
		t.Fatalf("picked product id=%d not found in list after update (pickedIdx=%d)", pickedID, pickedIdx)
	}
	if _, ok := listItem["cost_price"]; ok {
		t.Fatalf("list item exposed cost_price: %v", listItem["cost_price"])
	}
	if _, ok := listItem["costPrice"]; ok {
		t.Fatalf("list item exposed costPrice: %v", listItem["costPrice"])
	}
	if k, ok := mapHasFloatValue(listItem, costPrice); ok {
		t.Fatalf("list item exposed cost_price value under key %q: %v", k, listItem[k])
	}

	// Detail for THAT product must not expose cost_price under any name.
	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/products/"+strconv.FormatInt(pickedID, 10), "", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/products/%d status=%d body=%s", pickedID, resp.StatusCode, string(body))
	}
	detail := decodeMap(t, body)
	if _, ok := detail["cost_price"]; ok {
		t.Fatalf("detail exposed cost_price: %v", detail["cost_price"])
	}
	if _, ok := detail["costPrice"]; ok {
		t.Fatalf("detail exposed costPrice: %v", detail["costPrice"])
	}
	if k, ok := mapHasFloatValue(detail, costPrice); ok {
		t.Fatalf("detail exposed cost_price value under key %q: %v", k, detail[k])
	}
}

// covers: F-schema-033, F-schema-065
func TestSerialization_EditableFalse_PublicIDAndViewCount(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()
	db := app.DB.DB
	rebind := app.DB.Rebind
	_ = ctx

	alice := app.Login(t, harness.AliceUsername, harness.AlicePassword)

	// --- orders.public_id is Editable(false): create request sending public_id must not control stored value ---
	sentPublicID := "00000000-0000-0000-0000-000000000001"
	resp, body := app.DoJSON(t, http.MethodPost, "/api/v1/orders/", alice, map[string]any{
		"order_number":   "ORD-EDITPUB-1",
		"customer_email": harness.AliceEmail,
		"subtotal":       10,
		"total":          10,
		"public_id":      sentPublicID,
	}, nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create order with public_id: expected 201, got %d body=%s", resp.StatusCode, string(body))
	}
	created := decodeMap(t, body)
	idVal, ok := created["id"].(float64)
	if !ok {
		t.Fatalf("create response missing numeric id: %s", string(body))
	}
	orderID := int64(idVal)
	if orderID == 0 {
		t.Fatalf("create response has id=0: %s", string(body))
	}
	var storedPublicID string
	if err := db.QueryRow(rebind(`SELECT public_id FROM orders WHERE id=$1`), orderID).Scan(&storedPublicID); err != nil {
		t.Fatalf("select public_id: %v", err)
	}
	if storedPublicID == "" {
		t.Fatalf("stored public_id is empty; BeforeSave should fill it")
	}
	if storedPublicID == sentPublicID {
		t.Fatalf("stored public_id was overridden by client: %q", storedPublicID)
	}

	// PATCH public_id: must return 200 and stored value must remain unchanged.
	var beforePatchPublicID string
	if err := db.QueryRow(rebind(`SELECT public_id FROM orders WHERE id=$1`), orderID).Scan(&beforePatchPublicID); err != nil {
		t.Fatalf("select public_id before patch: %v", err)
	}
	resp2, body2 := app.DoJSON(t, http.MethodPatch, "/api/v1/orders/"+strconv.FormatInt(orderID, 10), alice, map[string]any{
		"public_id": "99999999-9999-9999-9999-999999999999",
	}, nil)
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("patch public_id: expected 200, got %d body=%s", resp2.StatusCode, string(body2))
	}
	var afterPatchPublicID string
	if err := db.QueryRow(rebind(`SELECT public_id FROM orders WHERE id=$1`), orderID).Scan(&afterPatchPublicID); err != nil {
		t.Fatalf("select public_id after patch: %v", err)
	}
	if afterPatchPublicID != beforePatchPublicID {
		t.Fatalf("public_id changed from %q to %q after PATCH", beforePatchPublicID, afterPatchPublicID)
	}

	// --- products.view_count is Editable(false): PATCH sending view_count must return 200 and not change stored value ---
	admin := app.Login(t, harness.AdminUsername, harness.AdminPassword)
	var prodID int64
	var beforeVC int
	if err := db.QueryRow(rebind(`SELECT id, view_count FROM products ORDER BY id LIMIT 1`)).Scan(&prodID, &beforeVC); err != nil {
		t.Fatalf("select product: %v", err)
	}
	resp3, body3 := app.DoJSON(t, http.MethodPatch, "/api/v1/products/"+strconv.FormatInt(prodID, 10), admin, map[string]any{
		"view_count": beforeVC + 999,
	}, nil)
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("patch view_count: expected 200, got %d body=%s", resp3.StatusCode, string(body3))
	}
	var afterVC int
	if err := db.QueryRow(rebind(`SELECT view_count FROM products WHERE id=$1`), prodID).Scan(&afterVC); err != nil {
		t.Fatalf("select view_count after patch: %v", err)
	}
	if afterVC != beforeVC {
		t.Fatalf("view_count changed from %d to %d after PATCH", beforeVC, afterVC)
	}
}
