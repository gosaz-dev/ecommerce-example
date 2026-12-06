package api_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/api/permissions"
	"github.com/gosaz-dev/gosaz/orm"
	gosazserver "github.com/gosaz-dev/gosaz/server"
)

type noRulePerm struct{}

func (noRulePerm) HasPermission(*http.Request, permissions.ViewSet) bool            { return true }
func (noRulePerm) HasObjectPermission(*http.Request, permissions.ViewSet, any) bool { return true }
func (noRulePerm) GetMessage() string                                               { return "denied" }
func (noRulePerm) GetCode() string                                                  { return "denied" }
func (noRulePerm) HasObjectRules(*http.Request) bool                                { return false }

// covers: F-api-033
func TestObjectRuleReporterNoRulesUsesSQLPagination(t *testing.T) {
	app := harness.New(t)
	// Insert known rows so page 2 is deterministic (default ordering is by id asc).
	names := []string{"zz-p2-a", "zz-p2-b", "zz-p2-c", "zz-p2-d", "zz-p2-e"}
	for i, n := range names {
		_, err := app.DB.Exec(app.DB.Rebind("INSERT INTO categories (name, slug, description, is_active, sort_order) VALUES ($1,$2,$3,$4,$5)"), n, n, "", true, 100+i)
		if err != nil {
			t.Fatalf("insert %s: %v", n, err)
		}
	}
	mgr, err := orm.NewManagerWithDB[catalog.Category]("categories", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	vs := api.NewBaseViewSet(catalog.NewCategorySerializer, mgr, &catalog.Category{})
	vs.Permissions = []permissions.Permission{noRulePerm{}}

	router := api.NewRouter("/api/v1")
	router.Register("cats", vs)
	mux := gosazserver.NewRouter()
	router.RegisterRoutes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// Full list to know the ground-truth ordering.
	all := collectCatNames(t, srv.URL+"/api/v1/cats/?page_size=2")
	if len(all) < 5 {
		t.Fatalf("expected at least 5 categories, got %d: %v", len(all), all)
	}

	resp, body := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/?page=2&page_size=2", nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	type cat struct {
		Name string `json:"name"`
	}
	p := decode[page[cat]](t, body)
	if p.Count != len(all) {
		t.Fatalf("count=%d want %d (body=%s)", p.Count, len(all), string(body))
	}
	if len(p.Results) != 2 {
		t.Fatalf("page2 len=%d want 2 body=%s", len(p.Results), string(body))
	}
	if p.Results[0].Name != all[2] || p.Results[1].Name != all[3] {
		t.Fatalf("page2 got [%s,%s] want [%s,%s] (all=%v)", p.Results[0].Name, p.Results[1].Name, all[2], all[3], all)
	}
	if p.Previous == nil || *p.Previous == "" {
		t.Fatalf("page2 previous missing: %+v", p)
	}
}

func collectCatNames(t *testing.T, base string) []string {
	t.Helper()
	var out []string
	next := base
	client := &http.Client{}
	for next != "" {
		resp, body := doRaw(t, client, http.MethodGet, next, nil, nil)
		requireStatus(t, resp, body, http.StatusOK)
		var p struct {
			Next    *string `json:"next"`
			Results []struct {
				Name string `json:"name"`
			} `json:"results"`
		}
		p = decode[struct {
			Next    *string `json:"next"`
			Results []struct {
				Name string `json:"name"`
			} `json:"results"`
		}](t, body)
		for _, r := range p.Results {
			out = append(out, r.Name)
		}
		if p.Next == nil {
			break
		}
		next = *p.Next
	}
	return out
}
