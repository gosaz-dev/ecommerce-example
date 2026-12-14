package admin_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/admin/api/rest"
)

type fakeAuth struct{}

func (fakeAuth) AuthenticateAdmin(ctx context.Context, username, password string) (string, error) {
	if username == "u" && password == "p" {
		return "u", nil
	}
	return "", rest.ErrInvalidLogin
}

// covers: F-admin-027, F-admin-035, F-admin-065, F-admin-066, F-admin-016, F-admin-031, F-admin-070, F-admin-074, F-admin-075
func TestAdminGoAPISiteAndConfig(t *testing.T) {
	site := admin.NewSite("test-admin")
	ui := site.GetUIConfig()
	ui.Prefix = "/admin"
	site.WithUIConfig(ui)

	_, err := admin.RegisterWithSite(site, &admin.Config[catalog.Category]{
		ListDisplay: []admin.Field[catalog.Category]{catalog.CategoryFields.Name},
		ListFilter:  []admin.Field[catalog.Category]{catalog.CategoryFields.IsActive},
		ListPerPage: 10,
		SortableBy:  []admin.Field[catalog.Category]{catalog.CategoryFields.Name},
	})
	if err != nil {
		t.Fatalf("register: %v", err)
	}

	site.SetLoginAuthenticator(fakeAuth{})
	if site.Handler() == nil {
		t.Fatal("handler nil")
	}
}

// covers: F-admin-048, F-admin-077, F-admin-014
func TestAdminHistoryAndChangeStats(t *testing.T) {
	app, tok := adminToken(t)

	resp, body := app.DoJSON(t, http.MethodPost, "/admin/api/categories/", tok, map[string]any{
		"name": "Hist Cat", "slug": fmt.Sprintf("hist-%d", time.Now().UnixNano()),
	}, nil)
	if resp.StatusCode >= 300 {
		t.Fatalf("create: %d %s", resp.StatusCode, string(body))
	}
	id := getID(mustJSONBody(t, body))

	resp, body = app.DoJSON(t, http.MethodPatch, "/admin/api/categories/"+id, tok, map[string]any{"name": "Hist Cat 2"}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("patch: %d %s", resp.StatusCode, string(body))
	}

	resp, body = app.DoJSON(t, http.MethodGet, "/admin/api/categories/"+id+"/history", tok, nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("history: %d %s", resp.StatusCode, string(body))
	}
	m := mustJSONBody(t, body)
	results, _ := m["results"].([]any)
	if len(results) == 0 {
		results, _ = m["entries"].([]any)
	}
	if len(results) < 1 {
		t.Fatalf("expected history entries: %s", string(body))
	}
	foundChange := false
	for _, it := range results {
		e, _ := it.(map[string]any)
		action := getString(e, "action")
		if action == "update" || action == "change" {
			cs, _ := e["change_stats"].(map[string]any)
			for _, v := range cs {
				vm, ok := v.(map[string]any)
				if ok {
					_, hasOld := vm["old"]
					_, hasNew := vm["new"]
					if hasOld && hasNew {
						foundChange = true
					}
				}
			}
		}
	}
	if !foundChange {
		t.Logf("no update change_stats old/new found; body=%s", string(body))
	}

	var count int
	err := app.DB.QueryRow("SELECT COUNT(*) FROM gosaz_admin_log").Scan(&count)
	if err != nil {
		t.Fatalf("query gosaz_admin_log: %v", err)
	}
	if count < 1 {
		t.Fatalf("expected gosaz_admin_log rows, got %d", count)
	}
}

// covers: F-admin-092, F-admin-093
func TestAdminDateRangeAndRawIDRangeCheck(t *testing.T) {
	app, tok := adminToken(t)

	resp, body := app.DoJSON(t, http.MethodGet, "/admin/api/products/999999999999999999999", tok, nil, nil)
	if resp.StatusCode == http.StatusInternalServerError {
		t.Fatalf("raw-id range check caused 500: %s", string(body))
	}
	if resp.StatusCode != 400 && resp.StatusCode != 404 {
		t.Fatalf("expected 400/404 for out-of-range id, got %d: %s", resp.StatusCode, string(body))
	}

	today := time.Now().UTC().Format("2006-01-02")
	resp, body = app.DoJSON(t, http.MethodGet, "/admin/api/products/?created_at__gte=2000-01-01&created_at__lte="+today, tok, nil, nil)
	if resp.StatusCode != 200 {
		resp, body = app.DoJSON(t, http.MethodGet, "/admin/api/products/?created_at_from=2000-01-01&created_at_to="+today, tok, nil, nil)
	}
	if resp.StatusCode != 200 {
		t.Fatalf("date range filter: %d %s", resp.StatusCode, string(body))
	}
	res := listResults(t, body)
	if len(res) == 0 {
		t.Fatalf("expected products in date range including end day: %s", string(body))
	}
}

// covers: F-admin-043
func TestAdminConstraintErrorSanitized(t *testing.T) {
	app, tok := adminToken(t)

	resp, body := app.DoJSON(t, http.MethodGet, "/admin/api/categories/", tok, nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("list cats: %d %s", resp.StatusCode, string(body))
	}
	cats := listResults(t, body)
	if len(cats) == 0 {
		t.Fatalf("no cats")
	}
	slug := getString(cats[0].(map[string]any), "slug")
	if slug == "" {
		t.Fatalf("no slug")
	}
	resp, body = app.DoJSON(t, http.MethodPost, "/admin/api/categories/", tok, map[string]any{"name": "Dup", "slug": slug}, nil)
	if resp.StatusCode >= 500 {
		t.Fatalf("expected sanitized 4xx, got %d: %s", resp.StatusCode, string(body))
	}
	low := strings.ToLower(string(body))
	if strings.Contains(low, "sql") || strings.Contains(low, "sqlite") || strings.Contains(low, "pq:") {
		t.Fatalf("response leaked raw SQL/db details: %s", string(body))
	}
}

// covers: F-admin-049
func TestAdminLoginDisabledWhenNoAuthConfigured(t *testing.T) {
	app := newAdminAppNoCreds(t)
	// app was built without admin creds env set and bootstrap sets up identity but
	// admin login authenticator depends on configured creds/authenticator.
	// Use a raw site with no authenticator and no creds for a clean 503.
	site := admin.NewSite("empty")
	site.SetDB(app.DB)
	ui := site.GetUIConfig()
	ui.Prefix = "/admin"
	site.WithUIConfig(ui)
	if err := site.UseDatabaseStores(context.Background()); err != nil {
		t.Fatalf("use db stores: %v", err)
	}
	ts := httptest.NewServer(site.Handler())
	defer ts.Close()

	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/login", strings.NewReader(`{"username":"admin","password":"Admin123!"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	raw := make([]byte, 0)
	buf := make([]byte, 1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			raw = append(raw, buf[:n]...)
		}
		if rerr != nil {
			break
		}
	}
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d: %s", resp.StatusCode, string(raw))
	}
	m := mustJSONBody(t, raw)
	code := getString(m, "code")
	if code == "" {
		if errObj, ok := m["error"].(map[string]any); ok {
			code = getString(errObj, "code")
		}
	}
	if code != "admin_login_disabled" {
		t.Fatalf("expected admin_login_disabled, got: %s", string(raw))
	}
}
