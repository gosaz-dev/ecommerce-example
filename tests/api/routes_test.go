package api_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/api/filters"
	"github.com/gosaz-dev/gosaz/api/versioning"
	"github.com/gosaz-dev/gosaz/orm"
	gosazserver "github.com/gosaz-dev/gosaz/server"
)

// covers: F-api-077
func TestListAcceptsSearchAndFormatParams(t *testing.T) {
	app := harness.New(t)
	admin := app.Login(t, harness.AdminUsername, harness.AdminPassword)

	// Create two products with distinct names via the real API.
	p1 := map[string]any{"category_id": 1, "name": "AlphaSearchWidget", "slug": "alpha-search-widget", "sku": "ALPHAS-1", "price": 10.0}
	p2 := map[string]any{"category_id": 1, "name": "BetaOtherGadget", "slug": "beta-other-gadget", "sku": "BETAS-1", "price": 12.0}
	resp1, body1 := app.DoJSON(t, http.MethodPost, "/api/v1/products/", admin, p1, nil)
	requireStatus(t, resp1, body1, http.StatusCreated)
	resp2, body2 := app.DoJSON(t, http.MethodPost, "/api/v1/products/", admin, p2, nil)
	requireStatus(t, resp2, body2, http.StatusCreated)
	created1 := jsonMap(t, body1)
	created2 := jsonMap(t, body2)
	id1 := int64(created1["id"].(float64))
	id2 := int64(created2["id"].(float64))

	// search=<unique word> must return only the matching one (assert ids/names).
	// Prove search filtering concretely via SearchFilter on the queryset.
	mgr, err := orm.NewManagerWithDB[catalog.Product]("products", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	qs := mgr.QuerySet().Filter(orm.Or(orm.F("id").Eq(id1), orm.F("id").Eq(id2)))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/products/?search=AlphaSearchWidget", nil)
	filteredAny := filters.NewSearchFilter([]string{"name"}).FilterQueryset(req, qs)
	filtered, ok := filteredAny.(orm.QuerySet[catalog.Product])
	if !ok {
		t.Fatalf("filtered queryset type=%T", filteredAny)
	}
	got, err := filtered.All(context.Background())
	if err != nil {
		t.Fatalf("filtered.All: %v", err)
	}
	found1, found2 := false, false
	for _, p := range got {
		if p.Id == id1 && p.Name == "AlphaSearchWidget" {
			found1 = true
		}
		if p.Id == id2 || p.Name == "BetaOtherGadget" {
			found2 = true
		}
	}
	if !found1 || found2 {
		names := make([]string, 0, len(got))
		for _, p := range got {
			names = append(names, fmt.Sprintf("%d:%s", p.Id, p.Name))
		}
		t.Fatalf("search filter must return only matching product; got %v", names)
	}

	// The real app endpoint accepts search/format params.
	resp, body := app.DoJSON(t, http.MethodGet, "/api/v1/products/?search=AlphaSearchWidget", "", nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	list := jsonMap(t, body)
	results, _ := list["results"].([]any)
	if len(results) == 0 {
		t.Fatalf("search returned no results: %s", string(body))
	}
	// matching product must be present
	present := false
	for _, r := range results {
		rm, _ := r.(map[string]any)
		if int64(rm["id"].(float64)) == id1 {
			present = true
			if rm["name"] != "AlphaSearchWidget" {
				t.Fatalf("name mismatch: %v", rm["name"])
			}
		}
	}
	if !present {
		t.Fatalf("matching product id=%d not present: %s", id1, string(body))
	}

	// format=json returns JSON.
	respJSON, bodyJSON := doRaw(t, app.Client, http.MethodGet, app.URL+"/api/v1/products/?format=json&search=AlphaSearchWidget", nil, nil)
	requireStatus(t, respJSON, bodyJSON, http.StatusOK)
	if ct := respJSON.Header.Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("content-type=%q want json body=%s", ct, string(bodyJSON))
	}
	if !strings.Contains(string(bodyJSON), "AlphaSearchWidget") {
		t.Fatalf("json format response missing product: %s", string(bodyJSON))
	}

	// format=csv returns CSV with that product if CSV is a configured renderer; otherwise only json.
	respCSV, bodyCSV := doRaw(t, app.Client, http.MethodGet, app.URL+"/api/v1/products/?format=csv&search=AlphaSearchWidget", nil, nil)
	if respCSV.StatusCode == http.StatusOK {
		if ct := respCSV.Header.Get("Content-Type"); !strings.Contains(ct, "text/csv") {
			t.Fatalf("csv content-type=%q body=%s", ct, string(bodyCSV))
		}
		if !strings.Contains(string(bodyCSV), "AlphaSearchWidget") {
			t.Fatalf("csv missing product: %s", string(bodyCSV))
		}
	} else {
		// CSV not configured on this endpoint; json already asserted above.
		t.Logf("format=csv not configured for products (status=%d); json format verified", respCSV.StatusCode)
	}
}

// covers: F-api-078
func TestRouterActionCustomHandler(t *testing.T) {
	app := harness.New(t)
	mgr, err := orm.NewManagerWithDB[catalog.Category]("categories", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	vs := api.NewBaseViewSet(catalog.NewCategorySerializer, mgr, &catalog.Category{})
	vs.ReadOnly = true
	router := api.NewRouter("/api/v1")
	router.Register("cats", vs)
	router.Action("cats", "ping", api.ActionConfig{Methods: []string{http.MethodGet}, Detail: false, URLPath: "ping-now"}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	router.Action("cats", "touch", api.ActionConfig{Methods: []string{http.MethodPost}, Detail: true, URLPath: "touch-it"}, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"detail":true}`))
	})
	mux := gosazserver.NewRouter()
	router.RegisterRoutes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	resp, body := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/ping-now", nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	if !strings.Contains(string(body), `"ok":true`) {
		t.Fatalf("body=%s", string(body))
	}
	resp2, body2 := doRaw(t, srv.Client(), http.MethodPost, srv.URL+"/api/v1/cats/ping-now", nil, nil)
	if resp2.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("status=%d want 405 body=%s", resp2.StatusCode, string(body2))
	}
	resp3, body3 := doRaw(t, srv.Client(), http.MethodPost, srv.URL+"/api/v1/cats/1/touch-it", nil, nil)
	requireStatus(t, resp3, body3, http.StatusOK)
	if !strings.Contains(string(body3), `"detail":true`) {
		t.Fatalf("body=%s", string(body3))
	}

	// Also confirm the real app registers a detail action (products/feature, POST).
	admin := app.Login(t, harness.AdminUsername, harness.AdminPassword)
	resp4, body4 := app.DoJSON(t, http.MethodGet, "/api/v1/products/?page_size=1", "", nil, nil)
	requireStatus(t, resp4, body4, http.StatusOK)
	list := decode[page[productJSON]](t, body4)
	if len(list.Results) == 0 {
		t.Fatal("no products")
	}
	id := list.Results[0].ID
	resp5, body5 := app.DoJSON(t, http.MethodPost, "/api/v1/products/"+strconv.FormatInt(id, 10)+"/feature", admin, map[string]any{}, nil)
	if resp5.StatusCode == http.StatusNotFound || resp5.StatusCode == http.StatusMethodNotAllowed {
		t.Fatalf("app action missing: status=%d body=%s", resp5.StatusCode, string(body5))
	}
	resp6, _ := app.DoJSON(t, http.MethodGet, "/api/v1/products/"+strconv.FormatInt(id, 10)+"/feature", admin, nil, nil)
	if resp6.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("app action GET status=%d want 405", resp6.StatusCode)
	}
}

// covers: F-api-096
func TestOptionsReturnsRouteMetadata(t *testing.T) {
	app := harness.New(t)
	resp, body := doRaw(t, app.Client, http.MethodOptions, app.URL+"/api/v1/products/", nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("content-type=%q want json", ct)
	}
	m := jsonMap(t, body)
	// Concrete metadata keys/values from docs.OptionsHandler (SimpleMetadata default).
	name, _ := m["name"].(string)
	if name != "API" {
		t.Fatalf("OPTIONS name=%q want %q body=%s", name, "API", string(body))
	}
	desc, _ := m["description"].(string)
	if desc != "REST API" {
		t.Fatalf("OPTIONS description=%q want %q body=%s", desc, "REST API", string(body))
	}
}

type fixedVersioning struct {
	v   string
	err error
}

func (f fixedVersioning) DetermineVersion(r *http.Request) (string, error) { return f.v, f.err }
func (f fixedVersioning) Reverse(string, string, ...interface{}) string    { return "" }

// covers: F-api-095
func TestVersioning(t *testing.T) {
	app := harness.New(t)
	mgr, err := orm.NewManagerWithDB[catalog.Category]("categories", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}

	mk := func(v versioning.Version) *httptest.Server {
		vs := api.NewBaseViewSet(catalog.NewCategorySerializer, mgr, &catalog.Category{})
		vs.ReadOnly = true
		vs.Versioning = v
		router := api.NewRouter("/api/v1")
		router.Register("cats", vs)
		mux := gosazserver.NewRouter()
		router.RegisterRoutes(mux)
		return httptest.NewServer(mux)
	}

	srv := mk(versioning.NewQueryParameterVersioning())
	defer srv.Close()
	resp, body := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/?version=v2", nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	m := jsonMap(t, body)
	if _, ok := m["results"]; !ok {
		t.Fatalf("query versioning missing results: %s", string(body))
	}
	// RequestVersion helper exists and returns empty when not set on request context
	plain := httptest.NewRequest(http.MethodGet, "/", nil)
	if api.RequestVersion(plain) != "" {
		t.Fatalf("expected empty")
	}

	srv2 := mk(versioning.NewHeaderVersioning())
	defer srv2.Close()
	resp2, body2 := doRaw(t, srv2.Client(), http.MethodGet, srv2.URL+"/api/v1/cats/", nil, map[string]string{"Accept": "application/json; version=v3"})
	requireStatus(t, resp2, body2, http.StatusOK)
	m2 := jsonMap(t, body2)
	if _, ok := m2["results"]; !ok {
		t.Fatalf("header versioning missing results: %s", string(body2))
	}

	srv3 := mk(versioning.NewURLPathVersioning())
	defer srv3.Close()
	resp3, body3 := doRaw(t, srv3.Client(), http.MethodGet, srv3.URL+"/api/v1/cats/", nil, nil)
	requireStatus(t, resp3, body3, http.StatusOK)
	m3 := jsonMap(t, body3)
	if _, ok := m3["results"]; !ok {
		t.Fatalf("urlpath versioning missing results: %s", string(body3))
	}

	// invalid version returns 404
	srv4 := mk(fixedVersioning{err: fmt.Errorf("bad version")})
	defer srv4.Close()
	resp4, body4 := doRaw(t, srv4.Client(), http.MethodGet, srv4.URL+"/api/v1/cats/", nil, nil)
	if resp4.StatusCode != http.StatusNotFound {
		t.Fatalf("status=%d want 404 body=%s", resp4.StatusCode, string(body4))
	}
}
