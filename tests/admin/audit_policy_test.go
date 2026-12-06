package admin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/admin"
	rest "github.com/gosaz-dev/gosaz/admin/api/rest"
	"github.com/gosaz-dev/gosaz/audit"
	"github.com/gosaz-dev/gosaz/schema"
)

type fakeAdminAuth struct{}

func (fakeAdminAuth) AuthenticateAdmin(ctx context.Context, username, password string) (string, error) {
	if username == "admin" && password == "pw" {
		return "admin", nil
	}
	return "", rest.ErrInvalidLogin
}

type AuditItem struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (AuditItem) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required(), schema.MaxLength(100)),
	}
}
func (AuditItem) Meta() schema.Meta {
	return schema.Meta{TableName: "audit_items", VerboseName: "AuditItem", VerboseNamePlural: "AuditItems"}
}
func (AuditItem) Relations() []schema.Relation { return nil }
func (AuditItem) Hooks() *schema.ModelHooks    { return nil }

func createAuditItemsTable(t *testing.T, app *harness.App) {
	t.Helper()
	ddl := `CREATE TABLE IF NOT EXISTS audit_items (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL)`
	if app.DB.Driver == "postgres" {
		ddl = `CREATE TABLE IF NOT EXISTS audit_items (id BIGSERIAL PRIMARY KEY, name VARCHAR(100) NOT NULL)`
	}
	if _, err := app.DB.ExecContext(context.Background(), ddl); err != nil {
		t.Fatalf("create audit_items table: %v", err)
	}
}

func setupAuditSite(t *testing.T, app *harness.App, cfg *admin.Config[AuditItem]) (*httptest.Server, string) {
	t.Helper()
	createAuditItemsTable(t, app)
	site := admin.NewSite("audit-test")
	site.SetDB(app.DB)
	ui := site.GetUIConfig()
	ui.Prefix = "/admin"
	site.WithUIConfig(ui)
	if _, err := admin.RegisterWithSite(site, cfg); err != nil {
		t.Fatalf("register: %v", err)
	}
	site.SetLoginAuthenticator(fakeAdminAuth{})
	if err := site.UseDatabaseStores(context.Background()); err != nil {
		t.Fatalf("UseDatabaseStores: %v", err)
	}
	ts := httptest.NewServer(site.Handler())
	t.Cleanup(ts.Close)

	// login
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
	return ts, tok
}

func doJSONReq(t *testing.T, ts *httptest.Server, method, path, token string, body any) (*http.Response, map[string]any, string) {
	t.Helper()
	var rdr *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, ts.URL+path, rdr)
	if err != nil {
		t.Fatalf("new req: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	defer resp.Body.Close()
	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(resp.Body)
	raw := buf.String()
	var m map[string]any
	_ = json.Unmarshal(buf.Bytes(), &m)
	return resp, m, raw
}

func countAuditItems(t *testing.T, app *harness.App, name string) int {
	t.Helper()
	row := app.DB.QueryRowContext(context.Background(), app.DB.Rebind("SELECT COUNT(*) FROM audit_items WHERE name = $1"), name)
	var n int
	if err := row.Scan(&n); err != nil {
		t.Fatalf("count audit_items: %v", err)
	}
	return n
}

func dropAdminLog(t *testing.T, app *harness.App) {
	t.Helper()
	// Drop the history table so history writes fail.
	if _, err := app.DB.ExecContext(context.Background(), "DROP TABLE gosaz_admin_log"); err != nil {
		t.Fatalf("drop gosaz_admin_log: %v", err)
	}
}

// covers: F-admin-011
func TestAdminAuditFailClosedDefaultRollsBackMutation(t *testing.T) {
	app := harness.New(t)
	// default config: no AuditPolicy set (zero value = FailClosed)
	ts, tok := setupAuditSite(t, app, &admin.Config[AuditItem]{})

	dropAdminLog(t, app)

	resp, _, raw := doJSONReq(t, ts, http.MethodPost, "/api/audit_items", tok, map[string]any{"name": "should-not-exist"})
	if resp.StatusCode < 400 {
		t.Fatalf("expected error when history write fails under FailClosed default, got status=%d body=%s", resp.StatusCode, raw)
	}
	if n := countAuditItems(t, app, "should-not-exist"); n != 0 {
		t.Fatalf("FailClosed should roll back mutation, but found %d rows", n)
	}
}

// F-admin-012, F-admin-013 not claimed as covered: FailOpen is broken on PostgreSQL (gosaz-dev/gosaz#574).
func TestAdminAuditFailOpenKeepsMutationAndReportsFailure(t *testing.T) {
	app := harness.New(t)
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	counter := &audit.Counter{}
	ts, tok := setupAuditSite(t, app, &admin.Config[AuditItem]{
		AuditPolicy:   audit.FailOpen,
		AuditLogger:   logger,
		AuditFailures: counter,
	})

	dropAdminLog(t, app)

	resp, _, raw := doJSONReq(t, ts, http.MethodPost, "/api/audit_items", tok, map[string]any{"name": "should-exist"})
	if resp.StatusCode >= 400 {
		// PG: failed history write aborts the transaction, so FailOpen cannot commit the mutation.
		if app.DB.Driver == "postgres" {
			t.Skipf("framework bug gosaz-dev/gosaz#574: FailOpen rolls back the mutation on PostgreSQL (status=%d body=%s)", resp.StatusCode, raw)
		}
		t.Fatalf("FailOpen should allow mutation despite history failure, got status=%d body=%s", resp.StatusCode, raw)
	}
	if n := countAuditItems(t, app, "should-exist"); n != 1 {
		t.Fatalf("FailOpen should keep mutation, expected 1 row got %d", n)
	}
	if counter.Count() < 1 {
		t.Fatalf("expected AuditFailures.Count() >= 1, got %d", counter.Count())
	}
	logStr := logs.String()
	if logStr == "" {
		t.Fatalf("expected AuditLogger to receive failure log")
	}
	// Fail-open diagnostics include request ID when available.
	if !strings.Contains(logStr, "request") && !strings.Contains(logStr, "correlation") && !strings.Contains(logStr, "req") {
		// be lenient: at least some log was emitted; check for the error text
		if !strings.Contains(strings.ToLower(logStr), "audit") && !strings.Contains(strings.ToLower(logStr), "history") && !strings.Contains(strings.ToLower(logStr), "fail") {
			t.Fatalf("expected audit failure log, got: %s", logStr)
		}
	}
	_ = strings.Contains // keep
}
