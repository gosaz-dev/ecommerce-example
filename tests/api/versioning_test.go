package api_test

import (
	"net/http"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
)

type versionedResp struct {
	APIVersion string `json:"api_version"`
	Status     string `json:"status"`
}

func TestVersioning_URLPathQueryHeader(t *testing.T) {
	// covers: F-api-065, F-api-066, F-api-067, F-api-083
	app := harness.New(t)

	// URL path versioning: /api/v1/... resolves "1".
	resp, body := app.DoJSON(t, http.MethodGet, "/api/v1/catalog/versioned", "", nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	v := decode[versionedResp](t, body)
	if v.APIVersion != "1" {
		t.Fatalf("url-path api_version = %q, want %q (body=%s)", v.APIVersion, "1", body)
	}

	// Query parameter versioning.
	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/catalog/versioned?version=2", "", nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	v = decode[versionedResp](t, body)
	if v.APIVersion != "2" {
		t.Fatalf("query-param api_version = %q, want %q (body=%s)", v.APIVersion, "2", body)
	}

	// Header versioning.
	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/catalog/versioned", "", nil, map[string]string{
		"Accept": "application/json; version=3",
	})
	requireStatus(t, resp, body, http.StatusOK)
	v = decode[versionedResp](t, body)
	if v.APIVersion != "3" {
		t.Fatalf("header api_version = %q, want %q (body=%s)", v.APIVersion, "3", body)
	}
}
