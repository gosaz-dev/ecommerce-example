package giftcards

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

// NewGiftCardViewSet exposes owner-scoped read-only gift card balances.
// Issuance and redemptions run atomically through operation.Runner.
func NewGiftCardViewSet() *api.ConfigurableViewSet[GiftCard] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[GiftCard]{
		Model:                      &GiftCard{},
		Queryset:                   GiftCardObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[GiftCard]{GiftCardFields.Code, GiftCardFields.Status, GiftCardFields.Currency},
		Searchable:                 []api.Field[GiftCard]{GiftCardFields.Code, GiftCardFields.RecipientEmail},
		Ordering:                   []api.Field[GiftCard]{GiftCardFields.CreatedAt, GiftCardFields.BalanceCents},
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
			return GiftCardObjects.Filter(GiftCardFields.IssuedToUserId.Eq(uid))
		},
	})
}

// NewGiftCardTransactionViewSet exposes the immutable gift card ledger to staff.
func NewGiftCardTransactionViewSet() *api.ConfigurableViewSet[GiftCardTransaction] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[GiftCardTransaction]{
		Model:                      &GiftCardTransaction{},
		Queryset:                   GiftCardTransactionObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[GiftCardTransaction]{GiftCardTransactionFields.GiftCardId, GiftCardTransactionFields.TxType, GiftCardTransactionFields.OrderId},
		Ordering:                   []api.Field[GiftCardTransaction]{GiftCardTransactionFields.CreatedAt},
		Permissions:                []permissions.Permission{permissions.NewIsStaffUser()},
		ReadOnly:                   true,
		RejectUnknownRequestFields: true,
	})
}

// RegisterAPIRoutesOn registers all giftcards REST ViewSets onto an existing api.Router.
func RegisterAPIRoutesOn(apiRouter *api.Router) {
	apiRouter.Register("gift-cards", NewGiftCardViewSet())
	apiRouter.Register("gift-card-transactions", NewGiftCardTransactionViewSet())
}

// RegisterAPIRoutes registers all giftcards REST endpoints on a server.Router.
func RegisterAPIRoutes(router *gosazhttp.Router) {
	apiRouter := api.NewRouter("/api/v1")
	RegisterAPIRoutesOn(apiRouter)
	apiRouter.RegisterRoutes(router)
}
