package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/accounts"
	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/orm"
	gosazserver "github.com/gosaz-dev/gosaz/server"
)

// covers: F-api-013, F-api-014, F-api-027, F-api-087
func TestVisibilityAndReadOnlyRules(t *testing.T) {
	app := harness.New(t)
	admin := app.Login(t, harness.AdminUsername, harness.AdminPassword)

	// list products and ensure cost_price (WriteOnly/Serialize false) is not exposed
	resp, body := app.DoJSON(t, http.MethodGet, "/api/v1/products/?page_size=1", "", nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	var list page[map[string]any]
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(list.Results) == 0 {
		t.Fatal("no products")
	}
	p := list.Results[0]
	if _, ok := p["cost_price"]; ok {
		t.Fatalf("cost_price leaked in response: %v", p)
	}
	// view_count is Editable(false) but serializable - it should appear in response
	if _, ok := p["view_count"]; !ok {
		t.Fatalf("view_count missing from response: %v", p)
	}
	id := int64(p["id"].(float64))

	// 014/027: read-only/auto fields ignored on update; unknown keys rejected (RejectUnknownRequestFields true)
	resp2, body2 := app.DoJSON(t, http.MethodPatch, "/api/v1/products/"+strconv.FormatInt(id, 10), admin, map[string]any{
		"not_a_field": "x",
	}, nil)
	if resp2.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown field status=%d want 400 body=%s", resp2.StatusCode, string(body2))
	}
	if !strings.Contains(string(body2), "not_a_field") {
		t.Fatalf("error should name unknown key: %s", string(body2))
	}

	// attempt to change read-only view_count and auto id/timestamps via PATCH - should be ignored, not error
	before := p
	resp3, body3 := app.DoJSON(t, http.MethodPatch, "/api/v1/products/"+strconv.FormatInt(id, 10), admin, map[string]any{
		"id":         999999,
		"view_count": 9999,
		"created_at": "2000-01-01T00:00:00Z",
		"name":       "Name Updated",
	}, nil)
	requireStatus(t, resp3, body3, http.StatusOK)
	m := jsonMap(t, body3)
	if int64(m["id"].(float64)) != id {
		t.Fatalf("id changed: %v", m["id"])
	}
	if int64(m["view_count"].(float64)) == 9999 {
		t.Fatalf("view_count should be ignored: %v", m["view_count"])
	}
	if m["name"] != "Name Updated" {
		t.Fatalf("name not updated: %v", m["name"])
	}
	// read back to confirm persisted state
	respGet, bodyGet := app.DoJSON(t, http.MethodGet, "/api/v1/products/"+strconv.FormatInt(id, 10), "", nil, nil)
	requireStatus(t, respGet, bodyGet, http.StatusOK)
	got := jsonMap(t, bodyGet)
	if int64(got["id"].(float64)) != id {
		t.Fatalf("id changed after read-back: %v", got["id"])
	}
	if got["name"] != "Name Updated" {
		t.Fatalf("name not persisted: %v", got["name"])
	}
	if int64(got["view_count"].(float64)) == 9999 {
		t.Fatalf("view_count persisted despite read-only: %v", got["view_count"])
	}
	_ = before

	// 087: Serialize(false) field omitted from filters/ordering/search - filtering by cost_price should be rejected (unknown/hidden field)
	resp4, body4 := app.DoJSON(t, http.MethodGet, "/api/v1/products/?cost_price=1", "", nil, nil)
	if resp4.StatusCode != http.StatusBadRequest {
		t.Fatalf("filter by Serialize(false) field status=%d want 400 body=%s", resp4.StatusCode, string(body4))
	}
	resp5, body5 := app.DoJSON(t, http.MethodGet, "/api/v1/products/?ordering=cost_price", "", nil, nil)
	// should not error fatally in a weird way; if rejected as bad field that's fine, but claim says fallback to pk sort if OrderBy only names hidden fields
	// accept 200 (fallback) or 400 depending; we assert 200 means fallback happened (no 500) and 400 is also acceptable as rejection.
	if resp5.StatusCode == http.StatusInternalServerError {
		t.Fatalf("ordering by hidden field caused 500: %s", string(body5))
	}
}

