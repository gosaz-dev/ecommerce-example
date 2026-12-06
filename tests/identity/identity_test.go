package identity_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/identity"
	"github.com/gosaz-dev/gosaz/identity/models"
	"github.com/gosaz-dev/gosaz/identity/principal"
	"github.com/gosaz-dev/gosaz/identity/repository"
	"github.com/gosaz-dev/gosaz/identity/service"
)

type userJSON struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Email    string `json:"email"`
	IsActive *bool  `json:"is_active"`
	IsLocked *bool  `json:"is_locked"`
}

// problemJSON is the RFC 7807 envelope shared by identity error responses.
// request_id and meta are per-request and intentionally excluded.
type problemJSON struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Code   string `json:"code"`
	Status int    `json:"status"`
}

func requireStatus(t *testing.T, resp *http.Response, body []byte, want int) {
	t.Helper()
	if resp.StatusCode != want {
		t.Fatalf("%s %s status = %d, want %d (body=%s)",
			resp.Request.Method, resp.Request.URL.Path, resp.StatusCode, want, string(body))
	}
}

// requireStatusIn accepts any of the listed statuses. It is used where the
// documentation promises a rejection but not a specific HTTP status.
func requireStatusIn(t *testing.T, resp *http.Response, body []byte, want ...int) {
	t.Helper()
	for _, status := range want {
		if resp.StatusCode == status {
			return
		}
	}
	t.Fatalf("%s %s status = %d, want one of %v (body=%s)",
		resp.Request.Method, resp.Request.URL.Path, resp.StatusCode, want, string(body))
}

func decodeJSON[T any](t *testing.T, body []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(body, &v); err != nil {
		t.Fatalf("decode JSON response: %v (body=%s)", err, string(body))
	}
	return v
}

func userPath(id int64) string {
	return "/api/users/" + strconv.FormatInt(id, 10)
}

func userID(t *testing.T, app *harness.App, username string) int64 {
	t.Helper()
	user, err := app.Identity.UserRepo.GetByUsername(context.Background(), username)
	if err != nil {
		t.Fatalf("look up user %q: %v", username, err)
	}
	return user.ID
}

func login(t *testing.T, app *harness.App, username, password string) (*http.Response, []byte) {
	t.Helper()
	return app.DoJSON(t, http.MethodPost, "/api/auth/login", "", map[string]string{
		"username": username,
		"password": password,
	}, nil)
}

func fetchMe(t *testing.T, app *harness.App, token string) (*http.Response, []byte) {
	t.Helper()
	return app.DoJSON(t, http.MethodGet, "/api/auth/me", token, nil, nil)
}

// covers: F-identity-023, F-identity-019
func TestLoginLogoutMeOverHTTP(t *testing.T) {
	app := harness.New(t)

	token := app.Login(t, harness.AliceUsername, harness.AlicePassword)

	resp, body := fetchMe(t, app, token)
	requireStatus(t, resp, body, http.StatusOK)
	me := decodeJSON[userJSON](t, body)
	if me.Username != harness.AliceUsername {
		t.Fatalf("/api/auth/me username = %q, want %q (body=%s)", me.Username, harness.AliceUsername, string(body))
	}

	// An unknown user and a known user with the wrong password must be
	// indistinguishable: same status and same body.
	badPasswordResp, badPasswordBody := login(t, app, harness.AliceUsername, "definitely-not-the-password")
	unknownUserResp, unknownUserBody := login(t, app, "no-such-user", "definitely-not-the-password")
	requireStatus(t, badPasswordResp, badPasswordBody, http.StatusUnauthorized)
	requireStatus(t, unknownUserResp, unknownUserBody, http.StatusUnauthorized)
	badProblem := decodeJSON[problemJSON](t, badPasswordBody)
	unknownProblem := decodeJSON[problemJSON](t, unknownUserBody)
	if badProblem != unknownProblem {
		t.Fatalf("login responses differ between a known and an unknown user:\nknown:   %+v\nunknown: %+v",
			badProblem, unknownProblem)
	}

	// Logout revokes the caller's session, so the bearer token stops working.
	resp, body = app.DoJSON(t, http.MethodPost, "/api/auth/logout", token, map[string]string{"session_key": token}, nil)
	requireStatus(t, resp, body, http.StatusNoContent)

	resp, body = fetchMe(t, app, token)
	requireStatus(t, resp, body, http.StatusUnauthorized)
}

