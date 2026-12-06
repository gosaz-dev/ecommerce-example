package errors_test

import (
	"testing"
	"time"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	apierrors "github.com/gosaz-dev/gosaz/api/errors"
)

// covers: F-errors-016
func TestInMemoryIdempotencyStore(t *testing.T) {
	store := apierrors.NewInMemoryStore()
	key := "k1"
	_, err := store.Get(key)
	if err != apierrors.ErrIdempotencyMiss {
		t.Fatalf("expected miss, got err=%v", err)
	}

	resp := &apierrors.CachedResponse{StatusCode: 201, Body: []byte(`{"ok":true}`), Timestamp: time.Now()}
	if err := store.Set(key, resp, time.Minute); err != nil {
		t.Fatalf("set: %v", err)
	}
	got, err := store.Get(key)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.StatusCode != 201 || string(got.Body) != `{"ok":true}` {
		t.Fatalf("got = %+v", got)
	}

	if err := store.Delete(key); err != nil {
		t.Fatalf("delete: %v", err)
	}
	_, err = store.Get(key)
	if err != apierrors.ErrIdempotencyMiss {
		t.Fatalf("expected miss after delete, got err=%v", err)
	}
}

// covers: F-errors-016
func TestDatabaseIdempotencyStorePersists(t *testing.T) {
	app := harness.New(t)
	store, err := apierrors.NewDatabaseStore(app.DB, "")
	if err != nil {
		t.Fatalf("NewDatabaseStore: %v", err)
	}

	key := "db-key-1"
	_, err = store.Get(key)
	if err != apierrors.ErrIdempotencyMiss {
		t.Fatalf("expected miss, got err=%v", err)
	}

	resp := &apierrors.CachedResponse{StatusCode: 200, Body: []byte(`{"stored":true}`), Timestamp: time.Now()}
	if err := store.Set(key, resp, time.Hour); err != nil {
		t.Fatalf("set: %v", err)
	}
	got, err := store.Get(key)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.StatusCode != 200 || string(got.Body) != `{"stored":true}` {
		t.Fatalf("got = %+v", got)
	}

	// Second store instance sees the same persisted row.
	store2, err := apierrors.NewDatabaseStore(app.DB, "")
	if err != nil {
		t.Fatalf("NewDatabaseStore(2): %v", err)
	}
	got2, err := store2.Get(key)
	if err != nil {
		t.Fatalf("get2: %v", err)
	}
	if got2.StatusCode != 200 || string(got2.Body) != `{"stored":true}` {
		t.Fatalf("got2 = %+v", got2)
	}
}
