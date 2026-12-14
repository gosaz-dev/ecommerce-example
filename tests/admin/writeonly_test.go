package admin_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/schema"
)

type SecretItem struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Secret string `json:"secret"`
}

func (SecretItem) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required(), schema.MaxLength(100)),
		schema.StringField("secret", schema.Optional(), schema.MaxLength(100), schema.WriteOnly()),
	}
}
func (SecretItem) Meta() schema.Meta {
	return schema.Meta{TableName: "secret_items", VerboseName: "SecretItem", VerboseNamePlural: "SecretItems"}
}
func (SecretItem) Relations() []schema.Relation { return nil }
func (SecretItem) Hooks() *schema.ModelHooks    { return nil }

func createSecretItemsTable(t *testing.T, app *harness.App) {
	t.Helper()
	ddl := `CREATE TABLE IF NOT EXISTS secret_items (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, secret TEXT)`
	if app.DB.Driver == "postgres" {
		ddl = `CREATE TABLE IF NOT EXISTS secret_items (id BIGSERIAL PRIMARY KEY, name VARCHAR(100) NOT NULL, secret VARCHAR(100))`
	}
	if _, err := app.DB.ExecContext(context.Background(), ddl); err != nil {
		t.Fatalf("create secret_items table: %v", err)
	}
}

// covers: F-admin-042
func TestAdminWriteOnlyFieldExcludedFromResponsesAndExport(t *testing.T) {
	app := harness.New(t)
	createSecretItemsTable(t, app)

	site := admin.NewSite("wo-test")
	site.SetDB(app.DB)
	ui := site.GetUIConfig()
	ui.Prefix = "/admin"
	site.WithUIConfig(ui)
	_, err := admin.RegisterWithSite(site, &admin.Config[SecretItem]{
		ListDisplay: []admin.Field[SecretItem]{admin.Name[SecretItem]("name"), admin.Name[SecretItem]("secret")},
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

	// Create with secret
	b, _ := json.Marshal(map[string]any{"name": "public-name", "secret": "TOPSECRET"})
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/secret_items", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	var created map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&created)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		t.Fatalf("create status=%d body=%v", resp.StatusCode, created)
	}
	if _, exists := created["secret"]; exists {
		t.Fatalf("create response leaked write-only field: %v", created)
	}
	id := fmtAny(created["id"])
	if id == "" || id == "<nil>" {
		t.Fatalf("missing id: %v", created)
	}

	// Detail
	req2, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/secret_items/"+id, nil)
	req2.Header.Set("Authorization", "Bearer "+tok)
	resp2, err := ts.Client().Do(req2)
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	var detail map[string]any
	_ = json.NewDecoder(resp2.Body).Decode(&detail)
	_ = resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("detail status=%d body=%v", resp2.StatusCode, detail)
	}
	if _, exists := detail["secret"]; exists {
		t.Fatalf("detail response leaked write-only field: %v", detail)
	}
	if detail["name"] != "public-name" {
		t.Fatalf("detail missing name: %v", detail)
	}

	// List
	req3, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/secret_items", nil)
	req3.Header.Set("Authorization", "Bearer "+tok)
	resp3, err := ts.Client().Do(req3)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var listRaw any
	_ = json.NewDecoder(resp3.Body).Decode(&listRaw)
	_ = resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("list status=%d body=%v", resp3.StatusCode, listRaw)
	}
	listBytes, _ := json.Marshal(listRaw)
	if strings.Contains(string(listBytes), "TOPSECRET") {
		t.Fatalf("list response leaked write-only secret: %s", string(listBytes))
	}

	// Export CSV
	req4, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/secret_items/export?format=csv", nil)
	req4.Header.Set("Authorization", "Bearer "+tok)
	resp4, err := ts.Client().Do(req4)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	csvBody := new(bytes.Buffer)
	_, _ = csvBody.ReadFrom(resp4.Body)
	_ = resp4.Body.Close()
	if resp4.StatusCode != http.StatusOK {
		t.Fatalf("export status=%d body=%s", resp4.StatusCode, csvBody.String())
	}
	if strings.Contains(csvBody.String(), "TOPSECRET") {
		t.Fatalf("csv export leaked write-only secret: %s", csvBody.String())
	}
	if strings.Contains(strings.ToLower(csvBody.String()), "secret") {
		// header or value containing "secret" - check more specifically
		r := csv.NewReader(strings.NewReader(csvBody.String()))
		recs, _ := r.ReadAll()
		if len(recs) > 0 {
			for _, h := range recs[0] {
				if strings.EqualFold(strings.TrimSpace(h), "secret") {
					t.Fatalf("csv export included write-only column header: %v", recs[0])
				}
			}
		}
	}

	// Audit payload (new/create entry) must not contain write-only value.
	var stats string
	q := app.DB.Rebind("SELECT change_stats FROM gosaz_admin_log WHERE object_id = $1 ORDER BY id DESC LIMIT 1")
	if err := app.DB.QueryRowContext(context.Background(), q, id).Scan(&stats); err == nil {
		if strings.Contains(stats, "TOPSECRET") {
			t.Fatalf("audit payload leaked write-only secret: %s", stats)
		}
		if strings.Contains(strings.ToLower(stats), "\"secret\"") {
			t.Fatalf("audit payload included write-only field name: %s", stats)
		}
	}
	_ = csvBody
}

func fmtAny(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		if x == float64(int64(x)) {
			return strings.TrimSuffix(strings.TrimSuffix(strings.TrimRight(strings.TrimRight(fmtFloat(x), "0"), "."), ""), "")
		}
		return fmtFloat(x)
	default:
		if v == nil {
			return ""
		}
		b, _ := json.Marshal(v)
		s := string(b)
		if s == "null" {
			return ""
		}
		return strings.Trim(s, "\"")
	}
}

func fmtFloat(f float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%f", f), "0"), ".")
}
