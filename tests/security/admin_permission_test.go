package security_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/admin"
	rest "github.com/gosaz-dev/gosaz/admin/api/rest"
)

type fakeAdminAuth struct{}

func (fakeAdminAuth) AuthenticateAdmin(ctx context.Context, username, password string) (string, error) {
	if username == "admin" && password == "pw" {
		return "admin", nil
	}
	return "", rest.ErrInvalidLogin
}

func adminLoginToken(t *testing.T, ts *httptest.Server) string {
	t.Helper()
	b, _ := json.Marshal(map[string]string{"username": "admin", "password": "pw"})
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/login", bytes.NewReader(b))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	defer resp.Body.Close()
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatalf("decode login: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login status=%d body=%v", resp.StatusCode, m)
	}
	tok, _ := m["token"].(string)
	if tok == "" {
		t.Fatalf("login missing token: %v", m)
	}
	return tok
}

func doAdminGET(t *testing.T, ts *httptest.Server, path, token string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, ts.URL+path, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(resp.Body)
	return resp, buf.Bytes()
}

// covers: F-security-004, F-security-005
func TestAdminSearchAndExportOmitDeniedObjects(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()

	// Pick two real products; deny one by ID.
	rows, err := app.DB.DB.QueryContext(ctx, "SELECT id, name FROM products ORDER BY id LIMIT 2")
	if err != nil {
		t.Fatalf("query products: %v", err)
	}
	type prod struct {
		id   int64
		name string
	}
	var prods []prod
	for rows.Next() {
		var p prod
		if err := rows.Scan(&p.id, &p.name); err != nil {
			_ = rows.Close()
			t.Fatalf("scan: %v", err)
		}
		prods = append(prods, p)
	}
	_ = rows.Close()
	if len(prods) < 2 {
		t.Fatalf("need >=2 products, got %d", len(prods))
	}
	denied := prods[0]
	allowed := prods[1]

	site := admin.NewSite("sec-admin")
	site.SetDB(app.DB)
	ui := site.GetUIConfig()
	ui.Prefix = "/admin"
	site.WithUIConfig(ui)
	_, err = admin.RegisterWithSite(site, &admin.Config[catalog.Product]{
		ListDisplay:  []admin.Field[catalog.Product]{catalog.ProductFields.Name, catalog.ProductFields.Sku},
		SearchFields: []admin.Field[catalog.Product]{catalog.ProductFields.Name, catalog.ProductFields.Sku},
		HasViewPermission: func(ctx context.Context, modelAdmin *admin.Admin[catalog.Product], user interface{}, obj *catalog.Product) bool {
			if obj == nil {
				return true
			}
			return obj.Id != denied.id
		},
	})
	if err != nil {
		t.Fatalf("register product admin: %v", err)
	}
	site.SetLoginAuthenticator(fakeAdminAuth{})
	if err := site.UseDatabaseStores(ctx); err != nil {
		t.Fatalf("UseDatabaseStores: %v", err)
	}
	ts := httptest.NewServer(site.Handler())
	defer ts.Close()

	token := adminLoginToken(t, ts)

	// Autocomplete (F-security-004): denied object must not appear.
	resp, body := doAdminGET(t, ts, "/api/products/autocomplete?q="+allowed.name[:3], token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("autocomplete status=%d body=%s", resp.StatusCode, string(body))
	}
	autoBody := string(body)
	if strings.Contains(autoBody, strconv.FormatInt(denied.id, 10)) {
		t.Fatalf("autocomplete leaked denied product id %d: %s", denied.id, autoBody)
	}
	if strings.Contains(autoBody, denied.name) {
		t.Fatalf("autocomplete leaked denied product name %q: %s", denied.name, autoBody)
	}

	// Global search (F-security-004): denied object must not appear.
	resp, body = doAdminGET(t, ts, "/api/search?q="+denied.name[:3], token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("global search status=%d body=%s", resp.StatusCode, string(body))
	}
	searchBody := string(body)
	if strings.Contains(searchBody, strconv.FormatInt(denied.id, 10)) && strings.Contains(strings.ToLower(searchBody), strings.ToLower(denied.name)) {
		t.Fatalf("global search leaked denied product id/name: %s", searchBody)
	}
	// also search for allowed name to ensure search works
	resp, body = doAdminGET(t, ts, "/api/search?q="+allowed.name[:3], token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("global search (allowed) status=%d body=%s", resp.StatusCode, string(body))
	}
	allowedSearchBody := string(body)
	if !strings.Contains(strings.ToLower(allowedSearchBody), strings.ToLower(allowed.name)) {
		t.Fatalf("global search missing allowed product %q: %s", allowed.name, allowedSearchBody)
	}
	if strings.Contains(allowedSearchBody, strconv.FormatInt(denied.id, 10)) && strings.Contains(strings.ToLower(allowedSearchBody), strings.ToLower(denied.name)) {
		t.Fatalf("global search leaked denied product when searching allowed: %s", allowedSearchBody)
	}

	// CSV export (F-security-005): denied object must not appear, allowed must.
	resp, body = doAdminGET(t, ts, "/api/products/export?format=csv", token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("csv export status=%d body=%s", resp.StatusCode, string(body))
	}
	csvText := string(body)
	if strings.Contains(csvText, denied.name) {
		t.Fatalf("csv export leaked denied product name %q: %s", denied.name, csvText)
	}
	if !strings.Contains(csvText, allowed.name) {
		t.Fatalf("csv export missing allowed product name %q: %s", allowed.name, csvText)
	}
	// Parse CSV to be sure it's valid and has rows.
	r := csv.NewReader(strings.NewReader(csvText))
	recs, err := r.ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v\n%s", err, csvText)
	}
	if len(recs) < 2 { // header + at least allowed
		t.Fatalf("csv too few rows: %d", len(recs))
	}
	_ = json.Marshal // keep import
}
