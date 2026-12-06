package api_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/api/authentication"
	"github.com/gosaz-dev/gosaz/api/permissions"
	"github.com/gosaz-dev/gosaz/orm"
	gosazserver "github.com/gosaz-dev/gosaz/server"
)

type sessionMgr struct{ user interface{} }

func (m sessionMgr) GetUser(r *http.Request) (interface{}, error) {
	// For HTTP tests: authenticate only when X-Session-User header is "alice".
	if r.Header.Get("X-Session-User") == "alice" {
		return m.user, nil
	}
	if m.user != nil && r.Header.Get("X-Session-Direct") == "1" {
		return m.user, nil
	}
	return nil, nil
}

type basicUser struct {
	Username string
	Active   bool
}

func (u basicUser) IsAuthenticated() bool { return true }
func (u basicUser) IsActive() bool        { return u.Active }

// covers: F-api-003
func TestSessionAuthentication(t *testing.T) {
	// Direct check (kept): Authenticate returns user when session manager resolves one.
	sa := authentication.NewSessionAuthentication(sessionMgr{user: &basicUser{Username: "alice", Active: true}})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Session-Direct", "1")
	res, err := sa.Authenticate(req)
	if err != nil {
		t.Fatalf("authenticate err: %v", err)
	}
	if res == nil || res.User == nil {
		t.Fatalf("expected authenticated user, got %+v", res)
	}
	if sa.AuthenticateHeader(req) != "" {
		t.Fatalf("expected no WWW-Authenticate challenge")
	}

	// no session user => no auth, no error
	sa2 := authentication.NewSessionAuthentication(sessionMgr{user: nil})
	res2, err2 := sa2.Authenticate(req)
	if err2 != nil || res2 != nil {
		t.Fatalf("expected nil,nil got res=%+v err=%v", res2, err2)
	}

	// HTTP proof: session auth + IsAuthenticated over a real router.
	app := harness.New(t)
	alice, err := app.Identity.UserRepo.GetByUsername(context.Background(), harness.AliceUsername)
	if err != nil || alice == nil {
		t.Fatalf("get alice: %v", err)
	}
	mgr, err := orm.NewManagerWithDB[catalog.Category]("categories", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	vs := api.NewBaseViewSet(catalog.NewCategorySerializer, mgr, &catalog.Category{})
	vs.ReadOnly = true
	vs.Authentication = []authentication.Authentication{authentication.NewSessionAuthentication(sessionMgr{user: alice})}
	vs.Permissions = []permissions.Permission{permissions.NewIsAuthenticated()}
	router := api.NewRouter("/api/v1")
	router.Register("cats", vs)
	mux := gosazserver.NewRouter()
	router.RegisterRoutes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// valid session -> 200 with data
	resp, body := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/", nil, map[string]string{"X-Session-User": "alice"})
	requireStatus(t, resp, body, http.StatusOK)
	m := jsonMap(t, body)
	if _, ok := m["results"]; !ok {
		t.Fatalf("expected list results, got %s", string(body))
	}
	if got := resp.Header.Get("WWW-Authenticate"); got != "" {
		t.Fatalf("session auth must not set WWW-Authenticate, got %q", got)
	}

	// Missing session: Session auth is no-challenge, so unauthenticated requests must get 403
	// (docs-site/docs/api/permissions.md:29, gosaz module).
	resp2, body2 := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/", nil, nil)
	if resp2.StatusCode != http.StatusForbidden {
		t.Fatalf("missing-session status=%d want 403 (no challenge) body=%s", resp2.StatusCode, string(body2))
	}
	if got := resp2.Header.Get("WWW-Authenticate"); got != "" {
		t.Fatalf("missing session must not set WWW-Authenticate, got %q body=%s", got, string(body2))
	}
}

// covers: F-api-005
func TestBasicAuthentication(t *testing.T) {
	ba := authentication.NewBasicAuthentication(func(username, password string) (interface{}, error) {
		if username == "alice" && password == "secret" {
			return &basicUser{Username: username, Active: true}, nil
		}
		return nil, nil
	})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.SetBasicAuth("alice", "secret")
	res, err := ba.Authenticate(req)
	if err != nil {
		t.Fatalf("authenticate err: %v", err)
	}
	if res == nil || res.User == nil {
		t.Fatalf("expected authenticated user")
	}
	if ba.AuthenticateHeader(req) != `Basic realm="api"` {
		t.Fatalf("challenge=%q", ba.AuthenticateHeader(req))
	}

	// missing creds => nil,nil (not an error) and challenge is Basic realm="api"
	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	res2, err2 := ba.Authenticate(req2)
	if err2 != nil || res2 != nil {
		t.Fatalf("expected nil,nil got res=%+v err=%v", res2, err2)
	}

	// HTTP proof: Basic auth + IsAuthenticated over a real router.
	app := harness.New(t)
	alice, err := app.Identity.UserRepo.GetByUsername(context.Background(), harness.AliceUsername)
	if err != nil || alice == nil {
		t.Fatalf("get alice: %v", err)
	}
	baHTTP := authentication.NewBasicAuthentication(func(username, password string) (interface{}, error) {
		if username == "alice" && password == "secret" {
			return alice, nil
		}
		return nil, nil
	})
	mgr, err := orm.NewManagerWithDB[catalog.Category]("categories", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	vs := api.NewBaseViewSet(catalog.NewCategorySerializer, mgr, &catalog.Category{})
	vs.ReadOnly = true
	vs.Authentication = []authentication.Authentication{baHTTP}
	vs.Permissions = []permissions.Permission{permissions.NewIsAuthenticated()}
	router := api.NewRouter("/api/v1")
	router.Register("cats", vs)
	mux := gosazserver.NewRouter()
	router.RegisterRoutes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	// valid credentials -> 200 with data
	good := http.Header{"Authorization": []string{"Basic YWxpY2U6c2VjcmV0"}} // alice:secret
	resp, body := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/", nil, map[string]string{"Authorization": good.Get("Authorization")})
	requireStatus(t, resp, body, http.StatusOK)
	m := jsonMap(t, body)
	if _, ok := m["results"]; !ok {
		t.Fatalf("expected list results, got %s", string(body))
	}

	// missing credentials -> 401 with WWW-Authenticate
	resp2, body2 := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/", nil, nil)
	if resp2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing basic status=%d want 401 body=%s", resp2.StatusCode, string(body2))
	}
	if got := resp2.Header.Get("WWW-Authenticate"); got != `Basic realm="api"` {
		t.Fatalf("missing basic WWW-Authenticate=%q want %q body=%s", got, `Basic realm="api"`, string(body2))
	}

	// wrong credentials -> 401
	bad := http.Header{"Authorization": []string{"Basic YWxpY2U6d3Jvbmc="}} // alice:wrong
	resp3, body3 := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/", nil, map[string]string{"Authorization": bad.Get("Authorization")})
	if resp3.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong basic status=%d want 401 body=%s", resp3.StatusCode, string(body3))
	}
	if got := resp3.Header.Get("WWW-Authenticate"); got != `Basic realm="api"` {
		t.Fatalf("wrong basic WWW-Authenticate=%q want %q body=%s", got, `Basic realm="api"`, string(body3))
	}
}

