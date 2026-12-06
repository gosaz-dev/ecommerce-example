package security_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/api/permissions"
	"github.com/gosaz-dev/gosaz/orm"
	"github.com/gosaz-dev/gosaz/schema"
	gosazserver "github.com/gosaz-dev/gosaz/server"
)

func doJSON(t *testing.T, client *http.Client, method, url, token string, body any) (*http.Response, map[string]any) {
	t.Helper()
	var reqBody *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		reqBody = bytes.NewReader(b)
	} else {
		reqBody = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, url, reqBody)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&m)
	return resp, m
}

func assertNoCostPrice(t *testing.T, label string, m map[string]any) {
	t.Helper()
	if _, ok := m["cost_price"]; ok {
		t.Fatalf("%s: cost_price leaked: %v", label, m["cost_price"])
	}
	if _, ok := m["costPrice"]; ok {
		t.Fatalf("%s: costPrice leaked: %v", label, m["costPrice"])
	}
	for k, v := range m {
		if n, ok := v.(float64); ok && n == 12.34 {
			t.Fatalf("%s: cost_price value leaked under key %q: %v", label, k, m)
		}
	}
}

func assertNoCostPriceValue(t *testing.T, label string, m map[string]any, forbidden float64) {
	t.Helper()
	if _, ok := m["cost_price"]; ok {
		t.Fatalf("%s: cost_price leaked: %v", label, m["cost_price"])
	}
	if _, ok := m["costPrice"]; ok {
		t.Fatalf("%s: costPrice leaked: %v", label, m["costPrice"])
	}
	for k, v := range m {
		if n, ok := v.(float64); ok && n == forbidden {
			t.Fatalf("%s: cost_price value leaked under key %q: %v", label, k, m)
		}
	}
}

type variantWithProduct struct {
	schema.BaseSchema
	ID        int64            `json:"id" db:"id"`
	ProductID int64            `json:"product_id" db:"product_id"`
	Sku       string           `json:"sku" db:"sku"`
	Name      string           `json:"name" db:"name"`
	Product   *catalog.Product `json:"product" db:"product"`
}

func (variantWithProduct) Meta() schema.Meta { return schema.Meta{TableName: "product_variants"} }
func (variantWithProduct) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("product_id"),
		schema.StringField("sku"),
		schema.StringField("name"),
	}
}
func (variantWithProduct) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("Product", "Product"),
	}
}

type prefetchingVariantGetter struct {
	qs  orm.QuerySet[variantWithProduct]
	mgr *orm.Manager[variantWithProduct]
}

func (g prefetchingVariantGetter) Get(ctx context.Context, id int64) (*variantWithProduct, error) {
	items, err := g.qs.All(ctx)
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		if it.ID == id {
			return it, nil
		}
	}
	return nil, fmt.Errorf("variant %d not found", id)
}

func (g prefetchingVariantGetter) All(ctx context.Context) ([]*variantWithProduct, error) {
	return g.qs.All(ctx)
}

func (g prefetchingVariantGetter) Count(ctx context.Context) (int64, error) {
	return g.qs.Count(ctx)
}

func (g prefetchingVariantGetter) Filter(expr orm.Expression) orm.QuerySet[variantWithProduct] {
	return g.qs.Filter(expr)
}

func (g prefetchingVariantGetter) OrderBy(fields ...any) orm.QuerySet[variantWithProduct] {
	return g.qs.OrderBy(fields...)
}

func (g prefetchingVariantGetter) Offset(n int) orm.QuerySet[variantWithProduct] {
	return g.qs.Offset(n)
}
func (g prefetchingVariantGetter) Limit(n int) orm.QuerySet[variantWithProduct] { return g.qs.Limit(n) }

