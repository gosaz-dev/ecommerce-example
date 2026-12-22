package commerce

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gosaz-dev/ecommerce-example/app/operations"
	"github.com/gosaz-dev/gosaz/api/authentication"
	"github.com/gosaz-dev/gosaz/identity"
	"github.com/gosaz-dev/gosaz/identity/principal"
	"github.com/gosaz-dev/gosaz/server"
)

// IdentityAuthenticator bridges Gosaz's identity session store into api/authentication
// for both Bearer/Token Authorization headers and CSRF-checked session_key cookies.
type IdentityAuthenticator struct {
	idSys *identity.IdentitySystem
}

// NewIdentityAuthenticator returns an api/authentication.Authentication backed by idSys.
func NewIdentityAuthenticator(idSys *identity.IdentitySystem) *IdentityAuthenticator {
	return &IdentityAuthenticator{idSys: idSys}
}

func (a *IdentityAuthenticator) Authenticate(r *http.Request) (*authentication.AuthResult, error) {
	if a.idSys == nil {
		return nil, nil
	}

	if u, ok := authentication.GetUserFromRequest(r); ok && u != nil {
		return &authentication.AuthResult{User: u, Auth: "context"}, nil
	}

	var token string
	fromHeader := false
	if hdr := strings.TrimSpace(r.Header.Get("Authorization")); hdr != "" {
		parts := strings.Fields(hdr)
		if len(parts) == 2 && (strings.EqualFold(parts[0], "Bearer") || strings.EqualFold(parts[0], "Token")) {
			token = parts[1]
			fromHeader = true
		} else {
			return nil, authentication.ErrInvalidToken
		}
	}

	if token == "" {
		if c, err := r.Cookie("session_key"); err == nil && c.Value != "" {
			if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions || server.CSRFChecked(r) {
				token = c.Value
			}
		}
	}

	if token == "" {
		return nil, nil
	}

	sess, err := a.idSys.SessionRepo.GetByKey(r.Context(), token)
	if err != nil || sess == nil || sess.IsExpired() || (sess.ExpiresAt != nil && time.Now().After(*sess.ExpiresAt)) {
		if fromHeader {
			return nil, authentication.ErrInvalidToken
		}
		return nil, nil
	}

	user, err := a.idSys.UserRepo.GetByID(r.Context(), sess.UserID)
	if err != nil || user == nil || !user.IsActive {
		if fromHeader {
			return nil, authentication.ErrInvalidToken
		}
		return nil, nil
	}

	p, err := identity.PrincipalFromUser(user)
	if err != nil {
		return nil, err
	}
	return &authentication.AuthResult{User: p, Auth: token}, nil
}

func (a *IdentityAuthenticator) AuthenticateHeader(_ *http.Request) string {
	return `Bearer realm="api"`
}

// ResolveActor extracts an operations.UserActor from the request.
func (a *IdentityAuthenticator) ResolveActor(r *http.Request) (operations.UserActor, bool, error) {
	if u, ok := authentication.GetUserFromRequest(r); ok && u != nil {
		if actor, ok := actorFromAny(u); ok {
			return actor, true, nil
		}
	}
	res, err := a.Authenticate(r)
	if err != nil {
		return operations.UserActor{}, false, err
	}
	if res == nil || res.User == nil {
		return operations.UserActor{}, false, nil
	}
	if actor, ok := actorFromAny(res.User); ok {
		return actor, true, nil
	}
	return operations.UserActor{}, false, nil
}

func actorFromAny(u interface{}) (operations.UserActor, bool) {
	switch v := u.(type) {
	case principal.Principal:
		return actorFromPrincipal(v), true
	case *principal.Principal:
		if v == nil {
			return operations.UserActor{}, false
		}
		return actorFromPrincipal(*v), true
	default:
		return operations.UserActor{}, false
	}
}

func actorFromPrincipal(p principal.Principal) operations.UserActor {
	uid, _ := strconv.ParseInt(p.ID, 10, 64)
	isStaff, isSuper := false, false
	for _, r := range p.Roles() {
		if r == "staff" {
			isStaff = true
		}
		if r == "superuser" {
			isSuper = true
		}
	}
	return operations.UserActor{
		UserID:      uid,
		Username:    p.DisplayName,
		IsStaff:     isStaff,
		IsSuperuser: isSuper,
	}
}
