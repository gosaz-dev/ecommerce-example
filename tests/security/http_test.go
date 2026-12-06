package security_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"io"
	"net/http"
	"strings"
	"testing"
)

func doRaw(t *testing.T, client *http.Client, method, url string, body []byte, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(b))
	return resp, b
}

// Note: F-security-001 (admin console CSP) is blocked by gosaz-dev/gosaz#566; not claimed as covered.
func TestAdminConsoleCSP(t *testing.T) {
	app := harness.New(t)
	resp, _ := doRaw(t, app.Client, http.MethodGet, app.URL+"/admin/", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/ status=%d want 200", resp.StatusCode)
	}
	csp := resp.Header.Get("Content-Security-Policy")
	if csp == "" {
		t.Skip("framework bug gosaz-dev/gosaz#566: admin console sends no Content-Security-Policy")
	}
	if !strings.Contains(csp, "script-src 'self'") {
		t.Fatalf("CSP missing script-src 'self': %q", csp)
	}
}

// covers: F-security-010
func TestCSVFormulaEscaping(t *testing.T) {
	app := harness.New(t)

	// Insert directly so the test is independent of serializer field names.
	_, err := app.DB.ExecContext(context.Background(), app.DB.Rebind(
		`INSERT INTO products (category_id, name, slug, sku, short_description, description, image_url, price, compare_at_price, stock_quantity, is_active, is_featured, rating_average, rating_count, created_at, updated_at)
		 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,CURRENT_TIMESTAMP,CURRENT_TIMESTAMP)`),
		1, "=SUM(1+1)", "csv-formula-test", "CSV-FORM-1", "short", "desc", "https://example.com/x.png", 9.99, 0.0, 5, true, false, 0.0, 0)
	if err != nil {
		t.Fatalf("insert product: %v", err)
	}

	resp2, body2 := app.DoJSON(t, http.MethodGet, "/api/v1/products/?format=csv", "", nil, map[string]string{"Accept": "text/csv"})
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("GET csv status=%d body=%s", resp2.StatusCode, string(body2))
	}
	ct := resp2.Header.Get("Content-Type")
	if !strings.Contains(ct, "text/csv") {
		t.Fatalf("csv content-type=%q body=%s", ct, string(body2))
	}

	r := csv.NewReader(bytes.NewReader(body2))
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v body=%s", err, string(body2))
	}
	found := false
	for _, row := range rows {
		for _, cell := range row {
			if strings.Contains(cell, "SUM(1+1)") {
				found = true
				if !strings.HasPrefix(cell, "'") {
					t.Fatalf("formula cell not escaped: row=%v cell=%q", row, cell)
				}
			}
		}
	}
	if !found {
		t.Fatalf("formula product not found in csv: %s", string(body2))
	}
	sawNumeric := false
	for _, row := range rows[1:] {
		for _, cell := range row {
			if cell == "9.99" || cell == "5" || cell == "0" {
				sawNumeric = true
			}
		}
	}
	if !sawNumeric {
		t.Fatalf("expected unquoted numeric cell in csv rows: %#v", rows)
	}
}

// covers: F-security-012
func TestViewSetFilteringAllowlist(t *testing.T) {
	app := harness.New(t)

	// Allowed field works.
	resp, body := app.DoJSON(t, http.MethodGet, "/api/v1/products/?name__icontains=a", "", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("allowed filter status=%d body=%s", resp.StatusCode, string(body))
	}

	// Unknown field rejected with 400.
	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/products/?secret_field=1", "", nil, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown field status=%d want 400 body=%s", resp.StatusCode, string(body))
	}

	// Unsupported lookup rejected with 400.
	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/products/?name__regex=foo", "", nil, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unsupported lookup status=%d want 400 body=%s", resp.StatusCode, string(body))
	}

	// Hidden/internal field name should also be rejected (same as unknown).
	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/products/?password=foo", "", nil, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("hidden field status=%d want 400 body=%s", resp.StatusCode, string(body))
	}
}

// covers: F-security-023
func TestIsAuthenticatedOnOrders(t *testing.T) {
	app := harness.New(t)

	resp, body := app.DoJSON(t, http.MethodGet, "/api/v1/orders/", "", nil, nil)
	if resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusForbidden {
		t.Fatalf("unauthenticated orders status=%d want 401/403 body=%s", resp.StatusCode, string(body))
	}

	token := app.Login(t, harness.AliceUsername, harness.AlicePassword)
	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/orders/", token, nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authenticated orders status=%d want 200 body=%s", resp.StatusCode, string(body))
	}
}

// covers: F-security-025
func TestJSONDepthCheckIgnoresContentTypeWhitespace(t *testing.T) {
	app := harness.New(t)
	// Deeply nested JSON (depth > limit). Send with whitespace around media type params.
	deep := strings.Repeat("{\"a\":", 200) + "1" + strings.Repeat("}", 200)
	headers := map[string]string{"Content-Type": "application/json ; charset=utf-8"}
	resp, body := doRaw(t, app.Client, http.MethodPost, app.URL+"/api/auth/login", []byte(deep), headers)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("deep nested json status=%d want 400 body=%s", resp.StatusCode, string(body))
	}
	_ = json.Valid(body) // body may be error json
}
