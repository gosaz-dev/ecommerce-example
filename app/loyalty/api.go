package loyalty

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

// NewLoyaltyRuleViewSet exposes active loyalty tier rules publicly as read-only.
func NewLoyaltyRuleViewSet() *api.ConfigurableViewSet[LoyaltyRule] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[LoyaltyRule]{
		Model:                      &LoyaltyRule{},
		Queryset:                   LoyaltyRuleObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[LoyaltyRule]{LoyaltyRuleFields.Code, LoyaltyRuleFields.MinTier, LoyaltyRuleFields.IsActive},
		Searchable:                 []api.Field[LoyaltyRule]{LoyaltyRuleFields.Code, LoyaltyRuleFields.Name},
		Ordering:                   []api.Field[LoyaltyRule]{LoyaltyRuleFields.PointsPerDollar, LoyaltyRuleFields.Code},
		Permissions:                []permissions.Permission{permissions.NewAllowAny()},
		ReadOnly:                   true,
		RejectUnknownRequestFields: true,
	})
}

// NewLoyaltyTransactionViewSet exposes owner-scoped immutable loyalty points ledger entries.
func NewLoyaltyTransactionViewSet() *api.ConfigurableViewSet[LoyaltyTransaction] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[LoyaltyTransaction]{
		Model:                      &LoyaltyTransaction{},
		Queryset:                   LoyaltyTransactionObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[LoyaltyTransaction]{LoyaltyTransactionFields.TxType, LoyaltyTransactionFields.OrderId},
		Ordering:                   []api.Field[LoyaltyTransaction]{LoyaltyTransactionFields.CreatedAt},
		Pagination:                 api.PaginationAuto,
		Permissions:                []permissions.Permission{permissions.NewIsAuthenticated()},
		ReadOnly:                   true,
		RejectUnknownRequestFields: true,
		GetQueryset: func(r *http.Request, base interface{}) (interface{}, error) {
			uid, isStaff, ok := extractCaller(r)
			if !ok {
				return nil, fmt.Errorf("authentication required")
			}
			if isStaff {
				return base, nil
			}
			return LoyaltyTransactionObjects.Filter(LoyaltyTransactionFields.UserId.Eq(uid))
		},
	})
}

// RegisterAPIRoutesOn registers all loyalty REST ViewSets onto an existing api.Router.
func RegisterAPIRoutesOn(apiRouter *api.Router) {
	apiRouter.Register("loyalty-rules", NewLoyaltyRuleViewSet())
	apiRouter.Register("loyalty-transactions", NewLoyaltyTransactionViewSet())
}

// RegisterAPIRoutes registers all loyalty REST endpoints on a server.Router.
func RegisterAPIRoutes(router *gosazhttp.Router) {
	apiRouter := api.NewRouter("/api/v1")
	RegisterAPIRoutesOn(apiRouter)
	apiRouter.RegisterRoutes(router)
}