// covers: F-identity-019, F-identity-015
func TestLogoutRejectsOtherUsersSession(t *testing.T) {
	app := harness.New(t)

	aliceToken := app.Login(t, harness.AliceUsername, harness.AlicePassword)
	bobToken := app.Login(t, harness.BobUsername, harness.BobPassword)

	// Bob is authenticated but submits Alice's session key in the logout body.
	resp, body := app.DoJSON(t, http.MethodPost, "/api/auth/logout", bobToken, map[string]string{
		"session_key": aliceToken,
	}, nil)
	requireStatus(t, resp, body, http.StatusForbidden)

	// Alice's session must still be valid.
	resp, body = fetchMe(t, app, aliceToken)
	requireStatus(t, resp, body, http.StatusOK)
	if me := decodeJSON[userJSON](t, body); me.Username != harness.AliceUsername {
		t.Fatalf("/api/auth/me username = %q, want %q", me.Username, harness.AliceUsername)
	}

	// Bob can still log out his own session.
	resp, body = app.DoJSON(t, http.MethodPost, "/api/auth/logout", bobToken, map[string]string{
		"session_key": bobToken,
	}, nil)
	requireStatus(t, resp, body, http.StatusNoContent)

	resp, body = fetchMe(t, app, bobToken)
	requireStatus(t, resp, body, http.StatusUnauthorized)
}

