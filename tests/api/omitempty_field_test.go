package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/api/permissions"
	"github.com/gosaz-dev/gosaz/orm"
	"github.com/gosaz-dev/gosaz/schema"
	gosazserver "github.com/gosaz-dev/gosaz/server"
)

func doJSON(t *testing.T, client *http.Client, method, url, token string, body any) (*http.Response, map[string]any) {
	t.Helper()
	var rdr *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		rdr = bytes.NewReader(b)
	} else {
		rdr = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	var out map[string]any
	dec := json.NewDecoder(resp.Body)
	_ = dec.Decode(&out)
	return resp, out
}

type omitemptyModel struct {
	schema.BaseSchema
	ID     int64  `json:"id" db:"id"`
	Label  string `json:",omitempty" db:"label"`
	Note   string `json:"note" db:"note"`
	Hidden string `json:"-" db:"hidden"`
}

func (omitemptyModel) Meta() schema.Meta { return schema.Meta{TableName: "omitempty_models"} }
func (omitemptyModel) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("label", schema.Optional(), schema.MaxLength(100)),
		schema.StringField("note", schema.Optional(), schema.MaxLength(100)),
		schema.StringField("hidden", schema.Optional(), schema.MaxLength(100), schema.Serialize(false), schema.Editable(false)),
	}
}
func (omitemptyModel) Relations() []schema.Relation { return nil }
func (omitemptyModel) Hooks() *schema.ModelHooks    { return nil }

// covers: F-api-079
func TestOmitemptyTaggedFieldAcceptedUnderGoFieldName(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()
	_, err := app.DB.DB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS omitempty_models (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		label TEXT,
		note TEXT,
		hidden TEXT
	)`)
	if err != nil {
		// postgres
		_, err = app.DB.DB.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS omitempty_models (
			id BIGSERIAL PRIMARY KEY,
			label TEXT,
			note TEXT,
			hidden TEXT
		)`)
		if err != nil {
			t.Fatalf("create table: %v", err)
		}
	}
	if _, err := app.DB.DB.ExecContext(ctx, app.DB.Rebind("INSERT INTO omitempty_models (label, note, hidden) VALUES ($1,$2,$3)"), "before", "keep", "secret"); err != nil {
		t.Fatalf("insert: %v", err)
	}
	var id int64
	if err := app.DB.DB.QueryRowContext(ctx, "SELECT id FROM omitempty_models LIMIT 1").Scan(&id); err != nil {
		t.Fatalf("select id: %v", err)
	}

	mgr, err := orm.NewManagerWithDB[omitemptyModel]("omitempty_models", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	vs := api.NewBaseViewSet(func() api.Serializer { return api.NewModelSerializer(&omitemptyModel{}) }, mgr, &omitemptyModel{})
	vs.Permissions = []permissions.Permission{&permissions.AllowAny{}}

	router := api.NewRouter("/api/v1")
	router.Register("omitempty-models", vs)
	mux := gosazserver.NewRouter()
	router.RegisterRoutes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// GET detail: field tagged json:",omitempty" is serialized under Go field name.
	resp, body := doJSON(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/omitempty-models/"+strconv.FormatInt(id, 10), "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET status=%d body=%v", resp.StatusCode, body)
	}
	if _, ok := body["Label"]; !ok {
		t.Fatalf("GET body missing Go field name key \"Label\" (json:\",omitempty\"): %v", body)
	}
	if got, _ := body["Label"].(string); got != "before" {
		t.Fatalf("GET Label=%q want %q body=%v", got, "before", body)
	}
	// Neither serialized nor editable field must not appear.
	if _, ok := body["hidden"]; ok {
		t.Fatalf("hidden field should not be serialized: %v", body)
	}
	if _, ok := body["Hidden"]; ok {
		t.Fatalf("Hidden field should not be serialized: %v", body)
	}

	// PUT the body returned by GET with changed value under Go field name.
	putBody := map[string]any{}
	for k, v := range body {
		putBody[k] = v
	}
	putBody["Label"] = "changed"
	putBody["note"] = "keep2"
	resp2, body2 := doJSON(t, srv.Client(), http.MethodPut, srv.URL+"/api/v1/omitempty-models/"+strconv.FormatInt(id, 10), "", putBody)
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("PUT status=%d body=%v", resp2.StatusCode, body2)
	}

	var label, hidden string
	if err := app.DB.DB.QueryRowContext(ctx, app.DB.Rebind("SELECT label, hidden FROM omitempty_models WHERE id=$1"), id).Scan(&label, &hidden); err != nil {
		t.Fatalf("select after PUT: %v", err)
	}
	if label != "changed" {
		t.Fatalf("stored label=%q want %q (omitempty Go field name not accepted on write)", label, "changed")
	}
	if hidden != "secret" {
		t.Fatalf("hidden field was modified (should stay unwritable): %q", hidden)
	}

	// A field neither serialized nor editable stays unwritable even if sent by name.
	putBody2 := map[string]any{"Label": "changed2", "note": "keep3", "hidden": "hacked", "Hidden": "hacked2"}
	resp3, body3 := doJSON(t, srv.Client(), http.MethodPut, srv.URL+"/api/v1/omitempty-models/"+strconv.FormatInt(id, 10), "", putBody2)
	// Request may be 200 (ignored unknown/unwritable) or 400 depending on strictness; either way value must not change.
	if resp3.StatusCode != http.StatusOK && resp3.StatusCode != http.StatusBadRequest {
		t.Fatalf("PUT hidden status=%d body=%v", resp3.StatusCode, body3)
	}
	var hidden2 string
	if err := app.DB.DB.QueryRowContext(ctx, app.DB.Rebind("SELECT hidden FROM omitempty_models WHERE id=$1"), id).Scan(&hidden2); err != nil {
		t.Fatalf("select hidden after PUT: %v", err)
	}
	if hidden2 != "secret" {
		t.Fatalf("hidden field changed via request (should stay unwritable): %q", hidden2)
	}
}
