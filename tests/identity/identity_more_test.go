package identity_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	gosazapi "github.com/gosaz-dev/gosaz/api/core"
	"github.com/gosaz-dev/gosaz/identity"
	"github.com/gosaz-dev/gosaz/identity/backends"
	"github.com/gosaz-dev/gosaz/identity/config"
	"github.com/gosaz-dev/gosaz/identity/models"
	"github.com/gosaz-dev/gosaz/identity/principal"
	"github.com/gosaz-dev/gosaz/identity/repository"
	"github.com/gosaz-dev/gosaz/identity/service"
)

type fakeBackend struct {
	name     string
	credType string
}

func (f fakeBackend) Authenticate(context.Context, map[string]string) (*models.User, error) {
	return nil, nil
}
func (f fakeBackend) GetUser(context.Context, string) (*models.User, error) { return nil, nil }
func (f fakeBackend) Name() string                                          { return f.name }
func (f fakeBackend) Supports(credentialType string) bool                   { return credentialType == f.credType }

type backendUser struct {
	ID          int64
	Username    string
	IsActive    bool
	IsLocked    bool
	IsStaff     bool
	IsSuperuser bool
}

func (u *backendUser) GetID() string          { return "svc-42" }
func (u *backendUser) GetDisplayName() string { return u.Username }

// covers: F-identity-003, F-identity-014
func TestPrincipalAdaptersAndContextPropagation(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()

	alice, err := app.Identity.UserRepo.GetByUsername(ctx, harness.AliceUsername)
	if err != nil {
		t.Fatalf("GetByUsername(alice): %v", err)
	}

	p, err := principal.FromUser(alice)
	if err != nil {
		t.Fatalf("FromUser(alice): %v", err)
	}
	if p.Kind != principal.KindUser || p.DisplayName == "" || p.ID == "" {
		t.Fatalf("unexpected principal from user: %+v", p)
	}
	if p.DisplayName != alice.GetDisplayName() {
		t.Fatalf("principal display name = %q, want %q", p.DisplayName, alice.GetDisplayName())
	}
	if p.AccountStateError() != nil {
		t.Fatalf("active user principal should have no account state error: %v", p.AccountStateError())
	}

	anon := principal.Anonymous()
	if anon.Kind != principal.KindAnonymous || anon.ID != "anonymous" || anon.DisplayName != "Anonymous" {
		t.Fatalf("unexpected anonymous principal: %+v", anon)
	}
	sys := principal.System("cli")
	if sys.Kind != principal.KindSystem || sys.ID != "cli" || sys.DisplayName != "cli" {
		t.Fatalf("unexpected system principal: %+v", sys)
	}

	// FromBackend adapts custom backend values.
	adapted, ok := principal.FromBackend(&backendUser{ID: 7, Username: "svc-user", IsActive: true, IsStaff: true})
	if !ok {
		t.Fatal("FromBackend should adapt supported active backend user")
	}
	if adapted.ID != "svc-42" || adapted.DisplayName != "svc-user" || adapted.Kind != principal.KindUser {
		t.Fatalf("unexpected adapted principal: %+v", adapted)
	}
	roles := strings.Join(adapted.Roles(), ",")
	if !strings.Contains(roles, "staff") {
		t.Fatalf("expected staff role, got %v", adapted.Roles())
	}
	if _, ok := principal.FromBackend(&backendUser{ID: 8, Username: "locked", IsActive: true, IsLocked: true}); ok {
		t.Fatal("FromBackend should reject locked backend user")
	}

	// Context propagation via WithPrincipal / PrincipalFromContext.
	ctx2 := principal.WithPrincipal(ctx, p)
	got, ok := principal.PrincipalFromContext(ctx2)
	if !ok || got.ID != p.ID || got.Kind != p.Kind {
		t.Fatalf("PrincipalFromContext round-trip mismatch: ok=%v got=%+v want=%+v", ok, got, p)
	}

	// api/core.WithUser adapts supported values into the request principal.
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	ctxWithUser := gosazapi.WithUser(r.Context(), alice)
	r = r.WithContext(ctxWithUser)
	got2, ok := principal.PrincipalFromContext(r.Context())
	if !ok || got2.DisplayName != alice.GetDisplayName() || got2.Kind != principal.KindUser {
		t.Fatalf("WithUser did not propagate principal: ok=%v got=%+v", ok, got2)
	}

	// Actor adapter exposes ID/Kind/permission check surface.
	actor := principal.Actor(sys)
	if actor.ID() != "cli" || actor.Kind() != string(principal.KindSystem) {
		t.Fatalf("Actor mismatch: id=%q kind=%q", actor.ID(), actor.Kind())
	}
	allowed, err := actor.HasPermission(ctx, "anything")
	if err != nil || allowed {
		t.Fatalf("system actor default permission = (%v,%v), want (false,nil)", allowed, err)
	}
}

