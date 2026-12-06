package middleware_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	apierrors "github.com/gosaz-dev/gosaz/api/errors"
	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/server"
)

type failingStore struct{}

func (f failingStore) Get(key string) (*apierrors.CachedResponse, error) {
	return nil, errors.New("store down")
}
func (f failingStore) Set(key string, response *apierrors.CachedResponse, ttl time.Duration) error {
	return errors.New("store down")
}
func (f failingStore) Delete(key string) error { return errors.New("store down") }

// covers: F-middleware-018
func TestIdempotencyMiddlewareFromSettingsDisabledPassThrough(t *testing.T) {
	settings := config.LoadSettings(config.NewConfig())
	settings.Errors.Idempotency.Enabled = false

	mw, err := server.IdempotencyMiddlewareFromSettings(settings.Errors.Idempotency, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	called := false
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusCreated)
	}))
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/things", nil)
	h.ServeHTTP(rr, req)
	if !called {
		t.Fatalf("pass-through middleware did not call next")
	}
	if rr.Code != http.StatusCreated {
		t.Fatalf("status = %d", rr.Code)
	}
}

// covers: F-middleware-017, F-middleware-018
func TestIdempotencyMiddlewareFromSettingsMissingDBErrors(t *testing.T) {
	settings := config.LoadSettings(config.NewConfig())
	settings.Errors.Idempotency.Enabled = true
	settings.Errors.Idempotency.StoreType = "database"

	_, err := server.IdempotencyMiddlewareFromSettings(settings.Errors.Idempotency, nil)
	if err == nil {
		t.Fatalf("expected error when database store requested without db")
	}
}

// covers: F-middleware-017
func TestIdempotencyMiddlewareFailingStoreReturnsError(t *testing.T) {
	mw := apierrors.IdempotencyMiddleware(failingStore{}, "Idempotency-Key", time.Hour, 32)
	called := false
	h := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusCreated)
	}))

	req := httptest.NewRequest(http.MethodPost, "/things", nil)
	req.Header.Set("Idempotency-Key", "abc-123")
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if called {
		t.Fatalf("handler should not be called when idempotency store fails")
	}
	if rr.Code != http.StatusInternalServerError && rr.Code != http.StatusServiceUnavailable && rr.Code != http.StatusBadGateway {
		// Framework should return an error response, not pass through.
		// Accept any 5xx/4xx error that is not a successful pass-through.
		if rr.Code == http.StatusCreated {
			t.Fatalf("request passed through despite failing store")
		}
		// any explicit error status is acceptable as long as it didn't pass through
	}
	if rr.Code == http.StatusCreated || rr.Code == http.StatusOK {
		t.Fatalf("status = %d, want error response (not pass-through)", rr.Code)
	}
}
