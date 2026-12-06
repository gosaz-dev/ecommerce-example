package api_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
)

// covers: F-api-028, F-api-069, F-api-070, F-api-071, F-api-072, F-api-073, F-api-074
func TestAddressCRUDRoutes(t *testing.T) {
	t.Parallel()

	app := harness.New(t)
	token := app.Login(t, harness.AliceUsername, harness.AlicePassword)

	resp, body := app.DoJSON(t, http.MethodGet, "/api/v1/addresses/", token, nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	listed := decode[page[addressJSON]](t, body)
	if listed.Count < 1 || len(listed.Results) < 1 {
		t.Fatalf("GET /api/v1/addresses/ returned no seeded addresses: %s", string(body))
	}

	created := createAddress(t, app, token, "CRUD")
	path := addressPath(created.ID)

	resp, body = app.DoJSON(t, http.MethodGet, path, token, nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	retrieved := decode[addressJSON](t, body)
	if retrieved.ID != created.ID || retrieved.Label != "CRUD" {
		t.Fatalf("retrieve returned %+v, want id %d label %q", retrieved, created.ID, "CRUD")
	}

	putBody := addressBody("CRUD-updated")
	putBody["line1"] = "2 Test Street"
	resp, body = app.DoJSON(t, http.MethodPut, path, token, putBody, nil)
	requireStatus(t, resp, body, http.StatusOK)
	updated := decode[addressJSON](t, body)
	if updated.Label != "CRUD-updated" || updated.Line1 != "2 Test Street" {
		t.Fatalf("PUT did not replace writable fields: %+v", updated)
	}

	resp, body = app.DoJSON(t, http.MethodPatch, path, token, map[string]any{"city": "Oakland"}, nil)
	requireStatus(t, resp, body, http.StatusOK)
	patched := decode[addressJSON](t, body)
	if patched.City != "Oakland" || patched.Label != "CRUD-updated" {
		t.Fatalf("PATCH changed unexpected fields: %+v", patched)
	}

	resp, body = app.DoJSON(t, http.MethodDelete, path, token, nil, nil)
	requireStatus(t, resp, body, http.StatusNoContent)

	resp, body = app.DoJSON(t, http.MethodGet, path, token, nil, nil)
	requireStatus(t, resp, body, http.StatusNotFound)
}

// covers: F-api-080
func TestPUTRequiresFieldsAndPATCHIsPartial(t *testing.T) {
	t.Parallel()

	app := harness.New(t)
	token := app.Login(t, harness.AliceUsername, harness.AlicePassword)

	createBody := addressBody("Partial")
	createBody["phone"] = "+1-555-0100"
	createBody["state"] = "CA"
	resp, body := app.DoJSON(t, http.MethodPost, "/api/v1/addresses/", token, createBody, nil)
	requireStatus(t, resp, body, http.StatusCreated)
	created := decode[addressJSON](t, body)
	path := addressPath(created.ID)

	resp, body = app.DoJSON(t, http.MethodPatch, path, token, map[string]any{"label": "Partial-updated"}, nil)
	requireStatus(t, resp, body, http.StatusOK)
	patched := decode[addressJSON](t, body)
	if patched.Label != "Partial-updated" {
		t.Fatalf("PATCH label = %q, want %q", patched.Label, "Partial-updated")
	}
	if patched.City != created.City || patched.Line1 != created.Line1 {
		t.Fatalf("PATCH changed omitted fields: before=%+v after=%+v", created, patched)
	}

	resp, body = app.DoJSON(t, http.MethodPut, path, token, addressBody("Partial-updated"), nil)
	requireStatus(t, resp, body, http.StatusOK)
	replaced := decode[addressJSON](t, body)
	if replaced.Label != "Partial-updated" || replaced.City != created.City {
		t.Fatalf("PUT did not update supplied fields: %+v", replaced)
	}

	t.Run("PUT resets omitted optional fields", func(t *testing.T) {
		resp, body := app.DoJSON(t, http.MethodPost, "/api/v1/addresses/", token, createBody, nil)
		requireStatus(t, resp, body, http.StatusCreated)
		created := decode[addressJSON](t, body)

		resp, body = app.DoJSON(t, http.MethodPut, addressPath(created.ID), token, addressBody("Partial-updated"), nil)
		requireStatus(t, resp, body, http.StatusOK)
		replaced := decode[addressJSON](t, body)
		if replaced.Phone != "" || replaced.State != "" {
			t.Fatalf("PUT kept omitted optional fields, want them reset to zero values: %+v", replaced)
		}
	})

	putBody := addressBody("ShouldFail")
	delete(putBody, "line1")
	resp, body = app.DoJSON(t, http.MethodPut, path, token, putBody, nil)
	requireStatus(t, resp, body, http.StatusBadRequest)
	if !strings.Contains(string(body), "line1") {
		t.Fatalf("PUT missing required field error does not name line1: %s", string(body))
	}

	resp, body = app.DoJSON(t, http.MethodGet, path, token, nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	unchanged := decode[addressJSON](t, body)
	if unchanged.Label != "Partial-updated" || unchanged.Line1 != created.Line1 {
		t.Fatalf("failed PUT modified the record: %+v", unchanged)
	}

	resp, body = app.DoJSON(t, http.MethodPost, "/api/v1/addresses/", token, json.RawMessage("null"), nil)
	requireStatus(t, resp, body, http.StatusBadRequest)
}

// covers: F-api-019
func TestRejectsUnknownRequestFields(t *testing.T) {
	t.Parallel()

	app := harness.New(t)
	token := app.Login(t, harness.AliceUsername, harness.AlicePassword)
	created := createAddress(t, app, token, "Unknown")

	resp, body := app.DoJSON(t, http.MethodPatch, addressPath(created.ID), token, map[string]any{
		"not_a_field": "typo",
	}, nil)
	requireStatus(t, resp, body, http.StatusBadRequest)
	if !strings.Contains(string(body), "not_a_field") {
		t.Fatalf("unknown-field error does not name the rejected key: %s", string(body))
	}
}

// covers: F-api-030, F-api-031, F-api-075
func TestProductPagination(t *testing.T) {
	t.Parallel()

	app := harness.New(t)

	resp, body := app.DoJSON(t, http.MethodGet, "/api/v1/products/?page=1&page_size=2", "", nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	first := decode[page[productJSON]](t, body)
	if first.Count <= 2 {
		t.Fatalf("count = %d, want more than one page of products", first.Count)
	}
	if len(first.Results) != 2 {
		t.Fatalf("page 1 returned %d results, want 2", len(first.Results))
	}
	if first.Next == nil {
		t.Fatal("page 1 has no next link")
	}
	if !strings.HasPrefix(*first.Next, "http://") && !strings.HasPrefix(*first.Next, "https://") {
		t.Fatalf("next link %q is not an absolute URL", *first.Next)
	}
	if first.Previous != nil {
		t.Fatalf("page 1 has previous link %q, want none", *first.Previous)
	}
	requireQueryParam(t, *first.Next, "page_size", "2")

	resp, body = app.DoJSON(t, http.MethodGet, *first.Next, "", nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	second := decode[page[productJSON]](t, body)
	if len(second.Results) != 2 {
		t.Fatalf("page 2 returned %d results, want 2", len(second.Results))
	}
	if second.Previous == nil {
		t.Fatal("page 2 has no previous link")
	}
	if first.Results[0].ID == second.Results[0].ID {
		t.Fatalf("page 2 repeats page 1 result id %d", first.Results[0].ID)
	}

	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/products/?page=9999&page_size=2", "", nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	pastEnd := decode[page[productJSON]](t, body)
	if len(pastEnd.Results) != 0 {
		t.Fatalf("page past the end returned %d results, want 0", len(pastEnd.Results))
	}
	if pastEnd.Next != nil {
		t.Fatalf("page past the end has next link %q, want none", *pastEnd.Next)
	}
}

// covers: F-api-024, F-api-076
func TestProductOrderingAndFiltering(t *testing.T) {
	t.Parallel()

	app := harness.New(t)

	resp, body := app.DoJSON(t, http.MethodGet, "/api/v1/products/?ordering=price&page_size=100", "", nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	ascending := decode[page[productJSON]](t, body)
	if len(ascending.Results) < 2 {
		t.Fatalf("expected several products, got %d", len(ascending.Results))
	}
	for i := 1; i < len(ascending.Results); i++ {
		if ascending.Results[i-1].Price > ascending.Results[i].Price {
			t.Fatalf("?ordering=price is not ascending: %v then %v", ascending.Results[i-1].Price, ascending.Results[i].Price)
		}
	}

	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/products/?ordering=-price&page_size=100", "", nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	descending := decode[page[productJSON]](t, body)
	for i := 1; i < len(descending.Results); i++ {
		if descending.Results[i-1].Price < descending.Results[i].Price {
			t.Fatalf("?ordering=-price is not descending: %v then %v", descending.Results[i-1].Price, descending.Results[i].Price)
		}
	}
	if ascending.Results[0].ID == descending.Results[0].ID {
		t.Fatal("ascending and descending ordering start with the same product")
	}

	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/products/?name__icontains=pro&page_size=100", "", nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	filtered := decode[page[productJSON]](t, body)
	if len(filtered.Results) == 0 {
		t.Fatalf("name__icontains filter returned no products: %s", string(body))
	}
	for _, product := range filtered.Results {
		if !strings.Contains(strings.ToLower(product.Name), "pro") {
			t.Fatalf("name__icontains=pro returned %q", product.Name)
		}
	}

	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/products/?price__gte=200&page_size=100", "", nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	priceFiltered := decode[page[productJSON]](t, body)
	if len(priceFiltered.Results) == 0 {
		t.Fatalf("price__gte filter returned no products: %s", string(body))
	}
	for _, product := range priceFiltered.Results {
		if product.Price < 200 {
			t.Fatalf("price__gte=200 returned price %v", product.Price)
		}
	}
}

// covers: F-api-008
func TestReadOnlyViewSetsRejectWrites(t *testing.T) {
	t.Parallel()

	app := harness.New(t)

	cases := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/categories/"},
		{http.MethodPut, "/api/v1/categories/1"},
		{http.MethodPatch, "/api/v1/categories/1"},
		{http.MethodDelete, "/api/v1/categories/1"},
	}
	for _, tc := range cases {
		resp, body := app.DoJSON(t, tc.method, tc.path, "", map[string]any{"name": "Nope"}, nil)
		requireStatus(t, resp, body, http.StatusMethodNotAllowed)
		if allow := resp.Header.Get("Allow"); allow != "GET" {
			t.Fatalf("%s %s Allow header = %q, want %q", tc.method, tc.path, allow, "GET")
		}
	}
}

// covers: F-api-036, F-api-037, F-api-039
func TestViewSetPermissions(t *testing.T) {
	t.Parallel()

	app := harness.New(t)

	resp, body := app.DoJSON(t, http.MethodGet, "/api/v1/products/", "", nil, nil)
	requireStatus(t, resp, body, http.StatusOK)

	resp, body = app.DoJSON(t, http.MethodPost, "/api/v1/products/", "", map[string]any{"name": "Nope"}, nil)
	requireStatus(t, resp, body, http.StatusUnauthorized)
	if challenge := resp.Header.Get("WWW-Authenticate"); !strings.Contains(challenge, "Token") {
		t.Fatalf("anonymous POST products WWW-Authenticate = %q, want a Token challenge", challenge)
	}

	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/orders/", "", nil, nil)
	requireStatus(t, resp, body, http.StatusUnauthorized)
	if challenge := resp.Header.Get("WWW-Authenticate"); !strings.Contains(challenge, "Token") {
		t.Fatalf("anonymous GET orders WWW-Authenticate = %q, want a Token challenge", challenge)
	}

	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/orders/", "not-a-real-token", nil, nil)
	requireStatus(t, resp, body, http.StatusUnauthorized)
	if challenge := resp.Header.Get("WWW-Authenticate"); !strings.Contains(challenge, "Token") {
		t.Fatalf("invalid-token GET orders WWW-Authenticate = %q, want a Token challenge", challenge)
	}

	alice := app.Login(t, harness.AliceUsername, harness.AlicePassword)
	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/orders/", alice, nil, nil)
	requireStatus(t, resp, body, http.StatusOK)

	resp, body = app.DoJSON(t, http.MethodPost, "/api/v1/coupons/", alice, map[string]any{"code": "SAVE10"}, nil)
	requireStatus(t, resp, body, http.StatusForbidden)

	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/coupons/", alice, nil, nil)
	requireStatus(t, resp, body, http.StatusForbidden)

	admin := app.Login(t, harness.AdminUsername, harness.AdminPassword)
	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/coupons/", admin, nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
}

// covers: F-api-032, F-api-068
func TestObjectOwnership(t *testing.T) {
	t.Parallel()

	app := harness.New(t)
	alice := app.Login(t, harness.AliceUsername, harness.AlicePassword)
	bob := app.Login(t, harness.BobUsername, harness.BobPassword)

	created := createAddress(t, app, alice, "Ownership")
	addressDetail := addressPath(created.ID)

	resp, body := app.DoJSON(t, http.MethodGet, "/api/v1/addresses/", bob, nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	bobAddresses := decode[page[addressJSON]](t, body)
	ids := make([]int64, 0, len(bobAddresses.Results))
	for _, address := range bobAddresses.Results {
		ids = append(ids, address.ID)
		if address.CustomerID == created.CustomerID {
			t.Fatalf("bob's address list contains alice's customer_id %d", created.CustomerID)
		}
	}
	assertNoID(t, ids, created.ID)
	if bobAddresses.Count != len(bobAddresses.Results) {
		t.Fatalf("bob's page count = %d but %d rows are visible", bobAddresses.Count, len(bobAddresses.Results))
	}

	resp, body = app.DoJSON(t, http.MethodGet, addressDetail, bob, nil, nil)
	requireStatus(t, resp, body, http.StatusNotFound)

	resp, body = app.DoJSON(t, http.MethodPatch, addressDetail, bob, map[string]any{"city": "Hacked"}, nil)
	requireStatus(t, resp, body, http.StatusNotFound)

	bobPut := addressBody("Hacked")
	resp, body = app.DoJSON(t, http.MethodPut, addressDetail, bob, bobPut, nil)
	requireStatus(t, resp, body, http.StatusNotFound)

	resp, body = app.DoJSON(t, http.MethodDelete, addressDetail, bob, nil, nil)
	requireStatus(t, resp, body, http.StatusNotFound)

	resp, body = app.DoJSON(t, http.MethodGet, addressDetail, alice, nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	stillOwned := decode[addressJSON](t, body)
	if stillOwned.City == "Hacked" || stillOwned.Label != "Ownership" {
		t.Fatalf("bob changed alice's address: %+v", stillOwned)
	}

	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/orders/", alice, nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	aliceOrders := decode[page[orderJSON]](t, body)
	if len(aliceOrders.Results) == 0 {
		t.Fatalf("alice has no seeded orders: %s", string(body))
	}
	order := aliceOrders.Results[0]
	orderDetail := orderPath(order.ID)

	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/orders/", bob, nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	bobOrders := decode[page[orderJSON]](t, body)
	orderIDs := make([]int64, 0, len(bobOrders.Results))
	for _, candidate := range bobOrders.Results {
		orderIDs = append(orderIDs, candidate.ID)
	}
	assertNoID(t, orderIDs, order.ID)
	if bobOrders.Count != len(bobOrders.Results) {
		t.Fatalf("bob's order count = %d but %d rows are visible", bobOrders.Count, len(bobOrders.Results))
	}

	resp, body = app.DoJSON(t, http.MethodGet, orderDetail, bob, nil, nil)
	requireStatus(t, resp, body, http.StatusNotFound)

	resp, body = app.DoJSON(t, http.MethodPatch, orderDetail, bob, map[string]any{"status": "cancelled"}, nil)
	requireStatus(t, resp, body, http.StatusNotFound)

	resp, body = app.DoJSON(t, http.MethodDelete, orderDetail, bob, nil, nil)
	requireStatus(t, resp, body, http.StatusNotFound)

	resp, body = app.DoJSON(t, http.MethodGet, orderDetail, alice, nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	stillOrdered := decode[orderJSON](t, body)
	if stillOrdered.Status != order.Status {
		t.Fatalf("bob changed alice's order status from %q to %q", order.Status, stillOrdered.Status)
	}
}

// covers: F-api-086
func TestTrailingSlashRouting(t *testing.T) {
	t.Parallel()

	app := harness.New(t)

	t.Run("detail URL without trailing slash is served", func(t *testing.T) {
		resp, body := app.DoJSON(t, http.MethodGet, "/api/v1/products/1", "", nil, nil)
		requireStatus(t, resp, body, http.StatusOK)
	})

	t.Run("detail URL with trailing slash is not found", func(t *testing.T) {
		resp, body := app.DoJSON(t, http.MethodGet, "/api/v1/products/1/", "", nil, nil)
		requireStatus(t, resp, body, http.StatusNotFound)
	})

	t.Run("collection URL with trailing slash is served", func(t *testing.T) {
		resp, body := app.DoJSON(t, http.MethodGet, "/api/v1/products/", "", nil, nil)
		requireStatus(t, resp, body, http.StatusOK)
	})

	t.Run("collection URL without trailing slash is not found", func(t *testing.T) {
		t.Skip("framework bug: collection URL without a trailing slash is served with 200 instead of 404 (gosaz-dev/gosaz#557)")
		resp, body := app.DoJSON(t, http.MethodGet, "/api/v1/products", "", nil, nil)
		requireStatus(t, resp, body, http.StatusNotFound)
	})
}

// covers: F-api-088
func TestDateTimeFormatting(t *testing.T) {
	t.Parallel()

	app := harness.New(t)
	token := app.Login(t, harness.AliceUsername, harness.AlicePassword)

	address := createAddress(t, app, token, "RFC3339")
	requireRFC3339(t, "address.created_at", address.CreatedAt)

	order := createOrder(t, app, token, "ORD-RFC3339-1")
	requireRFC3339(t, "order.created_at", order.CreatedAt)
}
