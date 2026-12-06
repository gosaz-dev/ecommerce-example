package api_test

import (
	"context"
	"errors"
	"testing"
	"time"

	apierrors "github.com/gosaz-dev/gosaz/api/errors"
	"github.com/gosaz-dev/gosaz/stores/storestest"
)

// covers: F-api-082
func TestIdempotencyStoresExpiredAndIncomplete(t *testing.T) {
	// InMemoryStore: expired TTL returns ErrIdempotencyMiss.
	mem := apierrors.NewInMemoryStore()
	if err := mem.Set("k1", &apierrors.CachedResponse{StatusCode: 200, Body: []byte("ok")}, 10*time.Millisecond); err != nil {
		t.Fatalf("mem.Set: %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	_, err := mem.Get("k1")
	if !errors.Is(err, apierrors.ErrIdempotencyMiss) {
		t.Fatalf("inmemory expired get err=%v want ErrIdempotencyMiss", err)
	}

	// DatabaseStore: expired TTL returns ErrIdempotencyMiss and deletes the DB row.
	dsn := storestest.SQLitePath(t)
	database := storestest.Open(t, "sqlite3", dsn)
	storestest.Migrate(t, database)
	store, err := apierrors.NewDatabaseStore(database, "idempotency_keys")
	if err != nil {
		t.Fatalf("NewDatabaseStore: %v", err)
	}
	if err := store.EnsureSchema(context.Background()); err != nil {
		t.Fatalf("EnsureSchema: %v", err)
	}
	if err := store.Set("k2", &apierrors.CachedResponse{StatusCode: 201, Body: []byte("made")}, 10*time.Millisecond); err != nil {
		t.Fatalf("db.Set: %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	_, err = store.Get("k2")
	if !errors.Is(err, apierrors.ErrIdempotencyMiss) {
		t.Fatalf("db expired get err=%v want ErrIdempotencyMiss", err)
	}
	// Row deleted on expired read.
	var n int
	if err := database.QueryRow(database.Rebind("SELECT COUNT(*) FROM idempotency_keys WHERE key = $1"), "k2").Scan(&n); err != nil {
		t.Fatalf("count row: %v", err)
	}
	if n != 0 {
		t.Fatalf("expired row should be deleted, count=%d", n)
	}

	// DatabaseStore: unfinished (claimed but no response) returns "response not completed".
	claimed, err := store.Claim("k3", time.Minute)
	if err != nil {
		t.Fatalf("Claim: %v", err)
	}
	if !claimed {
		t.Fatalf("expected claim to succeed")
	}
	_, err = store.Get("k3")
	if err == nil || err.Error() != "response not completed" {
		t.Fatalf("unfinished get err=%v want %q", err, "response not completed")
	}
}
