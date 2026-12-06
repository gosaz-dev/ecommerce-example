package api_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"testing"
	"time"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/api/authentication"
)

func TestJWTAuth_ValidTamperedExpired(t *testing.T) {
	// covers: F-api-004, F-identity-020
	const jwtSecret = "test-secret-jwt-1234567890-32bytes!"
	t.Setenv("ECOMMERCE_JWT_SECRET", jwtSecret)
	app := harness.New(t)

	// Obtain JWT via endpoint.
	resp, body := app.DoJSON(t, http.MethodPost, "/api/v1/auth/jwt", "", map[string]any{
		"username": harness.AliceEmail,
		"password": harness.AlicePassword,
	}, nil)
	requireStatus(t, resp, body, http.StatusOK)
	tok := decode[struct {
		Token string `json:"token"`
	}](t, body)
	if tok.Token == "" {
		t.Fatalf("missing token in response: %s", body)
	}

	// Valid JWT -> 200.
	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/addresses/", "", nil, map[string]string{
		"Authorization": "Bearer " + tok.Token,
	})
	requireStatus(t, resp, body, http.StatusOK)

	// Session key sent as Bearer still authenticates (not mistaken for a JWT).
	sessionToken := app.Login(t, harness.AliceEmail, harness.AlicePassword)
	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/addresses/", "", nil, map[string]string{
		"Authorization": "Bearer " + sessionToken,
	})
	requireStatus(t, resp, body, http.StatusOK)

	// Tampered JWT -> 401.
	tampered := tok.Token + "tampered"
	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/addresses/", "", nil, map[string]string{
		"Authorization": "Bearer " + tampered,
	})
	requireStatus(t, resp, body, http.StatusUnauthorized)

	// Expired JWT -> 401.
	expiredAuth := authentication.NewJWTAuthentication([]byte(jwtSecret), nil)
	expired, err := expiredAuth.SignToken(authentication.JWTClaims{
		"user_id": float64(1),
		"sub":     "1",
		"exp":     time.Now().Add(-1 * time.Hour).Unix(),
		"iat":     time.Now().Add(-2 * time.Hour).Unix(),
	})
	if err != nil {
		t.Fatalf("sign expired token: %v", err)
	}
	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/addresses/", "", nil, map[string]string{
		"Authorization": "Bearer " + expired,
	})
	requireStatus(t, resp, body, http.StatusUnauthorized)
}

func TestJWTAuth_NotConfigured(t *testing.T) {
	app := harness.NewWithoutJWT(t)

	resp, body := app.DoJSON(t, http.MethodPost, "/api/v1/auth/jwt", "", map[string]any{
		"username": harness.AliceEmail,
		"password": harness.AlicePassword,
	}, nil)
	requireStatus(t, resp, body, http.StatusServiceUnavailable)
	if got := decode[map[string]any](t, body)["error"]; got != "jwt authentication is not configured" {
		t.Fatalf("error = %v, want %q", got, "jwt authentication is not configured")
	}

	// A JWT-shaped Bearer token is not accepted as a session and gets 401.
	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/addresses/", "", nil, map[string]string{
		"Authorization": "Bearer aaa.bbb.ccc",
	})
	requireStatus(t, resp, body, http.StatusUnauthorized)
}

func TestAPIKeyAuth_ValidAndUnknown(t *testing.T) {
	// covers: F-api-006
	app := harness.New(t)
	admin := app.Login(t, harness.AdminEmail, harness.AdminPassword)
	_ = admin

	// Seed an API key for admin (no framework API-key store exists; seed directly).
	var adminID int64
	if err := app.DB.DB.QueryRowContext(context.Background(), app.DB.RebindPlaceholders("SELECT id FROM users WHERE username = $1"), harness.AdminUsername).Scan(&adminID); err != nil {
		// try email
		if err2 := app.DB.DB.QueryRowContext(context.Background(), app.DB.RebindPlaceholders("SELECT id FROM users WHERE email = $1"), harness.AdminEmail).Scan(&adminID); err2 != nil {
			t.Fatalf("find admin user: %v / %v", err, err2)
		}
	}
	sum := sha256.Sum256([]byte("test-admin-api-key-1"))
	keyHash := hex.EncodeToString(sum[:])
	_, err := app.DB.DB.ExecContext(context.Background(), app.DB.RebindPlaceholders("INSERT INTO api_keys (user_id, name, key_hash, created_at) VALUES ($1, $2, $3, $4)"), adminID, "admin test key", keyHash, time.Now().UTC())
	if err != nil {
		t.Fatalf("insert api key: %v", err)
	}

	// Valid API key -> 200.
	resp, body := app.DoJSON(t, http.MethodGet, "/api/v1/addresses/", "", nil, map[string]string{
		"X-API-Key": "test-admin-api-key-1",
	})
	requireStatus(t, resp, body, http.StatusOK)

	// Unknown key -> 401.
	resp, body = app.DoJSON(t, http.MethodGet, "/api/v1/addresses/", "", nil, map[string]string{
		"X-API-Key": "no-such-key",
	})
	requireStatus(t, resp, body, http.StatusUnauthorized)
}
