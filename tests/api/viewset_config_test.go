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
	"github.com/gosaz-dev/gosaz/api/authentication"
	"github.com/gosaz-dev/gosaz/api/permissions"
	"github.com/gosaz-dev/gosaz/api/throttling"
	"github.com/gosaz-dev/gosaz/orm"
	gosazserver "github.com/gosaz-dev/gosaz/server"
)

// covers: F-api-001
func TestSetDefaultAuthenticationAndPermissions(t *testing.T) {
	origAuth := api.GetSettings().DefaultAuthentication
	origPerm := api.GetSettings().DefaultPermissions
	t.Cleanup(func() {
		api.SetDefaultAuthentication(origAuth...)
		api.SetDefaultPermissions(origPerm...)
	})

	app := harness.New(t)
	alice, err := app.Identity.UserRepo.GetByUsername(context.Background(), harness.AliceUsername)
	if err != nil || alice == nil {
		t.Fatalf("get alice: %v", err)
	}
	api.SetDefaultAuthentication(authentication.NewTokenAuthentication(func(token string) (interface{}, error) {
		if token == "ok" {
			return alice, nil
		}
		return nil, nil
	}))
	api.SetDefaultPermissions(permissions.NewIsAuthenticated())
	mgr, err := orm.NewManagerWithDB[catalog.Category]("categories", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	vs := api.NewBaseViewSet(catalog.NewCategorySerializer, mgr, &catalog.Category{})
	vs.ReadOnly = true

	router := api.NewRouter("/api/v1")
	router.Register("cats", vs)
	mux := gosazserver.NewRouter()
	router.RegisterRoutes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	resp, body := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/", nil, nil)
	if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("anon status=%d want 401/403 body=%s", resp.StatusCode, string(body))
	}

	resp, body = doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/", nil, map[string]string{"Authorization": "Token ok"})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authed status=%d want 200 body=%s", resp.StatusCode, string(body))
	}
}

// covers: F-api-009, F-api-029
func TestRouterRegisterPanicsOnMissingMethods(t *testing.T) {
	// Register panics on missing/mismatched methods, naming the resource.
	bad := api.NewBaseViewSet(catalog.NewCategorySerializer, struct{}{}, &catalog.Category{})
	mustPanicContains(t, func() {
		router := api.NewRouter("/api/v1")
		router.Register("cats", bad)
	}, "cats")

	// RegisterRoutes also checks configuration and panics naming resource.
	app := harness.New(t)
	mgr, err := orm.NewManagerWithDB[catalog.Category]("categories", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	good := api.NewBaseViewSet(catalog.NewCategorySerializer, mgr, &catalog.Category{})
	router2 := api.NewRouter("/api/v1")
	router2.Register("cats", good)
	// mutate after register: remove required methods by swapping queryset to bad one
	good.Queryset = struct{}{}
	mustPanicContains(t, func() {
		router2.RegisterRoutes(gosazserver.NewRouter())
	}, "cats")
}

// covers: F-api-010
func TestCheckConfigurationReturnsAllErrors(t *testing.T) {
	vs := api.NewBaseViewSet(nil, struct{}{}, nil)
	err := vs.CheckConfiguration()
	if err == nil {
		t.Fatal("expected error")
	}
	msg := err.Error()
	// should mention multiple problems at once (serializer/model/queryset)
	count := 0
	for _, needle := range []string{"serializer", "model", "Queryset"} {
		if containsFold(msg, needle) {
			count++
		}
	}
	if count < 2 {
		t.Fatalf("expected multiple errors at once, got: %s", msg)
	}
}

func containsFold(s, needle string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(needle))
}