// covers: F-identity-006
func TestBackendRegistryRegisterAndResolve(t *testing.T) {
	reg := backends.NewBackendRegistry()
	pw := fakeBackend{name: "password", credType: "password"}
	tok := fakeBackend{name: "token", credType: "token"}
	widget := fakeBackend{name: "widget", credType: "widget"}
	reg.Register(pw)
	reg.Register(tok)
	reg.Register(widget)

	got, err := reg.Get("password")
	if err != nil || got.Name() != "password" {
		t.Fatalf("Get(password) = (%v,%v)", got, err)
	}
	got, err = reg.Get("widget")
	if err != nil || got.Name() != "widget" {
		t.Fatalf("Get(widget) = (%v,%v)", got, err)
	}
	if _, err := reg.Get("missing"); err == nil {
		t.Fatal("Get(missing) should error")
	}

	byCred := reg.GetByCredentialType("widget")
	if len(byCred) != 1 || byCred[0].Name() != "widget" {
		names := make([]string, 0, len(byCred))
		for _, b := range byCred {
			names = append(names, b.Name())
		}
		t.Fatalf("GetByCredentialType(widget) = %v, want [widget]", names)
	}
	none := reg.GetByCredentialType("oauth")
	if len(none) != 0 {
		t.Fatalf("GetByCredentialType(oauth) = %d, want 0", len(none))
	}

	// The real app registry also resolves registered backends.
	app := harness.New(t)
	if _, err := app.Identity.BackendRegistry.Get("password"); err != nil {
		t.Fatalf("app registry missing password backend: %v", err)
	}
	if _, err := app.Identity.BackendRegistry.Get("token"); err != nil {
		t.Fatalf("app registry missing token backend: %v", err)
	}
}

// covers: F-identity-009
func TestStaffLoginAuthenticatorDeniesAndAllows(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()

	pwBackend, err := app.Identity.BackendRegistry.Get("password")
	if err != nil {
		t.Fatalf("get password backend: %v", err)
	}
	auth := backends.NewStaffLoginAuthenticator(pwBackend)

	// valid staff/superuser allowed
	username, err := auth.AuthenticateAdmin(ctx, harness.AdminUsername, harness.AdminPassword)
	if err != nil || username != harness.AdminUsername {
		t.Fatalf("admin login = (%q,%v), want (%q,nil)", username, err, harness.AdminUsername)
	}

	// invalid credentials denied
	_, err = auth.AuthenticateAdmin(ctx, harness.AdminUsername, "wrong-password")
	var denied *backends.AdminLoginDeniedError
	if !errors.As(err, &denied) || !errors.Is(err, backends.ErrAdminLoginDenied) {
		t.Fatalf("wrong password err = %T %v, want AdminLoginDeniedError wrapping ErrAdminLoginDenied", err, err)
	}

	// non-staff/non-superuser denied
	_, err = auth.AuthenticateAdmin(ctx, harness.AliceUsername, harness.AlicePassword)
	if !errors.As(err, &denied) || !errors.Is(err, backends.ErrAdminLoginDenied) {
		t.Fatalf("non-staff err = %T %v, want AdminLoginDeniedError", err, err)
	}

	// inactive account denied
	alice, err := app.Identity.UserRepo.GetByUsername(ctx, harness.AliceUsername)
	if err != nil {
		t.Fatalf("get alice: %v", err)
	}
	alice.IsStaff = true
	alice.IsActive = false
	if err := app.Identity.UserRepo.Update(ctx, alice); err != nil {
		t.Fatalf("update alice inactive: %v", err)
	}
	_, err = auth.AuthenticateAdmin(ctx, harness.AliceUsername, harness.AlicePassword)
	if !errors.As(err, &denied) || !errors.Is(err, backends.ErrAdminLoginDenied) {
		t.Fatalf("inactive staff err = %T %v, want AdminLoginDeniedError", err, err)
	}

	// locked account denied (use bob, make staff+locked)
	bob, err := app.Identity.UserRepo.GetByUsername(ctx, harness.BobUsername)
	if err != nil {
		t.Fatalf("get bob: %v", err)
	}
	bob.IsStaff = true
	bob.IsLocked = true
	if err := app.Identity.UserRepo.Update(ctx, bob); err != nil {
		t.Fatalf("update bob locked: %v", err)
	}
	_, err = auth.AuthenticateAdmin(ctx, harness.BobUsername, harness.BobPassword)
	if !errors.As(err, &denied) || !errors.Is(err, backends.ErrAdminLoginDenied) {
		t.Fatalf("locked staff err = %T %v, want AdminLoginDeniedError", err, err)
	}
}

