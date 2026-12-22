package b2b

import (
	"context"
	"fmt"

	"github.com/gosaz-dev/ecommerce-example/app/operations"
	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/admin/core"
	"github.com/gosaz-dev/gosaz/audit"
	"github.com/gosaz-dev/gosaz/operation"
)

func adminStaffCtx(ctx context.Context) context.Context {
	return operation.WithActor(ctx, operations.UserActor{
		Username:    "admin",
		IsStaff:     true,
		IsSuperuser: true,
		System:      true,
	})
}

// RegisterAdmin registers B2B enterprise models under the B2B & Wholesale group.
func RegisterAdmin(site *admin.Site, runner *operation.Runner) error {
	approveCompanies := admin.NewAction[CompanyAccount]("approve_companies", "Approve selected B2B accounts", func(ctx context.Context, items []*CompanyAccount) error {
		opCtx := adminStaffCtx(ctx)
		for _, c := range items {
			if c.Status == "approved" {
				continue
			}
			op := operations.WithAuditTarget(ctx, operations.ApproveCompanyAccountOp, c.Id, c.Name)
			if _, err := operation.Run(opCtx, runner, op, operations.ApproveCompanyAccountInput{
				CompanyID: c.Id,
				Status:    "approved",
			}); err != nil {
				return err
			}
		}
		return nil
	}).WithDescription("Approve B2B company accounts for Net Terms purchasing and RFQs.").WithIcon("check-circle")

	suspendCompanies := admin.NewAction[CompanyAccount]("suspend_companies", "Suspend selected B2B accounts", func(ctx context.Context, items []*CompanyAccount) error {
		opCtx := adminStaffCtx(ctx)
		for _, c := range items {
			if c.Status == "suspended" {
				continue
			}
			op := operations.WithAuditTarget(ctx, operations.ApproveCompanyAccountOp, c.Id, c.Name)
			if _, err := operation.Run(opCtx, runner, op, operations.ApproveCompanyAccountInput{
				CompanyID: c.Id,
				Status:    "suspended",
			}); err != nil {
				return err
			}
		}
		return nil
	}).WithDescription("Suspend credit purchasing for selected B2B accounts.").WithIcon("ban").WithConfirmation("Suspend selected B2B company accounts?").WithDangerous(true)

	approveQuotes := admin.NewAction[QuoteRequest]("approve_quotes", "Approve selected RFQs", func(ctx context.Context, items []*QuoteRequest) error {
		opCtx := adminStaffCtx(ctx)
		for _, q := range items {
			if q.Status != "submitted" && q.Status != "draft" {
				continue
			}
			op := operations.WithAuditTarget(ctx, operations.ApproveQuoteOp, q.Id, q.QuoteNumber)
			if _, err := operation.Run(opCtx, runner, op, operations.ApproveQuoteInput{
				QuoteID:   q.Id,
				ValidDays: 14,
			}); err != nil {
				return err
			}
		}
		return nil
	}).WithDescription("Approve submitted B2B quotes for 14 days.").WithIcon("check-circle").WithConfirmation("Approve selected B2B quotes?")

	convertQuotes := admin.NewAction[QuoteRequest]("convert_quotes_to_orders", "Convert approved quotes to B2B orders", func(ctx context.Context, items []*QuoteRequest) error {
		opCtx := adminStaffCtx(ctx)
		for _, q := range items {
			if q.Status != "approved" {
				continue
			}
			op := operations.WithAuditTarget(ctx, operations.ConvertQuoteToOrderOp, q.Id, q.QuoteNumber)
			if _, err := operation.Run(opCtx, runner, op, operations.ConvertQuoteToOrderInput{
				QuoteID: q.Id,
			}); err != nil {
				return fmt.Errorf("convert %s: %w", q.QuoteNumber, err)
			}
		}
		return nil
	}).WithDescription("Allocate multi-warehouse stock, charge company Net Terms credit, and create orders.").WithIcon("shopping-bag").WithConfirmation("Convert selected approved quotes into live B2B orders?")

	regs := []func() error{
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[CompanyAccount]{
				Group:             "B2B & Wholesale",
				VerboseName:       "Company Account",
				VerboseNamePlural: "Company Accounts",
				Description:       "Enterprise B2B organizations with Net Terms credit limits, buyers, and contract price lists.",
				Icon:              "building-2",
				AuditPolicy:       audit.FailClosed,
				ListDisplay:       []admin.Field[CompanyAccount]{CompanyAccountFields.Name, CompanyAccountFields.Slug, CompanyAccountFields.Status, CompanyAccountFields.PaymentTerms, admin.Computed[CompanyAccount]("AvailableCredit"), CompanyAccountFields.BillingEmail},
				ListDisplayLinks:  []admin.Field[CompanyAccount]{CompanyAccountFields.Name},
				ListFilter:        []admin.Field[CompanyAccount]{CompanyAccountFields.Status, CompanyAccountFields.PaymentTerms},
				SearchFields:      []admin.Field[CompanyAccount]{CompanyAccountFields.Name, CompanyAccountFields.Slug, CompanyAccountFields.BillingEmail, CompanyAccountFields.TaxId},
				ReadOnlyFields:    []admin.Field[CompanyAccount]{CompanyAccountFields.CreatedAt, CompanyAccountFields.UpdatedAt},
				Fieldsets: []admin.Fieldset[CompanyAccount]{
					admin.NewFieldset[CompanyAccount]("Organization Profile", CompanyAccountFields.Name, CompanyAccountFields.Slug, CompanyAccountFields.TaxId, CompanyAccountFields.BillingEmail, CompanyAccountFields.Status),
					admin.NewFieldset[CompanyAccount]("Credit & Payment Terms", CompanyAccountFields.PaymentTerms, CompanyAccountFields.Currency, CompanyAccountFields.CreditLimitCents, CompanyAccountFields.CreditUsedCents),
					{
						Name:        "ERP & Portal Metadata",
						Collapsed:   true,
						Description: "Structured JSON metadata for ERP/EDI integrations.",
						Fields:      []admin.Field[CompanyAccount]{CompanyAccountFields.Metadata},
					},
				},
				InlineRelations: map[string]core.InlineRelationConfig{
					"members": {
						Type:         "one_to_many",
						Label:        "Authorized Buyers",
						RelatedModel: "CompanyMember",
						RelatedField: "company_id",
						Fields:       []string{"user_id", "role", "spending_limit_cents", "is_active"},
					},
					"quotes": {
						Type:         "one_to_many",
						Label:        "Quote Requests (RFQs)",
						RelatedModel: "QuoteRequest",
						RelatedField: "company_id",
						Fields:       []string{"quote_number", "status", "quoted_total_cents", "expires_at"},
					},
				},
				Actions: []admin.Action[CompanyAccount]{approveCompanies, suspendCompanies},
			})
			return err
		},
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[CompanyMember]{
				Group:              "B2B & Wholesale",
				VerboseName:        "Company Member",
				VerboseNamePlural:  "Company Members",
				Description:        "Buyer and approver memberships linked to B2B company accounts.",
				Icon:               "user-check",
				ListDisplay:        []admin.Field[CompanyMember]{CompanyMemberFields.Id, CompanyMemberFields.CompanyId, CompanyMemberFields.UserId, CompanyMemberFields.Role, CompanyMemberFields.SpendingLimitCents, CompanyMemberFields.IsActive},
				ListFilter:         []admin.Field[CompanyMember]{CompanyMemberFields.Role, CompanyMemberFields.IsActive, CompanyMemberFields.CompanyId},
				AutocompleteFields: []admin.Field[CompanyMember]{CompanyMemberFields.CompanyId, CompanyMemberFields.UserId},
				ReadOnlyFields:     []admin.Field[CompanyMember]{CompanyMemberFields.CreatedAt, CompanyMemberFields.UpdatedAt},
			})
			return err
		},
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[PriceList]{
				Group:              "B2B & Wholesale",
				VerboseName:        "Price List",
				VerboseNamePlural:  "Contract Price Lists",
				Description:        "Volume and contract pricing overrides for B2B companies and VIP tiers.",
				Icon:               "badge-dollar-sign",
				ListDisplay:        []admin.Field[PriceList]{PriceListFields.Code, PriceListFields.Name, PriceListFields.CompanyId, PriceListFields.CustomerTier, PriceListFields.Priority, PriceListFields.IsActive},
				ListDisplayLinks:   []admin.Field[PriceList]{PriceListFields.Code},
				ListFilter:         []admin.Field[PriceList]{PriceListFields.CustomerTier, PriceListFields.IsActive},
				SearchFields:       []admin.Field[PriceList]{PriceListFields.Code, PriceListFields.Name},
				AutocompleteFields: []admin.Field[PriceList]{PriceListFields.CompanyId},
				ReadOnlyFields:     []admin.Field[PriceList]{PriceListFields.CreatedAt, PriceListFields.UpdatedAt},
				InlineRelations: map[string]core.InlineRelationConfig{
					"entries": {
						Type:         "one_to_many",
						Label:        "Volume Tier Entries",
						RelatedModel: "PriceListEntry",
						RelatedField: "price_list_id",
						Fields:       []string{"variant_id", "min_quantity", "unit_price_cents"},
					},
				},
			})
			return err
		},
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[PriceListEntry]{
				Group:              "B2B & Wholesale",
				VerboseName:        "Price List Entry",
				VerboseNamePlural:  "Price List Entries",
				Description:        "Individual SKU volume-break unit prices.",
				Icon:               "list-checks",
				ListDisplay:        []admin.Field[PriceListEntry]{PriceListEntryFields.Id, PriceListEntryFields.PriceListId, PriceListEntryFields.VariantId, PriceListEntryFields.MinQuantity, PriceListEntryFields.UnitPriceCents},
				ListFilter:         []admin.Field[PriceListEntry]{PriceListEntryFields.PriceListId},
				AutocompleteFields: []admin.Field[PriceListEntry]{PriceListEntryFields.PriceListId, PriceListEntryFields.VariantId},
				ReadOnlyFields:     []admin.Field[PriceListEntry]{PriceListEntryFields.CreatedAt, PriceListEntryFields.UpdatedAt},
			})
			return err
		},
		func() error {
			_, err := admin.RegisterWithSite(site, &admin.Config[QuoteRequest]{
				Group:              "B2B & Wholesale",
				VerboseName:        "Quote Request (RFQ)",
				VerboseNamePlural:  "Quote Requests (RFQs)",
				Description:        "B2B quote workflow with approval and atomic credit-checked order conversion.",
				Icon:               "file-text",
				AuditPolicy:        audit.FailClosed,
				Ordering:           []admin.Field[QuoteRequest]{admin.Desc(QuoteRequestFields.CreatedAt)},
				ListDisplay:        []admin.Field[QuoteRequest]{QuoteRequestFields.QuoteNumber, QuoteRequestFields.CompanyId, QuoteRequestFields.Status, admin.Computed[QuoteRequest]("FormattedQuotedTotal"), QuoteRequestFields.ExpiresAt, QuoteRequestFields.ConvertedOrderId},
				ListDisplayLinks:   []admin.Field[QuoteRequest]{QuoteRequestFields.QuoteNumber},
				ListFilter:         []admin.Field[QuoteRequest]{QuoteRequestFields.Status, QuoteRequestFields.CompanyId, QuoteRequestFields.ExpiresAt},
				SearchFields:       []admin.Field[QuoteRequest]{QuoteRequestFields.QuoteNumber, QuoteRequestFields.Notes},
				AutocompleteFields: []admin.Field[QuoteRequest]{QuoteRequestFields.CompanyId, QuoteRequestFields.RequestedById},
				ReadOnlyFields:     []admin.Field[QuoteRequest]{QuoteRequestFields.QuoteNumber, QuoteRequestFields.CreatedAt, QuoteRequestFields.UpdatedAt},
				Fieldsets: []admin.Fieldset[QuoteRequest]{
					admin.NewFieldset[QuoteRequest]("RFQ Lifecycle", QuoteRequestFields.QuoteNumber, QuoteRequestFields.CompanyId, QuoteRequestFields.RequestedById, QuoteRequestFields.Status, QuoteRequestFields.QuotedTotalCents, QuoteRequestFields.Currency, QuoteRequestFields.ExpiresAt, QuoteRequestFields.ConvertedOrderId),
					admin.NewFieldset[QuoteRequest]("Requested Line Items & Notes", QuoteRequestFields.RequestedItems, QuoteRequestFields.Notes),
				},
				Actions: []admin.Action[QuoteRequest]{approveQuotes, convertQuotes},
				HasAddPermission: func(context.Context, *core.Admin[QuoteRequest], interface{}) bool {
					return false
				},
				HasDeletePermission: func(context.Context, *core.Admin[QuoteRequest], interface{}, *QuoteRequest) bool {
					return false
				},
			})
			return err
		},
	}

	for _, fn := range regs {
		if err := fn(); err != nil {
			return err
		}
	}
	return nil
}
