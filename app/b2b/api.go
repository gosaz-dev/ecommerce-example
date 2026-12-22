package b2b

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

// NewCompanyAccountViewSet exposes B2B organizations to staff (and read-only to authenticated users).
func NewCompanyAccountViewSet() *api.ConfigurableViewSet[CompanyAccount] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[CompanyAccount]{
		Model:                      &CompanyAccount{},
		Queryset:                   CompanyAccountObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[CompanyAccount]{CompanyAccountFields.Slug, CompanyAccountFields.Status, CompanyAccountFields.PaymentTerms},
		Searchable:                 []api.Field[CompanyAccount]{CompanyAccountFields.Name, CompanyAccountFields.Slug, CompanyAccountFields.BillingEmail},
		Ordering:                   []api.Field[CompanyAccount]{CompanyAccountFields.Name, CompanyAccountFields.CreditLimitCents, CompanyAccountFields.CreatedAt},
		Pagination:                 api.PaginationAuto,
		OperationOnlyFields:        []api.Field[CompanyAccount]{CompanyAccountFields.Status, CompanyAccountFields.CreditUsedCents},
		Permissions:                []permissions.Permission{permissions.NewIsStaffUser()},
		RejectUnknownRequestFields: true,
	})
}

// NewCompanyMemberViewSet manages organization buyers and approvers.
func NewCompanyMemberViewSet() *api.ConfigurableViewSet[CompanyMember] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[CompanyMember]{
		Model:                      &CompanyMember{},
		Queryset:                   CompanyMemberObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[CompanyMember]{CompanyMemberFields.CompanyId, CompanyMemberFields.UserId, CompanyMemberFields.Role, CompanyMemberFields.IsActive},
		Ordering:                   []api.Field[CompanyMember]{CompanyMemberFields.CreatedAt},
		Permissions:                []permissions.Permission{permissions.NewIsStaffUser()},
		RejectUnknownRequestFields: true,
	})
}

// NewPriceListViewSet exposes contract and customer-tier price lists.
func NewPriceListViewSet() *api.ConfigurableViewSet[PriceList] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[PriceList]{
		Model:                      &PriceList{},
		Queryset:                   PriceListObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[PriceList]{PriceListFields.Code, PriceListFields.CompanyId, PriceListFields.CustomerTier, PriceListFields.IsActive},
		Searchable:                 []api.Field[PriceList]{PriceListFields.Code, PriceListFields.Name},
		Ordering:                   []api.Field[PriceList]{PriceListFields.Priority, PriceListFields.Code},
		Permissions:                []permissions.Permission{permissions.NewIsStaffUser()},
		RejectUnknownRequestFields: true,
	})
}

// NewPriceListEntryViewSet manages SKU volume pricing tiers inside a PriceList.
func NewPriceListEntryViewSet() *api.ConfigurableViewSet[PriceListEntry] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[PriceListEntry]{
		Model:                      &PriceListEntry{},
		Queryset:                   PriceListEntryObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[PriceListEntry]{PriceListEntryFields.PriceListId, PriceListEntryFields.VariantId, PriceListEntryFields.MinQuantity},
		Ordering:                   []api.Field[PriceListEntry]{PriceListEntryFields.MinQuantity, PriceListEntryFields.UnitPriceCents},
		Permissions:                []permissions.Permission{permissions.NewIsStaffUser()},
		RejectUnknownRequestFields: true,
	})
}

// NewQuoteRequestViewSet returns an owner-scoped read-only ViewSet for B2B QuoteRequests.
// Quote submission, approval, and order conversion run through operation.Runner.
func NewQuoteRequestViewSet() *api.ConfigurableViewSet[QuoteRequest] {
	return api.NewConfigurableViewSet(&api.ViewSetConfig[QuoteRequest]{
		Model:                      &QuoteRequest{},
		Queryset:                   QuoteRequestObjects,
		Serializer:                 api.NewBaseSerializer(nil),
		Filterable:                 []api.Field[QuoteRequest]{QuoteRequestFields.QuoteNumber, QuoteRequestFields.CompanyId, QuoteRequestFields.Status},
		Searchable:                 []api.Field[QuoteRequest]{QuoteRequestFields.QuoteNumber},
		Ordering:                   []api.Field[QuoteRequest]{QuoteRequestFields.CreatedAt, QuoteRequestFields.QuotedTotalCents},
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
			return QuoteRequestObjects.Filter(QuoteRequestFields.RequestedById.Eq(uid))
		},
	})
}

// RegisterAPIRoutesOn registers all b2b REST ViewSets onto an existing api.Router.
func RegisterAPIRoutesOn(apiRouter *api.Router) {
	apiRouter.Register("company-accounts", NewCompanyAccountViewSet())
	apiRouter.Register("company-members", NewCompanyMemberViewSet())
	apiRouter.Register("price-lists", NewPriceListViewSet())
	apiRouter.Register("price-list-entries", NewPriceListEntryViewSet())
	apiRouter.Register("quotes", NewQuoteRequestViewSet())
}

// RegisterAPIRoutes registers all b2b REST endpoints on a server.Router.
func RegisterAPIRoutes(router *gosazhttp.Router) {
	apiRouter := api.NewRouter("/api/v1")
	RegisterAPIRoutesOn(apiRouter)
	apiRouter.RegisterRoutes(router)
}
