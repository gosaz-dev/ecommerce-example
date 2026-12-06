package admin_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/admin"
)

// covers: F-admin-054
func TestAdminUIOverridesExposedInMetaAPI(t *testing.T) {
	app := harness.New(t)
	createAuditItemsTable(t, app)

	site := admin.NewSite("uiov-test")
	site.SetDB(app.DB)
	ui := site.GetUIConfig()
	ui.Prefix = "/admin"
	site.WithUIConfig(ui)
	_, err := admin.RegisterWithSite(site, &admin.Config[AuditItem]{
		UIOverrides: map[string]string{
			"list.actions": "MyActions",
			"form.header":  "MyHeader",
		},
	})
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	site.SetLoginAuthenticator(fakeAdminAuth{})
	if err := site.UseDatabaseStores(context.Background()); err != nil {
		t.Fatalf("UseDatabaseStores: %v", err)
	}
	ts := httptest.NewServer(site.Handler())
	t.Cleanup(ts.Close)

	tok := loginStandalone(t, ts)
	req, err := http.NewRequest(http.MethodGet, ts.URL+"/api/meta/audit_items", nil)
	if err != nil {
		t.Fatalf("new req: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	var meta map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&meta); err != nil {
		t.Fatalf("decode meta: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("meta status=%d body=%v", resp.StatusCode, meta)
	}
	overrides, ok := meta["ui_overrides"].(map[string]any)
	if !ok {
		t.Fatalf("meta.ui_overrides missing or wrong type: %v", meta["ui_overrides"])
	}
	if overrides["list.actions"] != "MyActions" {
		t.Fatalf("ui_overrides.list.actions=%v want MyActions", overrides["list.actions"])
	}
	if overrides["form.header"] != "MyHeader" {
		t.Fatalf("ui_overrides.form.header=%v want MyHeader", overrides["form.header"])
	}
}
