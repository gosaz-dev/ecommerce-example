package api_test

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/api/throttling"
	"github.com/gosaz-dev/gosaz/stores"
	"github.com/gosaz-dev/gosaz/stores/storestest"
)

// covers: F-api-061
func TestDefaultThrottleStoreSharedAcrossTwoStoresOnSameDB(t *testing.T) {
	app := harness.New(t)
	a, err := stores.New(app.DB)
	if err != nil {
		t.Fatalf("stores.New(a): %v", err)
	}
	b, err := stores.New(app.DB)
	if err != nil {
		t.Fatalf("stores.New(b): %v", err)
	}
	// Same name/limit/window => same bucket in gosaz_rate_limits.
	la := a.RateLimiter("pkt61", 10, time.Minute).WithTimeout(0)
	lb := b.RateLimiter("pkt61", 10, time.Minute).WithTimeout(0)

	allowed1, retry1 := la.Allow("client-x")
	if !allowed1 || retry1 != 0 {
		t.Fatalf("first allow=%v retry=%v want true,0", allowed1, retry1)
	}
	allowed2, retry2 := lb.Allow("client-x")
	if !allowed2 || retry2 != 0 {
		t.Fatalf("second allow=%v retry=%v want true,0", allowed2, retry2)
	}

	// Row exists in gosaz_rate_limits and reflects both hits.
	var hits int64
	err = app.DB.QueryRow(app.DB.Rebind("SELECT hits FROM gosaz_rate_limits WHERE bucket = $1"), "rate:pkt61:client-x").Scan(&hits)
	if err != nil {
		t.Fatalf("query gosaz_rate_limits: %v", err)
	}
	if hits != 2 {
		t.Fatalf("hits=%d want 2 (shared across two stores on same DB)", hits)
	}

	// A third store on the same DB sees the accumulated count.
	c, err := stores.New(app.DB)
	if err != nil {
		t.Fatalf("stores.New(c): %v", err)
	}
	lc := c.RateLimiter("pkt61", 10, time.Minute).WithTimeout(0)
	allowed3, _ := lc.Allow("client-x")
	if !allowed3 {
		t.Fatalf("third allow=%v want true", allowed3)
	}
	err = app.DB.QueryRow(app.DB.Rebind("SELECT hits FROM gosaz_rate_limits WHERE bucket = $1"), "rate:pkt61:client-x").Scan(&hits)
	if err != nil {
		t.Fatalf("query gosaz_rate_limits after third: %v", err)
	}
	if hits != 3 {
		t.Fatalf("hits=%d want 3", hits)
	}
}

func newClosedRateLimiter(t *testing.T) *stores.RateLimiter {
	t.Helper()
	dsn := storestest.SQLitePath(t)
	database := storestest.Open(t, "sqlite3", dsn)
	storestest.Migrate(t, database)
	s, err := stores.New(database)
	if err != nil {
		t.Fatalf("stores.New: %v", err)
	}
	lim := s.RateLimiter("pkt62closed", 10, time.Minute)
	if err := database.DB.Close(); err != nil {
		t.Fatalf("close db: %v", err)
	}
	return lim
}

// covers: F-api-062
func TestThrottleDBOutageFailsOpenAndClientDisconnectRefuses(t *testing.T) {
	closed := newClosedRateLimiter(t)

	// DB outage: closed DB => request allowed and error logged.
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)

	allowed, retry := closed.Allow("client-y")
	if !allowed {
		t.Fatalf("DB outage should fail open, got allowed=%v retry=%v", allowed, retry)
	}
	logged := buf.String()
	if !strings.Contains(logged, "rate limiter") || !strings.Contains(logged, "pkt62closed") {
		t.Fatalf("expected logged rate limiter error on DB outage, got logs: %q", logged)
	}

	// Client disconnect: cancelled context => refused, no "allowing request" log line.
	app := harness.New(t)
	s, err := stores.New(app.DB)
	if err != nil {
		t.Fatalf("stores.New: %v", err)
	}
	limiter := s.RateLimiter("pkt62", 10, time.Minute)
	th := throttling.NewAnonRateThrottleWithStore("10/min", limiter)

	buf.Reset()
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // simulate client disconnect before/during check
	r := httptest.NewRequest(http.MethodGet, "/api/v1/things/", nil).WithContext(ctx)
	r.RemoteAddr = "10.0.0.9:1234"
	allowed2, wait, err2 := th.AllowRequest(r, nil)
	if err2 != nil {
		t.Fatalf("AllowRequest on cancelled ctx returned err: %v", err2)
	}
	if allowed2 {
		t.Fatalf("cancelled client context should be refused, got allowed=true wait=%v", wait)
	}
	if strings.Contains(buf.String(), "allowing request") {
		t.Fatalf("disconnect should not log 'allowing request', logs: %q", buf.String())
	}
}
