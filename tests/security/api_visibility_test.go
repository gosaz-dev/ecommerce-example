package security_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/api/permissions"
	"github.com/gosaz-dev/gosaz/orm"
	gosazserver "github.com/gosaz-dev/gosaz/server"
)

func decodeMap(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("decode json: %v body=%s", err, string(body))
	}
	return m
}

// covers: F-security-008
func TestWriteRequestsIgnoreReadOnlyAndBodyPKCaseInsensitively(t *testing.T) {
	app := harness.New(t)
	admin := app.Login(t, harness.AdminUsername, harness.AdminPassword)

	resp, body := app.DoJSON(t, http.MethodGet, "/api/v1/products/?page_size=1", "", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list products status=%d body=%s", resp.StatusCode, string(body))
	}
	list := decodeMap(t, body)
	results, _ := list["results"].([]any)
	if len(results) == 0 {
		t.Fatal("no products returned")
	}
	first, _ := results[0].(map[string]any)
	id := int64(first["id"].(float64))
	origViewCount := int64(first["view_count"].(float64))

	// Body PK and read-only/auto fields are ignored case-insensitively; URL determines row.
	resp2, body2 := app.DoJSON(t, http.MethodPatch, "/api/v1/products/"+strconv.FormatInt(id, 10), admin, map[string]any{
		"ID":         999999,
		"VIEW_COUNT": origViewCount + 500,
		"Created_At": "2000-01-01T00:00:00Z",
		"name":       "SecurityNameUpdated",
	}, nil)
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("patch status=%d body=%s", resp2.StatusCode, string(body2))
	}
	got := decodeMap(t, body2)
	if int64(got["id"].(float64)) != id {
		t.Fatalf("body PK changed id: got %v want %d", got["id"], id)
	}
	if got["name"] != "SecurityNameUpdated" {
		t.Fatalf("name not updated: %v", got["name"])
	}
	if int64(got["view_count"].(float64)) == origViewCount+500 {
		t.Fatalf("view_count should be ignored case-insensitively: got %v", got["view_count"])
	}

	// Read back to confirm URL row was updated and read-only fields were not.
	resp3, body3 := app.DoJSON(t, http.MethodGet, "/api/v1/products/"+strconv.FormatInt(id, 10), "", nil, nil)
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("get status=%d body=%s", resp3.StatusCode, string(body3))
	}
	got2 := decodeMap(t, body3)
	if int64(got2["id"].(float64)) != id {
		t.Fatalf("read-back id=%v want %d", got2["id"], id)
	}
	if got2["name"] != "SecurityNameUpdated" {
		t.Fatalf("read-back name=%v", got2["name"])
	}
	if int64(got2["view_count"].(float64)) == origViewCount+500 {
		t.Fatalf("read-back view_count was mutated: %v", got2["view_count"])
	}
}

type denyCategoryName struct {
	denied string
}

func (p denyCategoryName) HasPermission(r *http.Request, view permissions.ViewSet) bool { return true }
func (p denyCategoryName) HasObjectPermission(r *http.Request, view permissions.ViewSet, obj interface{}) bool {
	switch v := obj.(type) {
	case *catalog.Category:
		return v.Name != p.denied
	case catalog.Category:
		return v.Name != p.denied
	default:
		return false
	}
}
func (p denyCategoryName) GetMessage() string { return "permission denied" }
func (p denyCategoryName) GetCode() string    { return "PERMISSION_DENIED" }

// covers: F-security-019
func TestObjectPermissionsFilterListAndDenyDetail(t *testing.T) {
	app := harness.New(t)

	// Find a real category to deny.
	rows, err := app.DB.QueryContext(context.Background(), "SELECT id, name FROM categories ORDER BY id ASC")
	if err != nil {
		t.Fatalf("select categories: %v", err)
	}
	type catRow struct {
		ID   int64
		Name string
	}
	var cats []catRow
	for rows.Next() {
		var c catRow
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			_ = rows.Close()
			t.Fatalf("scan category: %v", err)
		}
		cats = append(cats, c)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate categories: %v", err)
	}
	if len(cats) < 2 {
		t.Fatalf("need at least 2 categories, got %d", len(cats))
	}
	denied := cats[0]
	allowed := cats[1]

	mgr, err := orm.NewManagerWithDB[catalog.Category]("categories", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	vs := api.NewBaseViewSet(catalog.NewCategorySerializer, mgr, &catalog.Category{})
	vs.ReadOnly = true
	vs.Permissions = []permissions.Permission{denyCategoryName{denied: denied.Name}}
	router := api.NewRouter("/api/v1")
	router.Register("cats", vs)
	mux := gosazserver.NewRouter()
	router.RegisterRoutes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	resp, body := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list status=%d body=%s", resp.StatusCode, string(body))
	}
	list := decodeMap(t, body)
	results, _ := list["results"].([]any)
	count := int(list["count"].(float64))
	// Denied row must be removed before pagination; count reflects visible rows only.
	if count != len(cats)-1 {
		t.Fatalf("count=%d want %d (denied row should be removed before pagination) body=%s", count, len(cats)-1, string(body))
	}
	if len(results) != count {
		t.Fatalf("len(results)=%d count=%d", len(results), count)
	}
	for _, r := range results {
		m, _ := r.(map[string]any)
		if m["name"] == denied.Name {
			t.Fatalf("denied category %q leaked in list: %s", denied.Name, string(body))
		}
	}
	foundAllowed := false
	for _, r := range results {
		m, _ := r.(map[string]any)
		if m["name"] == allowed.Name {
			foundAllowed = true
		}
	}
	if !foundAllowed {
		t.Fatalf("allowed category %q missing from list: %s", allowed.Name, string(body))
	}

	// Detail request for denied row returns permission error.
	resp2, body2 := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/"+strconv.FormatInt(denied.ID, 10), nil, nil)
	if resp2.StatusCode != http.StatusForbidden {
		t.Fatalf("denied detail status=%d want 403 permission error body=%s", resp2.StatusCode, string(body2))
	}

	// Detail request for allowed row succeeds.
	resp3, body3 := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/"+strconv.FormatInt(allowed.ID, 10), nil, nil)
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("allowed detail status=%d body=%s", resp3.StatusCode, string(body3))
	}
}
