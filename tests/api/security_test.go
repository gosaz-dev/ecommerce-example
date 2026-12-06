package api_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
)

// covers: F-api-002, F-api-039
func TestInactiveUserSessionIsRejected(t *testing.T) {
	t.Parallel()

	app := harness.New(t)
	token := app.Login(t, harness.AliceUsername, harness.AlicePassword)

	if _, err := app.DB.ExecContext(context.Background(),
		"UPDATE users SET is_active = false WHERE username = $1", harness.AliceUsername); err != nil {
		t.Fatalf("deactivate alice: %v", err)
	}

	// validateAccountState returns identity/models.ErrUserInactive for an
	// inactive account. The ViewSet wraps that in exceptions.AuthenticationFailed,
	// which maps to HTTP 401 Unauthorized (not 403 Forbidden).
	for _, scheme := range []string{"Bearer", "Token"} {
		resp, body := app.DoJSON(t, http.MethodGet, "/api/v1/addresses/", token, nil,
			map[string]string{"Authorization": scheme + " " + token})
		requireStatus(t, resp, body, http.StatusUnauthorized)
	}
}

// covers: F-api-038, F-api-068
func TestStaffCannotCreateRowsForCustomer(t *testing.T) {
	t.Parallel()

	app := harness.New(t)
	manager := app.Login(t, harness.ManagerUsername, harness.ManagerPassword)

	ctx := context.Background()

	var managerProfiles int
	if err := app.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM customer_profiles WHERE user_id = (SELECT id FROM users WHERE username = $1)`,
		harness.ManagerUsername).Scan(&managerProfiles); err != nil {
		t.Fatalf("count manager customer profiles: %v", err)
	}
	if managerProfiles != 0 {
		t.Fatalf("manager has %d customer profile(s), want none for this test", managerProfiles)
	}

	var aliceCustomerID int64
	if err := app.DB.QueryRowContext(ctx,
		`SELECT id FROM customer_profiles WHERE user_id = (SELECT id FROM users WHERE username = $1)`,
		harness.AliceUsername).Scan(&aliceCustomerID); err != nil {
		t.Fatalf("look up alice customer profile: %v", err)
	}

	countAliceAddresses := func() int {
		var n int
		if err := app.DB.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM addresses WHERE customer_id = $1", aliceCustomerID).Scan(&n); err != nil {
			t.Fatalf("count alice addresses: %v", err)
		}
		return n
	}
	before := countAliceAddresses()

	body := addressBody("Hijack")
	body["customer_id"] = aliceCustomerID
	resp, raw := app.DoJSON(t, http.MethodPost, "/api/v1/addresses/", manager, body, nil)
	requireStatus(t, resp, raw, http.StatusForbidden)

	if after := countAliceAddresses(); after != before {
		t.Fatalf("alice's address count changed from %d to %d", before, after)
	}
}
