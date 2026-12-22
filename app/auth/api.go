package auth

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/gosaz-dev/gosaz/api"
	"github.com/gosaz-dev/gosaz/api/authentication"
	"github.com/gosaz-dev/gosaz/api/permissions"
	"github.com/gosaz-dev/gosaz/identity/principal"
	gosazhttp "github.com/gosaz-dev/gosaz/server"
)

func extractCaller(r *http.Request) (uid int64, isStaff bool, ok bool) {
	u, exists := authentication.GetUserFromRequest(r)
	if !exists || u == nil {
		return 0, false, false
	}
	var p principal.Principal
	switch v := u.(type) {
	case principal.Principal:
		p = v
	case *principal.Principal:
		if v == nil {
			return 0, false, false
		}
		p = *v
	default:
		return 0, false, false
	}
	uid, _ = strconv.ParseInt(p.ID, 10, 64)
	for _, role := range p.Roles() {
		if role == "staff" || role == "superuser" {
			isStaff = true
		}
	}
	return uid, isStaff, true
}

// AddressSerializer handles serialization for Address.
type AddressSerializer struct {
	api.BaseSerializer
}

func NewAddressSerializer() api.Serializer {
	return &AddressSerializer{BaseSerializer: *api.NewBaseSerializer(nil)}
}

func (s *AddressSerializer) New() api.Serializer { return NewAddressSerializer() }

// NewAddressViewSet creates an owner-scoped REST ViewSet for Address.
func NewAddressViewSet() *api.ConfigurableViewSet[Address] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[Address]{
		Model:                      &Address{},
		Queryset:                   AddressObjects,
		Serializer:                 NewAddressSerializer(),
		Filterable:                 []api.Field[Address]{AddressFields.AddressType, AddressFields.CountryCode, AddressFields.IsDefault},
		Searchable:                 []api.Field[Address]{AddressFields.RecipientName, AddressFields.City, AddressFields.PostalCode},
		Ordering:                   []api.Field[Address]{AddressFields.IsDefault, AddressFields.CreatedAt},
		ReadOnlyRequestFields:      []api.Field[Address]{AddressFields.Id, AddressFields.UserId, AddressFields.CreatedAt, AddressFields.UpdatedAt},
		Permissions: []permissions.Permission{
			permissions.And(
				permissions.NewIsAuthenticated(),
				permissions.Or(permissions.NewIsStaffUser(), permissions.NewIsOwner("user_id")),
			),
		},
		RejectUnknownRequestFields: true,
		GetQueryset: func(r *http.Request, base interface{}) (interface{}, error) {
			uid, isStaff, ok := extractCaller(r)
			if !ok {
				return nil, fmt.Errorf("authentication required")
			}
			if isStaff {
				return base, nil
			}
			return AddressObjects.Filter(AddressFields.UserId.Eq(uid))
		},
		PerformCreate: func(r *http.Request, instance interface{}) error {
			uid, _, ok := extractCaller(r)
			if !ok || uid <= 0 {
				return fmt.Errorf("authentication required")
			}
			addr, ok := instance.(*Address)
			if !ok {
				return fmt.Errorf("unexpected instance type %T", instance)
			}
			addr.UserId = uid
			return AddressObjects.Create(r.Context(), addr)
		},
	})
}

// RegisterAPIRoutesOn registers all auth REST ViewSets onto an existing api.Router.
func RegisterAPIRoutesOn(apiRouter *api.Router) {
	apiRouter.Register("addresses", NewAddressViewSet())
}

// RegisterAPIRoutes registers all auth REST endpoints on a server.Router.
func RegisterAPIRoutes(router *gosazhttp.Router) {
	apiRouter := api.NewRouter("/api/v1")
	RegisterAPIRoutesOn(apiRouter)
	apiRouter.RegisterRoutes(router)
}
