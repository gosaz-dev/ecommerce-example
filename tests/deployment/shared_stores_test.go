package deployment_test

import (
	"context"
	"testing"
	"time"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	rest "github.com/gosaz-dev/gosaz/admin/api/rest"
	"github.com/gosaz-dev/gosaz/admin/core"
	"github.com/gosaz-dev/gosaz/stores"
	"github.com/gosaz-dev/gosaz/stores/adminstore"
)

// covers: F-deployment-002
func TestExpiredStoreRowsPrunedOnWriteAtMostOncePerMinute(t *testing.T) {
	app := harness.New(t)
	s, err := stores.New(app.DB)
	if err != nil {
		t.Fatalf("stores.New: %v", err)
	}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	s.SetClock(func() time.Time { return now })
	ctx := context.Background()

	// --- sessions (cleanup on Commit) ---
	// Insert an already-expired session row directly.
	_, err = app.DB.Exec(app.DB.Rebind("INSERT INTO gosaz_sessions (token, data, expires_at) VALUES ($1,$2,$3)"), "expired-sess", []byte("x"), now.Add(-time.Minute).UnixMilli())
	if err != nil {
		t.Fatalf("insert expired session: %v", err)
	}
	// A write-path Commit triggers cleanup.
	if err := s.Sessions().CommitCtx(ctx, "live-sess", []byte("v"), now.Add(time.Hour)); err != nil {
		t.Fatalf("commit: %v", err)
	}
	assertRowCount(t, app, "SELECT COUNT(*) FROM gosaz_sessions WHERE token = $1", "expired-sess", 0)

	// Insert another expired row; advance < 1 minute => cleanup should NOT run.
	_, err = app.DB.Exec(app.DB.Rebind("INSERT INTO gosaz_sessions (token, data, expires_at) VALUES ($1,$2,$3)"), "expired-sess-2", []byte("x"), now.Add(-time.Minute).UnixMilli())
	if err != nil {
		t.Fatalf("insert expired session 2: %v", err)
	}
	now = now.Add(30 * time.Second)
	if err := s.Sessions().CommitCtx(ctx, "live-sess-2", []byte("v"), now.Add(time.Hour)); err != nil {
		t.Fatalf("commit 2: %v", err)
	}
	assertRowCount(t, app, "SELECT COUNT(*) FROM gosaz_sessions WHERE token = $1", "expired-sess-2", 1) // still there (<1min)

	// Advance past 1 minute => cleanup runs on next write.
	now = now.Add(31 * time.Second)
	if err := s.Sessions().CommitCtx(ctx, "live-sess-3", []byte("v"), now.Add(time.Hour)); err != nil {
		t.Fatalf("commit 3: %v", err)
	}
	assertRowCount(t, app, "SELECT COUNT(*) FROM gosaz_sessions WHERE token = $1", "expired-sess-2", 0)

	// --- rate limits (cleanup on hit via RateLimiter) ---
	now = time.Date(2026, 2, 1, 12, 0, 0, 0, time.UTC)
	s2, _ := stores.New(app.DB)
	s2.SetClock(func() time.Time { return now })
	_, err = app.DB.Exec(app.DB.Rebind("INSERT INTO gosaz_rate_limits (bucket, hits, reset_at) VALUES ($1,$2,$3)"), "rate:old:bucket", 5, now.Add(-time.Minute).UnixMilli())
	if err != nil {
		t.Fatalf("insert expired rate limit: %v", err)
	}
	lim := s2.RateLimiter("rltest", 10, time.Minute).WithTimeout(0)
	allowed, _ := lim.Allow("u1")
	if !allowed {
		t.Fatalf("expected allow")
	}
	assertRowCount(t, app, "SELECT COUNT(*) FROM gosaz_rate_limits WHERE bucket = $1", "rate:old:bucket", 0)

	// < 1 minute: not pruned.
	_, err = app.DB.Exec(app.DB.Rebind("INSERT INTO gosaz_rate_limits (bucket, hits, reset_at) VALUES ($1,$2,$3)"), "rate:old:bucket2", 5, now.Add(-time.Minute).UnixMilli())
	if err != nil {
		t.Fatalf("insert expired rate limit 2: %v", err)
	}
	now = now.Add(30 * time.Second)
	lim.Allow("u2")
	assertRowCount(t, app, "SELECT COUNT(*) FROM gosaz_rate_limits WHERE bucket = $1", "rate:old:bucket2", 1)
	now = now.Add(31 * time.Second)
	lim.Allow("u3")
	assertRowCount(t, app, "SELECT COUNT(*) FROM gosaz_rate_limits WHERE bucket = $1", "rate:old:bucket2", 0)

	// --- admin tokens (cleanup on IssueToken) ---
	now = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	s3, _ := stores.New(app.DB)
	s3.SetClock(func() time.Time { return now })
	_, err = app.DB.Exec(app.DB.Rebind("INSERT INTO gosaz_admin_tokens (token_hash, username, created_at, expires_at) VALUES ($1,$2,$3,$4)"), "expiredhash", "admin", now.UTC(), now.Add(-time.Minute).UnixMilli())
	if err != nil {
		t.Fatalf("insert expired token: %v", err)
	}
	_, err = s3.AdminTokens().IssueToken(ctx, "admin", time.Hour)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	assertRowCount(t, app, "SELECT COUNT(*) FROM gosaz_admin_tokens WHERE token_hash = $1", "expiredhash", 0)

	_, err = app.DB.Exec(app.DB.Rebind("INSERT INTO gosaz_admin_tokens (token_hash, username, created_at, expires_at) VALUES ($1,$2,$3,$4)"), "expiredhash2", "admin", now.UTC(), now.Add(-time.Minute).UnixMilli())
	if err != nil {
		t.Fatalf("insert expired token 2: %v", err)
	}
	now = now.Add(30 * time.Second)
	_, err = s3.AdminTokens().IssueToken(ctx, "admin", time.Hour)
	if err != nil {
		t.Fatalf("IssueToken 2: %v", err)
	}
	assertRowCount(t, app, "SELECT COUNT(*) FROM gosaz_admin_tokens WHERE token_hash = $1", "expiredhash2", 1)
	now = now.Add(31 * time.Second)
	_, err = s3.AdminTokens().IssueToken(ctx, "admin", time.Hour)
	if err != nil {
		t.Fatalf("IssueToken 3: %v", err)
	}
	assertRowCount(t, app, "SELECT COUNT(*) FROM gosaz_admin_tokens WHERE token_hash = $1", "expiredhash2", 0)
}