// covers: F-api-007
func TestBaseViewSetCallsQuerysetMethods(t *testing.T) {
	app := harness.New(t)
	mgr, err := orm.NewManagerWithDB[catalog.Category]("categories", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	// Prove the standard methods are callable through the viewset against a real manager/queryset.
	vs := api.NewBaseViewSet(catalog.NewCategorySerializer, mgr, &catalog.Category{})
	router := api.NewRouter("/api/v1")
	router.Register("cats", vs)
	mux := gosazserver.NewRouter()
	router.RegisterRoutes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// Create
	resp, body := doRaw(t, srv.Client(), http.MethodPost, srv.URL+"/api/v1/cats/", mustJSONBody(t, map[string]any{"name": "Q7 Cat", "slug": "q7-cat"}), map[string]string{"Content-Type": "application/json"})
	requireStatus(t, resp, body, http.StatusCreated)
	created := jsonMap(t, body)
	id := int64(created["id"].(float64))

	// List (Count/All/QuerySet path)
	resp2, body2 := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/?page=1&page_size=10", nil, nil)
	requireStatus(t, resp2, body2, http.StatusOK)
	list := jsonMap(t, body2)
	if _, ok := list["results"]; !ok {
		t.Fatalf("list missing results: %s", string(body2))
	}
	results, ok := list["results"].([]any)
	if !ok || len(results) == 0 {
		t.Fatalf("list results empty: %s", string(body2))
	}

	// Retrieve (Get)
	resp3, body3 := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/"+strconv.FormatInt(id, 10), nil, nil)
	requireStatus(t, resp3, body3, http.StatusOK)
	got := jsonMap(t, body3)
	if got["name"] != "Q7 Cat" {
		t.Fatalf("retrieve name=%v", got["name"])
	}

	// Update
	resp4, body4 := doRaw(t, srv.Client(), http.MethodPatch, srv.URL+"/api/v1/cats/"+strconv.FormatInt(id, 10), mustJSONBody(t, map[string]any{"name": "Q7b Cat"}), map[string]string{"Content-Type": "application/json"})
	requireStatus(t, resp4, body4, http.StatusOK)
	updated := jsonMap(t, body4)
	if updated["name"] != "Q7b Cat" {
		t.Fatalf("updated name=%v", updated["name"])
	}

	// Delete
	resp5, body5 := doRaw(t, srv.Client(), http.MethodDelete, srv.URL+"/api/v1/cats/"+strconv.FormatInt(id, 10), nil, nil)
	if resp5.StatusCode != http.StatusNoContent && resp5.StatusCode != http.StatusOK {
		t.Fatalf("delete status=%d body=%s", resp5.StatusCode, string(body5))
	}
	resp6, body6 := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/"+strconv.FormatInt(id, 10), nil, nil)
	if resp6.StatusCode != http.StatusNotFound {
		t.Fatalf("after delete status=%d want 404 body=%s", resp6.StatusCode, string(body6))
	}
}

// covers: F-api-034
func TestPaginationHelpersAndSetSettings(t *testing.T) {
	orig := api.GetSettings()
	t.Cleanup(func() { api.SetSettings(orig) })

	s := api.DefaultSettings()
	s.PageSize = 5
	s.MaxPageSize = 7
	api.SetSettings(s)

	r := httptest.NewRequest(http.MethodGet, "/things?page=2&page_size=50", nil)
	page, pageSize, offset := api.ParsePaginationParams(r, 5)
	if page != 2 || pageSize != 7 || offset != 7 {
		t.Fatalf("got page=%d size=%d offset=%d want 2,7,7", page, pageSize, offset)
	}

	p := api.NewPagination(2, 5, 12)
	if p.TotalPages != 3 || !p.HasNext || !p.HasPrev || p.NextPage == nil || *p.NextPage != 3 || p.PrevPage == nil || *p.PrevPage != 1 {
		t.Fatalf("pagination=%+v", p)
	}

	respRec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://example.test/api/items?page=1&page_size=2&foo=bar", nil)
	if err := api.SendPaginatedResponse(respRec, req, []map[string]any{{"id": 1}}, 3, 1, 2); err != nil {
		t.Fatalf("SendPaginatedResponse: %v", err)
	}
	out := jsonMap(t, respRec.Body.Bytes())
	if out["count"].(float64) != 3 {
		t.Fatalf("count=%v", out["count"])
	}
	if out["next"] == nil {
		t.Fatalf("next missing: %v", out)
	}
	next := out["next"].(string)
	if next == "" {
		t.Fatalf("next empty")
	}

	built := api.BuildPaginatedResponse(req, []map[string]any{{"id": 1}}, 3, 1, 2)
	if built == nil || built.Count != 3 || built.Next == nil {
		t.Fatalf("built=%+v", built)
	}
}

// covers: F-api-091
func TestViewSetConfig(t *testing.T) {
	app := harness.New(t)
	mgr, err := orm.NewManagerWithDB[catalog.Category]("categories", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	ser := catalog.NewCategorySerializer()
	cfg := &api.ViewSetConfig{
		Model:                      &catalog.Category{},
		Queryset:                   mgr,
		Serializer:                 ser,
		PerPage:                    2,
		RejectUnknownRequestFields: true,
		Authentication:             []authentication.Authentication{},
		Permissions:                []permissions.Permission{permissions.NewAllowAny()},
		Throttles:                  []throttling.Throttle{},
	}
	vs := api.NewConfigurableViewSet(cfg)
	// PerPage copied
	if vs.BaseViewSet.PerPage != 2 {
		t.Fatalf("PerPage=%d", vs.BaseViewSet.PerPage)
	}
	if !vs.BaseViewSet.RejectUnknownRequestFields {
		t.Fatalf("RejectUnknownRequestFields not copied")
	}
	// serves list
	router := api.NewRouter("/api/v1")
	router.Register("cats", cfg) // ViewSetConfig implements ViewSet
	mux := gosazserver.NewRouter()
	router.RegisterRoutes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// create 3
	for i := 0; i < 3; i++ {
		resp, body := doRaw(t, srv.Client(), http.MethodPost, srv.URL+"/api/v1/cats/", mustJSONBody(t, map[string]any{"name": fmt.Sprintf("C%d", i), "slug": fmt.Sprintf("c-%d", i)}), map[string]string{"Content-Type": "application/json"})
		requireStatus(t, resp, body, http.StatusCreated)
	}
	resp, body := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/", nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	m := jsonMap(t, body)
	results := m["results"].([]any)
	if len(results) > 2 {
		t.Fatalf("PerPage not applied, got %d results", len(results))
	}
}

// covers: F-api-092
func TestDocsRoutesCopiesFields(t *testing.T) {
	router := api.NewRouter("/api/v1")
	app := harness.New(t)
	mgr, err := orm.NewManagerWithDB[catalog.Category]("categories", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	vs := api.NewBaseViewSet(catalog.NewCategorySerializer, mgr, &catalog.Category{})
	vs.ReadOnly = true
	router.Register("cats", vs)
	descs := router.Routes()
	routes := api.DocsRoutes(descs)
	if len(routes) == 0 {
		t.Fatal("no routes")
	}
	found := false
	for i, r := range routes {
		if r.Method != descs[i].Method || r.Path != descs[i].Path || r.Resource != descs[i].Resource || r.Action != descs[i].Action || r.Detail != descs[i].Detail {
			t.Fatalf("route %d not copied: %+v vs %+v", i, r, descs[i])
		}
		if r.Resource == "cats" && r.Action == "list" {
			found = true
			if len(r.Fields) != 0 || len(r.Security) != 0 {
				t.Fatalf("Fields/Security should be empty: %+v", r)
			}
		}
	}
	if !found {
		t.Fatalf("cats list route not found: %+v", routes)
	}
}
