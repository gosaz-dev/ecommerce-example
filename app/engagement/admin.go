package engagement

import (
	"context"

	"github.com/gosaz-dev/gosaz/admin"
)

// RegisterAdmin registers Review (with moderation actions) and WishlistItem under Customers.
func RegisterAdmin(site *admin.Site) error {
	publishReviews := admin.NewAction[Review]("publish_reviews", "Publish selected reviews", func(ctx context.Context, items []*Review) error {
		for _, r := range items {
			r.Status = "published"
			if err := ReviewObjects.Update(ctx, r); err != nil {
				return err
			}
		}
		return nil
	})

	rejectReviews := admin.NewAction[Review]("reject_reviews", "Reject selected reviews", func(ctx context.Context, items []*Review) error {
		for _, r := range items {
			r.Status = "rejected"
			if err := ReviewObjects.Update(ctx, r); err != nil {
				return err
			}
		}
		return nil
	})

	if _, err := admin.RegisterWithSite(site, &admin.Config[Review]{
		Group:              "Customers",
		VerboseName:        "Product Review",
		VerboseNamePlural:  "Customer Reviews",
		Description:        "Verified-purchase product ratings and review moderation queue.",
		Icon:               "star",
		ListDisplay:        []admin.Field[Review]{ReviewFields.Id, ReviewFields.ProductId, ReviewFields.UserId, ReviewFields.Rating, ReviewFields.Title, ReviewFields.OrderItemId, ReviewFields.Status},
		ListFilter:         []admin.Field[Review]{ReviewFields.Status, ReviewFields.Rating},
		SearchFields:       []admin.Field[Review]{ReviewFields.Title, ReviewFields.Body},
		AutocompleteFields: []admin.Field[Review]{ReviewFields.ProductId, ReviewFields.UserId},
		ReadOnlyFields:     []admin.Field[Review]{ReviewFields.OrderItemId, ReviewFields.CreatedAt, ReviewFields.UpdatedAt},
		Actions:            []admin.Action[Review]{publishReviews, rejectReviews},
	}); err != nil {
		return err
	}

	_, err := admin.RegisterWithSite(site, &admin.Config[WishlistItem]{
		Group:              "Customers",
		VerboseName:        "Wishlist Item",
		VerboseNamePlural:  "Customer Wishlists",
		Description:        "High-intent SKUs saved by customers for demand forecasting.",
		Icon:               "heart",
		ListDisplay:        []admin.Field[WishlistItem]{WishlistItemFields.Id, WishlistItemFields.UserId, WishlistItemFields.VariantId, WishlistItemFields.CreatedAt},
		AutocompleteFields: []admin.Field[WishlistItem]{WishlistItemFields.UserId, WishlistItemFields.VariantId},
		ReadOnlyFields:     []admin.Field[WishlistItem]{WishlistItemFields.CreatedAt},
	})
	return err
}
