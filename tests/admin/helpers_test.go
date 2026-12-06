package admin_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
)

func adminLogin(t testing.TB, app *harness.App, username, password string) string {
	t.Helper()
	resp, body := app.DoJSON(t, http.MethodPost, "/admin/api/login", "", map[string]string{
		"username": username,
		"password": password,
	}, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin login %s: status=%d body=%s", username, resp.StatusCode, string(body))
	}
	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("decode admin login: %v body=%s", err, string(body))
	}
	tok, _ := parsed["token"].(string)
	if tok == "" {
		t.Fatalf("admin login missing token: %s", string(body))
	}
	return tok
}

func mustJSONBody(t testing.TB, body []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("unmarshal json: %v body=%s", err, string(body))
	}
	return m
}

func mustJSONArray(t testing.TB, body []byte) []any {
	t.Helper()
	var a []any
	if err := json.Unmarshal(body, &a); err != nil {
		// maybe wrapped
		var m map[string]any
		if err2 := json.Unmarshal(body, &m); err2 == nil {
			t.Fatalf("expected json array, got object: %s", string(body))
		}
		t.Fatalf("unmarshal json array: %v body=%s", err, string(body))
	}
	return a
}

func doRaw(t testing.TB, app *harness.App, method, path, token string, reqBody io.Reader, contentType string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, app.URL+path, reqBody)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := app.Client.Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	raw, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	return resp, raw
}

func doMultipart(t testing.TB, app *harness.App, method, path, token, fieldName, fileName string, content []byte) (*http.Response, []byte) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile(fieldName, fileName)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	return doRaw(t, app, method, path, token, &buf, w.FormDataContentType())
}

func getString(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return v
}

func getFloat(m map[string]any, key string) float64 {
	switch v := m[key].(type) {
	case float64:
		return v
	case json.Number:
		f, _ := v.Float64()
		return f
	default:
		return 0
	}
}

func findModelName(t testing.TB, meta []any, candidates ...string) string {
	t.Helper()
	seen := map[string]bool{}
	for _, it := range meta {
		m, _ := it.(map[string]any)
		name := getString(m, "name")
		seen[name] = true
	}
	for _, c := range candidates {
		if seen[c] {
			return c
		}
	}
	t.Fatalf("none of model candidates found: %v (seen %d models)", candidates, len(seen))
	return ""
}

func loginAs(t testing.TB, app *harness.App, username, password string) string {
	t.Helper()
	return app.Login(t, username, password)
}

func _fmt(v any) string { return fmt.Sprintf("%v", v) }