// covers: F-identity-015, F-identity-018
func TestUserAPIEnforcesRoleHierarchy(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()

	aliceID := userID(t, app, harness.AliceUsername)
	bobID := userID(t, app, harness.BobUsername)

	aliceToken := app.Login(t, harness.AliceUsername, harness.AlicePassword)
	managerToken := app.Login(t, harness.ManagerUsername, harness.ManagerPassword)
	adminToken := app.Login(t, harness.AdminUsername, harness.AdminPassword)

	// A customer cannot list users.
	resp, body := app.DoJSON(t, http.MethodGet, "/api/users/", aliceToken, nil, nil)
	requireStatus(t, resp, body, http.StatusForbidden)

	// Staff (manager) and superuser (admin) can list.
	for _, tc := range []struct {
		name  string
		token string
	}{
		{"manager", managerToken},
		{"admin", adminToken},
	} {
		resp, body = app.DoJSON(t, http.MethodGet, "/api/users/", tc.token, nil, nil)
		requireStatus(t, resp, body, http.StatusOK)
		page := decodeJSON[struct {
			Count int `json:"count"`
		}](t, body)
		if page.Count < 4 {
			t.Fatalf("%s list count = %d, want at least the 4 seeded users", tc.name, page.Count)
		}
	}

	// A customer can read only their own record.
	resp, body = app.DoJSON(t, http.MethodGet, userPath(aliceID), aliceToken, nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	resp, body = app.DoJSON(t, http.MethodGet, userPath(bobID), aliceToken, nil, nil)
	requireStatus(t, resp, body, http.StatusForbidden)

	// Staff can read other users but cannot create or delete them.
	resp, body = app.DoJSON(t, http.MethodGet, userPath(aliceID), managerToken, nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	resp, body = app.DoJSON(t, http.MethodPost, "/api/users/", managerToken, map[string]any{
		"username": "created-by-manager",
		"email":    "created-by-manager@example.com",
		"password": "ManagerCreated123!",
	}, nil)
	requireStatus(t, resp, body, http.StatusForbidden)
	resp, body = app.DoJSON(t, http.MethodDelete, userPath(bobID), managerToken, nil, nil)
	requireStatus(t, resp, body, http.StatusForbidden)

	// Setting status flags requires a superuser and is rejected before saving,
	// both for another user (manager) and for the caller's own record (alice).
	resp, body = app.DoJSON(t, http.MethodPut, userPath(aliceID), managerToken, map[string]any{"is_active": false}, nil)
	requireStatus(t, resp, body, http.StatusForbidden)
	resp, body = app.DoJSON(t, http.MethodPut, userPath(aliceID), aliceToken, map[string]any{"is_active": false}, nil)
	requireStatus(t, resp, body, http.StatusForbidden)

	stored, err := app.Identity.UserRepo.GetByID(ctx, aliceID)
	if err != nil {
		t.Fatalf("reload alice: %v", err)
	}
	if !stored.IsActive {
		t.Fatal("alice was deactivated by a forbidden PUT; the update was saved before authorization failed")
	}
	if stored.IsLocked {
		t.Fatal("alice was locked by a forbidden PUT")
	}

	// A superuser can set the same flag.
	resp, body = app.DoJSON(t, http.MethodPut, userPath(bobID), adminToken, map[string]any{"is_locked": true}, nil)
	requireStatus(t, resp, body, http.StatusOK)
	locked := decodeJSON[userJSON](t, body)
	if locked.IsLocked == nil || !*locked.IsLocked {
		t.Fatalf("admin lock response is_locked = %v, want true (body=%s)", locked.IsLocked, string(body))
	}
}

// covers: F-identity-010, F-identity-011
func TestInactiveAndLockedAccountsCannotAuthenticate(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()

	bobID := userID(t, app, harness.BobUsername)
	bobToken := app.Login(t, harness.BobUsername, harness.BobPassword)

	stateService, ok := app.Identity.UserService.(service.AccountStateService)
	if !ok {
		t.Fatalf("UserService %T does not expose DeactivateUser/LockUser", app.Identity.UserService)
	}

	// Deactivation refuses password login and destroys existing sessions.
	if err := stateService.DeactivateUser(ctx, bobID); err != nil {
		t.Fatalf("DeactivateUser: %v", err)
	}

	resp, body := login(t, app, harness.BobUsername, harness.BobPassword)
	if resp.StatusCode == http.StatusOK {
		t.Fatalf("inactive bob logged in successfully (body=%s)", string(body))
	}
	requireStatusIn(t, resp, body, http.StatusUnauthorized, http.StatusForbidden)

	resp, body = fetchMe(t, app, bobToken)
	requireStatus(t, resp, body, http.StatusUnauthorized)
	if _, err := app.Identity.AuthService.GetSession(ctx, bobToken); err == nil {
		t.Fatal("GetSession accepted a session belonging to a deactivated user")
	}
	if _, err := app.Identity.AuthService.RefreshSession(ctx, bobToken); err == nil {
		t.Fatal("RefreshSession accepted a session belonging to a deactivated user")
	}
	sessions, err := app.Identity.SessionRepo.GetByUserID(ctx, bobID)
	if err != nil {
		t.Fatalf("list bob sessions: %v", err)
	}
	if len(sessions) != 0 {
		t.Fatalf("deactivation left %d sessions for bob, want 0", len(sessions))
	}

	// Reactivate so the lockout half starts from a usable account.
	active := true
	if _, err := app.Identity.UserService.UpdateUser(ctx, bobID, &service.UpdateUserRequest{IsActive: &active}); err != nil {
		t.Fatalf("reactivate bob: %v", err)
	}
	bobToken = app.Login(t, harness.BobUsername, harness.BobPassword)

	if err := stateService.LockUser(ctx, bobID, "behaviour test"); err != nil {
		t.Fatalf("LockUser: %v", err)
	}
	resp, body = login(t, app, harness.BobUsername, harness.BobPassword)
	if resp.StatusCode == http.StatusOK {
		t.Fatalf("locked bob logged in successfully (body=%s)", string(body))
	}
	requireStatusIn(t, resp, body, http.StatusUnauthorized, http.StatusForbidden)

	resp, body = fetchMe(t, app, bobToken)
	requireStatus(t, resp, body, http.StatusUnauthorized)
	sessions, err = app.Identity.SessionRepo.GetByUserID(ctx, bobID)
	if err != nil {
		t.Fatalf("list bob sessions after lock: %v", err)
	}
	if len(sessions) != 0 {
		t.Fatalf("lockout left %d sessions for bob, want 0", len(sessions))
	}

	stored, err := app.Identity.UserRepo.GetByID(ctx, bobID)
	if err != nil {
		t.Fatalf("reload bob: %v", err)
	}
	if !stored.IsLocked {
		t.Fatal("bob is not locked after LockUser")
	}
}

// covers: F-identity-012, F-identity-021
func TestPasswordChangeRevokesSessions(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()

	aliceID := userID(t, app, harness.AliceUsername)
	oldToken := app.Login(t, harness.AliceUsername, harness.AlicePassword)

	const newPassword = "Changed12345!"
	if err := app.Identity.PasswordService.ChangePassword(ctx, aliceID, &service.ChangePasswordRequest{
		CurrentPassword: harness.AlicePassword,
		NewPassword:     newPassword,
	}); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}

	// Empty CurrentSessionKey revokes every session, including the caller's.
	resp, body := fetchMe(t, app, oldToken)
	requireStatus(t, resp, body, http.StatusUnauthorized)
	sessions, err := app.Identity.SessionRepo.GetByUserID(ctx, aliceID)
	if err != nil {
		t.Fatalf("list alice sessions: %v", err)
	}
	if len(sessions) != 0 {
		t.Fatalf("password change left %d sessions for alice, want 0", len(sessions))
	}

	resp, body = login(t, app, harness.AliceUsername, harness.AlicePassword)
	requireStatus(t, resp, body, http.StatusUnauthorized)

	newToken := app.Login(t, harness.AliceUsername, newPassword)
	resp, body = fetchMe(t, app, newToken)
	requireStatus(t, resp, body, http.StatusOK)

	// The catalog says HashPassword guards against re-hashing an existing
	// bcrypt hash, but the documented behaviour is the opposite: it always
	// hashes its input and IsHashed exists only to inspect stored values
	// (docs-site/docs/server/security.md:62). Assert what the docs describe.
	t.Run("HashPassword always hashes input", func(t *testing.T) {
		stored, err := identity.HashPassword("s3cr3t-password")
		if err != nil {
			t.Fatalf("HashPassword: %v", err)
		}
		if !identity.IsHashed(stored) {
			t.Fatalf("HashPassword produced %q, which IsHashed does not recognise", stored)
		}
		rehashed, err := identity.HashPassword(stored)
		if err != nil {
			t.Fatalf("HashPassword(stored hash): %v", err)
		}
		if rehashed == stored {
			t.Fatal("HashPassword returned the stored bcrypt hash unchanged")
		}
		if !identity.CheckPassword(stored, rehashed) {
			t.Fatal("HashPassword did not hash the full bcrypt string it was given")
		}
		if identity.CheckPassword("s3cr3t-password", rehashed) {
			t.Fatal("HashPassword treated an existing hash as the original plaintext password")
		}
	})
}

// covers: F-identity-017
func TestPasswordResetRequiresNotifier(t *testing.T) {
	app := harness.New(t)

	err := app.Identity.PasswordService.RequestPasswordReset(context.Background(), harness.AliceEmail)
	if !errors.Is(err, service.ErrResetNotifierNotConfigured) {
		t.Fatalf("RequestPasswordReset error = %v, want service.ErrResetNotifierNotConfigured", err)
	}
}

// covers: F-identity-007, F-identity-008, F-identity-022
func TestBackendRegistryAuthenticatesAndFindsUser(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()
	registry := app.Identity.BackendRegistry

	passwordBackend, err := registry.Get("password")
	if err != nil {
		t.Fatalf("registry.Get(password): %v", err)
	}
	tokenBackend, err := registry.Get("token")
	if err != nil {
		t.Fatalf("registry.Get(token): %v", err)
	}
	if passwordBackend.Name() != "password" || tokenBackend.Name() != "token" {
		t.Fatalf("registered backends = %q, %q; want password, token", passwordBackend.Name(), tokenBackend.Name())
	}
	if !passwordBackend.Supports("password") || passwordBackend.Supports("token") {
		t.Fatalf("password backend credential support is wrong")
	}
	passwordBackends := registry.GetByCredentialType("password")
	if len(passwordBackends) != 1 || passwordBackends[0].Name() != "password" {
		t.Fatalf("GetByCredentialType(password) = %v, want exactly the password backend", passwordBackends)
	}

	user, err := registry.Authenticate(ctx, map[string]string{
		"username": harness.AliceUsername,
		"password": harness.AlicePassword,
	})
	if err != nil {
		t.Fatalf("registry.Authenticate: %v", err)
	}
	if user.Username != harness.AliceUsername {
		t.Fatalf("authenticated user = %q, want %q", user.Username, harness.AliceUsername)
	}

	if _, err := registry.Authenticate(ctx, map[string]string{
		"username": harness.AliceUsername,
		"password": "wrong-password",
	}); err == nil {
		t.Fatal("registry.Authenticate accepted a wrong password")
	}

	// GetUser resolves users from the token backend by session key and reports
	// ErrUserNotFound when no backend recognises the identifier.
	token := app.Login(t, harness.AliceUsername, harness.AlicePassword)
	found, err := registry.GetUser(ctx, token)
	if err != nil {
		t.Fatalf("registry.GetUser(session key): %v", err)
	}
	if found.ID != user.ID {
		t.Fatalf("registry.GetUser returned user id %d, want %d", found.ID, user.ID)
	}

	if _, err := registry.GetUser(ctx, "not-a-session-key"); !errors.Is(err, repository.ErrUserNotFound) {
		t.Fatalf("registry.GetUser(unknown identifier) error = %v, want repository.ErrUserNotFound", err)
	}
}

// covers: F-identity-004, F-identity-005
func TestPrincipalAdapters(t *testing.T) {
	inactive := &models.User{ID: 7, Username: "inactive", IsActive: false}
	if _, err := principal.FromUser(inactive); !errors.Is(err, models.ErrUserInactive) {
		t.Fatalf("FromUser(inactive) error = %v, want models.ErrUserInactive", err)
	}

	locked := &models.User{ID: 8, Username: "locked", IsActive: true, IsLocked: true}
	if _, err := principal.FromUser(locked); !errors.Is(err, models.ErrUserLocked) {
		t.Fatalf("FromUser(locked) error = %v, want models.ErrUserLocked", err)
	}

	if _, ok := principal.FromBackend(inactive); ok {
		t.Fatal("FromBackend accepted an inactive user")
	}
	if _, ok := principal.FromBackend(locked); ok {
		t.Fatal("FromBackend accepted a locked user")
	}

	active := &models.User{ID: 9, Username: "staffer", IsActive: true, IsStaff: true}
	adapted, err := principal.FromUser(active)
	if err != nil {
		t.Fatalf("FromUser(active): %v", err)
	}
	if adapted.Kind != principal.KindUser || adapted.ID != "9" {
		t.Fatalf("FromUser(active) = %+v, want user principal with ID 9", adapted)
	}
	if roles := adapted.Roles(); len(roles) != 1 || roles[0] != "staff" {
		t.Fatalf("FromUser(active) roles = %v, want [staff]", roles)
	}

	for _, tc := range []struct {
		name string
		p    principal.Principal
	}{
		{"empty ID", principal.Principal{Kind: principal.KindUser}},
		{"empty kind", principal.Principal{ID: "9"}},
		{"empty principal", principal.Principal{}},
	} {
		ctx := principal.WithPrincipal(context.Background(), tc.p)
		got, ok := principal.PrincipalFromContext(ctx)
		if !ok {
			t.Fatalf("%s: PrincipalFromContext reported no principal", tc.name)
		}
		if got.Kind != principal.KindAnonymous || got.ID != "anonymous" {
			t.Fatalf("%s: WithPrincipal stored %+v, want Anonymous()", tc.name, got)
		}
	}
}

// covers: F-identity-002
func TestIdentityTimestampsAreUTC(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()

	token := app.Login(t, harness.AliceUsername, harness.AlicePassword)

	session, err := app.Identity.SessionRepo.GetByKey(ctx, token)
	if err != nil {
		t.Fatalf("SessionRepo.GetByKey: %v", err)
	}
	requireUTC(t, "user_sessions.created_at (repository)", session.CreatedAt)
	requireUTC(t, "user_sessions.last_activity (repository)", session.LastActivity)

	var sessionCreatedAt time.Time
	if err := app.DB.QueryRowContext(ctx,
		"SELECT created_at FROM user_sessions WHERE session_key = $1", token,
	).Scan(&sessionCreatedAt); err != nil {
		t.Fatalf("read user_sessions.created_at: %v", err)
	}
	requireUTC(t, "user_sessions.created_at (raw SQL)", sessionCreatedAt)

	user, err := app.Identity.UserRepo.GetByUsername(ctx, harness.AliceUsername)
	if err != nil {
		t.Fatalf("UserRepo.GetByUsername: %v", err)
	}
	if user.LastLogin == nil {
		t.Fatal("login did not store last_login")
	}
	requireUTC(t, "users.last_login (repository)", *user.LastLogin)

	var lastLogin time.Time
	if err := app.DB.QueryRowContext(ctx,
		"SELECT last_login FROM users WHERE username = $1", harness.AliceUsername,
	).Scan(&lastLogin); err != nil {
		t.Fatalf("read users.last_login: %v", err)
	}
	requireUTC(t, "users.last_login (raw SQL)", lastLogin)
}

// requireUTC asserts that ts is a recent instant expressed in UTC. Databases
// may return a fixed +00:00 zone rather than the time.UTC pointer, so the
// meaningful check is a zero zone offset.
func requireUTC(t *testing.T, name string, ts time.Time) {
	t.Helper()
	if ts.IsZero() {
		t.Fatalf("%s is the zero time, want a persisted UTC instant", name)
	}
	if _, offset := ts.Zone(); offset != 0 {
		t.Fatalf("%s = %s (zone offset %ds), want UTC", name, ts.Format(time.RFC3339Nano), offset)
	}
	if delta := time.Since(ts); delta < -time.Minute || delta > 10*time.Minute {
		t.Fatalf("%s = %s is not a recent login timestamp (delta %s)", name, ts.Format(time.RFC3339Nano), delta)
	}
}