type dummyUserMutations struct{ repository.UserRepository }

func (dummyUserMutations) SetLastLogin(context.Context, int64, time.Time) error      { return nil }
func (dummyUserMutations) UpdateFields(context.Context, int64, map[string]any) error { return nil }
func (dummyUserMutations) ChangePasswordIfCurrent(context.Context, int64, string, string, time.Time) error {
	return nil
}
func (dummyUserMutations) CommitPasswordReset(context.Context, int64, int64, string, time.Time) error {
	return nil
}
func (dummyUserMutations) CommitEmailVerification(context.Context, int64, int64, string, time.Time) error {
	return nil
}

type dummyUserEmailMutations struct{ repository.UserRepository }

func (dummyUserEmailMutations) UpdateEmailIfCurrent(context.Context, int64, string, map[string]any) error {
	return nil
}

type dummyAccountStateMutations struct{ repository.UserRepository }

func (dummyAccountStateMutations) SetAccountStateAndRevokeSessions(context.Context, int64, map[string]any) error {
	return nil
}

type dummyPasswordSessionMutations struct{ repository.UserRepository }

func (dummyPasswordSessionMutations) ChangePasswordAndRevokeOtherSessions(context.Context, int64, string, string, string, time.Time) error {
	return nil
}

type dummyTokenCommit struct{ repository.TokenRepository }

func (dummyTokenCommit) CommitPasswordReset(context.Context, repository.UserMutations, int64, int64, string, time.Time) error {
	return nil
}
func (dummyTokenCommit) CommitEmailVerification(context.Context, repository.UserMutations, int64, int64, string, time.Time) error {
	return nil
}

// covers: F-identity-013
func TestIdentityRepositoryMutationInterfaces(t *testing.T) {
	// The interfaces exist and custom repositories can implement them.
	var _ repository.UserMutations = dummyUserMutations{}
	var _ repository.UserEmailMutations = dummyUserEmailMutations{}
	var _ repository.AccountStateMutations = dummyAccountStateMutations{}
	var _ repository.PasswordSessionMutations = dummyPasswordSessionMutations{}
	var _ repository.TokenCommitRepository = dummyTokenCommit{}

	// The built-in SQL user repo implements the atomic user mutation interfaces.
	app := harness.New(t)
	if _, ok := app.Identity.UserRepo.(repository.UserMutations); !ok {
		t.Fatalf("UserRepo (%T) does not implement repository.UserMutations", app.Identity.UserRepo)
	}
	if _, ok := app.Identity.UserRepo.(repository.UserEmailMutations); !ok {
		t.Fatalf("UserRepo (%T) does not implement repository.UserEmailMutations", app.Identity.UserRepo)
	}
	if _, ok := app.Identity.UserRepo.(repository.AccountStateMutations); !ok {
		t.Fatalf("UserRepo (%T) does not implement repository.AccountStateMutations", app.Identity.UserRepo)
	}
	if _, ok := app.Identity.UserRepo.(repository.PasswordSessionMutations); !ok {
		t.Fatalf("UserRepo (%T) does not implement repository.PasswordSessionMutations", app.Identity.UserRepo)
	}
}

