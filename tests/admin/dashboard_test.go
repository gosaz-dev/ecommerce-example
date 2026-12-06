package admin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/admin/components"
	"github.com/gosaz-dev/gosaz/admin/core"
)

func loginStandalone(t *testing.T, ts *httptest.Server) string {
	t.Helper()
	b, _ := json.Marshal(map[string]string{"username": "admin", "password": "pw"})
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/login", bytes.NewReader(b))
	if err != nil {
		t.Fatalf("new login req: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	defer resp.Body.Close()
	var m map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		t.Fatalf("decode login: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login status=%d body=%v", resp.StatusCode, m)
	}
	tok, _ := m["token"].(string)
	if tok == "" {
		t.Fatalf("missing token: %v", m)
	}
	return tok
}

// covers: F-admin-037
func TestAdminDashboardConfigExposedInConfigAPI(t *testing.T) {
	// Restore global dashboard after test.
	t.Cleanup(func() { core.SetDashboard(core.DefaultDashboard()) })

	app := harness.New(t)

	points := []map[string]any{{"name": "Mon", "orders": 4}, {"name": "Tue", "orders": 7}}
	core.SetDashboard(core.DashboardConfig{
		Title: "Sales",
		Layout: components.Grid(12).WithChildren(
			components.Chart("Orders", "line", points),
		),
	})
	site := admin.NewSite("dash-test")
	site.SetDB(app.DB)
	ui := site.GetUIConfig()
	ui.Prefix = "/admin"
	site.WithUIConfig(ui)
	site.SetLoginAuthenticator(fakeAdminAuth{})
	if err := site.UseDatabaseStores(context.Background()); err != nil {
		t.Fatalf("UseDatabaseStores: %v", err)
	}
	ts := httptest.NewServer(site.Handler())
	t.Cleanup(ts.Close)

	tok := loginStandalone(t, ts)
	req, err := http.NewRequest(http.MethodGet, ts.URL+"/api/config", nil)
	if err != nil {
		t.Fatalf("new req: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	var cfg map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&cfg); err != nil {
		t.Fatalf("decode config: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("config status=%d body=%v", resp.StatusCode, cfg)
	}

	dash, ok := cfg["dashboard"].(map[string]any)
	if !ok {
		t.Fatalf("config.dashboard missing or wrong type: %v", cfg["dashboard"])
	}
	title, _ := dash["title"].(string)
	if title == "" {
		title, _ = dash["Title"].(string)
	}
	if title != "Sales" {
		t.Fatalf("dashboard title not found; title=%q Title=%v dash=%v", title, dash["Title"], dash)
	}
	layout, ok := dash["layout"].(map[string]any)
	if !ok {
		layout, ok = dash["Layout"].(map[string]any)
	}
	if !ok {
		t.Fatalf("dashboard.layout missing: %v", dash)
	}
	// layout should be a grid containing a chart child
	if layout["type"] != "grid" {
		t.Fatalf("layout.type=%v want grid", layout["type"])
	}
	children, ok := layout["children"].([]any)
	if !ok || len(children) == 0 {
		t.Fatalf("layout.children missing: %v", layout["children"])
	}
	chart, ok := children[0].(map[string]any)
	if !ok {
		t.Fatalf("chart child wrong type: %T", children[0])
	}
	if chart["type"] != "chart" {
		t.Fatalf("chart.type=%v want chart", chart["type"])
	}
	props, _ := chart["props"].(map[string]any)
	if props["title"] != "Orders" {
		t.Fatalf("chart.props.title=%v want Orders", props["title"])
	}
	if props["chartType"] != "line" {
		t.Fatalf("chart.props.chartType=%v want line", props["chartType"])
	}
	data, ok := props["data"].([]any)
	if !ok || len(data) != 2 {
		t.Fatalf("chart.props.data=%v want 2 points", props["data"])
	}
	p0, _ := data[0].(map[string]any)
	if p0["name"] != "Mon" {
		t.Fatalf("data[0].name=%v want Mon", p0["name"])
	}
	// orders may decode as float64
	switch v := p0["orders"].(type) {
	case float64:
		if v != 4 {
			t.Fatalf("data[0].orders=%v want 4", v)
		}
	default:
		t.Fatalf("data[0].orders unexpected type %T value=%v", v, v)
	}
}
