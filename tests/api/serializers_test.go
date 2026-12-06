package api_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/orm"
	gosazserver "github.com/gosaz-dev/gosaz/server"
)

type customSer struct {
	*api.BaseSerializer
	data map[string]interface{}
}

func newCustomSer() api.Serializer {
	return &customSer{BaseSerializer: api.NewBaseSerializer(nil)}
}
func (s *customSer) New() api.Serializer { return newCustomSer() }
func (s *customSer) SetData(data map[string]interface{}) {
	s.data = data
	s.BaseSerializer.SetData(data)
}
func (s *customSer) Fields() []string          { return []string{"id", "name", "slug", "description", "secret"} }
func (s *customSer) ReadOnlyFields() []string  { return []string{"description"} }
func (s *customSer) WriteOnlyFields() []string { return []string{"secret"} }
func (s *customSer) Validate() error {
	if v, _ := s.data["name"].(string); v == "bad-name" {
		s.AddError("name", "name is not allowed")
		return fmt.Errorf("validation failed")
	}
	return s.BaseSerializer.Validate()
}

type excludeSer struct{ *api.BaseSerializer }

func newExcludeSer() api.Serializer       { return &excludeSer{BaseSerializer: api.NewBaseSerializer(nil)} }
func (s *excludeSer) New() api.Serializer { return newExcludeSer() }
func (s *excludeSer) Exclude() []string   { return []string{"description"} }

// covers: F-api-017
func TestSerializeModelAndSerializeMany(t *testing.T) {
	p := &catalog.Product{}
	p.Name = "Ser"
	p.Sku = "SER-1"
	p.Price = 10
	p.CostPrice = 5.5
	p.CategoryId = 1

	m := api.SerializeModel(p)
	if _, ok := m["cost_price"]; ok {
		t.Fatalf("SerializeModel leaked non-serializable cost_price: %v", m)
	}
	if m["name"] != "Ser" {
		t.Fatalf("name=%v", m["name"])
	}

	many := api.SerializeMany([]*catalog.Product{p})
	if len(many) != 1 {
		t.Fatalf("len=%d", len(many))
	}
	if _, ok := many[0]["cost_price"]; ok {
		t.Fatalf("SerializeMany leaked cost_price: %v", many[0])
	}
	if many[0]["name"] != "Ser" {
		t.Fatalf("name=%v", many[0]["name"])
	}
}

// covers: F-api-023, F-api-051, F-api-052, F-api-053, F-api-055, F-api-056
func TestSerializerContract(t *testing.T) {
	app := harness.New(t)
	mgr, err := orm.NewManagerWithDB[catalog.Category]("categories", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	// 051: New() isolates per-request state
	s1 := newCustomSer().(*customSer)
	s1.SetData(map[string]interface{}{"name": "x"})
	s1.AddError("name", "boom")
	s2 := s1.New().(*customSer)
	if fmt.Sprintf("%p", s1) == fmt.Sprintf("%p", s2) {
		t.Fatalf("New() returned same instance")
	}
	if len(s2.Errors()) != 0 {
		t.Fatalf("New() leaked errors from previous instance: %v", s2.Errors())
	}

	vs := api.NewBaseViewSet(newCustomSer, mgr, &catalog.Category{})
	router := api.NewRouter("/api/v1")
	router.Register("cats", vs)
	mux := gosazserver.NewRouter()
	router.RegisterRoutes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// 052: Validate() invoked, AddError records field error
	resp, body := doRaw(t, srv.Client(), http.MethodPost, srv.URL+"/api/v1/cats/", mustJSONBody(t, map[string]any{"name": "bad-name", "slug": "s1", "secret": "pw"}), map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d want 400 body=%s", resp.StatusCode, string(body))
	}
	if !strings.Contains(string(body), "name") {
		t.Fatalf("validation error missing field name: %s", string(body))
	}

	// create ok (description is read-only in serializer, so client-sent description must be ignored on POST)
	resp2, body2 := doRaw(t, srv.Client(), http.MethodPost, srv.URL+"/api/v1/cats/", mustJSONBody(t, map[string]any{"name": "ok-name", "slug": "ok-slug", "description": "HACKED", "secret": "pw"}), map[string]string{"Content-Type": "application/json"})
	requireStatus(t, resp2, body2, http.StatusCreated)
	m := jsonMap(t, body2)
	// 053: Fields() restricts output (level not listed)
	if _, ok := m["level"]; ok {
		t.Fatalf("level should be excluded by Fields(): %s", string(body2))
	}
	// 056: WriteOnlyFields omitted from response
	if _, ok := m["secret"]; ok {
		t.Fatalf("secret write-only leaked: %s", string(body2))
	}
	// 055: ReadOnlyFields serialized in response but ignored on write
	if _, ok := m["description"]; !ok {
		t.Fatalf("description missing from response: %s", string(body2))
	}
	if m["description"] == "HACKED" {
		t.Fatalf("read-only description was accepted on POST: %s", string(body2))
	}
	id := int64(m["id"].(float64))

	// 055: read-only ignored on PATCH
	resp3, body3 := doRaw(t, srv.Client(), http.MethodPatch, srv.URL+"/api/v1/cats/"+strconv.FormatInt(id, 10), mustJSONBody(t, map[string]any{"description": "hacked"}), map[string]string{"Content-Type": "application/json"})
	requireStatus(t, resp3, body3, http.StatusOK)
	m3 := jsonMap(t, body3)
	if m3["description"] == "hacked" {
		t.Fatalf("read-only description was overwritten: %s", string(body3))
	}
}

// covers: F-api-054
func TestSerializerExclude(t *testing.T) {
	app := harness.New(t)
	mgr, err := orm.NewManagerWithDB[catalog.Category]("categories", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	vs := api.NewBaseViewSet(newExcludeSer, mgr, &catalog.Category{})
	router := api.NewRouter("/api/v1")
	router.Register("cats", vs)
	mux := gosazserver.NewRouter()
	router.RegisterRoutes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	resp, body := doRaw(t, srv.Client(), http.MethodPost, srv.URL+"/api/v1/cats/", mustJSONBody(t, map[string]any{"name": "Ex", "slug": "ex-1", "description": "hide me"}), map[string]string{"Content-Type": "application/json"})
	requireStatus(t, resp, body, http.StatusCreated)
	m := jsonMap(t, body)
	if _, ok := m["description"]; ok {
		t.Fatalf("description should be excluded: %s", string(body))
	}
	if m["name"] != "Ex" {
		t.Fatalf("name missing/wrong: %s", string(body))
	}
}
