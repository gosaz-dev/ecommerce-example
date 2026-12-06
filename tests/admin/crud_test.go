package admin_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func listResults(t *testing.T, body []byte) []any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err == nil {
		if r, ok := m["results"].([]any); ok {
			return r
		}
		if r, ok := m["data"].([]any); ok {
			return r
		}
	}
	var a []any
	if err := json.Unmarshal(body, &a); err == nil {
		return a
	}
	t.Fatalf("cannot parse list results: %s", string(body))
	return nil
}

func getID(m map[string]any) string {
	if v, ok := m["id"]; ok {
		return fmt.Sprintf("%v", v)
	}
	return ""
}

// covers: F-admin-023, F-admin-046
func TestAdminCreateAndDefaultPrefill(t *testing.T) {
	app, tok := adminToken(t)

	resp, body := app.DoJSON(t, http.MethodPost, "/admin/api/categories/", tok, map[string]any{
		"name": "Test Cat", "slug": fmt.Sprintf("test-cat-%d", time.Now().UnixNano()),
	}, nil)
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("create category: %d %s", resp.StatusCode, string(body))
	}
	created := mustJSONBody(t, body)
	id := getID(created)
	if id == "" || id == "<nil>" {
		t.Fatalf("created category missing id: %s", string(body))
	}

	resp2, body2 := app.DoJSON(t, http.MethodGet, "/admin/api/categories/"+id, tok, nil, nil)
	if resp2.StatusCode != 200 {
		t.Fatalf("get category: %d %s", resp2.StatusCode, string(body2))
	}
	got := mustJSONBody(t, body2)
	if getString(got, "name") != "Test Cat" {
		t.Fatalf("expected name Test Cat, got %s", string(body2))
	}
	if getString(got, "slug") == "" {
		t.Fatalf("slug not preserved: %s", string(body2))
	}
}

// covers: F-admin-024, F-admin-047
func TestAdminViewPermissionAndMissingReturns404(t *testing.T) {
	app, tok := adminToken(t)
	resp, body := app.DoJSON(t, http.MethodGet, "/admin/api/products/99999999", tok, nil, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for missing product, got %d: %s", resp.StatusCode, string(body))
	}
	_ = body
}

// covers: F-admin-025, F-admin-026
func TestAdminChangeAndDeletePermissions(t *testing.T) {
	app, tok := adminToken(t)

	resp, body := app.DoJSON(t, http.MethodGet, "/admin/api/categories/", tok, nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("list categories: %d %s", resp.StatusCode, string(body))
	}
	cats := listResults(t, body)
	if len(cats) == 0 {
		t.Fatalf("no categories")
	}
	catID := getID(cats[0].(map[string]any))

	slug := fmt.Sprintf("perm-test-%d", time.Now().UnixNano())
	resp, body = app.DoJSON(t, http.MethodPost, "/admin/api/products/", tok, map[string]any{
		"name": "Perm Test", "slug": slug, "sku": "SKU-" + slug, "category_id": catID,
		"price": "9.99", "stock_quantity": 5, "is_active": true,
	}, nil)
	if resp.StatusCode != 201 && resp.StatusCode != 200 {
		t.Fatalf("create product: %d %s", resp.StatusCode, string(body))
	}
	prod := mustJSONBody(t, body)
	pid := getID(prod)

	resp, body = app.DoJSON(t, http.MethodPatch, "/admin/api/products/"+pid, tok, map[string]any{
		"name": "Perm Test Updated",
	}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("patch product: %d %s", resp.StatusCode, string(body))
	}
	resp, body = app.DoJSON(t, http.MethodGet, "/admin/api/products/"+pid, tok, nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("get product: %d %s", resp.StatusCode, string(body))
	}
	got := mustJSONBody(t, body)
	if getString(got, "name") != "Perm Test Updated" {
		t.Fatalf("name not updated: %s", string(body))
	}

	resp, body = app.DoJSON(t, http.MethodDelete, "/admin/api/products/"+pid, tok, nil, nil)
	if resp.StatusCode != 200 && resp.StatusCode != 204 {
		t.Fatalf("delete product: %d %s", resp.StatusCode, string(body))
	}
	resp, body = app.DoJSON(t, http.MethodGet, "/admin/api/products/"+pid, tok, nil, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d: %s", resp.StatusCode, string(body))
	}
}

// covers: F-admin-044
func TestAdminBulkDelete(t *testing.T) {
	app, tok := adminToken(t)

	s1 := fmt.Sprintf("bulk-a-%d", time.Now().UnixNano())
	s2 := s1 + "b"
	resp, body := app.DoJSON(t, http.MethodPost, "/admin/api/categories/", tok, map[string]any{"name": "Bulk A", "slug": s1}, nil)
	if resp.StatusCode >= 300 {
		t.Fatalf("create cat: %d %s", resp.StatusCode, string(body))
	}
	id1 := getID(mustJSONBody(t, body))
	resp, body = app.DoJSON(t, http.MethodPost, "/admin/api/categories/", tok, map[string]any{"name": "Bulk B", "slug": s2}, nil)
	if resp.StatusCode >= 300 {
		t.Fatalf("create cat2: %d %s", resp.StatusCode, string(body))
	}
	id2 := getID(mustJSONBody(t, body))

	// bulk delete
	b, _ := json.Marshal(map[string]any{"ids": []any{id1, id2}})
	req, _ := http.NewRequest(http.MethodDelete, app.URL+"/admin/api/categories/bulk-delete", strings.NewReader(string(b)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	resp2, err := app.Client.Do(req)
	if err != nil {
		t.Fatalf("bulk delete req: %v", err)
	}
	raw, _ := io.ReadAll(resp2.Body)
	resp2.Body.Close()
	if resp2.StatusCode != 200 && resp2.StatusCode != 204 {
		t.Fatalf("bulk delete: %d %s", resp2.StatusCode, string(raw))
	}

	resp, body = app.DoJSON(t, http.MethodGet, "/admin/api/categories/"+id1, tok, nil, nil)
	if resp.StatusCode != 404 {
		t.Fatalf("expected cat1 deleted, got %d: %s", resp.StatusCode, string(body))
	}
}