// covers: F-identity-016
func TestSetupIdentitySystemInitializesComponents(t *testing.T) {
	app := harness.New(t)
	if app.Identity == nil {
		t.Fatal("identity system is nil")
	}
	if app.Identity.UserRepo == nil || app.Identity.SessionRepo == nil || app.Identity.TokenRepo == nil || app.Identity.PermissionRepo == nil || app.Identity.GroupRepo == nil {
		t.Fatalf("repos not initialized: %+v", app.Identity)
	}
	if app.Identity.UserService == nil || app.Identity.AuthService == nil || app.Identity.PasswordService == nil || app.Identity.PermissionService == nil {
		t.Fatalf("services not initialized: %+v", app.Identity)
	}
	if app.Identity.BackendRegistry == nil || app.Identity.Config == nil {
		t.Fatalf("backend registry/config not initialized: %+v", app.Identity)
	}
	if _, err := app.Identity.BackendRegistry.Get("password"); err != nil {
		t.Fatalf("password backend missing: %v", err)
	}
	if _, err := app.Identity.BackendRegistry.Get("token"); err != nil {
		t.Fatalf("token backend missing: %v", err)
	}

	// A fresh SetupIdentitySystem call also initializes the system.
	sys, err := identity.SetupIdentitySystem(app.DB, nil)
	if err != nil {
		t.Fatalf("SetupIdentitySystem: %v", err)
	}
	if sys.UserRepo == nil || sys.SessionRepo == nil || sys.TokenRepo == nil || sys.PermissionRepo == nil || sys.GroupRepo == nil {
		t.Fatal("SetupIdentitySystem returned nil repos")
	}
	if sys.UserService == nil || sys.AuthService == nil || sys.PasswordService == nil || sys.PermissionService == nil {
		t.Fatal("SetupIdentitySystem returned nil services")
	}
	if sys.BackendRegistry == nil || sys.Config == nil {
		t.Fatal("SetupIdentitySystem returned nil registry/config")
	}
}

// covers: F-identity-026
func TestPasswordServiceEnforcesConfiguredPolicy(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()

	strict := config.PasswordPolicy{
		MinLength:        12,
		RequireUppercase: true,
		RequireLowercase: true,
		RequireNumbers:   true,
		RequireSymbols:   true,
	}
	svc := service.NewPasswordService(app.Identity.UserRepo, app.Identity.TokenRepo, strict)
	alice, err := app.Identity.UserRepo.GetByUsername(ctx, harness.AliceUsername)
	if err != nil {
		t.Fatalf("get alice: %v", err)
	}

	for _, bad := range []string{"short1A!", "nouppercase123!", "NOLOWERCASE123!", "NoNumbers!!!!", "NoSymbols1234A"} {
		if err := svc.ValidatePassword(bad, alice); err == nil {
			t.Fatalf("ValidatePassword(%q) should fail under strict policy", bad)
		}
	}
	good := "GoodPass123!x"
	if err := svc.ValidatePassword(good, alice); err != nil {
		t.Fatalf("ValidatePassword(%q) unexpected error: %v", good, err)
	}

	// Too-long passwords are rejected by policy validation as well.
	tooLong := strings.Repeat("A", 73) + "a1!"
	if err := svc.ValidatePassword(tooLong, alice); err == nil {
		t.Fatal("ValidatePassword(>72 bytes) should fail")
	}
}

