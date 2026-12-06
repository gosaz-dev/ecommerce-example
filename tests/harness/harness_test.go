package harness_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
)

func TestHarnessBoots(t *testing.T) {
	app := harness.New(t)

	resp, body := app.DoJSON(t, http.MethodGet, "/health", "", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /health status = %d, want %d (body=%s)", resp.StatusCode, http.StatusOK, string(body))
	}
	var health map[string]any
	if err := json.Unmarshal(body, &health); err != nil {
		t.Fatalf("decode /health response: %v (body=%s)", err, string(body))
	}
	if health["status"] != "healthy" {
		t.Fatalf("GET /health status field = %v, want %q", health["status"], "healthy")
	}
	checks, _ := health["checks"].(map[string]any)
	if checks["database"] != "healthy" {
		t.Fatalf("GET /health checks.database = %v, want %q", checks["database"], "healthy")
	}

	token := app.Login(t, harness.AdminEmail, harness.AdminPassword)
	if token == "" {
		t.Fatal("expected non-empty bearer token from admin login")
	}

	// Verify admin username login also succeeds.
	tokenByUsername := app.Login(t, harness.AdminUsername, harness.AdminPassword)
	if tokenByUsername == "" {
		t.Fatal("expected non-empty bearer token from admin username login")
	}
}

func TestHarnessFreshDatabasePerCall(t *testing.T) {
	first := harness.New(t)
	second := harness.New(t)

	if first.URL == second.URL {
		t.Fatalf("expected distinct server URLs, both were %q", first.URL)
	}
	if first.DB == second.DB {
		t.Fatal("expected distinct database handles per harness.New call")
	}
	resp, body := second.DoJSON(t, http.MethodGet, "/health", "", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("second harness GET /health status = %d, want %d (body=%s)", resp.StatusCode, http.StatusOK, string(body))
	}
}

func TestHarnessParallel(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"instance_a", "instance_b"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			app := harness.New(t)

			resp, body := app.DoJSON(t, http.MethodGet, "/health", "", nil, nil)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("GET /health status = %d, want %d (body=%s)", resp.StatusCode, http.StatusOK, string(body))
			}

			resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/products/", "", nil, nil)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("GET /api/v1/products/ status = %d, want %d (body=%s)", resp.StatusCode, http.StatusOK, string(body))
			}

			resp, body = app.DoJSON(t, http.MethodPost, "/admin/api/login", "", map[string]string{
				"username": harness.AdminEmail,
				"password": harness.AdminPassword,
			}, nil)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("POST /admin/api/login status = %d, want %d (body=%s)", resp.StatusCode, http.StatusOK, string(body))
			}
		})
	}
}
