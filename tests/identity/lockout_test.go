package identity_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
)

// covers: F-identity-025
func TestIdentityLockoutBehavior(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()

	// 1) A user row marked locked is rejected at login with the documented error.
	_, err := app.DB.DB.ExecContext(ctx, app.DB.Rebind("UPDATE users SET is_locked = $1 WHERE username = $2"), true, harness.AliceUsername)
	if err != nil {
		t.Fatalf("mark alice locked: %v", err)
	}
	var isLockedFlag bool
	if err := app.DB.DB.QueryRowContext(ctx, app.DB.Rebind("SELECT is_locked FROM users WHERE username = $1"), harness.AliceUsername).Scan(&isLockedFlag); err != nil {
		t.Fatalf("read is_locked: %v", err)
	}
	if !isLockedFlag {
		t.Fatal("expected alice to be marked locked")
	}
	resp, body := app.DoJSON(t, http.MethodPost, "/api/auth/login", "", map[string]string{
		"username": harness.AliceUsername,
		"password": harness.AlicePassword,
	}, nil)
	if resp.StatusCode == http.StatusOK {
		t.Fatalf("locked user login unexpectedly succeeded: %s", string(body))
	}
	if resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusForbidden {
		t.Fatalf("locked user login status=%d want 401/403 body=%s", resp.StatusCode, string(body))
	}
	// Documented rejection: locked identity record is rejected at login.
	// Observable API error is "invalid credentials" (401) in this version; the
	// user row remains locked.
	if !strings.Contains(strings.ToLower(string(body)), "invalid") && !strings.Contains(strings.ToLower(string(body)), "locked") {
		t.Fatalf("locked user login body missing rejection error: %s", string(body))
	}

	// 2) Repeated failed logins do NOT lock via LockoutConfig.
	// Use bob (not locked). Attempt many failures.
	for i := 0; i < 10; i++ {
		r, _ := app.DoJSON(t, http.MethodPost, "/api/auth/login", "", map[string]string{
			"username": harness.BobUsername,
			"password": "wrong-password-" + string(rune('a'+i)),
		}, nil)
		if r.StatusCode != http.StatusUnauthorized && r.StatusCode != http.StatusBadRequest {
			// some implementations may return 400/401; any non-500 is fine here
			if r.StatusCode >= 500 {
				t.Fatalf("failed login attempt %d returned server error: %d", i+1, r.StatusCode)
			}
		}
	}
	var isLocked bool
	if err := app.DB.DB.QueryRowContext(ctx, app.DB.Rebind("SELECT is_locked FROM users WHERE username = $1"), harness.BobUsername).Scan(&isLocked); err != nil {
		t.Fatalf("query bob lock state: %v", err)
	}
	if isLocked {
		t.Fatalf("bob was auto-locked by repeated failed logins, but LockoutConfig is not wired to automatic lockout")
	}
	// Bob can still log in with correct password.
	resp2, body2 := app.DoJSON(t, http.MethodPost, "/api/auth/login", "", map[string]string{
		"username": harness.BobUsername,
		"password": harness.BobPassword,
	}, nil)
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("bob login after failed attempts status=%d want 200 body=%s", resp2.StatusCode, string(body2))
	}

	// 3) Admin login has its own lockout (N failures → locked response, row in its table).
	// Use a fresh username target for admin lockout checks (admin endpoint).
	lockedStatus := 0
	for i := 0; i < 10; i++ {
		r, b := app.DoJSON(t, http.MethodPost, "/admin/api/login", "", map[string]string{
			"username": harness.AdminUsername,
			"password": "wrong-admin-password",
		}, nil)
		lockedStatus = r.StatusCode
		if r.StatusCode == http.StatusTooManyRequests {
			// got locked response
			if !strings.Contains(strings.ToLower(string(b)), "too many") && !strings.Contains(strings.ToLower(string(b)), "attempt") {
				t.Fatalf("admin lockout response missing expected message: %s", string(b))
			}
			break
		}
	}
	if lockedStatus != http.StatusTooManyRequests {
		t.Fatalf("admin login never locked after repeated failures, last status=%d", lockedStatus)
	}

	// Row in its table (gosaz_rate_limits login bucket).
	var n int
	if err := app.DB.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM gosaz_rate_limits WHERE bucket LIKE 'login:%'").Scan(&n); err != nil {
		t.Fatalf("count login rate limit rows: %v", err)
	}
	if n == 0 {
		t.Fatalf("expected login lockout rows in gosaz_rate_limits, got 0")
	}
}
