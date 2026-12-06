package errors_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
)

func jsonMap(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("decode json: %v body=%s", err, string(body))
	}
	return m
}

// covers: F-errors-011
func TestMalformedJSONReturns400ProblemDetails(t *testing.T) {
	app := harness.New(t)
	adminToken := app.Login(t, harness.AdminUsername, harness.AdminPassword)
	aliceToken := app.Login(t, harness.AliceUsername, harness.AlicePassword)

	cases := []struct {
		name  string
		path  string
		token string
	}{
		{name: "products_framework_viewset", path: "/api/v1/products/", token: adminToken},
		{name: "addresses_owner_wrapper", path: "/api/v1/addresses/", token: aliceToken},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodPost, app.URL+tc.path, bytes.NewBufferString("{"))
			if err != nil {
				t.Fatalf("new request: %v", err)
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+tc.token)
			resp, err := app.Client.Do(req)
			if err != nil {
				t.Fatalf("do: %v", err)
			}
			defer resp.Body.Close()
			var buf bytes.Buffer
			_, _ = buf.ReadFrom(resp.Body)
			body := buf.Bytes()

			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 body=%s", resp.StatusCode, string(body))
			}
			ct := resp.Header.Get("Content-Type")
			if ct != "application/problem+json" {
				t.Fatalf("content-type = %q, want application/problem+json body=%s", ct, string(body))
			}
			m := jsonMap(t, body)
			if m["detail"] != "Invalid JSON" {
				t.Fatalf("detail = %v, want %q body=%s", m["detail"], "Invalid JSON", string(body))
			}
			if m["status"] != float64(400) {
				t.Fatalf("status field = %v body=%s", m["status"], string(body))
			}
			if m["title"] == nil || m["title"] == "" {
				t.Fatalf("title missing: %v", m)
			}
			if m["type"] == nil || m["type"] == "" {
				t.Fatalf("type missing: %v", m)
			}
			if bytes.Contains(bytes.ToLower(body), []byte("unexpected end")) {
				t.Fatalf("body leaks decoder text: %s", string(body))
			}
		})
	}
}

// covers: F-errors-012
func TestSerializerValidationReturnsFieldErrors(t *testing.T) {
	app := harness.New(t)
	token := app.Login(t, harness.AliceUsername, harness.AlicePassword)

	// Missing required fields for address creation.
	resp, body := app.DoJSON(t, http.MethodPost, "/api/v1/addresses/", token, map[string]any{
		"label": "x",
	}, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 body=%s", resp.StatusCode, string(body))
	}
	m := jsonMap(t, body)
	// Field-level errors: map of field name -> list of messages.
	errs, ok := m["errors"].(map[string]any)
	if !ok {
		t.Fatalf("errors field missing or not an object: %v body=%s", m["errors"], string(body))
	}
	if len(errs) == 0 {
		t.Fatalf("expected field errors, got empty: body=%s", string(body))
	}
	// At least one known required field should be reported.
	foundList := false
	for field, v := range errs {
		list, ok := v.([]any)
		if !ok || len(list) == 0 {
			t.Fatalf("field %q errors not a non-empty list: %v", field, v)
		}
		// entries may be strings or objects with message; accept either but require content.
		for _, entry := range list {
			switch e := entry.(type) {
			case string:
				if e == "" {
					t.Fatalf("field %q has empty error string", field)
				}
				foundList = true
			case map[string]any:
				msg, _ := e["message"].(string)
				if msg == "" {
					t.Fatalf("field %q has empty message object: %v", field, e)
				}
				foundList = true
			default:
				t.Fatalf("field %q has unexpected error entry type %T: %v", field, entry, entry)
			}
		}
	}
	if !foundList {
		t.Fatalf("no field error messages found: %v", errs)
	}
}
