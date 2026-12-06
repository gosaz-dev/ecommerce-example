package security_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gosaz-dev/gosaz/api/authentication"
	"github.com/gosaz-dev/gosaz/config"
)

// covers: F-security-018
func TestJWTKeyRotationKidAndVerifyUntil(t *testing.T) {
	// Config names as documented: secret_key_id / previous_secret_keys / token_max_lifetime.
	sec := config.SecuritySettings{
		SecretKey:        "current-secret-key-32-bytes-min!!",
		SecretKeyID:      "kid-current",
		TokenMaxLifetime: 24 * time.Hour,
		PreviousSecretKeys: []config.PreviousSecretKeySettings{
			{
				ID:          "kid-old",
				Key:         "old-secret-key-32-bytes-minimum!!",
				VerifyUntil: time.Now().Add(1 * time.Hour),
			},
		},
	}
	if sec.TokenMaxLifetime <= 0 || sec.SecretKeyID == "" || len(sec.PreviousSecretKeys) != 1 {
		t.Fatalf("bad test config: %+v", sec)
	}

	current := []byte(sec.SecretKey)
	old := []byte(sec.PreviousSecretKeys[0].Key)
	oldAuth := authentication.NewJWTAuthentication(old, nil)
	auth := authentication.NewJWTAuthenticationWithKeys(sec.SecretKeyID, current, []authentication.JWTVerificationKey{
		{ID: sec.PreviousSecretKeys[0].ID, Key: old, VerifyUntil: sec.PreviousSecretKeys[0].VerifyUntil},
	}, func(claims authentication.JWTClaims) (interface{}, error) {
		return map[string]any{"id": claims["sub"]}, nil
	})

	// Token signed by current key includes kid header.
	newTok, err := auth.SignToken(authentication.JWTClaims{
		"sub": "1",
		"exp": time.Now().Add(30 * time.Minute).Unix(),
		"iat": time.Now().Unix(),
	})
	if err != nil {
		t.Fatalf("SignToken: %v", err)
	}
	// Verify it works (and thus kid was accepted).
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Authorization", "Bearer "+newTok)
	res, err := auth.Authenticate(r)
	if err != nil || res == nil {
		t.Fatalf("current-key token not accepted: res=%v err=%v", res, err)
	}

	// Token signed by old key (with old kid) verifies while verify_until is in the future.
	oldTok, err := oldAuth.SignToken(authentication.JWTClaims{
		"sub": "1",
		"exp": time.Now().Add(30 * time.Minute).Unix(),
		"iat": time.Now().Unix(),
	})
	if err != nil {
		t.Fatalf("old SignToken: %v", err)
	}
	// oldAuth signed without kid; NewJWTAuthenticationWithKeys requires kid when rotation configured.
	// So a kid-less token must be rejected.
	rNoKid := httptest.NewRequest(http.MethodGet, "/", nil)
	rNoKid.Header.Set("Authorization", "Bearer "+oldTok)
	if res, err := auth.Authenticate(rNoKid); err == nil {
		t.Fatalf("kid-less token should be rejected when rotation configured, got res=%v", res)
	}

	// Sign an old-kid token manually by building an authenticator that signs as kid-old.
	oldSigner := authentication.NewJWTAuthenticationWithKeys("kid-old", old, nil, nil)
	oldTokWithKid, err := oldSigner.SignToken(authentication.JWTClaims{
		"sub": "1",
		"exp": time.Now().Add(30 * time.Minute).Unix(),
		"iat": time.Now().Unix(),
	})
	if err != nil {
		t.Fatalf("oldSigner.SignToken: %v", err)
	}
	rOld := httptest.NewRequest(http.MethodGet, "/", nil)
	rOld.Header.Set("Authorization", "Bearer "+oldTokWithKid)
	res2, err := auth.Authenticate(rOld)
	if err != nil || res2 == nil {
		t.Fatalf("old-key token before verify_until should verify: res=%v err=%v", res2, err)
	}

	// After verify_until in the past, the old token is rejected.
	authExpiredOld := authentication.NewJWTAuthenticationWithKeys(sec.SecretKeyID, current, []authentication.JWTVerificationKey{
		{ID: "kid-old", Key: old, VerifyUntil: time.Now().Add(-1 * time.Minute)},
	}, func(claims authentication.JWTClaims) (interface{}, error) {
		return map[string]any{"id": claims["sub"]}, nil
	})
	rOld2 := httptest.NewRequest(http.MethodGet, "/", nil)
	rOld2.Header.Set("Authorization", "Bearer "+oldTokWithKid)
	if res, err := authExpiredOld.Authenticate(rOld2); err == nil {
		t.Fatalf("old-key token after verify_until should be rejected, got res=%v", res)
	}

	// Unknown kid is rejected.
	unknownSigner := authentication.NewJWTAuthenticationWithKeys("kid-unknown", []byte("unknown-secret-key-32-bytes-min!"), nil, nil)
	unknownTok, err := unknownSigner.SignToken(authentication.JWTClaims{
		"sub": "1",
		"exp": time.Now().Add(30 * time.Minute).Unix(),
		"iat": time.Now().Unix(),
	})
	if err != nil {
		t.Fatalf("unknownSigner.SignToken: %v", err)
	}
	rUnk := httptest.NewRequest(http.MethodGet, "/", nil)
	rUnk.Header.Set("Authorization", "Bearer "+unknownTok)
	if res, err := auth.Authenticate(rUnk); err == nil {
		t.Fatalf("unknown kid should be rejected, got res=%v", res)
	}
}