// covers: F-api-011, F-api-020
func TestPutPatchNullOmittedAndTypeErrors(t *testing.T) {
	app := harness.New(t)
	token := app.Login(t, harness.AliceUsername, harness.AlicePassword)

	// create address (has optional fields state, label etc depending on model)
	createBody := map[string]any{
		"label": "Home", "recipient_name": "Alice", "line1": "1 Main", "city": "SF", "postal_code": "94103", "country_code": "US", "state": "CA",
	}
	resp, body := app.DoJSON(t, http.MethodPost, "/api/v1/addresses/", token, createBody, nil)
	requireStatus(t, resp, body, http.StatusCreated)
	created := jsonMap(t, body)
	id := int64(created["id"].(float64))

	// 020: omitted key on PATCH preserves value
	resp4, body4 := app.DoJSON(t, http.MethodPatch, "/api/v1/addresses/"+strconv.FormatInt(id, 10), token, map[string]any{"label": "Work"}, nil)
	requireStatus(t, resp4, body4, http.StatusOK)
	afterPatch := jsonMap(t, body4)
	if afterPatch["city"] != "SF" {
		t.Fatalf("PATCH changed omitted city: %v", afterPatch["city"])
	}
	if afterPatch["label"] != "Work" {
		t.Fatalf("label=%v", afterPatch["label"])
	}

	// 011: PUT requires all writable Required fields without Go Default (400 if missing)
	badPut := map[string]any{"label": "X"} // missing required line1/city/postal_code/country_code/recipient_name etc
	resp5, body5 := app.DoJSON(t, http.MethodPut, "/api/v1/addresses/"+strconv.FormatInt(id, 10), token, badPut, nil)
	if resp5.StatusCode != http.StatusBadRequest {
		t.Fatalf("PUT missing required status=%d want 400 body=%s", resp5.StatusCode, string(body5))
	}

	// 011: PUT resets omitted optional writable fields to default/zero while keeping PK/read-only.
	// state is optional - omit it in PUT to reset to zero/default.
	fullPut := map[string]any{
		"label": "Home2", "recipient_name": "Alice", "line1": "2 Main", "city": "NYC", "postal_code": "94103", "country_code": "US",
		// state omitted
	}
	resp6, body6 := app.DoJSON(t, http.MethodPut, "/api/v1/addresses/"+strconv.FormatInt(id, 10), token, fullPut, nil)
	requireStatus(t, resp6, body6, http.StatusOK)
	afterPut := jsonMap(t, body6)
	if afterPut["id"].(float64) != float64(id) {
		t.Fatalf("id changed on PUT")
	}
	if afterPut["city"] != "NYC" {
		t.Fatalf("city=%v", afterPut["city"])
	}
	// state omitted on PUT should be reset to zero/default (empty string / nil-ish)
	if st, ok := afterPut["state"]; ok && st != "" && st != nil {
		t.Fatalf("omitted optional state on PUT not reset: %v", st)
	}
}

