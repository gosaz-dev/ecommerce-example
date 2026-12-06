package security_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/schema"
)

type hiddenModel struct {
	ID     int64  `json:"id" db:"id"`
	Name   string `json:"name" db:"name"`
	Hidden string `json:"-" db:"hidden"`
}

func (hiddenModel) Meta() schema.Meta { return schema.Meta{TableName: "hidden_models"} }
func (hiddenModel) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Optional(), schema.MaxLength(100)),
		schema.StringField("hidden", schema.Optional(), schema.MaxLength(100), schema.Serialize(false), schema.Editable(false)),
	}
}
func (hiddenModel) Relations() []schema.Relation { return nil }
func (hiddenModel) Hooks() *schema.ModelHooks    { return nil }

type hiddenSer struct{ api.BaseSerializer }

func newHiddenSer() api.Serializer {
	return &hiddenSer{BaseSerializer: *api.NewBaseSerializer(nil)}
}
func (s *hiddenSer) New() api.Serializer { return newHiddenSer() }

// covers: F-security-009
func TestStrictModeHiddenFieldMatchesUnknownKey(t *testing.T) {
	vs := api.NewBaseViewSet(newHiddenSer, &struct{}{}, &hiddenModel{})
	vs.RejectUnknownRequestFields = true

	body := bytes.NewBufferString(`{"hidden":"secret","zzz_unknown":"leak"}`)
	req := httptest.NewRequest(http.MethodPost, "/hidden", body)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	vs.Create(rec, req)

	res := rec.Result()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status=%d want 400 body=%s", res.StatusCode, rec.Body.String())
	}
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("decode: %v body=%s", err, rec.Body.String())
	}

	errorsAny, ok := m["errors"]
	if !ok {
		t.Fatalf("response missing errors: %v", m)
	}
	errorsMap, ok := errorsAny.(map[string]any)
	if !ok {
		t.Fatalf("errors not a map: %T %v", errorsAny, errorsAny)
	}

	hiddenErr, ok := errorsMap["hidden"]
	if !ok {
		t.Fatalf("missing hidden error entry (hidden field should be reported as unknown): %v", errorsMap)
	}
	unkErr, ok := errorsMap["zzz_unknown"]
	if !ok {
		t.Fatalf("missing zzz_unknown error entry: %v", errorsMap)
	}

	hiddenList, ok := hiddenErr.([]any)
	if !ok || len(hiddenList) == 0 {
		t.Fatalf("hidden error not a non-empty list: %T %v", hiddenErr, hiddenErr)
	}
	unkList, ok := unkErr.([]any)
	if !ok || len(unkList) == 0 {
		t.Fatalf("zzz_unknown error not a non-empty list: %T %v", unkErr, unkErr)
	}
	hiddenEntry, ok := hiddenList[0].(map[string]any)
	if !ok {
		t.Fatalf("hidden entry not object: %T %v", hiddenList[0], hiddenList[0])
	}
	unkEntry, ok := unkList[0].(map[string]any)
	if !ok {
		t.Fatalf("zzz_unknown entry not object: %T %v", unkList[0], unkList[0])
	}

	if len(hiddenEntry) != len(unkEntry) {
		t.Fatalf("entry shape differs: hidden=%v zzz_unknown=%v", hiddenEntry, unkEntry)
	}
	for k, hv := range hiddenEntry {
		uv, ok := unkEntry[k]
		if !ok {
			t.Fatalf("entry key %q missing from unknown entry: hidden=%v zzz_unknown=%v", k, hiddenEntry, unkEntry)
		}
		if hv != uv {
			t.Fatalf("entry field %q differs: hidden=%v zzz_unknown=%v", k, hv, uv)
		}
	}

	msg, _ := hiddenEntry["message"].(string)
	code, _ := hiddenEntry["code"].(string)
	if code != "INVALID_FIELD" {
		t.Fatalf("expected code INVALID_FIELD, got %q (entry=%v)", code, hiddenEntry)
	}
	if !strings.Contains(strings.ToLower(msg), "unknown") {
		t.Fatalf("expected unknown-field message, got %q", msg)
	}

	raw := rec.Body.String()
	low := strings.ToLower(raw)
	for _, leak := range []string{"editable", "serialize", "readonly", "uuidfield", "int64field", "stringfield", "schema"} {
		if strings.Contains(low, leak) {
			t.Fatalf("response leaks %q: %s", leak, raw)
		}
	}
}