// covers: F-identity-029, F-identity-030
func TestPasswordHashingCostAndLength(t *testing.T) {
	if identity.DefaultCost != 10 {
		t.Fatalf("DefaultCost=%d, want 10", identity.DefaultCost)
	}
	if identity.MaxPasswordBytes != 72 {
		t.Fatalf("MaxPasswordBytes=%d, want 72", identity.MaxPasswordBytes)
	}

	hash, err := identity.HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(hash, "$2") {
		t.Fatalf("hash prefix = %q, want bcrypt ($2*)", hash[:4])
	}
	if !identity.CheckPassword("correct horse battery staple", hash) {
		t.Fatal("CheckPassword rejected correct password")
	}
	if identity.CheckPassword("wrong-password", hash) {
		t.Fatal("CheckPassword accepted wrong password")
	}

	hash2, err := identity.HashPasswordWithCost("another-password", 10)
	if err != nil {
		t.Fatalf("HashPasswordWithCost: %v", err)
	}
	if !identity.CheckPassword("another-password", hash2) {
		t.Fatal("HashPasswordWithCost hash did not verify")
	}

	tooLong := strings.Repeat("a", 73)
	_, err = identity.HashPassword(tooLong)
	if !errors.Is(err, identity.ErrPasswordTooLong) {
		t.Fatalf("HashPassword(>72 bytes) err=%v, want ErrPasswordTooLong", err)
	}
	if identity.CheckPassword(tooLong, hash) {
		t.Fatal("CheckPassword should reject >72 byte password")
	}
}

// covers: F-identity-001
func TestEmailChangeClearsVerificationAndChecksCanonicalAddress(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()

	created, err := app.Identity.UserService.CreateUser(ctx, &service.CreateUserRequest{
		Username: "verifyme",
		Email:    "verifyme@example.com",
		Password: "VerifyMe123!pass",
		IsActive: true,
	})
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	// Create a verification token for the original email and verify it.
	tok, err := app.Identity.UserService.CreateEmailVerificationToken(ctx, created.ID, created.Email)
	if err != nil {
		t.Fatalf("CreateEmailVerificationToken: %v", err)
	}
	if tok == nil || tok.Token == "" {
		t.Fatalf("expected verification token, got %+v", tok)
	}
	if err := app.Identity.UserService.VerifyEmail(ctx, tok.Token); err != nil {
		t.Fatalf("VerifyEmail(original): %v", err)
	}
	verified, err := app.Identity.UserRepo.GetByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetByID after verify: %v", err)
	}
	if !verified.EmailVerified || verified.EmailVerifiedAt == nil {
		t.Fatalf("expected verified user after VerifyEmail, got verified=%v at=%v", verified.EmailVerified, verified.EmailVerifiedAt)
	}

	// Issue another token for the old address, then change email.
	oldToken, err := app.Identity.UserService.CreateEmailVerificationToken(ctx, created.ID, verified.Email)
	if err != nil {
		t.Fatalf("CreateEmailVerificationToken(old): %v", err)
	}
	newEmail := "new-canonical@example.com"
	updated, err := app.Identity.UserService.UpdateUser(ctx, created.ID, &service.UpdateUserRequest{Email: &newEmail})
	if err != nil {
		t.Fatalf("UpdateUser(email change): %v", err)
	}
	if updated.Email != newEmail {
		t.Fatalf("updated email = %q, want %q", updated.Email, newEmail)
	}
	if updated.EmailVerified || updated.EmailVerifiedAt != nil {
		t.Fatalf("email change must clear verification: verified=%v at=%v", updated.EmailVerified, updated.EmailVerifiedAt)
	}
	stored, err := app.Identity.UserRepo.GetByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetByID after email change: %v", err)
	}
	if stored.EmailVerified || stored.EmailVerifiedAt != nil {
		t.Fatalf("stored user still verified after email change: verified=%v at=%v", stored.EmailVerified, stored.EmailVerifiedAt)
	}

	// Proof token for the previous address must not verify the new canonical address.
	err = app.Identity.UserService.VerifyEmail(ctx, oldToken.Token)
	if err == nil {
		t.Fatal("VerifyEmail with old-address token should fail after email change")
	}
	if !errors.Is(err, service.ErrInvalidToken) {
		t.Fatalf("VerifyEmail(old token) err=%v, want ErrInvalidToken", err)
	}
	stored2, err := app.Identity.UserRepo.GetByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetByID after rejected verify: %v", err)
	}
	if stored2.EmailVerified {
		t.Fatal("user became verified from old-address token")
	}

	// A token for the current canonical address verifies successfully.
	newTok, err := app.Identity.UserService.CreateEmailVerificationToken(ctx, created.ID, newEmail)
	if err != nil {
		t.Fatalf("CreateEmailVerificationToken(new): %v", err)
	}
	if err := app.Identity.UserService.VerifyEmail(ctx, newTok.Token); err != nil {
		t.Fatalf("VerifyEmail(new canonical): %v", err)
	}
	final, err := app.Identity.UserRepo.GetByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetByID final: %v", err)
	}
	if !final.EmailVerified || final.Email != newEmail {
		t.Fatalf("expected verified canonical email, got email=%q verified=%v", final.Email, final.EmailVerified)
	}
}

