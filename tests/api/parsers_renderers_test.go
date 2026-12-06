package api_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/api/parsers"
	"github.com/gosaz-dev/gosaz/api/renderers"
	"github.com/gosaz-dev/gosaz/orm"
	gosazserver "github.com/gosaz-dev/gosaz/server"
)

type multipartWriterSimple struct {
	buf      *bytes.Buffer
	boundary string
}

func multipartWriter(buf *bytes.Buffer, fields map[string]string) *multipartWriterSimple {
	mw := &multipartWriterSimple{buf: buf, boundary: "----gosazboundary"}
	for k, v := range fields {
		buf.WriteString("--" + mw.boundary + "\r\n")
		buf.WriteString("Content-Disposition: form-data; name=\"" + k + "\"\r\n\r\n")
		buf.WriteString(v + "\r\n")
	}
	return mw
}

func (m *multipartWriterSimple) FormDataContentType() string {
	return "multipart/form-data; boundary=" + m.boundary
}
func (m *multipartWriterSimple) Close() error {
	m.buf.WriteString("--" + m.boundary + "--\r\n")
	return nil
}

// covers: F-api-040
func TestJSONParserDecodesApplicationJSON(t *testing.T) {
	app := harness.New(t)
	admin := app.Login(t, harness.AdminUsername, harness.AdminPassword)
	payload := map[string]any{
		"category_id": 1,
		"name":        "API040 Widget",
		"slug":        "api040-widget",
		"sku":         "API040-SKU",
		"price":       9.99,
	}
	resp, body := doRaw(t, app.Client, http.MethodPost, app.URL+"/api/v1/products/", mustJSONBody(t, payload), map[string]string{
		"Content-Type":  "application/json",
		"Authorization": "Bearer " + admin,
	})
	requireStatus(t, resp, body, http.StatusCreated)
	m := jsonMap(t, body)
	if m["name"] != "API040 Widget" {
		t.Fatalf("name=%v want API040 Widget", m["name"])
	}
	if m["sku"] != "API040-SKU" {
		t.Fatalf("sku=%v want API040-SKU", m["sku"])
	}
}

