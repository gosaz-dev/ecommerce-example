package api_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
)

func TestOpenAPI_FrameworkGenerated(t *testing.T) {
	// covers: F-api-022, F-api-026
	app := harness.New(t)
	resp, body := app.DoJSON(t, http.MethodGet, "/api/openapi.json", "", nil, nil)
	requireStatus(t, resp, body, http.StatusOK)

	var doc map[string]any
	doc = decode[map[string]any](t, body)

	openapi, _ := doc["openapi"].(string)
	if !strings.HasPrefix(openapi, "3.") {
		t.Fatalf("openapi version = %q, want prefix 3.", openapi)
	}
	paths, ok := doc["paths"].(map[string]any)
	if !ok || len(paths) == 0 {
		t.Fatalf("openapi paths missing or empty: %v", doc["paths"])
	}
	// Should list generated viewset paths.
	found := false
	for p := range paths {
		if strings.Contains(p, "/api/v1/products") {
			found = true
			break
		}
	}
	if !found {
		keys := make([]string, 0, len(paths))
		for k := range paths {
			keys = append(keys, k)
		}
		t.Fatalf("openapi paths missing products viewset path; got %v", keys)
	}
}