// covers: F-identity-024, F-identity-027
func TestIdentityMigrateAndCheckMigrated(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()

	// Migrations were applied by bootstrap; CheckMigrated must pass.
	if err := identity.CheckMigrated(ctx, app.DB); err != nil {
		t.Fatalf("CheckMigrated: %v", err)
	}

	// Version reports an applied version and not dirty.
	version, dirty, err := identity.Version(ctx, app.DB)
	if err != nil {
		t.Fatalf("Version: %v", err)
	}
	if dirty {
		t.Fatalf("identity migration ledger is dirty at version %d", version)
	}
	latest, err := identity.LatestVersion(app.DB.Driver)
	if err != nil {
		t.Fatalf("LatestVersion: %v", err)
	}
	if version != latest || version == 0 {
		t.Fatalf("applied version=%d latest=%d, want equal and non-zero", version, latest)
	}

	// The ledger table is the dedicated identity migrations table.
	var name string
	query := "SELECT name FROM sqlite_master WHERE type='table' AND name='gosaz_identity_migrations'"
	if app.DB.Driver == "postgres" {
		query = "SELECT table_name FROM information_schema.tables WHERE table_name='gosaz_identity_migrations'"
	}
	if err := app.DB.QueryRowContext(ctx, query).Scan(&name); err != nil {
		t.Fatalf("gosaz_identity_migrations table not found: %v", err)
	}
	if name != "gosaz_identity_migrations" {
		t.Fatalf("ledger table = %q, want gosaz_identity_migrations", name)
	}

	// Migrate is idempotent (no error, row count unchanged).
	var rowCountBefore int
	if err := app.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM gosaz_identity_migrations").Scan(&rowCountBefore); err != nil {
		t.Fatalf("count identity migrations before re-migrate: %v", err)
	}
	if err := identity.Migrate(ctx, app.DB); err != nil {
		t.Fatalf("second identity.Migrate: %v", err)
	}
	var rowCountAfter int
	if err := app.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM gosaz_identity_migrations").Scan(&rowCountAfter); err != nil {
		t.Fatalf("count identity migrations after re-migrate: %v", err)
	}
	if rowCountAfter != rowCountBefore {
		t.Fatalf("identity migration row count changed after re-migrate: before=%d after=%d", rowCountBefore, rowCountAfter)
	}
	version2, dirty2, err := identity.Version(ctx, app.DB)
	if err != nil {
		t.Fatalf("Version after re-migrate: %v", err)
	}
	if dirty2 || version2 != version {
		t.Fatalf("version after re-migrate = (%d, dirty=%v), want (%d, false)", version2, dirty2, version)
	}
	if err := identity.CheckMigrated(ctx, app.DB); err != nil {
		t.Fatalf("CheckMigrated after re-migrate: %v", err)
	}

	// SetupIdentitySystem works on a migrated DB (prerequisite satisfied).
	sys, err := identity.SetupIdentitySystem(app.DB, nil)
	if err != nil {
		t.Fatalf("SetupIdentitySystem after migrate: %v", err)
	}
	if sys == nil || sys.UserRepo == nil {
		t.Fatal("SetupIdentitySystem returned incomplete system")
	}
}