// covers: F-api-035
func TestAllowAnyPermission(t *testing.T) {
	app := harness.New(t)
	mgr, err := orm.NewManagerWithDB[catalog.Category]("categories", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	vs := api.NewBaseViewSet(catalog.NewCategorySerializer, mgr, &catalog.Category{})
	vs.ReadOnly = true
	vs.Permissions = []permissions.Permission{permissions.NewAllowAny()}
	router := api.NewRouter("/api/v1")
	router.Register("cats", vs)
	mux := gosazserver.NewRouter()
	router.RegisterRoutes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	resp, body := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/", nil, nil)
	requireStatus(t, resp, body, http.StatusOK)
	m := jsonMap(t, body)
	if _, ok := m["results"]; !ok {
		t.Fatalf("expected results: %s", string(body))
	}

	token := app.Login(t, harness.AliceUsername, harness.AlicePassword)
	resp2, body2 := doRaw(t, srv.Client(), http.MethodGet, srv.URL+"/api/v1/cats/", nil, map[string]string{"Authorization": "Bearer " + token})
	requireStatus(t, resp2, body2, http.StatusOK)
	m2 := jsonMap(t, body2)
	if _, ok := m2["results"]; !ok {
		t.Fatalf("expected results: %s", string(body2))
	}
}
