package api_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
)

// page mirrors the DRF-style pagination envelope returned by ViewSet lists.
type page[T any] struct {
	Count    int     `json:"count"`
	Next     *string `json:"next"`
	Previous *string `json:"previous"`
	Results  []T     `json:"results"`
}

type addressJSON struct {
	ID         int64  `json:"id"`
	CustomerID int64  `json:"customer_id"`
	Label      string `json:"label"`
	Line1      string `json:"line1"`
	City       string `json:"city"`
	Phone      string `json:"phone"`
	State      string `json:"state"`
	CreatedAt  string `json:"created_at"`
}

type productJSON struct {
	ID    int64   `json:"id"`
	Name  string  `json:"name"`
	Price float64 `json:"price"`
}

type orderJSON struct {
	ID          int64  `json:"id"`
	OrderNumber string `json:"order_number"`
	CustomerID  int64  `json:"customer_id"`
	Status      string `json:"status"`
	CreatedAt   string `json:"created_at"`
}

func decode[T any](t *testing.T, body []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("decode JSON response: %v (body=%s)", err, string(body))
	}
	return v
}

func requireStatus(t *testing.T, resp *http.Response, body []byte, want int) {
	t.Helper()
	if resp.StatusCode != want {
		t.Fatalf("%s %s status = %d, want %d (body=%s)", resp.Request.Method, resp.Request.URL.Path, resp.StatusCode, want, string(body))
	}
}

func addressBody(label string) map[string]any {
	return map[string]any{
		"label":          label,
		"recipient_name": "Alice Walker",
		"line1":          "1 Test Street",
		"city":           "San Francisco",
		"postal_code":    "94103",
		"country_code":   "US",
	}
}

func createAddress(t *testing.T, app *harness.App, token, label string) addressJSON {
	t.Helper()
	resp, body := app.DoJSON(t, http.MethodPost, "/api/v1/addresses/", token, addressBody(label), nil)
	requireStatus(t, resp, body, http.StatusCreated)
	created := decode[addressJSON](t, body)
	if created.ID == 0 {
		t.Fatalf("created address has no id (body=%s)", string(body))
	}
	return created
}

func createOrder(t *testing.T, app *harness.App, token, number string) orderJSON {
	t.Helper()
	body := map[string]any{
		"order_number":   number,
		"customer_email": harness.AliceEmail,
		"subtotal":       10,
		"total":          10,
	}
	resp, raw := app.DoJSON(t, http.MethodPost, "/api/v1/orders/", token, body, nil)
	requireStatus(t, resp, raw, http.StatusCreated)
	return decode[orderJSON](t, raw)
}

func addressPath(id int64) string {
	return "/api/v1/addresses/" + strconv.FormatInt(id, 10)
}

func orderPath(id int64) string {
	return "/api/v1/orders/" + strconv.FormatInt(id, 10)
}

func requireRFC3339(t *testing.T, field, value string) {
	t.Helper()
	if value == "" {
		t.Fatalf("%s is empty, want an RFC 3339 timestamp", field)
	}
	if _, err := time.Parse(time.RFC3339, value); err != nil {
		t.Fatalf("%s = %q is not RFC 3339: %v", field, value, err)
	}
}

func requireQueryParam(t *testing.T, rawURL, key, want string) {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse URL %q: %v", rawURL, err)
	}
	if got := parsed.Query().Get(key); got != want {
		t.Fatalf("%s in %q = %q, want %q", key, rawURL, got, want)
	}
}

func assertNoID(t *testing.T, ids []int64, forbidden int64) {
	t.Helper()
	for _, id := range ids {
		if id == forbidden {
			t.Fatalf("response exposed id %d, which belongs to another customer", forbidden)
		}
	}
}

func mustJSONBody(t *testing.T, v any) io.Reader {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return bytes.NewReader(b)
}

func doRaw(t *testing.T, client *http.Client, method, url string, body io.Reader, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	raw, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	return resp, raw
}

func jsonMap(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("decode json map: %v body=%s", err, string(body))
	}
	return m
}

func mustPanicContains(t *testing.T, fn func(), want string) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatalf("expected panic containing %q", want)
		}
		msg := fmt.Sprint(r)
		if !strings.Contains(msg, want) {
			t.Fatalf("panic %q does not contain %q", msg, want)
		}
	}()
	fn()
}

func isSQLite() bool {
	return os.Getenv("GOSAZ_TEST_POSTGRES") != "1"
}
