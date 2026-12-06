package security_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/bootstrap"
	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	gosazlog "github.com/gosaz-dev/gosaz/log"
)

type miniApp struct {
	URL    string
	Client *http.Client
	DB     *db.DB
}

func newMiniApp(t *testing.T, mutate func(*config.Config, *config.Settings)) *miniApp {
	t.Helper()
	migrationsRoot, err := filepath.Abs(filepath.Join("..", "..", "migrations"))
	if err != nil {
		t.Fatalf("migrations root: %v", err)
	}
	cfg := config.NewConfig()
	cfg.Set("database.driver", "sqlite3")
	cfg.Set("database.name", filepath.Join(t.TempDir(), "app.sqlite"))
	cfg.Set("security.secret_key", "test-security-secret-32-bytes-min!!")
	cfg.Set("security.session_secret", "test-session-secret-32-bytes-min!!!")
	// Default: no CSRF exemptions so we can test CSRF behavior.
	settings := config.LoadSettings(cfg)
	settings.Admin.Enabled = true
	settings.Admin.Path = "/admin"
	if mutate != nil {
		mutate(cfg, settings)
	}
	logger, err := gosazlog.NewLogger(true)
	if err != nil {
		t.Fatalf("logger: %v", err)
	}
	database, err := db.NewDBFromConfig(cfg)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	srv, err := bootstrap.BuildServer(context.Background(), cfg, settings, logger, database, migrationsRoot)
	if err != nil {
		t.Fatalf("build server: %v", err)
	}
	ts := httptest.NewServer(srv.Handler)
	t.Cleanup(ts.Close)
	return &miniApp{URL: ts.URL, Client: ts.Client(), DB: database}
}

func doReq(t *testing.T, c *http.Client, method, url string, body any, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatalf("new req: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	out, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(out))
	return resp, out
}

// covers: F-security-024, F-security-028
func TestCSRFExemptPathsAndSafeMethods(t *testing.T) {
	app := newMiniApp(t, func(cfg *config.Config, settings *config.Settings) {
		settings.Security.CSRFExemptPaths = []string{}
	})

	// Safe method passes (GET).
	resp, body := doReq(t, app.Client, http.MethodGet, app.URL+"/health", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("safe GET /health status=%d want 200 body=%s", resp.StatusCode, string(body))
	}

	// Request with no Sec-Fetch-Site and no Origin (typical CLI/webhook) passes CSRF check.
	req2, _ := http.NewRequest(http.MethodPost, app.URL+"/api/v1/products/", strings.NewReader(`{"name":"x"}`))
	req2.Header.Set("Content-Type", "application/json")
	r2, err := app.Client.Do(req2)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	body2, _ := io.ReadAll(r2.Body)
	_ = r2.Body.Close()
	if r2.StatusCode == http.StatusForbidden && strings.Contains(strings.ToLower(string(body2)), "cross-origin") {
		t.Fatalf("CLI-like request without Origin/Sec-Fetch-Site was blocked as CSRF: status=%d body=%s", r2.StatusCode, string(body2))
	}

	// Exempt path: cross-site POST to an exempt path and its descendant passes CSRF.
	app2 := newMiniApp(t, func(cfg *config.Config, settings *config.Settings) {
		settings.Security.CSRFExemptPaths = []string{"/api/v1/products"}
	})
	req4, _ := http.NewRequest(http.MethodPost, app2.URL+"/api/v1/products/", strings.NewReader(`{}`))
	req4.Header.Set("Content-Type", "application/json")
	req4.Header.Set("Sec-Fetch-Site", "cross-site")
	r4, err := app2.Client.Do(req4)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	body4, _ := io.ReadAll(r4.Body)
	_ = r4.Body.Close()
	if r4.StatusCode == http.StatusForbidden && strings.Contains(strings.ToLower(string(body4)), "cross-origin") {
		t.Fatalf("exempt path was CSRF-blocked: status=%d body=%s", r4.StatusCode, string(body4))
	}
	// descendant
	req5, _ := http.NewRequest(http.MethodPost, app2.URL+"/api/v1/products/1/feature", strings.NewReader(`{}`))
	req5.Header.Set("Content-Type", "application/json")
	req5.Header.Set("Sec-Fetch-Site", "cross-site")
	r5, err := app2.Client.Do(req5)
	if err != nil {
		t.Fatalf("do: %v", err)
	}
	body5, _ := io.ReadAll(r5.Body)
	_ = r5.Body.Close()
	if r5.StatusCode == http.StatusForbidden && strings.Contains(strings.ToLower(string(body5)), "cross-origin") {
		t.Fatalf("exempt descendant was CSRF-blocked: status=%d body=%s", r5.StatusCode, string(body5))
	}
}