func assertRowCount(t *testing.T, app *harness.App, query string, arg any, want int) {
	t.Helper()
	var n int
	if err := app.DB.QueryRow(app.DB.Rebind(query), arg).Scan(&n); err != nil {
		t.Fatalf("count query %q: %v", query, err)
	}
	if n != want {
		t.Fatalf("count query %q arg=%v got %d want %d", query, arg, n, want)
	}
}

// covers: F-deployment-003
func TestTwoInstancesShareSessionsTokensHistoryViewsThrottlesLockouts(t *testing.T) {
	app := harness.New(t)
	a, err := stores.New(app.DB)
	if err != nil {
		t.Fatalf("stores.New(a): %v", err)
	}
	b, err := stores.New(app.DB)
	if err != nil {
		t.Fatalf("stores.New(b): %v", err)
	}
	ctx := context.Background()
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	a.SetClock(func() time.Time { return now })
	b.SetClock(func() time.Time { return now })

	// Sessions shared.
	if err := a.Sessions().CommitCtx(ctx, "tok-shared", []byte("payload"), now.Add(time.Hour)); err != nil {
		t.Fatalf("commit session: %v", err)
	}
	data, found, err := b.Sessions().FindCtx(ctx, "tok-shared")
	if err != nil || !found || string(data) != "payload" {
		t.Fatalf("session shared: found=%v err=%v data=%q", found, err, string(data))
	}

	// Admin bearer tokens shared.
	token, err := a.AdminTokens().IssueToken(ctx, "admin", time.Hour)
	if err != nil {
		t.Fatalf("IssueToken: %v", err)
	}
	user, ok, err := b.AdminTokens().ValidateToken(ctx, token)
	if err != nil || !ok || user != "admin" {
		t.Fatalf("token shared: ok=%v user=%q err=%v", ok, user, err)
	}

	// API throttles shared.
	la := a.RateLimiter("dep3", 10, time.Minute).WithTimeout(0)
	lb := b.RateLimiter("dep3", 10, time.Minute).WithTimeout(0)
	la.Allow("ip1")
	lb.Allow("ip1")
	var hits int64
	if err := app.DB.QueryRow(app.DB.Rebind("SELECT hits FROM gosaz_rate_limits WHERE bucket = $1"), "rate:dep3:ip1").Scan(&hits); err != nil {
		t.Fatalf("query rate: %v", err)
	}
	if hits != 2 {
		t.Fatalf("throttle hits shared=%d want 2", hits)
	}

	// Login lockouts shared.
	lockA := a.LoginAttempts(2, time.Minute).WithTimeout(0)
	lockB := b.LoginAttempts(2, time.Minute).WithTimeout(0)
	if err := lockA.Failed(ctx, "alice"); err != nil {
		t.Fatalf("failed1: %v", err)
	}
	if err := lockA.Failed(ctx, "alice"); err != nil {
		t.Fatalf("failed2: %v", err)
	}
	blocked, _, err := lockB.Blocked(ctx, "alice")
	if err != nil || !blocked {
		t.Fatalf("lockout shared: blocked=%v err=%v", blocked, err)
	}

	// Saved views shared.
	viewsA := adminstore.NewSavedViews(a)
	viewsB := adminstore.NewSavedViews(b)
	saved, _, err := viewsA.SaveView(ctx, "admin", "products", rest.SavedViewRequest{Name: "my view", Search: "x"})
	if err != nil {
		t.Fatalf("SaveView: %v", err)
	}
	listViews, err := viewsB.ListSavedViews(ctx, "admin", "products")
	if err != nil {
		t.Fatalf("ListSavedViews: %v", err)
	}
	foundView := false
	for _, v := range listViews {
		if v.ID == saved.ID && v.Name == "my view" && v.Search == "x" {
			foundView = true
			break
		}
	}
	if !foundView {
		t.Fatalf("saved view not shared, got %+v", listViews)
	}

	// Change history shared.
	hA := adminstore.NewHistory(a)
	hB := adminstore.NewHistory(b)
	if err := hA.LogAction(ctx, core.LogEntry{UserName: "admin", Action: core.ActionAdd, ModelName: "products", ObjectID: "1", ObjectRepr: "p1"}); err != nil {
		t.Fatalf("LogAction: %v", err)
	}
	entries, err := hB.GetHistory(ctx, "products", "1")
	if err != nil {
		t.Fatalf("GetHistory: %v", err)
	}
	foundEntry := false
	for _, e := range entries {
		if e.ObjectID == "1" && e.Action == core.ActionAdd && e.UserName == "admin" {
			foundEntry = true
			break
		}
	}
	if !foundEntry {
		t.Fatalf("history entry not shared, got %+v", entries)
	}
}
