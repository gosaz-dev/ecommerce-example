package loyalty

import (
	"context"

	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/admin/core"
)

// RegisterAdmin registers LoyaltyRule and the immutable LoyaltyTransaction ledger under Marketing & Loyalty.
func RegisterAdmin(site *admin.Site) error {
	if _, err := admin.RegisterWithSite(site, &admin.Config[LoyaltyRule]{
		Group:            "Marketing & Loyalty",
		VerboseName:      "Loyalty Rule",
		VerboseNamePlural: "Loyalty Program Rules",
		Description:      "Configurable point earn multipliers and tier bonuses applied on payment capture.",
		Icon:             "sparkles",
		ListDisplay:      []admin.Field[LoyaltyRule]{LoyaltyRuleFields.Code, LoyaltyRuleFields.Name, LoyaltyRuleFields.MinTier, LoyaltyRuleFields.PointsPerDollar, LoyaltyRuleFields.BonusPercent, LoyaltyRuleFields.IsActive},
		ListDisplayLinks: []admin.Field[LoyaltyRule]{LoyaltyRuleFields.Code},
		ListFilter:       []admin.Field[LoyaltyRule]{LoyaltyRuleFields.MinTier, LoyaltyRuleFields.IsActive},
		SearchFields:     []admin.Field[LoyaltyRule]{LoyaltyRuleFields.Code, LoyaltyRuleFields.Name},
		ReadOnlyFields:   []admin.Field[LoyaltyRule]{LoyaltyRuleFields.CreatedAt, LoyaltyRuleFields.UpdatedAt},
	}); err != nil {
		return err
	}

	_, err := admin.RegisterWithSite(site, &admin.Config[LoyaltyTransaction]{
		Group:              "Marketing & Loyalty",
		VerboseName:        "Loyalty Transaction",
		VerboseNamePlural:  "Loyalty Points Ledger",
		Description:        "Immutable append-only ledger of customer loyalty points earned and redeemed.",
		Icon:               "coins",
		Ordering:           []admin.Field[LoyaltyTransaction]{admin.Desc(LoyaltyTransactionFields.CreatedAt)},
		ListDisplay:        []admin.Field[LoyaltyTransaction]{LoyaltyTransactionFields.Id, LoyaltyTransactionFields.UserId, LoyaltyTransactionFields.TxType, LoyaltyTransactionFields.PointsDelta, LoyaltyTransactionFields.BalanceAfter, LoyaltyTransactionFields.OrderId, LoyaltyTransactionFields.Reason, LoyaltyTransactionFields.CreatedAt},
		ListFilter:         []admin.Field[LoyaltyTransaction]{LoyaltyTransactionFields.TxType, LoyaltyTransactionFields.CreatedAt},
		SearchFields:       []admin.Field[LoyaltyTransaction]{LoyaltyTransactionFields.Reason},
		AutocompleteFields: []admin.Field[LoyaltyTransaction]{LoyaltyTransactionFields.UserId, LoyaltyTransactionFields.OrderId},
		HasAddPermission: func(context.Context, *core.Admin[LoyaltyTransaction], interface{}) bool {
			return false
		},
		HasChangePermission: func(context.Context, *core.Admin[LoyaltyTransaction], interface{}, *LoyaltyTransaction) bool {
			return false
		},
		HasDeletePermission: func(context.Context, *core.Admin[LoyaltyTransaction], interface{}, *LoyaltyTransaction) bool {
			return false
		},
	})
	return err
}
