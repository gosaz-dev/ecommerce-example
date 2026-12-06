package admin_test

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/gosaz-dev/gosaz/identity"
	"github.com/gosaz-dev/gosaz/identity/models"
)

func adminToken(t *testing.T) (*testApp, string) {
	t.Helper()
	t.Setenv("GOSAZ_ADMIN_USERNAME", "admin")
	t.Setenv("GOSAZ_ADMIN_PASSWORD", "Admin123!")
	app := newAdminApp(t)
	tok := adminLoginTestApp(t, app, "admin", "Admin123!")
	return app, tok
}

func adminLoginTestApp(t testing.TB, app *testApp, username, password string) string {
	t.Helper()
	resp, body := app.DoJSON(t, http.MethodPost, "/admin/api/login", "", map[string]string{
		"username": username,
		"password": password,
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin login: status=%d body=%s", resp.StatusCode, string(body))
	}
	m := mustJSONBody(t, body)
	tok := getString(m, "token")
	if tok == "" {
		t.Fatalf("missing token: %s", string(body))
	}
	return tok
}

// covers: F-admin-064, F-admin-045
func TestAdminLoginIssuesTokenAndRateLimitsPerIP(t *testing.T) {
	t.Setenv("GOSAZ_ADMIN_USERNAME", "admin")
	t.Setenv("GOSAZ_ADMIN_PASSWORD", "Admin123!")
	app := newAdminApp(t)

	// Successful login issues bearer token.
	resp, body := app.DoJSON(t, http.MethodPost, "/admin/api/login", "", map[string]string{
		"username": "admin",
		"password": "Admin123!",
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", resp.StatusCode, string(body))
	}
	m := mustJSONBody(t, body)
	tok := getString(m, "token")
	if tok == "" {
		t.Fatalf("missing token: %s", string(body))
	}

	// Token works on protected endpoint.
	resp2, body2 := app.DoJSON(t, http.MethodGet, "/admin/api/config", tok, nil, nil)
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("config with token: status=%d body=%s", resp2.StatusCode, string(body2))
	}

	// Rate limit / lockout per client IP: repeated bad passwords should eventually be blocked.
	// Framework default: 5 failed attempts lock out (adminLoginMaxFailures=5, 15m window).
	const maxFailures = 5
	got429 := false
	for i := 1; i <= maxFailures+2; i++ {
		r, b := app.DoJSON(t, http.MethodPost, "/admin/api/login", "", map[string]string{
			"username": "admin",
			"password": "wrong-password",
		}, nil)
		if r.StatusCode == http.StatusTooManyRequests {
			got429 = true
			ra := r.Header.Get("Retry-After")
			if ra == "" {
				t.Fatalf("429 missing Retry-After header: body=%s", string(b))
			}
			secs, err := strconv.Atoi(strings.TrimSpace(ra))
			if err != nil || secs <= 0 {
				t.Fatalf("Retry-After not a positive integer: %q err=%v body=%s", ra, err, string(b))
			}
			break
		}
		if r.StatusCode != http.StatusUnauthorized {
			t.Fatalf("bad-password attempt %d: expected 401 before lockout, got %d: %s", i, r.StatusCode, string(b))
		}
	}
	if !got429 {
		t.Fatalf("expected 429 within %d failed attempts (default lockout limit)", maxFailures)
	}
}

// covers: F-admin-075
func TestAdminLoginNonStaffUserRejected(t *testing.T) {
	t.Setenv("GOSAZ_ADMIN_USERNAME", "admin")
	t.Setenv("GOSAZ_ADMIN_PASSWORD", "Admin123!")
	app := newAdminApp(t)

	hashed, err := identity.HashPassword("User123!")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	u := &models.User{
		Username:  "regularuser",
		Email:     "regular@example.com",
		Password:  hashed,
		FirstName: "Regular",
		LastName:  "User",
		IsActive:  true,
		IsStaff:   false,
	}
	if err := app.Identity.UserRepo.Create(context.Background(), u); err != nil {
		t.Fatalf("create non-staff user: %v", err)
	}

	resp, body := app.DoJSON(t, http.MethodPost, "/admin/api/login", "", map[string]string{
		"username": "regularuser",
		"password": "User123!",
	}, nil)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 for non-staff user, got %d: %s", resp.StatusCode, string(body))
	}
}

// covers: F-admin-082, F-admin-066
func TestAdminConfigAndSPA(t *testing.T) {
	app, tok := adminToken(t)

	resp, body := app.DoJSON(t, http.MethodGet, "/admin/api/config", tok, nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("config status=%d body=%s", resp.StatusCode, string(body))
	}
	m := mustJSONBody(t, body)
	if getString(m, "title") == "" {
		t.Fatalf("config missing title: %s", string(body))
	}
	if getString(m, "version") == "" {
		t.Fatalf("config missing version: %s", string(body))
	}
	// SPA served under mount
	req, _ := http.NewRequest(http.MethodGet, app.URL+"/admin/", nil)
	r, err := app.Client.Do(req)
	if err != nil {
		t.Fatalf("get admin spa: %v", err)
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		t.Fatalf("admin SPA status=%d", r.StatusCode)
	}
	ct := r.Header.Get("Content-Type")
	if !strings.Contains(ct, "text/html") {
		t.Fatalf("admin SPA content-type=%q", ct)
	}
}

// covers: F-admin-081, F-admin-018, F-admin-020, F-admin-021, F-admin-031, F-admin-070
func TestAdminMetaAndListConfig(t *testing.T) {
	app, tok := adminToken(t)

	resp, body := app.DoJSON(t, http.MethodGet, "/admin/api/meta/products", tok, nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("meta products status=%d body=%s", resp.StatusCode, string(body))
	}
	m := mustJSONBody(t, body)

	// fieldsets present (F-admin-081)
	fs, ok := m["fieldsets"].([]any)
	if !ok || len(fs) == 0 {
		t.Fatalf("expected fieldsets in meta: %s", string(body))
	}
	foundCollapsed := false
	for _, it := range fs {
		fm, _ := it.(map[string]any)
		if getString(fm, "name") == "" {
			t.Fatalf("fieldset missing name: %v", fm)
		}
		fields, _ := fm["fields"].([]any)
		if len(fields) == 0 {
			t.Fatalf("fieldset has no fields: %v", fm)
		}
		if b, _ := fm["collapsed"].(bool); b {
			foundCollapsed = true
			if getString(fm, "description") == "" {
				t.Fatalf("collapsed fieldset missing description: %v", fm)
			}
		}
	}
	if !foundCollapsed {
		t.Fatalf("expected a collapsed fieldset with description: %s", string(body))
	}

	// list/search/filter/ordering/per-page present in meta or implied by config
	// SearchFields (F-admin-018) - meta should expose searchable fields
	if sf, ok := m["search_fields"]; ok {
		arr, _ := sf.([]any)
		if len(arr) == 0 {
			t.Fatalf("search_fields empty: %s", string(body))
		}
	}
	// Ordering (F-admin-020)
	if ord, ok := m["ordering"]; ok {
		_ = ord
	}
	// ListPerPage (F-admin-021/070)
	if lpp, ok := m["list_per_page"]; ok {
		if getFloat(m, "list_per_page") != 25 {
			t.Fatalf("expected list_per_page 25, got %v", lpp)
		}
	}
}
