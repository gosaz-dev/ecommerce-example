package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/api/caching"
	apierrors "github.com/gosaz-dev/gosaz/api/errors"
	"github.com/gosaz-dev/gosaz/api/throttling"
)

type fakeStore struct {
	allowed bool
	retry   time.Duration
	calls   int
}

func (s *fakeStore) Allow(key string) (bool, time.Duration) {
	s.calls++
	return s.allowed, s.retry
}

// covers: F-api-060
func TestThrottleRateParsing(t *testing.T) {
	for _, rate := range []string{"10/sec", "60/min", "1000/hour", "2/hr", "100/day"} {
		th := throttling.NewUserRateThrottle(rate)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		allowed, _, err := th.AllowRequest(req, nil)
		if err != nil {
			t.Fatalf("rate %q unexpected err: %v", rate, err)
		}
		if !allowed {
			t.Fatalf("rate %q unexpectedly denied", rate)
		}
	}
	bad := throttling.NewUserRateThrottle("not-a-rate")
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	allowed, _, err := bad.AllowRequest(req, nil)
	if err == nil {
		t.Fatalf("expected error for unparseable rate, allowed=%v", allowed)
	}
}

// covers: F-api-064
func TestThrottleWithStore(t *testing.T) {
	store := &fakeStore{allowed: false, retry: 2 * time.Second}
	th := throttling.NewUserRateThrottle("10/min").WithStore(store)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	allowed, retry, err := th.AllowRequest(req, nil)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if allowed {
		t.Fatalf("expected denied")
	}
	if retry != 2*time.Second {
		t.Fatalf("retry=%v want 2s", retry)
	}
	if store.calls == 0 {
		t.Fatalf("custom store was not called")
	}
}

// covers: F-api-090
func TestCachingInMemoryStore(t *testing.T) {
	c := caching.NewMemoryCache()
	t.Cleanup(func() { _ = c.Close() })
	if err := c.Set("k", "v", time.Minute); err != nil {
		t.Fatalf("set: %v", err)
	}
	v, err := c.Get("k")
	if err != nil || v != "v" {
		t.Fatalf("get=%v err=%v", v, err)
	}
	if err := c.Delete("k"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	v2, _ := c.Get("k")
	if v2 != nil {
		t.Fatalf("expected nil after delete, got %v", v2)
	}
}

// covers: F-api-081
func TestIdempotencyStores(t *testing.T) {
	// InMemoryStore
	mem := apierrors.NewInMemoryStore()
	resp := &apierrors.CachedResponse{StatusCode: 200, Headers: http.Header{"X": []string{"1"}}, Body: []byte(`{"ok":true}`)}
	if err := mem.Set("k1", resp, time.Minute); err != nil {
		t.Fatalf("set: %v", err)
	}
	got, err := mem.Get("k1")
	if err != nil || got.StatusCode != 200 || string(got.Body) != `{"ok":true}` {
		t.Fatalf("get=%+v err=%v", got, err)
	}
	if err := mem.Delete("k1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := mem.Get("k1"); err == nil {
		t.Fatalf("expected miss after delete")
	}

	// DatabaseStore
	app := harness.New(t)
	dbStore, err := apierrors.NewDatabaseStore(app.DB, "gosaz_idempotency_keys")
	if err != nil {
		t.Fatalf("NewDatabaseStore: %v", err)
	}
	if err := dbStore.EnsureSchema(context.Background()); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}
	if err := dbStore.Set("k2", resp, time.Minute); err != nil {
		t.Fatalf("db set: %v", err)
	}
	got2, err := dbStore.Get("k2")
	if err != nil || got2.StatusCode != 200 || string(got2.Body) != `{"ok":true}` {
		t.Fatalf("db get=%+v err=%v", got2, err)
	}
	if err := dbStore.Delete("k2"); err != nil {
		t.Fatalf("db delete: %v", err)
	}
	if _, err := dbStore.Get("k2"); err == nil {
		t.Fatalf("expected miss after db delete")
	}
	// Cleanup
	if err := dbStore.Cleanup(); err != nil {
		t.Fatalf("cleanup: %v", err)
	}

	// RedisStore constructor exists (not provable without Redis)
	_, err = apierrors.NewRedisStore(nil, "idemp:")
	if err != nil {
		t.Fatalf("NewRedisStore returned error: %v", err)
	}
}
