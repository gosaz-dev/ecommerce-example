package security_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/config"
	identitymiddleware "github.com/gosaz-dev/gosaz/identity/middleware"
	"github.com/gosaz-dev/gosaz/identity/service"
	gosazhttp "github.com/gosaz-dev/gosaz/server"
	"github.com/gosaz-dev/gosaz/stores/storestest"
)

func readSessionTimes(t *testing.T, app *harness.App, sessionKey string) (lastActivity any, expires any) {
	t.Helper()
	row := app.DB.DB.QueryRowContext(context.Background(), app.DB.Rebind("SELECT last_activity, expires_at FROM user_sessions WHERE session_key = $1"), sessionKey)
	var la, ex *time.Time
	if err := row.Scan(&la, &ex); err != nil {
		t.Fatalf("read session row: %v", err)
	}
	return la, ex
}

// covers: F-security-027, F-identity-028
func TestCSRFRunsBeforeSessionCookieAuth(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()

	alice, err := app.Identity.UserRepo.GetByUsername(ctx, harness.AliceUsername)
	if err != nil {
		t.Fatalf("GetByUsername(alice): %v", err)
	}
	sess, err := app.Identity.AuthService.CreateSession(ctx, alice.ID, &service.CreateSessionRequest{
		UserID:    alice.ID,
		IPAddress: "127.0.0.1",
		UserAgent: "test",
	})
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	if sess == nil || sess.SessionKey == "" {
		t.Fatalf("invalid session: %+v", sess)
	}

	beforeLastUsed, beforeExpires := readSessionTimes(t, app, sess.SessionKey)

	mw := identitymiddleware.NewAuthenticationMiddleware(nil, app.Identity.SessionRepo, app.Identity.UserRepo)
	cfg := config.NewConfig()
	settings := &config.Settings{Security: config.SecuritySettings{CSRFExemptPaths: []string{}}}
	srv, err := gosazhttp.NewServer(cfg, settings, nil, gosazhttp.WithDatabase(storestest.OpenMemory(t)))
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	srv.RegisterRoutes(func(r *gosazhttp.Router) {
		handler := mw.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Authed", "1")
			w.WriteHeader(http.StatusNoContent)
		}))
		r.Post("/protected", handler.ServeHTTP)
	})

	// Cross-origin cookie-authenticated POST: CSRF must reject before auth.
	req := httptest.NewRequest(http.MethodPost, "https://example.com/protected", nil)
	req.AddCookie(&http.Cookie{Name: "session_key", Value: sess.SessionKey})
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin status=%d want 403 body=%s", rec.Code, rec.Body.String())
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatalf("cross-origin 403 must not set cookies: %+v", rec.Result().Cookies())
	}
	if rec.Header().Get("X-Authed") != "" {
		t.Fatal("handler ran despite CSRF rejection")
	}

	afterLastUsed, afterExpires := readSessionTimes(t, app, sess.SessionKey)
	// Compare pointer identity/value as read.
	bLu, _ := beforeLastUsed.(*time.Time)
	aLu, _ := afterLastUsed.(*time.Time)
	bEx, _ := beforeExpires.(*time.Time)
	aEx, _ := afterExpires.(*time.Time)
	switch {
	case bLu == nil && aLu != nil:
		t.Fatalf("last_used_at changed from nil to %v", *aLu)
	case bLu != nil && aLu == nil:
		t.Fatalf("last_used_at changed from %v to nil", *bLu)
	case bLu != nil && aLu != nil && !bLu.Equal(*aLu):
		t.Fatalf("last_used_at changed: before=%v after=%v", *bLu, *aLu)
	}
	switch {
	case bEx == nil && aEx != nil:
		t.Fatalf("expires_at changed from nil to %v", *aEx)
	case bEx != nil && aEx == nil:
		t.Fatalf("expires_at changed from %v to nil", *bEx)
	case bEx != nil && aEx != nil && !bEx.Equal(*aEx):
		t.Fatalf("expires_at changed: before=%v after=%v", *bEx, *aEx)
	}

	// Same-origin cookie-authenticated POST succeeds (CSRF checked, then auth).
	req2 := httptest.NewRequest(http.MethodPost, "https://example.com/protected", nil)
	req2.AddCookie(&http.Cookie{Name: "session_key", Value: sess.SessionKey})
	req2.Header.Set("Sec-Fetch-Site", "same-origin")
	rec2 := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusNoContent {
		t.Fatalf("same-origin status=%d want 204 body=%s", rec2.Code, rec2.Body.String())
	}
	if rec2.Header().Get("X-Authed") != "1" {
		t.Fatal("same-origin request did not reach authenticated handler")
	}
}