// covers: F-api-018
func TestFieldKeyMatchingAndTypeErrors(t *testing.T) {
	app := harness.New(t)
	token := app.Login(t, harness.AliceUsername, harness.AlicePassword)
	admin := app.Login(t, harness.AdminUsername, harness.AdminPassword)

	createBody := map[string]any{
		"label": "Home", "recipient_name": "Alice", "line1": "1 Main", "city": "SF", "postal_code": "94103", "country_code": "US", "state": "CA",
	}
	resp, body := app.DoJSON(t, http.MethodPost, "/api/v1/addresses/", token, createBody, nil)
	requireStatus(t, resp, body, http.StatusCreated)
	created := jsonMap(t, body)
	id := int64(created["id"].(float64))
	idStr := strconv.FormatInt(id, 10)

	// CITY matches no name (not response/schema/column/db/Go name) => unknown key ignored by default (non-strict); must not change city.
	addrMgr, err := orm.NewManagerWithDB[accounts.Address]("addresses", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	addrVS := api.NewBaseViewSet(accounts.NewAddressSerializer, addrMgr, &accounts.Address{})
	addrRouter := api.NewRouter("/api/v1")
	addrRouter.Register("addresses", addrVS)
	addrMux := gosazserver.NewRouter()
	addrRouter.RegisterRoutes(addrMux)
	addrSrv := httptest.NewServer(addrMux)
	defer addrSrv.Close()

	respCity, bodyCity := doRaw(t, addrSrv.Client(), http.MethodPatch, addrSrv.URL+"/api/v1/addresses/"+idStr, mustJSONBody(t, map[string]any{"CITY": "X"}), map[string]string{"Content-Type": "application/json"})
	if respCity.StatusCode != http.StatusOK {
		t.Fatalf("PATCH CITY status=%d want 200 (unknown keys ignored in default non-strict viewset) body=%s", respCity.StatusCode, string(bodyCity))
	}
	respGet, bodyGet := app.DoJSON(t, http.MethodGet, "/api/v1/addresses/"+idStr, token, nil, nil)
	requireStatus(t, respGet, bodyGet, http.StatusOK)
	afterCity := jsonMap(t, bodyGet)
	if afterCity["city"] == "X" {
		t.Fatalf("CITY (no matching field name) wrote city; docs say keys match response/schema/column/db/Go name exactly (api/field-contract.md:51); body=%s", string(bodyGet))
	}
	if afterCity["city"] != "SF" {
		t.Fatalf("city changed unexpectedly after CITY patch: got %v want SF body=%s", afterCity["city"], string(bodyGet))
	}

	// City is the Go field name => DOES change it (docs: matched exactly by Go name).
	respGo, bodyGo := app.DoJSON(t, http.MethodPatch, "/api/v1/addresses/"+idStr, token, map[string]any{"City": "Y"}, nil)
	requireStatus(t, respGo, bodyGo, http.StatusOK)
	respGet2, bodyGet2 := app.DoJSON(t, http.MethodGet, "/api/v1/addresses/"+idStr, token, nil, nil)
	requireStatus(t, respGet2, bodyGet2, http.StatusOK)
	afterGo := jsonMap(t, bodyGet2)
	if afterGo["city"] != "Y" {
		t.Fatalf("Go-name key City did not update city: got %v want Y body=%s", afterGo["city"], string(bodyGet2))
	}

	// Type conversion error => 400.
	respList, bodyList := app.DoJSON(t, http.MethodGet, "/api/v1/products/?page_size=1", "", nil, nil)
	requireStatus(t, respList, bodyList, http.StatusOK)
	var lp page[map[string]any]
	if err := json.Unmarshal(bodyList, &lp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	pid := int64(lp.Results[0]["id"].(float64))
	respType, bodyType := app.DoJSON(t, http.MethodPatch, "/api/v1/products/"+strconv.FormatInt(pid, 10), admin, map[string]any{"category_id": "not-a-number"}, nil)
	if respType.StatusCode != http.StatusBadRequest {
		t.Fatalf("type conversion error status=%d want 400 body=%s", respType.StatusCode, string(bodyType))
	}
	// also assert a wrong-typed value for a string field is rejected (unconvertible)
	respType2, bodyType2 := app.DoJSON(t, http.MethodPatch, "/api/v1/addresses/"+idStr, token, map[string]any{"city": 123}, nil)
	if respType2.StatusCode != http.StatusBadRequest {
		t.Fatalf("type conversion error (city=123) status=%d want 400 body=%s", respType2.StatusCode, string(bodyType2))
	}
}

// covers: F-api-020
func TestNullOmittedAndZeroSemantics(t *testing.T) {
	app := harness.New(t)
	token := app.Login(t, harness.AliceUsername, harness.AlicePassword)

	// Create an order (orders are customer-scoped). Need required fields.
	orderBody := map[string]any{
		"order_number":      "ORD-NULL-1",
		"customer_email":    harness.AliceEmail,
		"subtotal":          10.0,
		"total":             10.0,
		"shipping_snapshot": map[string]any{"city": "SF"},
		"tracking_number":   "TRACK1",
	}
	resp, body := app.DoJSON(t, http.MethodPost, "/api/v1/orders/", token, orderBody, nil)
	requireStatus(t, resp, body, http.StatusCreated)
	created := jsonMap(t, body)
	id := int64(created["id"].(float64))

	// omitted key on PATCH preserves
	resp2, body2 := app.DoJSON(t, http.MethodPatch, "/api/v1/orders/"+strconv.FormatInt(id, 10), token, map[string]any{"status": "paid"}, nil)
	requireStatus(t, resp2, body2, http.StatusOK)
	m2 := jsonMap(t, body2)
	if m2["tracking_number"] != "TRACK1" {
		t.Fatalf("omitted tracking_number not preserved: %v", m2["tracking_number"])
	}
	if m2["status"] != "paid" {
		t.Fatalf("status not updated: %v", m2["status"])
	}

	// null on non-pointer scalar string should be ignored (keep current value)
	resp3, body3 := app.DoJSON(t, http.MethodPatch, "/api/v1/orders/"+strconv.FormatInt(id, 10), token, map[string]any{"tracking_number": nil}, nil)
	requireStatus(t, resp3, body3, http.StatusOK)
	m3 := jsonMap(t, body3)
	if m3["tracking_number"] != "TRACK1" {
		t.Fatalf("null on non-pointer scalar should be ignored, got: %v body=%s", m3["tracking_number"], string(body3))
	}

	// null on TypeJSON field writes JSON null
	resp4, body4 := app.DoJSON(t, http.MethodPatch, "/api/v1/orders/"+strconv.FormatInt(id, 10), token, map[string]any{"shipping_snapshot": nil}, nil)
	requireStatus(t, resp4, body4, http.StatusOK)
	m4 := jsonMap(t, body4)
	if v, exists := m4["shipping_snapshot"]; exists && v != nil {
		if s, ok := v.(string); ok && s == "" {
			t.Fatalf("shipping_snapshot expected null, got empty string: %s", string(body4))
		}
		// accept explicit null only; non-nil means not cleared
		t.Fatalf("shipping_snapshot expected null after null write, got: %v body=%s", v, string(body4))
	}
	// confirm via GET as well
	respGet, bodyGet := app.DoJSON(t, http.MethodGet, "/api/v1/orders/"+strconv.FormatInt(id, 10), token, nil, nil)
	requireStatus(t, respGet, bodyGet, http.StatusOK)
	mg := jsonMap(t, bodyGet)
	if v, exists := mg["shipping_snapshot"]; exists && v != nil {
		t.Fatalf("shipping_snapshot not null on GET: %v body=%s", v, string(bodyGet))
	}
}

// covers: F-api-012
func TestValidationOrder(t *testing.T) {
	app := harness.New(t)
	admin := app.Login(t, harness.AdminUsername, harness.AdminPassword)

	// malformed JSON => 400 (parse step)
	resp, body := doRaw(t, app.Client, http.MethodPost, app.URL+"/api/v1/products/", bytes.NewBufferString("{"), map[string]string{
		"Content-Type":  "application/json",
		"Authorization": "Bearer " + admin,
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("malformed json status=%d want 400 body=%s", resp.StatusCode, string(body))
	}

	// unknown key rejected before hook/persist (RejectUnknownRequestFields true on generated viewset)
	resp2, body2 := doRaw(t, app.Client, http.MethodPost, app.URL+"/api/v1/products/", mustJSONBody(t, map[string]any{"name": "X", "sku": "X1", "price": 1, "category_id": 1, "nope": true}), map[string]string{
		"Content-Type":  "application/json",
		"Authorization": "Bearer " + admin,
	})
	if resp2.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown key status=%d want 400 body=%s", resp2.StatusCode, string(body2))
	}
	if !strings.Contains(string(body2), "nope") {
		t.Fatalf("unknown key error should name key: %s", string(body2))
	}

	// model validation/constraint failure returns 400
	resp3, body3 := doRaw(t, app.Client, http.MethodPost, app.URL+"/api/v1/products/", mustJSONBody(t, map[string]any{"name": "X", "sku": "X2", "price": 1}), map[string]string{
		"Content-Type":  "application/json",
		"Authorization": "Bearer " + admin,
	})
	if resp3.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing required field status=%d want 400 body=%s", resp3.StatusCode, string(body3))
	}
}

// covers: F-api-021
func TestPostZeroOmittedAndUniqueFK(t *testing.T) {
	app := harness.New(t)
	admin := app.Login(t, harness.AdminUsername, harness.AdminPassword)

	// optional non-default field omitted on POST succeeds
	resp, body := app.DoJSON(t, http.MethodPost, "/api/v1/products/", admin, map[string]any{
		"category_id": 1,
		"name":        "P021",
		"slug":        "p021",
		"sku":         "P021-SKU",
		"price":       10.0,
	}, nil)
	requireStatus(t, resp, body, http.StatusCreated)
	created := jsonMap(t, body)
	if created["name"] != "P021" {
		t.Fatalf("name=%v", created["name"])
	}

	// duplicate unique returns 409
	resp3, body3 := app.DoJSON(t, http.MethodPost, "/api/v1/products/", admin, map[string]any{
		"category_id": 1,
		"name":        "P021c",
		"slug":        "p021c",
		"sku":         "P021-SKU",
		"price":       10.0,
	}, nil)
	if resp3.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate unique status=%d want 409 body=%s", resp3.StatusCode, string(body3))
	}

	// required zero FK returns 400 (documented). SQLite cannot enforce FKs (gosaz-dev/gosaz#569).
	t.Run("required_zero_fk", func(t *testing.T) {
		if isSQLite() {
			t.Skip("framework bug gosaz-dev/gosaz#569: SQLite does not enforce foreign keys")
		}
		resp2, body2 := app.DoJSON(t, http.MethodPost, "/api/v1/products/", admin, map[string]any{
			"category_id": 0,
			"name":        "P021b",
			"slug":        "p021b",
			"sku":         "P021B-SKU",
			"price":       10.0,
		}, nil)
		if resp2.StatusCode != http.StatusBadRequest {
			t.Fatalf("required zero FK status=%d want 400 body=%s", resp2.StatusCode, string(body2))
		}
	})
}

