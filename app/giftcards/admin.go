package giftcards

import (
	"context"

	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/admin/core"
	"github.com/gosaz-dev/gosaz/audit"
)

// RegisterAdmin registers GiftCard and its immutable GiftCardTransaction ledger under Marketing & Loyalty.
func RegisterAdmin(site *admin.Site) error {
	disableCards := admin.NewAction[GiftCard]("disable_gift_cards", "Disable selected gift cards", func(ctx context.Context, items []*GiftCard) error {
		for _, g := range items {
			if g.Status == "disabled" {
				continue
			}
			g.Status = "disabled"
			if err := GiftCardObjects.Update(ctx, g); err != nil {
				return err
			}
		}
		return nil
	}).WithDescription("Prevent further redemption of selected gift cards.").WithIcon("ban").WithConfirmation("Disable selected gift cards?").WithDangerous(true)

	if _, err := admin.RegisterWithSite(site, &admin.Config[GiftCard]{
		Group:              "Marketing & Loyalty",
		VerboseName:        "Gift Card",
		VerboseNamePlural:  "Gift Cards",
		Description:        "Prepaid digital gift cards and store-credit balances backed by an append-only transaction ledger.",
		Icon:               "gift",
		AuditPolicy:        audit.FailClosed,
		Ordering:           []admin.Field[GiftCard]{admin.Desc(GiftCardFields.CreatedAt)},
		ListDisplay:        []admin.Field[GiftCard]{GiftCardFields.Code, GiftCardFields.Status, admin.Computed[GiftCard]("FormattedBalance"), GiftCardFields.RecipientEmail, GiftCardFields.ExpiresAt},
		ListDisplayLinks:   []admin.Field[GiftCard]{GiftCardFields.Code},
		ListFilter:         []admin.Field[GiftCard]{GiftCardFields.Status, GiftCardFields.Currency, GiftCardFields.ExpiresAt},
		SearchFields:       []admin.Field[GiftCard]{GiftCardFields.Code, GiftCardFields.RecipientEmail, GiftCardFields.Note},
		AutocompleteFields: []admin.Field[GiftCard]{GiftCardFields.IssuedToUserId},
		ReadOnlyFields:     []admin.Field[GiftCard]{GiftCardFields.InitialBalanceCents, GiftCardFields.CreatedAt, GiftCardFields.UpdatedAt},
		Fieldsets: []admin.Fieldset[GiftCard]{
			admin.NewFieldset[GiftCard]("Gift Card Balance & State", GiftCardFields.Code, GiftCardFields.Status, GiftCardFields.Currency, GiftCardFields.InitialBalanceCents, GiftCardFields.BalanceCents, GiftCardFields.ExpiresAt),
			admin.NewFieldset[GiftCard]("Recipient & Metadata", GiftCardFields.IssuedToUserId, GiftCardFields.RecipientEmail, GiftCardFields.Note, GiftCardFields.Metadata),
		},
		InlineRelations: map[string]core.InlineRelationConfig{
			"transactions": {
				Type:         "one_to_many",
				Label:        "Balance Ledger",
				RelatedModel: "GiftCardTransaction",
				RelatedField: "gift_card_id",
				Fields:       []string{"tx_type", "amount_delta_cents", "balance_after_cents", "order_id", "reason"},
			},
		},
		Actions: []admin.Action[GiftCard]{disableCards},
		HasDeletePermission: func(context.Context, *core.Admin[GiftCard], interface{}, *GiftCard) bool {
			return false
		},
	}); err != nil {
		return err
	}

	_, err := admin.RegisterWithSite(site, &admin.Config[GiftCardTransaction]{
		Group:             "Marketing & Loyalty",
		VerboseName:       "Gift Card Transaction",
		VerboseNamePlural: "Gift Card Ledger",
		Description:       "Immutable append-only ledger of gift card issuances, redemptions, and refunds.",
		Icon:              "receipt",
		Ordering:          []admin.Field[GiftCardTransaction]{admin.Desc(GiftCardTransactionFields.CreatedAt)},
		ListDisplay:       []admin.Field[GiftCardTransaction]{GiftCardTransactionFields.Id, GiftCardTransactionFields.GiftCardId, GiftCardTransactionFields.TxType, GiftCardTransactionFields.AmountDeltaCents, GiftCardTransactionFields.BalanceAfterCents, GiftCardTransactionFields.OrderId, GiftCardTransactionFields.Reason, GiftCardTransactionFields.CreatedAt},
		ListFilter:        []admin.Field[GiftCardTransaction]{GiftCardTransactionFields.TxType, GiftCardTransactionFields.CreatedAt},
		SearchFields:      []admin.Field[GiftCardTransaction]{GiftCardTransactionFields.Reason},
		HasAddPermission: func(context.Context, *core.Admin[GiftCardTransaction], interface{}) bool {
			return false
		},
		HasChangePermission: func(context.Context, *core.Admin[GiftCardTransaction], interface{}, *GiftCardTransaction) bool {
			return false
		},
		HasDeletePermission: func(context.Context, *core.Admin[GiftCardTransaction], interface{}, *GiftCardTransaction) bool {
			return false
		},
	})
	return err
}
