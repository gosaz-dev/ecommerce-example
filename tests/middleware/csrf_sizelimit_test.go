package middleware_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/server"
)

// covers: F-middleware-002
func TestNewServerInstallsCSRFByDefault(t *testing.T) {
	srv := newBare(t, func(cfg *config.Config, settings *config.Settings) {
		// No exempt paths; CSRF should apply.
		cfg.Set("security.csrf_exempt_paths", []string{})
		settings.Security.CSRFExemptPaths = nil
	}, false)
	srv.RegisterRoutes(func(r *server.Router) {
		r.Post("/submit", func(w http.ResponseWriter, req *http.Request) {
			w.Write([]byte("ok"))
		})
	})
	ts := httptest.NewServer(srv.Handler)
	t.Cleanup(ts.Close)

	// A cross-origin browser POST should be rejected by default CSRF protection.
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/submit", strings.NewReader(`{}`))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want CSRF rejection (403) body=%s", resp.StatusCode, string(b))
	}
}

// covers: F-middleware-002
func TestNewServerAddsRequestSizeLimitWhenConfigured(t *testing.T) {
	srv := newBare(t, func(cfg *config.Config, settings *config.Settings) {
		settings.Server.MaxRequestSize = 64
		cfg.Set("server.max_request_size", 64)
		// Exempt CSRF so we actually hit size limit.
		settings.Security.CSRFExemptPaths = []string{"/"}
	}, false)
	srv.RegisterRoutes(func(r *server.Router) {
		r.Post("/echo", func(w http.ResponseWriter, req *http.Request) {
			_, _ = io.ReadAll(req.Body)
			w.Write([]byte("ok"))
		})
	})
	ts := httptest.NewServer(srv.Handler)
	t.Cleanup(ts.Close)

	big := bytes.Repeat([]byte("a"), 1024)
	resp, err := http.Post(ts.URL+"/echo", "application/octet-stream", bytes.NewReader(big))
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	// RequestSizeLimit typically returns 413 or 400 when body exceeds limit.
	if resp.StatusCode != http.StatusRequestEntityTooLarge && resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 413/400 for oversized body body=%s", resp.StatusCode, string(body))
	}
}