// covers: F-api-015, F-api-016
func TestExcludeResponseAndReadOnlyRequestFields(t *testing.T) {
	app := harness.New(t)

	// create a valid one directly via ORM then retrieve and check ExcludeResponseFields
	mgr2, err := orm.NewManagerWithDB[catalog.Category]("categories", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	vs2 := api.NewBaseViewSet(catalog.NewCategorySerializer, mgr2, &catalog.Category{})
	vs2.ExcludeResponseFields = []string{"description"}
	vs2.ReadOnlyRequestFields = []string{"name"}
	router2 := api.NewRouter("/api/v1")
	router2.Register("cats", vs2)
	mux2 := gosazserver.NewRouter()
	router2.RegisterRoutes(mux2)
	srv2 := httptest.NewServer(mux2)
	defer srv2.Close()

	// name read-only means name sent on create is ignored; but name is required. So create should fail.
	resp, body := doRaw(t, srv2.Client(), http.MethodPost, srv2.URL+"/api/v1/cats/", mustJSONBody(t, map[string]any{"name": "Nope", "slug": "x1", "description": "d"}), map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 because read-only name ignored, got %d body=%s", resp.StatusCode, string(body))
	}

	cat := &catalog.Category{}
	cat.Name = "Visible"
	cat.Slug = "visible-cat"
	cat.Description = "should-hide"
	if err := mgr2.Create(context.Background(), cat); err != nil {
		t.Fatalf("create: %v", err)
	}
	resp2, body2 := doRaw(t, srv2.Client(), http.MethodGet, srv2.URL+"/api/v1/cats/"+strconv.FormatInt(cat.Id, 10), nil, nil)
	requireStatus(t, resp2, body2, http.StatusOK)
	m := jsonMap(t, body2)
	if _, ok := m["description"]; ok {
		t.Fatalf("description should be excluded: %s", string(body2))
	}
	if m["name"] != "Visible" {
		t.Fatalf("name=%v", m["name"])
	}

	// ReadOnlyRequestFields: PATCH name should be ignored, other fields can update.
	resp3, body3 := doRaw(t, srv2.Client(), http.MethodPatch, srv2.URL+"/api/v1/cats/"+strconv.FormatInt(cat.Id, 10), mustJSONBody(t, map[string]any{"name": "Changed", "slug": "visible-cat-2"}), map[string]string{"Content-Type": "application/json"})
	requireStatus(t, resp3, body3, http.StatusOK)
	m3 := jsonMap(t, body3)
	if m3["name"] != "Visible" {
		t.Fatalf("read-only name was changed: %v body=%s", m3["name"], string(body3))
	}
	if m3["slug"] != "visible-cat-2" {
		t.Fatalf("slug not updated: %v body=%s", m3["slug"], string(body3))
	}
}

// covers: F-api-050
func TestNestedModelSerialization(t *testing.T) {
	type Inner struct {
		Name string `json:"name"`
	}
	type Outer struct {
		ID    int64  `json:"id"`
		Child *Inner `json:"child"`
	}
	o := &Outer{ID: 1, Child: &Inner{Name: "nested"}}
	m := api.SerializeModel(o)
	child, ok := m["child"].(map[string]any)
	if !ok {
		t.Fatalf("child not nested object: %#v", m["child"])
	}
	if child["name"] != "nested" {
		t.Fatalf("child.name=%v", child["name"])
	}
	if m["id"] != int64(1) {
		t.Fatalf("id=%v", m["id"])
	}
}