// covers: F-security-007
func TestWriteOnlyFieldOmittedOnAllOperationsAndNested(t *testing.T) {
	app := harness.New(t)
	admin := app.Login(t, harness.AdminUsername, harness.AdminPassword)

	resp, listBody := doJSON(t, app.Client, http.MethodGet, app.URL+"/api/v1/products/?page_size=1", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list products: status=%d body=%v", resp.StatusCode, listBody)
	}
	results, _ := listBody["results"].([]any)
	if len(results) == 0 {
		t.Fatal("no products")
	}
	first, _ := results[0].(map[string]any)
	pid := int64(first["id"].(float64))
	if _, err := app.DB.DB.ExecContext(context.Background(), app.DB.Rebind("UPDATE products SET cost_price = $1 WHERE id = $2"), 12.34, pid); err != nil {
		t.Fatalf("set cost_price: %v", err)
	}

	// list
	resp, listBody = doJSON(t, app.Client, http.MethodGet, app.URL+"/api/v1/products/?page_size=50", "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list: status=%d body=%v", resp.StatusCode, listBody)
	}
	results, _ = listBody["results"].([]any)
	found := false
	for _, it := range results {
		m, _ := it.(map[string]any)
		assertNoCostPrice(t, "list item", m)
		if idv, _ := m["id"].(float64); int64(idv) == pid {
			found = true
		}
	}
	if !found {
		t.Fatalf("product %d not found in list", pid)
	}

	// detail
	resp, detail := doJSON(t, app.Client, http.MethodGet, app.URL+"/api/v1/products/"+strconv.FormatInt(pid, 10), "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("detail: status=%d body=%v", resp.StatusCode, detail)
	}
	assertNoCostPrice(t, "detail", detail)

	// create
	resp, created := doJSON(t, app.Client, http.MethodPost, app.URL+"/api/v1/products/", admin, map[string]any{
		"category_id": 1,
		"name":        "Sec007 Product",
		"slug":        "sec007-product",
		"sku":         "SEC007-SKU",
		"price":       10.0,
		"cost_price":  12.34,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: status=%d body=%v", resp.StatusCode, created)
	}
	assertNoCostPrice(t, "create", created)
	createdID := int64(created["id"].(float64))

	// update (PUT)
	resp, updated := doJSON(t, app.Client, http.MethodPut, app.URL+"/api/v1/products/"+strconv.FormatInt(createdID, 10), admin, map[string]any{
		"category_id": 1,
		"name":        "Sec007 Product PUT",
		"slug":        "sec007-product",
		"sku":         "SEC007-SKU",
		"price":       11.0,
		"cost_price":  12.34,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("update: status=%d body=%v", resp.StatusCode, updated)
	}
	assertNoCostPrice(t, "update", updated)

	// patch
	resp, patched := doJSON(t, app.Client, http.MethodPatch, app.URL+"/api/v1/products/"+strconv.FormatInt(createdID, 10), admin, map[string]any{
		"name":       "Sec007 Product PATCH",
		"cost_price": 12.34,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("patch: status=%d body=%v", resp.StatusCode, patched)
	}
	assertNoCostPrice(t, "patch", patched)

	// Nested relation: product variant viewset prefetching product (which has write-only cost_price).
	const nestedCost = 77.55
	if _, err := app.DB.DB.ExecContext(context.Background(), app.DB.Rebind("UPDATE products SET cost_price = $1 WHERE id = $2"), nestedCost, pid); err != nil {
		t.Fatalf("set nested cost_price: %v", err)
	}
	var storedCost float64
	if err := app.DB.DB.QueryRowContext(context.Background(), app.DB.Rebind("SELECT cost_price FROM products WHERE id = $1"), pid).Scan(&storedCost); err != nil {
		t.Fatalf("verify nested cost_price: %v", err)
	}
	if storedCost != nestedCost {
		t.Fatalf("stored cost_price=%v want %v", storedCost, nestedCost)
	}
	// Ensure a variant exists for pid.
	var variantID int64
	err := app.DB.DB.QueryRowContext(context.Background(), app.DB.Rebind("SELECT id FROM product_variants WHERE product_id = $1 ORDER BY id ASC LIMIT 1"), pid).Scan(&variantID)
	if err != nil {
		if _, err2 := app.DB.DB.ExecContext(context.Background(), app.DB.Rebind("INSERT INTO product_variants (product_id, sku, name, stock_quantity, is_default, is_active) VALUES ($1,$2,$3,$4,$5,$6)"), pid, "SEC007-VAR", "Sec007 Variant", 1, false, true); err2 != nil {
			t.Fatalf("insert variant: %v (lookup err: %v)", err2, err)
		}
		if err3 := app.DB.DB.QueryRowContext(context.Background(), app.DB.Rebind("SELECT id FROM product_variants WHERE product_id = $1 ORDER BY id DESC LIMIT 1"), pid).Scan(&variantID); err3 != nil {
			t.Fatalf("lookup inserted variant: %v", err3)
		}
	}

	// Ensure no NULL numeric/date values so ORM scan into non-pointer fields succeeds during prefetch.
	if _, err := app.DB.DB.ExecContext(context.Background(), "UPDATE products SET cost_price = COALESCE(cost_price,0), compare_at_price = COALESCE(compare_at_price,0), weight_grams = COALESCE(weight_grams,0), released_on = COALESCE(released_on,'2000-01-01')"); err != nil {
		t.Fatalf("normalize product nulls: %v", err)
	}
	if _, err := app.DB.DB.ExecContext(context.Background(), app.DB.Rebind("UPDATE products SET cost_price = $1 WHERE id = $2"), nestedCost, pid); err != nil {
		t.Fatalf("re-set nested cost_price: %v", err)
	}

	if _, err := orm.GetModelSchema[catalog.Product](); err != nil {
		t.Fatalf("register product schema: %v", err)
	}
	mgr, err := orm.NewManagerWithDB[variantWithProduct]("product_variants", app.DB)
	if err != nil {
		t.Fatalf("variant manager: %v", err)
	}
	qs := mgr.QuerySet().PrefetchRelated("Product")

	// List: use prefetching queryset directly (List does not need manager.Get(id,...)).
	listVS := api.NewBaseViewSet(func() api.Serializer { return &api.ModelSerializer{} }, qs, &variantWithProduct{})
	listVS.ReadOnly = true
	listVS.Permissions = []permissions.Permission{&permissions.AllowAny{}}
	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/variants/?page_size=50", nil)
	listRec := httptest.NewRecorder()
	listVS.List(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("nested list: status=%d body=%s", listRec.Code, listRec.Body.String())
	}
	var bodyN map[string]any
	if err := json.Unmarshal(listRec.Body.Bytes(), &bodyN); err != nil {
		t.Fatalf("decode nested list: %v body=%s", err, listRec.Body.String())
	}
	nResults, _ := bodyN["results"].([]any)
	var nestedProduct map[string]any
	var nestedVariantID int64
	for _, it := range nResults {
		m, _ := it.(map[string]any)
		p, _ := m["product"].(map[string]any)
		if p == nil {
			continue
		}
		if idv, _ := p["id"].(float64); int64(idv) == pid {
			nestedProduct = p
			if iv, ok := m["id"].(float64); ok {
				nestedVariantID = int64(iv)
			}
			break
		}
	}
	if nestedProduct == nil {
		t.Fatalf("nested list: no variant with populated product id=%d found (response proves nothing); body=%s", pid, listRec.Body.String())
	}
	// Observed nested product JSON (trimmed example): {"id":8,"name":"...","sku":"...","price":...} (no cost_price).
	if _, ok := nestedProduct["cost_price"]; ok {
		t.Fatalf("write-only field leaks in nested relation")
	}
	if _, ok := nestedProduct["costPrice"]; ok {
		t.Fatalf("write-only field leaks in nested relation")
	}
	assertNoCostPriceValue(t, "nested list product", nestedProduct, nestedCost)
	if nestedProduct["id"] == nil {
		t.Fatalf("nested list product missing id: %v", nestedProduct)
	}

	// Detail: wrapper provides Get(ctx,id) over the prefetched queryset so nested relation is populated.
	detailVS := api.NewBaseViewSet(func() api.Serializer { return &api.ModelSerializer{} }, prefetchingVariantGetter{qs: qs}, &variantWithProduct{})
	detailVS.ReadOnly = true
	detailVS.Permissions = []permissions.Permission{&permissions.AllowAny{}}
	router := api.NewRouter("/api/v1")
	router.Register("variants", detailVS)
	mux := gosazserver.NewRouter()
	router.RegisterRoutes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	respD, bodyD := doJSON(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/variants/"+strconv.FormatInt(nestedVariantID, 10), "", nil)
	if respD.StatusCode != http.StatusOK {
		t.Fatalf("nested detail: status=%d body=%v", respD.StatusCode, bodyD)
	}
	pd, _ := bodyD["product"].(map[string]any)
	if pd == nil {
		t.Fatalf("nested detail: product missing (response proves nothing): %v", bodyD)
	}
	if _, ok := pd["cost_price"]; ok {
		t.Fatalf("write-only field leaks in nested relation")
	}
	if _, ok := pd["costPrice"]; ok {
		t.Fatalf("write-only field leaks in nested relation")
	}
	assertNoCostPriceValue(t, "nested detail product", pd, nestedCost)
}