// covers: F-api-084, F-api-093
func TestParsersContentNegotiation(t *testing.T) {
	app := harness.New(t)
	mgr, err := orm.NewManagerWithDB[catalog.Category]("categories", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	vs := api.NewBaseViewSet(catalog.NewCategorySerializer, mgr, &catalog.Category{})
	vs.Parsers = []parsers.Parser{parsers.NewJSONParser(), parsers.NewFormParser(), parsers.NewMultiPartParser()}
	router := api.NewRouter("/api/v1")
	router.Register("cats", vs)
	mux := gosazserver.NewRouter()
	router.RegisterRoutes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// JSON
	resp, body := doRaw(t, srv.Client(), http.MethodPost, srv.URL+"/api/v1/cats/", mustJSONBody(t, map[string]any{"name": "J", "slug": "j-1"}), map[string]string{"Content-Type": "application/json"})
	requireStatus(t, resp, body, http.StatusCreated)
	mj := jsonMap(t, body)
	if mj["name"] != "J" || mj["slug"] != "j-1" {
		t.Fatalf("json create mismatch: %s", string(body))
	}

	// form
	resp2, body2 := doRaw(t, srv.Client(), http.MethodPost, srv.URL+"/api/v1/cats/", strings.NewReader("name=F&slug=f-1"), map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	requireStatus(t, resp2, body2, http.StatusCreated)
	mf := jsonMap(t, body2)
	if mf["name"] != "F" || mf["slug"] != "f-1" {
		t.Fatalf("form create mismatch: %s", string(body2))
	}

	// multipart
	mpBody := &bytes.Buffer{}
	w := multipartWriter(mpBody, map[string]string{"name": "M", "slug": "m-1"})
	ct := w.FormDataContentType()
	_ = w.Close()
	resp3, body3 := doRaw(t, srv.Client(), http.MethodPost, srv.URL+"/api/v1/cats/", bytes.NewReader(mpBody.Bytes()), map[string]string{"Content-Type": ct})
	requireStatus(t, resp3, body3, http.StatusCreated)
	mm := jsonMap(t, body3)
	if mm["name"] != "M" || mm["slug"] != "m-1" {
		t.Fatalf("multipart create mismatch: %s", string(body3))
	}

	// unsupported media type => 415 problem+json
	resp4, body4 := doRaw(t, srv.Client(), http.MethodPost, srv.URL+"/api/v1/cats/", strings.NewReader("<x/>"), map[string]string{"Content-Type": "application/xml"})
	if resp4.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("status=%d want 415 body=%s", resp4.StatusCode, string(body4))
	}
	if cth := resp4.Header.Get("Content-Type"); !strings.Contains(cth, "application/problem+json") {
		t.Fatalf("content-type=%q want application/problem+json body=%s", cth, string(body4))
	}

	// empty content type defaults to JSON when no parsers configured or header empty
	resp5, body5 := doRaw(t, srv.Client(), http.MethodPost, srv.URL+"/api/v1/cats/", mustJSONBody(t, map[string]any{"name": "E", "slug": "e-1"}), map[string]string{})
	requireStatus(t, resp5, body5, http.StatusCreated)
	me := jsonMap(t, body5)
	if me["name"] != "E" {
		t.Fatalf("empty content-type create mismatch: %s", string(body5))
	}
}

// covers: F-api-085, F-api-094
func TestRenderersContentNegotiation(t *testing.T) {
	app := harness.New(t)
	mgr, err := orm.NewManagerWithDB[catalog.Category]("categories", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	vs := api.NewBaseViewSet(catalog.NewCategorySerializer, mgr, &catalog.Category{})
	vs.Renderers = []renderers.Renderer{renderers.NewJSONRenderer(), renderers.NewCSVRenderer()}
	router := api.NewRouter("/api/v1")
	router.Register("cats", vs)
	mux := gosazserver.NewRouter()
	router.RegisterRoutes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// seed a record so renderers have concrete data
	respSeed, bodySeed := doRaw(t, srv.Client(), http.MethodPost, srv.URL+"/api/v1/cats/", mustJSONBody(t, map[string]any{"name": "RenderCat", "slug": "render-cat"}), map[string]string{"Content-Type": "application/json"})
	requireStatus(t, respSeed, bodySeed, http.StatusCreated)

	// ?format=json
	resp, body := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/?format=json", nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	if !strings.Contains(resp.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("ct=%s", resp.Header.Get("Content-Type"))
	}
	m := jsonMap(t, body)
	results, _ := m["results"].([]any)
	if len(results) == 0 {
		t.Fatalf("expected results in json: %s", string(body))
	}

	// ?format=csv
	resp2, body2 := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/?format=csv", nil, nil)
	requireStatus(t, resp2, body2, http.StatusOK)
	if !strings.Contains(resp2.Header.Get("Content-Type"), "text/csv") {
		t.Fatalf("ct=%s body=%s", resp2.Header.Get("Content-Type"), string(body2))
	}
	if !strings.Contains(string(body2), "RenderCat") {
		t.Fatalf("csv missing seeded name: %s", string(body2))
	}

	// Accept header negotiation
	resp3, body3 := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/", nil, map[string]string{"Accept": "text/csv"})
	requireStatus(t, resp3, body3, http.StatusOK)
	if !strings.Contains(resp3.Header.Get("Content-Type"), "text/csv") {
		t.Fatalf("ct=%s body=%s", resp3.Header.Get("Content-Type"), string(body3))
	}
	if !strings.Contains(string(body3), "RenderCat") {
		t.Fatalf("accept-negotiated csv missing name: %s", string(body3))
	}

	// Accept with q values and */*
	resp4, body4 := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/", nil, map[string]string{"Accept": "text/plain;q=0.1, */*;q=0.5"})
	requireStatus(t, resp4, body4, http.StatusOK)

	// unmatched Accept => 406
	resp5, body5 := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/", nil, map[string]string{"Accept": "image/png"})
	if resp5.StatusCode != http.StatusNotAcceptable {
		t.Fatalf("status=%d want 406 body=%s", resp5.StatusCode, string(body5))
	}
}
