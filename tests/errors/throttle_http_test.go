package errors_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	apierrors "github.com/gosaz-dev/gosaz/api/errors"
	"github.com/gosaz-dev/gosaz/api/exceptions"
	"github.com/gosaz-dev/gosaz/server"
)

// covers: F-errors-013
func TestThrottledRequestReturnsProblemJSONWithRetryAfter(t *testing.T) {
	r := server.NewRouter()
	r.Use(server.ErrorHandler(server.DefaultErrorHandlerOptions()))
	r.Get("/limited", func(w http.ResponseWriter, req *http.Request) {
		// Simulate a throttled request as the framework does: map/write a Throttled exception.
		h := apierrors.NewHandler(apierrors.DefaultHandlerConfig())
		h.HandleError(w, req, exceptions.NewThrottled("too many requests", 7*time.Second))
	})

	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)

	resp, err := http.Get(srv.URL + "/limited")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	defer resp.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429 body=%v", resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("content-type = %q", ct)
	}
	if ra := resp.Header.Get("Retry-After"); ra != "7" {
		t.Fatalf("Retry-After = %q, want 7", ra)
	}
	if body["code"] != "RATE_LIMIT_EXCEEDED" {
		t.Fatalf("code = %v", body["code"])
	}
	meta, ok := body["meta"].(map[string]any)
	if !ok {
		t.Fatalf("meta missing: %v", body)
	}
	// JSON numbers decode as float64.
	if meta["retry_after_seconds"] != float64(7) {
		t.Fatalf("meta.retry_after_seconds = %v (%T)", meta["retry_after_seconds"], meta["retry_after_seconds"])
	}
}
