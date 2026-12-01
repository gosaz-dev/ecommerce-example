package seeder

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/forgego/ecommerce-example/app/accounts"
	"github.com/forgego/ecommerce-example/app/cart"
	"github.com/forgego/ecommerce-example/app/catalog"
	"github.com/forgego/ecommerce-example/app/inventory"
	"github.com/forgego/ecommerce-example/app/orders"
	"github.com/forgego/forge/db"
	"github.com/forgego/forge/identity"
	identitymodels "github.com/forgego/forge/identity/models"
	"github.com/forgego/forge/orm"
)

// SeedIfEmpty populates realistic demo users, catalog items, coupons, orders,
// and reviews when the database has no products yet. It is safe to call on startup.
func SeedIfEmpty(ctx context.Context, database *db.DB, idSys *identity.IdentitySystem) error {
	ctx = catalog.WithDB(ctx, database)

	profileMgr, err := orm.NewManagerWithDB[accounts.CustomerProfile]("customer_profiles", database)
	if err != nil {
		return fmt.Errorf("init customer profile manager: %w", err)
	}
	addressMgr, err := orm.NewManagerWithDB[accounts.Address]("addresses", database)
	if err != nil {
		return fmt.Errorf("init address manager: %w", err)
	}
	categoryMgr, err := orm.NewManagerWithDB[catalog.Category]("categories", database)
	if err != nil {
		return fmt.Errorf("init category manager: %w", err)
	}
	tagMgr, err := orm.NewManagerWithDB[catalog.Tag]("tags", database)
	if err != nil {
		return fmt.Errorf("init tag manager: %w", err)
	}
	productTagMgr, err := orm.NewManagerWithDB[catalog.ProductTag]("product_tags", database)
	if err != nil {
		return fmt.Errorf("init product tag manager: %w", err)
	}
	productMgr, err := orm.NewManagerWithDB[catalog.Product]("products", database)
	if err != nil {
		return fmt.Errorf("init product manager: %w", err)
	}
	variantMgr, err := orm.NewManagerWithDB[catalog.ProductVariant]("product_variants", database)
	if err != nil {
		return fmt.Errorf("init product variant manager: %w", err)
	}
	reviewMgr, err := orm.NewManagerWithDB[catalog.ProductReview]("product_reviews", database)
	if err != nil {
		return fmt.Errorf("init product review manager: %w", err)
	}
	couponMgr, err := orm.NewManagerWithDB[cart.Coupon]("coupons", database)
	if err != nil {
		return fmt.Errorf("init coupon manager: %w", err)
	}
	orderMgr, err := orm.NewManagerWithDB[orders.Order]("orders", database)
	if err != nil {
		return fmt.Errorf("init order manager: %w", err)
	}
	orderItemMgr, err := orm.NewManagerWithDB[orders.OrderItem]("order_items", database)
	if err != nil {
		return fmt.Errorf("init order item manager: %w", err)
	}
	paymentMgr, err := orm.NewManagerWithDB[orders.Payment]("payments", database)
	if err != nil {
		return fmt.Errorf("init payment manager: %w", err)
	}
	invLogMgr, err := orm.NewManagerWithDB[inventory.InventoryLog]("inventory_logs", database)
	if err != nil {
		return fmt.Errorf("init inventory log manager: %w", err)
	}

	count, err := productMgr.QuerySet().Count(ctx)
	if err != nil {
		return fmt.Errorf("count products: %w", err)
	}
	if count > 0 {
		return nil
	}

	// 1. Seed Identity Users (Admin, Store Manager, Demo Customers)
	if _, err := ensureUser(ctx, idSys, "admin", "admin@forge-shop.local", "Admin123!", "Forge", "Admin", true, true); err != nil {
		return err
	}
	if _, err := ensureUser(ctx, idSys, "manager", "manager@forge-shop.local", "Manager123!", "Store", "Manager", true, false); err != nil {
		return err
	}
	aliceUser, err := ensureUser(ctx, idSys, "alice", "alice@example.com", "Customer123!", "Alice", "Walker", false, false)
	if err != nil {
		return err
	}
	bobUser, err := ensureUser(ctx, idSys, "bob", "bob@example.com", "Customer123!", "Bob", "Mercer", false, false)
	if err != nil {
		return err
	}

	// 2. Seed CustomerProfiles & Addresses
	aliceProfile := &accounts.CustomerProfile{
		CustomerProfileGenerated: accounts.CustomerProfileGenerated{
			UserId:           aliceUser.ID,
			FullName:         "Alice Walker",
			Phone:            "+1-415-555-0142",
			LoyaltyTier:      "vip",
			DefaultCurrency:  "USD",
			TotalOrders:      1,
			TotalSpent:       349.00,
			AcceptsMarketing: true,
		},
	}
	if err := profileMgr.Create(ctx, aliceProfile); err != nil {
		return fmt.Errorf("seed alice profile: %w", err)
	}

	bobProfile := &accounts.CustomerProfile{
		CustomerProfileGenerated: accounts.CustomerProfileGenerated{
			UserId:           bobUser.ID,
			FullName:         "Bob Mercer",
			Phone:            "+1-212-555-0199",
			LoyaltyTier:      "standard",
			DefaultCurrency:  "USD",
			AcceptsMarketing: false,
		},
	}
	if err := profileMgr.Create(ctx, bobProfile); err != nil {
		return fmt.Errorf("seed bob profile: %w", err)
	}

	aliceHome := &accounts.Address{
		AddressGenerated: accounts.AddressGenerated{
			CustomerId:        aliceProfile.Id,
			Label:             "Home",
			RecipientName:     "Alice Walker",
			Phone:             "+1-415-555-0142",
			Line1:             "742 Market Street, Suite 4B",
			City:              "San Francisco",
			State:             "CA",
			PostalCode:        "94103",
			CountryCode:       "US",
			IsDefaultShipping: true,
			IsDefaultBilling:  true,
		},
	}
	if err := addressMgr.Create(ctx, aliceHome); err != nil {
		return err
	}
	if err := addressMgr.Create(ctx, &accounts.Address{
		AddressGenerated: accounts.AddressGenerated{
			CustomerId:    bobProfile.Id,
			Label:         "Office",
			RecipientName: "Bob Mercer",
			Line1:         "350 Fifth Avenue",
			City:          "New York",
			State:         "NY",
			PostalCode:    "10118",
			CountryCode:   "US",
			IsDefaultShipping: true,
			IsDefaultBilling:  true,
		},
	}); err != nil {
		return err
	}

	// 3. Seed Categories
	catSpecs := []struct {
		Name string
		Desc string
		Sort int32
	}{
		{"Workstations", "High-performance laptops, docks, and developer displays", 1},
		{"Audio & Wearables", "Studio headphones, ANC earbuds, and smart audio gear", 2},
		{"Keyboards & Input", "Mechanical keyboards, precision mice, and desk mats", 3},
		{"Smart Home & Travel", "Matter hubs, GaN chargers, and minimalist carry", 4},
	}
	cats := make([]*catalog.Category, 0, len(catSpecs))
	for _, cs := range catSpecs {
		c := &catalog.Category{
			CategoryGenerated: catalog.CategoryGenerated{
				Name:        cs.Name,
				Description: cs.Desc,
				SortOrder:   cs.Sort,
				IsActive:    true,
			},
		}
		if err := categoryMgr.Create(ctx, c); err != nil {
			return fmt.Errorf("seed category %s: %w", cs.Name, err)
		}
		cats = append(cats, c)
	}

	// 4. Seed Tags
	tagSpecs := []struct {
		Name  string
		Color string
	}{
		{"Best Seller", "#2563eb"},
		{"New Arrival", "#059669"},
		{"Limited Edition", "#7c3aed"},
		{"Eco-Friendly", "#0d9488"},
	}
	tags := make([]*catalog.Tag, 0, len(tagSpecs))
	for _, ts := range tagSpecs {
		t := &catalog.Tag{
			TagGenerated: catalog.TagGenerated{
				Name:  ts.Name,
				Color: ts.Color,
			},
		}
		if err := tagMgr.Create(ctx, t); err != nil {
			return fmt.Errorf("seed tag %s: %w", ts.Name, err)
		}
		tags = append(tags, t)
	}

	// 5. Seed Products & Variants
	type variantSeed struct {
		SKU     string
		Name    string
		Opt1N   string
		Opt1V   string
		Opt2N   string
		Opt2V   string
		Price   float64
		Stock   int32
		Default bool
	}
	prodSpecs := []struct {
		CatIdx   int
		SKU      string
		Name     string
		Short    string
		Desc     string
		ImageURL string
		Price    float64
		Compare  float64
		Stock    int32
		Featured bool
		TagIdxs  []int
		Variants []variantSeed
	}{
		{
			CatIdx: 0, SKU: "FORGE-BOOK-16", Name: "ForgeBook Pro 16",
			Short:    "16-inch OLED workstation with 32GB unified memory and 1TB NVMe.",
			Desc:     "Engineered for software builders and creators. Features a color-calibrated 120Hz OLED display, whisper-quiet vapor chamber cooling, and 18-hour battery life.",
			ImageURL: "https://images.unsplash.com/photo-1517336714731-489689fd1ca8?auto=format&fit=crop&w=900&q=80",
			Price:    1899.00, Compare: 2099.00, Stock: 22, Featured: true, TagIdxs: []int{0, 1},
			Variants: []variantSeed{
				{SKU: "FORGE-BOOK-16-32-SG", Name: "32GB / Space Gray", Opt1N: "Memory", Opt1V: "32GB", Opt2N: "Color", Opt2V: "Space Gray", Stock: 14, Default: true},
				{SKU: "FORGE-BOOK-16-64-SL", Name: "64GB / Silver", Opt1N: "Memory", Opt1V: "64GB", Opt2N: "Color", Opt2V: "Silver", Price: 2299.00, Stock: 8},
			},
		},
		{
			CatIdx: 1, SKU: "STUDIO-ANC-1", Name: "Studio Wireless ANC Headphones",
			Short:    "Lossless USB-C & Bluetooth 5.4 over-ear headphones with 45h battery.",
			Desc:     "Reference-grade 40mm planar drivers paired with adaptive hybrid noise cancellation and memory-foam lambskin earcups.",
			ImageURL: "https://images.unsplash.com/photo-1505740420928-5e560c06d30e?auto=format&fit=crop&w=900&q=80",
			Price:    349.00, Compare: 399.00, Stock: 45, Featured: true, TagIdxs: []int{0},
			Variants: []variantSeed{
				{SKU: "STUDIO-ANC-1-OBS", Name: "Obsidian Black", Opt1N: "Finish", Opt1V: "Obsidian Black", Stock: 28, Default: true},
				{SKU: "STUDIO-ANC-1-SND", Name: "Warm Sand", Opt1N: "Finish", Opt1V: "Warm Sand", Stock: 17},
			},
		},
		{
			CatIdx: 2, SKU: "MECH-75-PRO", Name: "Tactile 75% Mechanical Keyboard",
			Short:    "CNC aluminum gasket-mount keyboard with hot-swap QMK/VIA PCB.",
			Desc:     "Machined from a solid block of 6063 aluminum with tri-mode wireless, PBT dye-sub keycaps, and pre-lubed linear switches.",
			ImageURL: "https://images.unsplash.com/photo-1587829741301-dc798b83add3?auto=format&fit=crop&w=900&q=80",
			Price:    179.00, Compare: 0, Stock: 36, Featured: true, TagIdxs: []int{0, 2},
			Variants: []variantSeed{
				{SKU: "MECH-75-PRO-LIN", Name: "Graphite / Linear", Opt1N: "Switch", Opt1V: "Linear", Opt2N: "Color", Opt2V: "Graphite", Stock: 20, Default: true},
				{SKU: "MECH-75-PRO-TAC", Name: "Silver / Tactile", Opt1N: "Switch", Opt1V: "Tactile", Opt2N: "Color", Opt2V: "Silver", Stock: 16},
			},
		},
		{
			CatIdx: 0, SKU: "DOCK-TB5-14", Name: "Thunderbolt 5 Pro Dock",
			Short:    "14-port aluminum desktop hub with 140W PD and dual 6K display output.",
			Desc:     "Single-cable desktop connectivity with 2.5GbE Ethernet, UHS-II SD 4.0 reader, and 120Gbps bandwidth.",
			ImageURL: "https://images.unsplash.com/photo-1527443224154-c4a3942d3acf?auto=format&fit=crop&w=900&q=80",
			Price:    279.00, Compare: 319.00, Stock: 18, Featured: false, TagIdxs: []int{1},
			Variants: []variantSeed{
				{SKU: "DOCK-TB5-14-STD", Name: "Anodized Slate", Opt1N: "Finish", Opt1V: "Slate", Stock: 18, Default: true},
			},
		},
		{
			CatIdx: 3, SKU: "MATTER-HUB-2", Name: "Matter Smart Sensor Hub",
			Short:    "Thread border router with air quality, temperature, and presence sensors.",
			Desc:     "Local-first home automation controller supporting Matter over Thread and HomeKit without cloud lock-in.",
			ImageURL: "https://images.unsplash.com/photo-1558089687-f282ffcbc126?auto=format&fit=crop&w=900&q=80",
			Price:    89.00, Compare: 0, Stock: 4, Featured: false, TagIdxs: []int{3},
			Variants: []variantSeed{
				{SKU: "MATTER-HUB-2-WHT", Name: "Matte White", Opt1N: "Color", Opt1V: "White", Stock: 4, Default: true},
			},
		},
		{
			CatIdx: 2, SKU: "ERG-MOUSE-8K", Name: "Precision Wireless Mouse 8K",
			Short:    "54g magnesium-alloy ergonomic mouse with 8000Hz polling.",
			Desc:     "Designed for all-day CAD and coding comfort with optical microswitches and magnetic USB-C charging dock.",
			ImageURL: "https://images.unsplash.com/photo-1527864550417-7fd91fc51a46?auto=format&fit=crop&w=900&q=80",
			Price:    119.00, Compare: 139.00, Stock: 30, Featured: false, TagIdxs: []int{1},
			Variants: []variantSeed{
				{SKU: "ERG-MOUSE-8K-BLK", Name: "Stealth Black", Opt1N: "Color", Opt1V: "Black", Stock: 30, Default: true},
			},
		},
		{
			CatIdx: 3, SKU: "GAN-140W-TRVL", Name: "140W GaN Travel Charger",
			Short:    "Compact 4-port USB-C PD 3.1 GaN charger with foldable prongs.",
			Desc:     "Powers a 16-inch laptop, tablet, and phone simultaneously with dynamic thermal balancing.",
			ImageURL: "https://images.unsplash.com/photo-1583863788434-e58a36330cf0?auto=format&fit=crop&w=900&q=80",
			Price:    79.00, Compare: 0, Stock: 55, Featured: false, TagIdxs: []int{3},
			Variants: []variantSeed{
				{SKU: "GAN-140W-TRVL-US", Name: "US/Global Kit", Opt1N: "Plug", Opt1V: "US/Global", Stock: 55, Default: true},
			},
		},
		{
			CatIdx: 1, SKU: "PULSE-PODS-2", Name: "Pulse True Wireless Earbuds",
			Short:    "Pocketable spatial-audio earbuds with multipoint Bluetooth.",
			Desc:     "IPX5 sweat-resistant earbuds with wireless charging case and crystal-clear 6-mic call isolation.",
			ImageURL: "https://images.unsplash.com/photo-1590658268037-6bf12165a8df?auto=format&fit=crop&w=900&q=80",
			Price:    149.00, Compare: 169.00, Stock: 3, Featured: true, TagIdxs: []int{1, 3},
			Variants: []variantSeed{
				{SKU: "PULSE-PODS-2-TIT", Name: "Titanium", Opt1N: "Color", Opt1V: "Titanium", Stock: 3, Default: true},
			},
		},
	}

	createdProducts := make([]*catalog.Product, 0, len(prodSpecs))
	for _, ps := range prodSpecs {
		p := &catalog.Product{
			ProductGenerated: catalog.ProductGenerated{
				CategoryId:       cats[ps.CatIdx].Id,
				Name:             ps.Name,
				Sku:              ps.SKU,
				ShortDescription: ps.Short,
				Description:      ps.Desc,
				ImageUrl:         ps.ImageURL,
				Price:            ps.Price,
				CompareAtPrice:   ps.Compare,
				StockQuantity:    ps.Stock,
				IsActive:         true,
				IsFeatured:       ps.Featured,
			},
		}
		if err := productMgr.Create(ctx, p); err != nil {
			return fmt.Errorf("seed product %s: %w", ps.Name, err)
		}
		createdProducts = append(createdProducts, p)

		for _, ti := range ps.TagIdxs {
			_ = productTagMgr.Create(ctx, &catalog.ProductTag{
				ProductTagGenerated: catalog.ProductTagGenerated{
					ProductId: p.Id,
					TagId:     tags[ti].Id,
				},
			})
		}

		for _, vs := range ps.Variants {
			pv := &catalog.ProductVariant{
				ProductVariantGenerated: catalog.ProductVariantGenerated{
					ProductId:     p.Id,
					Sku:           vs.SKU,
					Name:          vs.Name,
					Option1Name:   vs.Opt1N,
					Option1Value:  vs.Opt1V,
					Option2Name:   vs.Opt2N,
					Option2Value:  vs.Opt2V,
					PriceOverride: vs.Price,
					StockQuantity: vs.Stock,
					IsDefault:     vs.Default,
					IsActive:      true,
				},
			}
			if err := variantMgr.Create(ctx, pv); err != nil {
				return fmt.Errorf("seed variant %s: %w", vs.SKU, err)
			}
			_ = invLogMgr.Create(ctx, &inventory.InventoryLog{
				InventoryLogGenerated: inventory.InventoryLogGenerated{
					ProductId:      p.Id,
					VariantId:      pv.Id,
					ChangeType:     "restock",
					Delta:          vs.Stock,
					QuantityBefore: 0,
					ReferenceType:  "manual",
					Note:           "Initial catalog seed",
				},
			})
		}
	}

	// 6. Seed Coupons
	now := time.Now().UTC()
	coupons := []*cart.Coupon{
		{
			CouponGenerated: cart.CouponGenerated{
				Code:              "FORGE20",
				Name:              "20% Off Storewide",
				DiscountType:      "percentage",
				DiscountValue:     20.0,
				MinOrderAmount:    50.0,
				MaxDiscountAmount: 400.0,
				UsageLimit:        500,
				ValidFrom:         now.Add(-24 * time.Hour),
				ValidUntil:        now.Add(365 * 24 * time.Hour),
				IsActive:          true,
			},
		},
		{
			CouponGenerated: cart.CouponGenerated{
				Code:           "SAVE25",
				Name:           "$25 Off Orders Over $100",
				DiscountType:   "fixed",
				DiscountValue:  25.0,
				MinOrderAmount: 100.0,
				UsageLimit:     250,
				ValidFrom:      now.Add(-24 * time.Hour),
				ValidUntil:     now.Add(365 * 24 * time.Hour),
				IsActive:       true,
			},
		},
		{
			CouponGenerated: cart.CouponGenerated{
				Code:          "FREESHIP",
				Name:          "Free Express Shipping",
				DiscountType:  "free_shipping",
				DiscountValue: 0,
				UsageLimit:    1000,
				ValidFrom:     now.Add(-24 * time.Hour),
				ValidUntil:    now.Add(365 * 24 * time.Hour),
				IsActive:      true,
			},
		},
	}
	for _, c := range coupons {
		if err := couponMgr.Create(ctx, c); err != nil {
			return fmt.Errorf("seed coupon %s: %w", c.Code, err)
		}
	}

	// 7. Seed a Completed Sample Order for Alice + Verified Reviews
	snapBytes, _ := json.Marshal(map[string]string{
		"recipient_name": aliceHome.RecipientName,
		"line1":          aliceHome.Line1,
		"city":           aliceHome.City,
		"state":          aliceHome.State,
		"postal_code":    aliceHome.PostalCode,
		"country_code":   aliceHome.CountryCode,
	})
	sampleOrder := &orders.Order{
		OrderGenerated: orders.OrderGenerated{
			OrderNumber:      "ORD-20260001",
			CustomerId:       aliceProfile.Id,
			CustomerEmail:    aliceUser.Email,
			ShippingSnapshot: snapBytes,
			Subtotal:         349.00,
			DiscountAmount:   0,
			TaxAmount:        27.92,
			ShippingAmount:   0,
			Total:            376.92,
			Status:           "delivered",
			PaymentStatus:    "succeeded",
			TrackingNumber:   "1Z999AA10123456784",
			Carrier:          "UPS",
			PaidAt:           now.Add(-72 * time.Hour),
			ShippedAt:        now.Add(-48 * time.Hour),
			DeliveredAt:      now.Add(-12 * time.Hour),
		},
	}
	if err := orderMgr.Create(ctx, sampleOrder); err != nil {
		return fmt.Errorf("seed sample order: %w", err)
	}
	_ = orderItemMgr.Create(ctx, &orders.OrderItem{
		OrderItemGenerated: orders.OrderItemGenerated{
			OrderId:     sampleOrder.Id,
			ProductId:   createdProducts[1].Id,
			ProductName: createdProducts[1].Name,
			Sku:         createdProducts[1].Sku,
			VariantName: "Obsidian Black",
			Quantity:    1,
			UnitPrice:   349.00,
		},
	})
	_ = paymentMgr.Create(ctx, &orders.Payment{
		PaymentGenerated: orders.PaymentGenerated{
			OrderId:       sampleOrder.Id,
			Provider:      "demo_card",
			TransactionId: "TXN-DEMO-20260001",
			Amount:        376.92,
			Currency:      "USD",
			Status:        "succeeded",
			CardLast4:     "4242",
			PaidAt:        now.Add(-72 * time.Hour),
		},
	})

	// Seed Verified Reviews (triggers RecomputeProductRating hook automatically)
	_ = reviewMgr.Create(ctx, &catalog.ProductReview{
		ProductReviewGenerated: catalog.ProductReviewGenerated{
			ProductId:          createdProducts[1].Id,
			CustomerId:         aliceProfile.Id,
			OrderId:            sampleOrder.Id,
			Rating:             5,
			Title:              "Incredible studio clarity and comfort",
			Body:               "Wore these for a 6-hour flight and a full week of deep work. ANC is silent and USB-C lossless mode sounds fantastic.",
			IsVerifiedPurchase: true,
			Status:             "approved",
			HelpfulCount:       12,
		},
	})
	_ = reviewMgr.Create(ctx, &catalog.ProductReview{
		ProductReviewGenerated: catalog.ProductReviewGenerated{
			ProductId:          createdProducts[0].Id,
			CustomerId:         bobProfile.Id,
			Rating:             5,
			Title:              "Best Linux/Go workstation I have owned",
			Body:               "Compiles massive Go workspaces without spinning up the fans, and the 120Hz OLED panel is razor sharp.",
			IsVerifiedPurchase: false,
			Status:             "approved",
			HelpfulCount:       7,
		},
	})

	return nil
}

func ensureUser(
	ctx context.Context,
	idSys *identity.IdentitySystem,
	username, email, password, firstName, lastName string,
	isStaff, isSuperuser bool,
) (*identitymodels.User, error) {
	if existing, err := idSys.UserRepo.GetByEmail(ctx, email); err == nil && existing != nil {
		return existing, nil
	}
	hash, err := identity.HashPassword(password)
	if err != nil {
		return nil, fmt.Errorf("hash password for %s: %w", email, err)
	}
	u := &identitymodels.User{
		Username:      username,
		Email:         email,
		Password:      hash,
		FirstName:     firstName,
		LastName:      lastName,
		IsActive:      true,
		IsStaff:       isStaff,
		IsSuperuser:   isSuperuser,
		EmailVerified: true,
	}
	if err := idSys.UserRepo.Create(ctx, u); err != nil {
		return nil, fmt.Errorf("create user %s: %w", email, err)
	}
	return u, nil
}
