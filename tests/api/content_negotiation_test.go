package api_test

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
)

func TestContentNegotiation_CSVAnd406AndForm(t *testing.T) {
	// covers: F-api-041, F-api-042, F-api-044, F-api-045, F-api-047, F-api-049
	app := harness.New(t)

	// CSV on a list endpoint.
	req, err := http.NewRequest(http.MethodGet, app.URL+"/api/v1/products/", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept", "text/csv")
	resp, err := app.Client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("csv status = %d, want 200 (body=%s)", resp.StatusCode, body)
	}
	ct := resp.Header.Get("Content-Type")
	if !strings.Contains(ct, "text/csv") {
		t.Fatalf("csv content-type = %q, want text/csv", ct)
	}
	lines := strings.Split(strings.TrimSpace(string(body)), "\n")
	if len(lines) < 2 {
		t.Fatalf("expected csv header + rows, got body=%q", string(body))
	}
	// header row should contain field names
	if !strings.Contains(lines[0], "id") || !strings.Contains(lines[0], "name") {
		t.Fatalf("csv header row missing expected columns: %q", lines[0])
	}

	// Unsupported Accept -> 406.
	req2, _ := http.NewRequest(http.MethodGet, app.URL+"/api/v1/products/", nil)
	req2.Header.Set("Accept", "image/png")
	resp2, err := app.Client.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	body2, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusNotAcceptable {
		t.Fatalf("unsupported accept status = %d, want 406 (body=%s)", resp2.StatusCode, body2)
	}

	// Form-encoded POST to a writable viewset is parsed.
	token := app.Login(t, harness.AliceEmail, harness.AlicePassword)
	form := url.Values{}
	form.Set("label", "Office")
	form.Set("recipient_name", "Alice Walker")
	form.Set("line1", "1 Test Street")
	form.Set("city", "San Francisco")
	form.Set("postal_code", "94103")
	form.Set("country_code", "US")
	req3, _ := http.NewRequest(http.MethodPost, app.URL+"/api/v1/addresses/", strings.NewReader(form.Encode()))
	req3.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req3.Header.Set("Authorization", "Bearer "+token)
	resp3, err := app.Client.Do(req3)
	if err != nil {
		t.Fatal(err)
	}
	body3, _ := io.ReadAll(resp3.Body)
	resp3.Body.Close()
	if resp3.StatusCode != http.StatusCreated {
		t.Fatalf("form post status = %d, want 201 (body=%s)", resp3.StatusCode, body3)
	}
	if !strings.Contains(string(body3), "Office") {
		t.Fatalf("form post response missing label: %s", body3)
	}
}
