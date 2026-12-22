package seeder

import (
	"context"
	"fmt"
	"time"

	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/identity"
)

// SeedDemo populates realistic multi-warehouse data across every domain table
// idempotently (no-op if brands already exist).
func SeedDemo(ctx context.Context, database *db.DB) error {
	var existing int
	if err := database.QueryRowContext(ctx, `SELECT count(*) FROM brands`).Scan(&existing); err != nil {
		return fmt.Errorf("check seed state: %w", err)
	}
	if existing > 0 {
		return nil
	}

	now := time.Now().UTC()

	// 1. Users (2 staff + 6 customers across loyalty tiers).
	users := []struct {
		username, email, password, first, last, display, phone, tier string
		points                                                       int64
		staff, superuser                                             bool
	}{
		{"admin", "admin@gosaz-shop.local", "AdminPass1234!", "Store", "Admin", "Store Admin", "+14155550100", "vip", 5000, true, true},
		{"manager", "manager@gosaz-shop.local", "ManagerPass123!", "Alex", "Rivera", "Alex (Ops)", "+14155550101", "gold", 1200, true, false},
		{"alice", "alice@example.com", "CustomerPass123!", "Alice", "Chen", "Alice C.", "+14155550199", "vip", 2450, false, false},
		{"bob", "bob@example.com", "CustomerPass123!", "Bob", "Patel", "Bob P.", "+15125550142", "standard", 320, false, false},
		{"clara", "clara@example.com", "CustomerPass123!", "Clara", "Lindqvist", "Clara L.", "+46705550188", "gold", 1580, false, false},
		{"david", "david@example.com", "CustomerPass123!", "David", "Kim", "David K.", "+12065550173", "silver", 740, false, false},
		{"elena", "elena@example.com", "CustomerPass123!", "Elena", "Rostova", "Elena R.", "+447700900123", "vip", 3120, false, false},
		{"frank", "frank@example.com", "CustomerPass123!", "Frank", "Moretti", "Frank M.", "+13125550164", "standard", 110, false, false},
	}

	userIDs := make(map[string]int64, len(users))
	for _, u := range users {
		hash, err := identity.HashPassword(u.password)
		if err != nil {
			return fmt.Errorf("hash password for %s: %w", u.username, err)
		}
		var uid int64
		err = database.QueryRowContext(ctx, `
			INSERT INTO users (
				username, email, password, first_name, last_name,
				is_active, is_staff, is_superuser, date_joined,
				display_name, phone, customer_tier, loyalty_points, marketing_opt_in, default_currency
			) VALUES ($1, $2, $3, $4, $5, TRUE, $6, $7, $8, $9, $10, $11, $12, TRUE, 'USD')
			ON CONFLICT (username) DO UPDATE SET display_name = EXCLUDED.display_name
			RETURNING id
		`, u.username, u.email, hash, u.first, u.last, u.staff, u.superuser, now.Add(-30*24*time.Hour), u.display, u.phone, u.tier, u.points).Scan(&uid)
		if err != nil {
			return fmt.Errorf("seed user %s: %w", u.username, err)
		}
		userIDs[u.username] = uid
	}

	// 2. Customer Addresses (shipping & billing; 1 default shipping per user).
	// Note: Alice only has a default shipping address here so TestExtendedUserAndPostgresConstraints
	// can verify inserting Alice's first default billing address succeeds.
	addrs := []struct {
		userKey, label, atype, name, phone, line1, city, state, postal, cc string
		isDef                                                              bool
	}{
		{"alice", "Home", "shipping", "Alice Chen", "+14155550199", "742 Evergreen Terrace", "San Francisco", "CA", "94107", "US", true},
		{"alice", "Studio", "shipping", "Alice Chen", "+14155550199", "550 Howard St", "San Francisco", "CA", "94105", "US", false},
		{"bob", "Home", "shipping", "Bob Patel", "+15125550142", "100 Congress Ave", "Austin", "TX", "78701", "US", true},
		{"bob", "Billing", "billing", "Bob Patel", "+15125550142", "100 Congress Ave", "Austin", "TX", "78701", "US", true},
		{"clara", "Apartment", "shipping", "Clara Lindqvist", "+46705550188", "221B Baker St", "London", "", "NW1 6XE", "GB", true},
		{"david", "Office", "shipping", "David Kim", "+12065550173", "400 Pine St", "Seattle", "WA", "98101", "US", true},
		{"elena", "Residence", "shipping", "Elena Rostova", "+447700900123", "18 Friedrichstr", "Berlin", "", "10117", "DE", true},
		{"elena", "Billing", "billing", "Elena Rostova", "+447700900123", "18 Friedrichstr", "Berlin", "", "10117", "DE", true},
		{"frank", "Home", "shipping", "Frank Moretti", "+13125550164", "233 S Wacker Dr", "Chicago", "IL", "60606", "US", true},
	}
	for _, a := range addrs {
		if _, err := database.ExecContext(ctx, `
			INSERT INTO addresses (
				user_id, label, address_type, recipient_name, phone,
				line1, city, state, postal_code, country_code, is_default, created_at, updated_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12)
		`, userIDs[a.userKey], a.label, a.atype, a.name, a.phone, a.line1, a.city, a.state, a.postal, a.cc, a.isDef, now); err != nil {
			return fmt.Errorf("seed address %s: %w", a.userKey, err)
		}
	}

	// 3. Multi-Warehouse Fulfillment Hubs (3 hubs).
	var whEast, whWest, whEU int64
	if err := database.QueryRowContext(ctx, `
		INSERT INTO warehouses (code, name, country_code, city, priority, is_active, created_at, updated_at)
		VALUES ('US-EAST', 'Newark Fulfillment Hub', 'US', 'Newark', 10, TRUE, $1, $1) RETURNING id
	`, now).Scan(&whEast); err != nil {
		return err
	}
	if err := database.QueryRowContext(ctx, `
		INSERT INTO warehouses (code, name, country_code, city, priority, is_active, created_at, updated_at)
		VALUES ('US-WEST', 'Reno Fulfillment Hub', 'US', 'Reno', 20, TRUE, $1, $1) RETURNING id
	`, now).Scan(&whWest); err != nil {
		return err
	}
	if err := database.QueryRowContext(ctx, `
		INSERT INTO warehouses (code, name, country_code, city, priority, is_active, created_at, updated_at)
		VALUES ('EU-CENT', 'Frankfurt Fulfillment Hub', 'DE', 'Frankfurt', 30, TRUE, $1, $1) RETURNING id
	`, now).Scan(&whEU); err != nil {
		return err
	}

	// 4. Brands (6 brands).
	brandMap := map[string]int64{}
	for _, b := range []struct{ name, slug, desc string }{
		{"Aether Audio", "aether-audio", "Precision studio headphones and acoustic hardware."},
		{"Nordic Craft", "nordic-craft", "Minimalist desk tools and ergonomic accessories."},
		{"Kinetix Gear", "kinetix-gear", "Durable everyday carry backpacks and travel gear."},
		{"Lumina Home", "lumina-home", "Smart ambient lighting and desk lamps."},
		{"Veloce Coffee", "veloce-coffee", "Precision pour-over kettles and burr grinders."},
		{"Terra Outdoor", "terra-outdoor", "Insulated bottles and ultralight field gear."},
	} {
		var id int64
		if err := database.QueryRowContext(ctx, `
			INSERT INTO brands (name, slug, description, is_active, created_at, updated_at)
			VALUES ($1, $2, $3, TRUE, $4, $4) RETURNING id
		`, b.name, b.slug, b.desc, now).Scan(&id); err != nil {
			return err
		}
		brandMap[b.slug] = id
	}

	// 5. Hierarchical Categories (8 categories: 5 roots + 3 subcategories).
	catMap := map[string]int64{}
	for i, c := range []struct{ name, slug, desc, parent string }{
		{"Audio", "audio", "Wireless headphones, earbuds, and desktop DACs.", ""},
		{"Workspace", "workspace", "Mechanical keyboards, stands, and desk organizers.", ""},
		{"Carry & Travel", "carry-travel", "Weatherproof packs, sleeves, and modular pouches.", ""},
		{"Lighting", "lighting", "Task lamps and smart ambient lighting.", ""},
		{"Coffee & Kitchen", "coffee-kitchen", "Precision brewers, kettles, and travel tumblers.", ""},
		{"Over-Ear Headphones", "headphones", "Reference studio and ANC over-ear headphones.", "audio"},
		{"Mechanical Keyboards", "keyboards", "Custom gasket-mount and wireless keyboards.", "workspace"},
		{"Desk Organization", "desk-org", "Monitor risers, trays, and cable management.", "workspace"},
	} {
		var parentPtr *int64
		if c.parent != "" {
			pid := catMap[c.parent]
			parentPtr = &pid
		}
		var id int64
		if err := database.QueryRowContext(ctx, `
			INSERT INTO categories (parent_id, name, slug, description, position, is_active, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, TRUE, $6, $6) RETURNING id
		`, parentPtr, c.name, c.slug, c.desc, i+1, now).Scan(&id); err != nil {
			return err
		}
		catMap[c.slug] = id
	}

	// 6. Products (12 products: 10 active, 1 draft, 1 archived), Variants (20 SKUs), Images, and Multi-Warehouse Stock.
	type seedVariant struct {
		sku, title, opts         string
		price, compareAt, cost   int64
		eastQty, westQty, euQty  int32
		safetyStock              int32
	}
	type seedProduct struct {
		brand, category, title, slug, subtitle, desc, status, img, extraImg string
		tags                                                                []string
		variants                                                            []seedVariant
	}

	catalogSeed := []seedProduct{
		{
			brand: "aether-audio", category: "audio", status: "active",
			title: "Aether Studio ANC Headphones", slug: "aether-studio-anc",
			subtitle: "45-hour lossless Bluetooth + hybrid active noise cancellation",
			desc:     "Engineered with 40mm planar drivers, plush memory foam earcups, and multi-point USB-C lossless audio.",
			img:      "https://images.unsplash.com/photo-1505740420928-5e560c06d30e?w=800",
			extraImg: "https://images.unsplash.com/photo-1484704849700-f032a568e944?w=800",
			tags:     []string{"wireless", "bestseller", "studio-grade"},
			variants: []seedVariant{
				{"AETH-ANC-BLK", "Matte Obsidian", `{"color":"Obsidian"}`, 27900, 32900, 11000, 18, 12, 10, 5},
				{"AETH-ANC-SLV", "Brushed Silver", `{"color":"Silver"}`, 27900, 32900, 11000, 10, 8, 6, 5},
			},
		},
		{
			brand: "nordic-craft", category: "workspace", status: "active",
			title: "Nordic 75% Mechanical Keyboard", slug: "nordic-75-keyboard",
			subtitle: "CNC aluminum gasket-mount wireless mechanical keyboard",
			desc:     "Hot-swappable PCB, PBT double-shot keycaps, tri-mode connectivity, and QMK/VIA programmability.",
			img:      "https://images.unsplash.com/photo-1587829741301-dc798b83add3?w=800",
			extraImg: "https://images.unsplash.com/photo-1595225476474-87563907a212?w=800",
			tags:     []string{"wireless", "ergonomic", "bestseller"},
			variants: []seedVariant{
				{"NRD-KB75-TAC", "Charcoal / Tactile", `{"color":"Charcoal","switch":"Tactile"}`, 16900, 19900, 7200, 25, 15, 12, 5},
				{"NRD-KB75-LIN", "Chalk / Linear", `{"color":"Chalk","switch":"Linear"}`, 16900, 19900, 7200, 14, 10, 8, 5},
			},
		},
		{
			brand: "kinetix-gear", category: "carry-travel", status: "active",
			title: "Kinetix Weatherproof Pack 24L", slug: "kinetix-pack-24l",
			subtitle: "Ballistic nylon commuter pack with suspended 16-inch laptop vault",
			desc:     "YKK AquaGuard zippers, magnetic sternum strap, and clamshell opening for effortless daily or weekend carry.",
			img:      "https://images.unsplash.com/photo-1553062407-98eeb64c6a62?w=800",
			tags:     []string{"travel-ready", "bestseller"},
			variants: []seedVariant{
				{"KIN-PK24-BLK", "24L / Stealth Black", `{"size":"24L","color":"Black"}`, 18500, 0, 6800, 20, 10, 9, 5},
				{"KIN-PK24-OLV", "24L / Olive Drab", `{"size":"24L","color":"Olive"}`, 18500, 0, 6800, 8, 6, 4, 5},
			},
		},
		{
			brand: "lumina-home", category: "lighting", status: "active",
			title: "Lumina Halo Desk Bar", slug: "lumina-halo-desk-bar",
			subtitle: "CRI 97 asymmetric monitor light bar with wireless rotary puck",
			desc:     "Zero screen glare, stepless 2700K-6500K color temperature control, and weighted magnetic counter-balance.",
			img:      "https://images.unsplash.com/photo-1507473885765-e6ed057f782c?w=800",
			tags:     []string{"ergonomic", "new-arrival"},
			variants: []seedVariant{
				{"LUM-BAR-BLK", "Anodized Black", `{"finish":"Black"}`, 9900, 11900, 3800, 30, 20, 15, 5},
				{"LUM-BAR-SLV", "Space Silver", `{"finish":"Silver"}`, 9900, 11900, 3800, 15, 9, 7, 5},
			},
		},
		{
			brand: "nordic-craft", category: "workspace", status: "active",
			title: "Walnut & Steel Monitor Riser", slug: "walnut-monitor-riser",
			subtitle: "Solid American walnut desk shelf with under-tray storage",
			desc:     "Hand-oiled solid walnut plank on powder-coated steel legs elevates displays to ergonomic eye level.",
			img:      "https://images.unsplash.com/photo-1527443224154-c4a3942d3acf?w=800",
			tags:     []string{"ergonomic", "eco-friendly"},
			variants: []seedVariant{
				// Keep NRD-RSR-STD at exactly 12 US-EAST + 8 US-WEST = 20 total (0 in EU) for concurrency test determinism.
				{"NRD-RSR-STD", "Standard (90cm)", `{"width":"90cm","wood":"Walnut"}`, 14500, 0, 5800, 12, 8, 0, 5},
				{"NRD-RSR-LRG", "Dual-Monitor (120cm)", `{"width":"120cm","wood":"Walnut"}`, 18900, 0, 7400, 6, 4, 3, 5},
			},
		},
		{
			brand: "aether-audio", category: "audio", status: "active",
			title: "Aether Pulse True Wireless Earbuds", slug: "aether-pulse-earbuds",
			subtitle: "IPX5 sweat-resistant earbuds with Qi wireless charging case",
			desc:     "Custom balanced armature acoustics, transparency mode, and 32 hours total playback.",
			img:      "https://images.unsplash.com/photo-1590658268037-6bf12165a8df?w=800",
			tags:     []string{"wireless", "new-arrival"},
			variants: []seedVariant{
				{"AETH-TWS-WHT", "Pearl White", `{"color":"White"}`, 12900, 14900, 4500, 24, 16, 12, 5},
				{"AETH-TWS-BLK", "Graphite Black", `{"color":"Black"}`, 12900, 14900, 4500, 19, 11, 8, 5},
			},
		},
		{
			brand: "veloce-coffee", category: "coffee-kitchen", status: "active",
			title: "Veloce Precision Gooseneck Kettle", slug: "veloce-gooseneck-kettle",
			subtitle: "PID temperature-controlled 0.9L electric pour-over kettle",
			desc:     "1-degree Celsius precision hold, built-in brew stopwatch, and matte stainless steel spout.",
			img:      "https://images.unsplash.com/photo-1517668808822-9ebb02f2a0e6?w=800",
			tags:     []string{"bestseller", "new-arrival"},
			variants: []seedVariant{
				{"VEL-KET-BLK", "Matte Black / 120V", `{"color":"Black","voltage":"120V"}`, 15900, 17900, 6200, 16, 10, 0, 5},
				{"VEL-KET-WHT", "Warm White / 120V", `{"color":"White","voltage":"120V"}`, 15900, 17900, 6200, 3, 5, 0, 5},
			},
		},
		{
			brand: "veloce-coffee", category: "coffee-kitchen", status: "active",
			title: "Veloce Flat-Burr Coffee Grinder", slug: "veloce-flat-burr-grinder",
			subtitle: "64mm steel flat burrs with anti-static ionizer and magnetic catch cup",
			desc:     "Whisper-quiet brushless motor tuned for pour-over, AeroPress, and espresso grind profiles.",
			img:      "https://images.unsplash.com/photo-1514432324607-a09d9b4aefdd?w=800",
			tags:     []string{"studio-grade", "limited-edition"},
			variants: []seedVariant{
				{"VEL-GRN-BLK", "Obsidian 64mm", `{"burr":"64mm","color":"Black"}`, 34900, 39900, 15500, 9, 4, 5, 5},
			},
		},
		{
			brand: "terra-outdoor", category: "carry-travel", status: "active",
			title: "Terra Vacuum Insulated Bottle 750ml", slug: "terra-insulated-bottle-750",
			subtitle: "Triple-wall copper-lined stainless bottle — 24h cold / 12h hot",
			desc:     "Powder-coated grip, leakproof chug cap, and recycled 18/8 food-grade steel.",
			img:      "https://images.unsplash.com/photo-1602143407151-7111542de6e8?w=800",
			tags:     []string{"travel-ready", "eco-friendly"},
			variants: []seedVariant{
				{"TER-BTL-SLG", "750ml / Slate Grey", `{"volume":"750ml","color":"Slate"}`, 3800, 4400, 1100, 45, 30, 25, 10},
				{"TER-BTL-SGE", "750ml / Sage Green", `{"volume":"750ml","color":"Sage"}`, 3800, 4400, 1100, 35, 22, 18, 10},
			},
		},
		{
			brand: "kinetix-gear", category: "carry-travel", status: "active",
			title: "Kinetix Tech Organizer Pouch", slug: "kinetix-tech-pouch",
			subtitle: "Origami-pocket cable, SSD, and GaN charger organizer",
			desc:     "Stands upright on cafe tables with magnetic pass-through charging slot.",
			img:      "https://images.unsplash.com/photo-1548036328-c9fa89d128fa?w=800",
			tags:     []string{"travel-ready", "new-arrival"},
			variants: []seedVariant{
				{"KIN-TCH-BLK", "Standard / Black", `{"color":"Black"}`, 4900, 0, 1600, 32, 18, 14, 8},
			},
		},
		{
			brand: "lumina-home", category: "lighting", status: "draft",
			title: "Lumina Architect Task Lamp (Upcoming)", slug: "lumina-architect-lamp",
			subtitle: "Articulated brushed-brass desk lamp with USB-C PD base",
			desc:     "Scheduled Q1 launch — draft listing awaiting final studio photography.",
			img:      "https://images.unsplash.com/photo-1513506003901-1e6a229e2d15?w=800",
			tags:     []string{"limited-edition"},
			variants: []seedVariant{
				{"LUM-ARC-BRS", "Brushed Brass", `{"finish":"Brass"}`, 22900, 0, 9200, 10, 0, 0, 5},
			},
		},
		{
			brand: "aether-audio", category: "audio", status: "archived",
			title: "Aether Studio Mk1 Headphones (Legacy)", slug: "aether-studio-mk1",
			subtitle: "First-generation wired studio headphones (discontinued)",
			desc:     "Replaced by Aether Studio ANC Headphones.",
			img:      "https://images.unsplash.com/photo-1546435770-a3e426bf472b?w=800",
			tags:     []string{"studio-grade"},
			variants: []seedVariant{
				{"AETH-MK1-BLK", "Legacy Black", `{"color":"Black"}`, 19900, 0, 8000, 2, 0, 0, 2},
			},
		},
	}

	// 7. Tags (8 tags).
	tagMap := map[string]int64{}
	for _, t := range []struct{ name, slug string }{
		{"Wireless", "wireless"},
		{"Ergonomic", "ergonomic"},
		{"Travel Ready", "travel-ready"},
		{"Best Seller", "bestseller"},
		{"New Arrival", "new-arrival"},
		{"Eco-Friendly", "eco-friendly"},
		{"Studio Grade", "studio-grade"},
		{"Limited Edition", "limited-edition"},
	} {
		var tid int64
		if err := database.QueryRowContext(ctx, `
			INSERT INTO tags (name, slug, created_at, updated_at)
			VALUES ($1, $2, $3, $3) RETURNING id
		`, t.name, t.slug, now).Scan(&tid); err != nil {
			return err
		}
		tagMap[t.slug] = tid
	}

	prodIDs := map[string]int64{}
	varIDs := map[string]int64{}
	stockItemIDs := map[string]int64{} // key: "CODE:SKU"

	for _, p := range catalogSeed {
		var pubAt *time.Time
		if p.status == "active" {
			t := now.Add(-14 * 24 * time.Hour)
			pubAt = &t
		}
		var prodID int64
		if err := database.QueryRowContext(ctx, `
			INSERT INTO products (
				brand_id, category_id, title, slug, subtitle, description, status,
				tax_class, attributes, seo_title, seo_description, published_at, created_at, updated_at
			) VALUES ($1, $2, $3, $4, $5, $6, $7, 'standard', '{"warranty":"2 years"}'::jsonb, $8, $9, $10, $11, $11)
			RETURNING id
		`, brandMap[p.brand], catMap[p.category], p.title, p.slug, p.subtitle, p.desc, p.status, p.title+" | Gosaz Shop", p.subtitle, pubAt, now).Scan(&prodID); err != nil {
			return fmt.Errorf("seed product %s: %w", p.slug, err)
		}
		prodIDs[p.slug] = prodID

		// Primary local SVG image + optional secondary image.
		imgURL := "/api/v1/storefront/images/" + p.slug + ".svg"
		if _, err := database.ExecContext(ctx, `
			INSERT INTO product_images (product_id, url, alt_text, position, is_primary, created_at, updated_at)
			VALUES ($1, $2, $3, 0, TRUE, $4, $4)
		`, prodID, imgURL, p.title, now); err != nil {
			return err
		}
		if p.extraImg != "" {
			_, _ = database.ExecContext(ctx, `
				INSERT INTO product_images (product_id, url, alt_text, position, is_primary, created_at, updated_at)
				VALUES ($1, $2, $3, 1, FALSE, $4, $4)
			`, prodID, "/api/v1/storefront/images/"+p.slug+"-alt.svg", p.title+" alternate angle", now)
		}

		// Product tags.
		for _, tslug := range p.tags {
			if tid, ok := tagMap[tslug]; ok {
				_, _ = database.ExecContext(ctx, `
					INSERT INTO product_tags (product_id, tag_id, created_at) VALUES ($1, $2, $3)
					ON CONFLICT DO NOTHING
				`, prodID, tid, now)
			}
		}

		// Variants & multi-warehouse stock.
		for idx, v := range p.variants {
			var cmpPtr *int64
			if v.compareAt > 0 {
				c := v.compareAt
				cmpPtr = &c
			}
			var varID int64
			if err := database.QueryRowContext(ctx, `
				INSERT INTO product_variants (
					product_id, sku, title, price_cents, compare_at_cents, cost_cents, currency,
					weight_grams, options, position, is_active, created_at, updated_at
				) VALUES ($1, $2, $3, $4, $5, $6, 'USD', 450, $7::jsonb, $8, $9, $10, $10)
				RETURNING id
			`, prodID, v.sku, v.title, v.price, cmpPtr, v.cost, v.opts, idx, p.status != "archived", now).Scan(&varID); err != nil {
				return fmt.Errorf("seed variant %s: %w", v.sku, err)
			}
			varIDs[v.sku] = varID

			whStocks := []struct {
				code string
				id   int64
				qty  int32
			}{
				{"US-EAST", whEast, v.eastQty},
				{"US-WEST", whWest, v.westQty},
				{"EU-CENT", whEU, v.euQty},
			}
			for _, wh := range whStocks {
				if wh.qty <= 0 {
					continue
				}
				var siID int64
				if err := database.QueryRowContext(ctx, `
					INSERT INTO stock_items (warehouse_id, variant_id, on_hand, reserved, safety_stock, version, created_at, updated_at)
					VALUES ($1, $2, $3, 0, $4, 1, $5, $5)
					RETURNING id
				`, wh.id, varID, wh.qty, v.safetyStock, now).Scan(&siID); err != nil {
					return err
				}
				stockItemIDs[wh.code+":"+v.sku] = siID
				if _, err := database.ExecContext(ctx, `
					INSERT INTO stock_movements (
						stock_item_id, movement_type, quantity_delta, on_hand_after, reserved_after,
						reference_type, reference_id, reason, actor_id, created_at
					) VALUES ($1, 'receive', $2, $2, 0, 'seed', $1, 'Initial warehouse stock', $3, $4)
				`, siID, wh.qty, userIDs["admin"], now.Add(-10*24*time.Hour)); err != nil {
					return err
				}
			}
		}
	}

	// 8. Collections (4 curated collections) & CollectionProducts.
	collections := []struct {
		title, slug, desc string
		products          []string
	}{
		{"Best Sellers", "best-sellers", "Our highest-rated hardware and daily carry staples.", []string{"aether-studio-anc", "nordic-75-keyboard", "kinetix-pack-24l", "veloce-gooseneck-kettle"}},
		{"Work From Home Essentials", "wfh-essentials", "Ergonomic keyboards, lighting, and desk risers.", []string{"nordic-75-keyboard", "lumina-halo-desk-bar", "walnut-monitor-riser", "aether-studio-anc"}},
		{"Travel & Commute", "travel-commute", "Built for flights, trains, and daily commutes.", []string{"kinetix-pack-24l", "kinetix-tech-pouch", "terra-insulated-bottle-750", "aether-pulse-earbuds"}},
		{"Coffee Bar Setup", "coffee-bar", "Specialty pour-over gear for home baristas.", []string{"veloce-gooseneck-kettle", "veloce-flat-burr-grinder"}},
	}
	for _, col := range collections {
		var cid int64
		if err := database.QueryRowContext(ctx, `
			INSERT INTO collections (title, slug, description, is_active, starts_at, created_at, updated_at)
			VALUES ($1, $2, $3, TRUE, $4, $4, $4) RETURNING id
		`, col.title, col.slug, col.desc, now).Scan(&cid); err != nil {
			return err
		}
		for pos, pslug := range col.products {
			if pid, ok := prodIDs[pslug]; ok {
				_, _ = database.ExecContext(ctx, `
					INSERT INTO collection_products (collection_id, product_id, position, created_at)
					VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING
				`, cid, pid, pos, now)
			}
		}
	}

	// 9. Coupons (6 coupons: 5 active + 1 expired/inactive).
	couponIDs := map[string]int64{}
	for _, c := range []struct {
		code, name, dtype string
		val, minOrder     int64
		active            bool
	}{
		{"GOSAZ20", "20% Off Orders $50+", "percentage", 20, 5000, true},
		{"SAVE25", "$25 Off Orders $100+", "fixed_amount", 2500, 10000, true},
		{"FREESHIP", "Free Standard Shipping", "free_shipping", 1, 0, true},
		{"WELCOME10", "10% First Order Welcome", "percentage", 10, 2500, true},
		{"VIP50", "$50 Off Orders $250+", "fixed_amount", 5000, 25000, true},
		{"WINTER15", "Winter Archive Promo (Ended)", "percentage", 15, 5000, false},
	} {
		var cid int64
		if err := database.QueryRowContext(ctx, `
			INSERT INTO coupons (code, name, discount_type, discount_value, min_order_cents, per_user_limit, usage_count, is_active, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, 5, 0, $6, $7, $7) RETURNING id
		`, c.code, c.name, c.dtype, c.val, c.minOrder, c.active, now).Scan(&cid); err != nil {
			return err
		}
		couponIDs[c.code] = cid
	}

	// 10. Shopping Carts & CartItems (2 active, 1 abandoned, 1 converted).
	seedCarts := []struct {
		userKey, sessTok, status, coupon string
		items                            []struct {
			sku string
			qty int32
		}
	}{
		{"clara", "", "active", "GOSAZ20", []struct {
			sku string
			qty int32
		}{{"VEL-KET-BLK", 1}, {"TER-BTL-SLG", 2}}},
		{"david", "", "active", "", []struct {
			sku string
			qty int32
		}{{"KIN-TCH-BLK", 1}, {"LUM-BAR-SLV", 1}}},
		{"", "guest-abandoned-demo-001", "abandoned", "", []struct {
			sku string
			qty int32
		}{{"VEL-GRN-BLK", 1}}},
		{"alice", "", "converted", "SAVE25", []struct {
			sku string
			qty int32
		}{{"KIN-PK24-BLK", 1}}},
	}
	for _, sc := range seedCarts {
		var uidPtr *int64
		if sc.userKey != "" {
			v := userIDs[sc.userKey]
			uidPtr = &v
		}
		var tokPtr *string
		if sc.sessTok != "" {
			s := sc.sessTok
			tokPtr = &s
		}
		var cidPtr *int64
		if sc.coupon != "" {
			v := couponIDs[sc.coupon]
			cidPtr = &v
		}
		var cartID int64
		if err := database.QueryRowContext(ctx, `
			INSERT INTO carts (user_id, session_token, coupon_id, currency, status, expires_at, created_at, updated_at)
			VALUES ($1, $2, $3, 'USD', $4, $5, $6, $6) RETURNING id
		`, uidPtr, tokPtr, cidPtr, sc.status, now.Add(7*24*time.Hour), now).Scan(&cartID); err == nil {
			for _, it := range sc.items {
				if vid, ok := varIDs[it.sku]; ok {
					var price int64
					_ = database.QueryRowContext(ctx, `SELECT price_cents FROM product_variants WHERE id = $1`, vid).Scan(&price)
					_, _ = database.ExecContext(ctx, `
						INSERT INTO cart_items (cart_id, variant_id, quantity, unit_price_snapshot_cents, created_at, updated_at)
						VALUES ($1, $2, $3, $4, $5, $5)
					`, cartID, vid, it.qty, price, now)
				}
			}
		}
	}

	// 11. Orders (10 orders across 7 days covering every lifecycle status), OrderItems, Payments,
	// Shipments, ShipmentItems, StockReservations, CouponRedemptions, Refunds, and ReturnRequests.
	aliceAddr := `{"recipient_name":"Alice Chen","line1":"742 Evergreen Terrace","city":"San Francisco","state":"CA","postal_code":"94107","country_code":"US"}`
	bobAddr := `{"recipient_name":"Bob Patel","line1":"100 Congress Ave","city":"Austin","state":"TX","postal_code":"78701","country_code":"US"}`
	claraAddr := `{"recipient_name":"Clara Lindqvist","line1":"221B Baker St","city":"London","postal_code":"NW1 6XE","country_code":"GB"}`
	elenaAddr := `{"recipient_name":"Elena Rostova","line1":"18 Friedrichstr","city":"Berlin","postal_code":"10117","country_code":"DE"}`

	type seedOrder struct {
		num, userKey, addr, status, payStatus, fulStatus, coupon string
		sku, pTitle, vTitle                                      string
		qty, fulfilled, refunded                                 int32
		unitPrice, discount, shipping                            int64
		daysAgo                                                  int
		carrier, tracking, shipStatus                            string
		whID                                                     int64
	}
	orderSeeds := []seedOrder{
		{"ORD-2026-DEMO01", "alice", aliceAddr, "delivered", "paid", "fulfilled", "", "KIN-PK24-BLK", "Kinetix Weatherproof Pack 24L", "24L / Stealth Black", 1, 1, 0, 18500, 0, 0, 2, "UPS", "TRK-DEMO-9001", "delivered", whEast},
		{"ORD-2026-DEMO02", "bob", bobAddr, "pending_payment", "unpaid", "unfulfilled", "", "AETH-TWS-WHT", "Aether Pulse True Wireless Earbuds", "Pearl White", 1, 0, 0, 12900, 0, 0, 0, "", "", "", whEast},
		{"ORD-2026-DEMO03", "alice", aliceAddr, "paid", "paid", "unfulfilled", "SAVE25", "NRD-KB75-TAC", "Nordic 75% Mechanical Keyboard", "Charcoal / Tactile", 1, 0, 0, 16900, 2500, 0, 0, "", "", "", whEast},
		{"ORD-2026-DEMO04", "bob", bobAddr, "completed", "paid", "fulfilled", "FREESHIP", "LUM-BAR-BLK", "Lumina Halo Desk Bar", "Anodized Black", 1, 1, 0, 9900, 0, 0, 4, "FedEx", "TRK-DEMO-9004", "delivered", whWest},
		{"ORD-2026-DEMO05", "clara", claraAddr, "shipped", "paid", "fulfilled", "GOSAZ20", "VEL-KET-BLK", "Veloce Precision Gooseneck Kettle", "Matte Black / 120V", 1, 1, 0, 15900, 3180, 0, 1, "DHL", "TRK-DEMO-9005", "in_transit", whEast},
		{"ORD-2026-DEMO06", "elena", elenaAddr, "completed", "paid", "fulfilled", "VIP50", "VEL-GRN-BLK", "Veloce Flat-Burr Coffee Grinder", "Obsidian 64mm", 1, 1, 0, 34900, 5000, 0, 5, "DHL", "TRK-DEMO-9006", "delivered", whEU},
		{"ORD-2026-DEMO07", "david", bobAddr, "paid", "paid", "unfulfilled", "", "TER-BTL-SLG", "Terra Vacuum Insulated Bottle 750ml", "750ml / Slate Grey", 2, 0, 0, 3800, 0, 999, 0, "", "", "", whWest},
		{"ORD-2026-DEMO08", "frank", bobAddr, "pending_payment", "unpaid", "unfulfilled", "", "KIN-TCH-BLK", "Kinetix Tech Organizer Pouch", "Standard / Black", 1, 0, 0, 4900, 0, 999, 1, "", "", "", whEast},
		{"ORD-2026-DEMO09", "clara", claraAddr, "delivered", "paid", "fulfilled", "", "NRD-KB75-LIN", "Nordic 75% Mechanical Keyboard", "Chalk / Linear", 1, 1, 0, 16900, 0, 0, 3, "UPS", "TRK-DEMO-9009", "delivered", whEast},
		{"ORD-2026-DEMO10", "frank", bobAddr, "refunded", "refunded", "returned", "", "TER-BTL-SGE", "Terra Vacuum Insulated Bottle 750ml", "750ml / Sage Green", 1, 1, 1, 3800, 0, 999, 6, "UPS", "TRK-DEMO-9010", "delivered", whEast},
	}

	orderIDs := map[string]int64{}
	orderItemIDs := map[string]int64{}
	paymentIDs := map[string]int64{}

	for _, so := range orderSeeds {
		vid := varIDs[so.sku]
		if vid == 0 {
			continue
		}
		placed := now.Add(-time.Duration(so.daysAgo)*24*time.Hour - 2*time.Hour)
		subtotal := so.unitPrice * int64(so.qty)
		taxable := subtotal - so.discount
		tax := (taxable * 800) / 10000
		total := taxable + so.shipping + tax

		var couponPtr *string
		if so.coupon != "" {
			c := so.coupon
			couponPtr = &c
		}
		var oid int64
		if err := database.QueryRowContext(ctx, `
			INSERT INTO orders (
				order_number, user_id, status, payment_status, fulfillment_status,
				currency, subtotal_cents, discount_cents, shipping_cents, tax_cents, total_cents,
				coupon_code_snapshot, shipping_address, billing_address, placed_at, created_at, updated_at
			) VALUES (
				$1, $2, $3, $4, $5,
				'USD', $6, $7, $8, $9, $10,
				$11, $12::jsonb, $12::jsonb, $13, $13, $13
			) RETURNING id
		`, so.num, userIDs[so.userKey], so.status, so.payStatus, so.fulStatus,
			subtotal, so.discount, so.shipping, tax, total, couponPtr, so.addr, placed).Scan(&oid); err != nil {
			return fmt.Errorf("seed order %s: %w", so.num, err)
		}
		orderIDs[so.num] = oid

		var oiID int64
		if err := database.QueryRowContext(ctx, `
			INSERT INTO order_items (
				order_id, variant_id, sku_snapshot, product_title_snapshot, variant_title_snapshot,
				variant_options_snapshot, quantity, fulfilled_quantity, refunded_quantity,
				unit_price_cents, discount_cents, tax_cents, line_total_cents, created_at, updated_at
			) VALUES ($1, $2, $3, $4, $5, '{}'::jsonb, $6, $7, $8, $9, $10, $11, $12, $13, $13)
			RETURNING id
		`, oid, vid, so.sku, so.pTitle, so.vTitle, so.qty, so.fulfilled, so.refunded, so.unitPrice, so.discount, tax, subtotal, placed).Scan(&oiID); err != nil {
			return err
		}
		orderItemIDs[so.num] = oiID

		// Payment record.
		pStatus := "captured"
		var capAt *time.Time
		if so.payStatus == "unpaid" {
			pStatus = "pending"
		} else {
			t := placed.Add(5 * time.Minute)
			capAt = &t
			if so.payStatus == "refunded" {
				pStatus = "refunded"
			}
		}
		var pid int64
		if err := database.QueryRowContext(ctx, `
			INSERT INTO payments (order_id, provider, provider_reference, method, status, amount_cents, currency, captured_at, created_at, updated_at)
			VALUES ($1, 'simulated', $2, 'card', $3, $4, 'USD', $5, $6, $6) RETURNING id
		`, oid, "SIM-"+so.num, pStatus, total, capAt, placed).Scan(&pid); err == nil {
			paymentIDs[so.num] = pid
		}

		// Coupon redemption if used.
		if so.coupon != "" {
			if cid, ok := couponIDs[so.coupon]; ok {
				_, _ = database.ExecContext(ctx, `UPDATE coupons SET usage_count = usage_count + 1 WHERE id = $1`, cid)
				_, _ = database.ExecContext(ctx, `
					INSERT INTO coupon_redemptions (coupon_id, user_id, order_id, discount_applied_cents, created_at)
					VALUES ($1, $2, $3, $4, $5) ON CONFLICT DO NOTHING
				`, cid, userIDs[so.userKey], oid, so.discount, placed)
			}
		}

		// Shipment & ShipmentItem if shipped/delivered.
		if so.tracking != "" {
			var delAt *time.Time
			if so.shipStatus == "delivered" {
				t := placed.Add(24 * time.Hour)
				delAt = &t
			}
			var shipID int64
			if err := database.QueryRowContext(ctx, `
				INSERT INTO shipments (order_id, warehouse_id, carrier, tracking_number, status, shipped_at, delivered_at, created_at, updated_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $6, $6) RETURNING id
			`, oid, so.whID, so.carrier, so.tracking, so.shipStatus, placed.Add(6*time.Hour), delAt).Scan(&shipID); err == nil {
				_, _ = database.ExecContext(ctx, `
					INSERT INTO shipment_items (shipment_id, order_item_id, quantity, created_at)
					VALUES ($1, $2, $3, $4)
				`, shipID, oiID, so.qty, placed.Add(6*time.Hour))
			}
		}

		// StockReservation for active unpaid orders (using stock_item without changing NRD-RSR-STD or AETH-ANC-BLK).
		if so.status == "pending_payment" {
			if siID, ok := stockItemIDs["US-EAST:"+so.sku]; ok {
				_, _ = database.ExecContext(ctx, `UPDATE stock_items SET reserved = reserved + $1 WHERE id = $2`, so.qty, siID)
				_, _ = database.ExecContext(ctx, `
					INSERT INTO stock_reservations (stock_item_id, order_id, quantity, status, expires_at, created_at, updated_at)
					VALUES ($1, $2, $3, 'active', $4, $5, $5)
				`, siID, oid, so.qty, now.Add(30*time.Minute), placed)
			}
		}
	}

	// 12. Refunds & Return Requests (3 RMAs: 1 requested, 1 approved, 1 refunded with Refund row).
	var refID int64
	if oid, ok := orderIDs["ORD-2026-DEMO10"]; ok {
		_ = database.QueryRowContext(ctx, `
			INSERT INTO refunds (payment_id, order_id, amount_cents, currency, reason, status, provider_reference, created_by_id, created_at, updated_at)
			VALUES ($1, $2, 3800, 'USD', 'Item arrived with dented box', 'succeeded', 'SIM-REF-DEMO10', $3, $4, $4) RETURNING id
		`, paymentIDs["ORD-2026-DEMO10"], oid, userIDs["admin"], now.Add(-3*24*time.Hour)).Scan(&refID)
	}

	rmas := []struct {
		num, orderNum, userKey, status, reason, notes, cond string
		refundID                                            *int64
		whID                                                *int64
	}{
		{"RMA-2026-DEMO01", "ORD-2026-DEMO01", "alice", "requested", "Preferred Olive colorway", "Unopened original packaging", "unopened", nil, nil},
		{"RMA-2026-DEMO02", "ORD-2026-DEMO09", "clara", "approved", "Switching to Tactile switches", "Return label sent via email", "opened", nil, &whEast},
		{"RMA-2026-DEMO03", "ORD-2026-DEMO10", "frank", "refunded", "Item arrived with dented box", "Restocked & refunded by ops", "damaged", &refID, &whEast},
	}
	for _, rm := range rmas {
		oid := orderIDs[rm.orderNum]
		oiID := orderItemIDs[rm.orderNum]
		if oid == 0 || oiID == 0 {
			continue
		}
		var rmaID int64
		if err := database.QueryRowContext(ctx, `
			INSERT INTO return_requests (rma_number, order_id, user_id, status, reason, customer_notes, restock_warehouse_id, refund_id, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9) RETURNING id
		`, rm.num, oid, userIDs[rm.userKey], rm.status, rm.reason, rm.notes, rm.whID, rm.refundID, now.Add(-4*time.Hour)).Scan(&rmaID); err == nil {
			_, _ = database.ExecContext(ctx, `
				INSERT INTO return_items (return_request_id, order_item_id, quantity, condition, created_at)
				VALUES ($1, $2, 1, $3, $4)
			`, rmaID, oiID, rm.cond, now.Add(-4*time.Hour))
		}
	}

	// 13. Verified-Purchase & General Product Reviews (8 reviews across products + 1 pending moderation).
	reviews := []struct {
		prodSlug, userKey, orderNum, status, title, body string
		rating                                           int32
	}{
		{"aether-studio-anc", "alice", "", "published", "Studio-grade sound and all-day comfort", "The noise cancellation on flights is phenomenal and the build feels rock solid.", 5},
		{"kinetix-pack-24l", "alice", "ORD-2026-DEMO01", "published", "Best commuter backpack I have owned", "Survived a week of Seattle rain without a drop inside. Laptop vault is super protective.", 5},
		{"lumina-halo-desk-bar", "bob", "ORD-2026-DEMO04", "published", "Zero glare on my OLED monitor", "The wireless puck makes adjusting brightness effortless during late-night coding.", 5},
		{"veloce-gooseneck-kettle", "clara", "ORD-2026-DEMO05", "published", "Precise pour flow and fast heat-up", "Holds 93C accurately for V60 pours and looks great on the counter.", 4},
		{"veloce-flat-burr-grinder", "elena", "ORD-2026-DEMO06", "published", "Incredible clarity in the cup", "Almost zero retention and noticeably quieter than my previous conical grinder.", 5},
		{"nordic-75-keyboard", "clara", "ORD-2026-DEMO09", "published", "Thocky gasket feel out of the box", "Heavy CNC frame with zero ping. VIA support worked immediately.", 5},
		{"terra-insulated-bottle-750", "david", "", "published", "Keeps ice for a full day", "Great grip texture and fits standard backpack side pockets.", 4},
		{"aether-pulse-earbuds", "frank", "", "pending", "Good sound, case slightly slippery", "Audio quality is punchy, though I wish the charging case had a matte finish.", 3},
	}
	for _, rv := range reviews {
		pid := prodIDs[rv.prodSlug]
		uid := userIDs[rv.userKey]
		if pid == 0 || uid == 0 {
			continue
		}
		var oiPtr *int64
		if rv.orderNum != "" {
			if id := orderItemIDs[rv.orderNum]; id > 0 {
				oiPtr = &id
			}
		}
		_, _ = database.ExecContext(ctx, `
			INSERT INTO reviews (product_id, user_id, order_item_id, rating, title, body, status, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)
			ON CONFLICT DO NOTHING
		`, pid, uid, oiPtr, rv.rating, rv.title, rv.body, rv.status, now)
	}

	// 14. Customer Wishlists (8 wishlist items).
	wishlists := []struct{ userKey, sku string }{
		{"alice", "VEL-GRN-BLK"},
		{"alice", "LUM-BAR-SLV"},
		{"bob", "NRD-KB75-TAC"},
		{"bob", "KIN-PK24-OLV"},
		{"clara", "AETH-ANC-SLV"},
		{"david", "NRD-RSR-LRG"},
		{"elena", "AETH-ANC-BLK"},
		{"frank", "VEL-KET-WHT"},
	}
	for _, wl := range wishlists {
		if vid, ok := varIDs[wl.sku]; ok {
			_, _ = database.ExecContext(ctx, `
				INSERT INTO wishlist_items (user_id, variant_id, created_at)
				VALUES ($1, $2, $3) ON CONFLICT DO NOTHING
			`, userIDs[wl.userKey], vid, now)
		}
	}

	// 15. Enterprise B2B Accounts, Contract Price Lists, and RFQs.
	var acmeID int64
	_ = database.QueryRowContext(ctx, `
		INSERT INTO company_accounts (name, slug, tax_id, billing_email, payment_terms, status, credit_limit_cents, credit_used_cents, currency, metadata, created_at, updated_at)
		VALUES ('Acme Design Studio', 'acme-design', 'US-94-1029384', 'ap@acme-design.example', 'net_30', 'approved', 2500000, 120000, 'USD', '{"erp":"netsuite","account_manager":"manager@gosaz-shop.local","tier":"enterprise"}'::jsonb, $1, $1)
		ON CONFLICT (slug) DO UPDATE SET updated_at = EXCLUDED.updated_at
		RETURNING id
	`, now).Scan(&acmeID)
	_, _ = database.ExecContext(ctx, `
		INSERT INTO company_accounts (name, slug, tax_id, billing_email, payment_terms, status, credit_limit_cents, credit_used_cents, currency, metadata, created_at, updated_at)
		VALUES ('Horizon Workspace Labs', 'horizon-labs', 'US-82-7741209', 'finance@horizon-labs.example', 'net_60', 'pending_review', 5000000, 0, 'USD', '{"erp":"sap","onboarding_stage":"credit_check"}'::jsonb, $1, $1)
		ON CONFLICT (slug) DO NOTHING
	`, now)

	if acmeID > 0 {
		_, _ = database.ExecContext(ctx, `
			INSERT INTO company_members (company_id, user_id, role, spending_limit_cents, is_active, created_at, updated_at)
			VALUES ($1, $2, 'admin', 1000000, TRUE, $3, $3),
			       ($1, $4, 'approver', 500000, TRUE, $3, $3)
			ON CONFLICT (company_id, user_id) DO NOTHING
		`, acmeID, userIDs["alice"], now, userIDs["clara"])

		var acmePLID, vipPLID int64
		_ = database.QueryRowContext(ctx, `
			INSERT INTO price_lists (code, name, company_id, currency, priority, is_active, created_at, updated_at)
			VALUES ('ACME-CONTRACT-2026', 'Acme Design Annual Hardware Contract', $1, 'USD', 10, TRUE, $2, $2)
			ON CONFLICT (code) DO UPDATE SET updated_at = EXCLUDED.updated_at
			RETURNING id
		`, acmeID, now).Scan(&acmePLID)
		_ = database.QueryRowContext(ctx, `
			INSERT INTO price_lists (code, name, customer_tier, currency, priority, is_active, created_at, updated_at)
			VALUES ('VIP-TIER-2026', 'VIP Customer Volume Tier Pricing', 'vip', 'USD', 50, TRUE, $1, $1)
			ON CONFLICT (code) DO UPDATE SET updated_at = EXCLUDED.updated_at
			RETURNING id
		`, now).Scan(&vipPLID)

		if acmePLID > 0 {
			if vid, ok := varIDs["AETH-ANC-BLK"]; ok {
				_, _ = database.ExecContext(ctx, `
					INSERT INTO price_list_entries (price_list_id, variant_id, min_quantity, unit_price_cents, created_at, updated_at)
					VALUES ($1, $2, 1, 24900, $3, $3), ($1, $2, 5, 22900, $3, $3)
					ON CONFLICT (price_list_id, variant_id, min_quantity) DO NOTHING
				`, acmePLID, vid, now)
			}
			if vid, ok := varIDs["NRD-KB75-LIN"]; ok {
				_, _ = database.ExecContext(ctx, `
					INSERT INTO price_list_entries (price_list_id, variant_id, min_quantity, unit_price_cents, created_at, updated_at)
					VALUES ($1, $2, 1, 16900, $3, $3), ($1, $2, 5, 15500, $3, $3)
					ON CONFLICT (price_list_id, variant_id, min_quantity) DO NOTHING
				`, acmePLID, vid, now)
			}
		}
		if vipPLID > 0 {
			if vid, ok := varIDs["LUM-BAR-BLK"]; ok {
				_, _ = database.ExecContext(ctx, `
					INSERT INTO price_list_entries (price_list_id, variant_id, min_quantity, unit_price_cents, created_at, updated_at)
					VALUES ($1, $2, 2, 10500, $3, $3)
					ON CONFLICT (price_list_id, variant_id, min_quantity) DO NOTHING
				`, vipPLID, vid, now)
			}
		}

		// Seed 2 B2B Quote Requests (1 submitted, 1 approved).
		if vid1, ok := varIDs["NRD-KB75-LIN"]; ok {
			itemsJSON := fmt.Sprintf(`[{"variant_id":%d,"sku":"NRD-KB75-LIN","title":"Graphite / Linear Switches","quantity":5,"unit_price_cents":15500,"line_total_cents":77500,"price_source":"price_list:ACME-CONTRACT-2026"}]`, vid1)
			_, _ = database.ExecContext(ctx, `
				INSERT INTO quote_requests (quote_number, company_id, requested_by_id, status, requested_items, quoted_total_cents, currency, notes, expires_at, created_at, updated_at)
				VALUES ('QT-2026-DEMO01', $1, $2, 'submitted', $3::jsonb, 77500, 'USD', 'Q1 engineering desk refresh (5 keyboards)', $4, $5, $5)
				ON CONFLICT (quote_number) DO NOTHING
			`, acmeID, userIDs["alice"], itemsJSON, now.Add(14*24*time.Hour), now)
		}
		if vid2, ok := varIDs["LUM-BAR-BLK"]; ok {
			itemsJSON := fmt.Sprintf(`[{"variant_id":%d,"sku":"LUM-BAR-BLK","title":"Matte Black","quantity":2,"unit_price_cents":10500,"line_total_cents":21000,"price_source":"price_list:VIP-TIER-2026"}]`, vid2)
			_, _ = database.ExecContext(ctx, `
				INSERT INTO quote_requests (quote_number, company_id, requested_by_id, status, requested_items, quoted_total_cents, currency, notes, expires_at, created_at, updated_at)
				VALUES ('QT-2026-DEMO02', $1, $2, 'approved', $3::jsonb, 21000, 'USD', 'Approved monitor lighting expansion', $4, $5, $5)
				ON CONFLICT (quote_number) DO NOTHING
			`, acmeID, userIDs["alice"], itemsJSON, now.Add(14*24*time.Hour), now)
		}
	}

	// 16. Digital Gift Cards & Ledger.
	giftCards := []struct {
		code, email, note string
		userKey           string
		balance           int64
	}{
		{"GIFT-VIP-100", "alice@example.com", "VIP anniversary store credit", "alice", 10000},
		{"GIFT-WELCOME-25", "bob@example.com", "Welcome promotional gift card", "bob", 2500},
	}
	for _, gc := range giftCards {
		var gcID int64
		err := database.QueryRowContext(ctx, `
			INSERT INTO gift_cards (code, initial_balance_cents, balance_cents, currency, status, issued_to_user_id, recipient_email, note, expires_at, metadata, created_at, updated_at)
			VALUES ($1, $2, $2, 'USD', 'active', $3, $4, $5, $6, '{"campaign":"enterprise_demo"}'::jsonb, $7, $7)
			ON CONFLICT (code) DO NOTHING
			RETURNING id
		`, gc.code, gc.balance, userIDs[gc.userKey], gc.email, gc.note, now.Add(365*24*time.Hour), now).Scan(&gcID)
		if err == nil && gcID > 0 {
			_, _ = database.ExecContext(ctx, `
				INSERT INTO gift_card_transactions (gift_card_id, tx_type, amount_delta_cents, balance_after_cents, actor_id, reason, created_at)
				VALUES ($1, 'issue', $2, $2, $3, $4, $5)
			`, gcID, gc.balance, userIDs["admin"], gc.note, now)
		}
	}

	// 17. Suppliers, Inbound Purchase Orders, and In-Transit Stock Transfer.
	var supAether, supNordic int64
	_ = database.QueryRowContext(ctx, `
		INSERT INTO suppliers (code, name, contact_name, contact_email, phone, lead_time_days, currency, payment_terms, status, metadata, created_at, updated_at)
		VALUES ('SUP-AETHER', 'Aether Acoustics Manufacturing', 'Kenji Sato', 'orders@aether-mfg.example', '+1-415-555-0190', 14, 'USD', 'net_30', 'active', '{"edi_capable":true,"iso_9001":true}'::jsonb, $1, $1)
		ON CONFLICT (code) DO UPDATE SET updated_at = EXCLUDED.updated_at
		RETURNING id
	`, now).Scan(&supAether)
	_ = database.QueryRowContext(ctx, `
		INSERT INTO suppliers (code, name, contact_name, contact_email, phone, lead_time_days, currency, payment_terms, status, metadata, created_at, updated_at)
		VALUES ('SUP-NORDIC', 'Nordic CNC Precision Works', 'Freja Lindqvist', 'supply@nordic-cnc.example', '+46-8-555-0122', 21, 'USD', 'net_60', 'active', '{"edi_capable":true,"region":"eu"}'::jsonb, $1, $1)
		ON CONFLICT (code) DO UPDATE SET updated_at = EXCLUDED.updated_at
		RETURNING id
	`, now).Scan(&supNordic)

	if supAether > 0 && varIDs["AETH-TWS-BLK"] > 0 {
		var poID int64
		err := database.QueryRowContext(ctx, `
			INSERT INTO purchase_orders (po_number, supplier_id, destination_warehouse_id, status, total_cost_cents, currency, expected_at, notes, created_by_id, created_at, updated_at)
			VALUES ('PO-2026-DEMO01', $1, $2, 'submitted', 144000, 'USD', $3, 'Replenish Aether Pulse earbuds at US-EAST', $4, $5, $5)
			ON CONFLICT (po_number) DO NOTHING
			RETURNING id
		`, supAether, whEast, now.Add(5*24*time.Hour), userIDs["manager"], now).Scan(&poID)
		if err == nil && poID > 0 {
			_, _ = database.ExecContext(ctx, `
				INSERT INTO purchase_order_items (purchase_order_id, variant_id, quantity_ordered, quantity_received, unit_cost_cents, created_at, updated_at)
				VALUES ($1, $2, 20, 0, 7200, $3, $3)
				ON CONFLICT DO NOTHING
			`, poID, varIDs["AETH-TWS-BLK"], now)
		}
	}
	if supNordic > 0 && varIDs["NRD-KB75-TAC"] > 0 {
		_, _ = database.ExecContext(ctx, `
			INSERT INTO stock_transfers (transfer_number, from_warehouse_id, to_warehouse_id, variant_id, quantity, status, notes, created_by_id, shipped_at, created_at, updated_at)
			VALUES ('TRF-2026-DEMO01', $1, $2, $3, 4, 'in_transit', 'Rebalance EU-CENT keyboard stock', $4, $5, $5, $5)
			ON CONFLICT (transfer_number) DO NOTHING
		`, whEast, whEU, varIDs["NRD-KB75-TAC"], userIDs["manager"], now.Add(-12*time.Hour))
	}

	// 18. Loyalty Program Rules & Ledger History.
	_, _ = database.ExecContext(ctx, `
		INSERT INTO loyalty_rules (code, name, min_tier, points_per_dollar, bonus_percent, is_active, created_at, updated_at)
		VALUES ('BASE-EARN', 'Standard 1x Earn Rate', 'standard', 1, 0, TRUE, $1, $1),
		       ('GOLD-BOOST', 'Gold 2x + 10% Bonus', 'gold', 2, 10, TRUE, $1, $1),
		       ('VIP-BOOST', 'VIP 2x + 25% Bonus', 'vip', 2, 25, TRUE, $1, $1)
		ON CONFLICT (code) DO NOTHING
	`, now)
	if aliceID := userIDs["alice"]; aliceID > 0 {
		_, _ = database.ExecContext(ctx, `
			INSERT INTO loyalty_transactions (user_id, tx_type, points_delta, balance_after, reason, created_at)
			VALUES ($1, 'earn', 1200, 1200, 'Historical VIP orders earn balance', $2),
			       ($1, 'tier_bonus', 650, 1850, 'VIP anniversary bonus points', $3)
		`, aliceID, now.Add(-10*24*time.Hour), now.Add(-3*24*time.Hour))
	}

	// 19. Webhook Endpoints (write-only HMAC secrets), Outbox Deliveries, and Back-in-Stock Alerts.
	var epERP, epBus int64
	_ = database.QueryRowContext(ctx, `
		INSERT INTO webhook_endpoints (name, url, secret, subscribed_events, is_active, failure_count, last_delivered_at, created_at, updated_at)
		VALUES ('ERP Order Sync', 'https://erp.example.internal/webhooks/orders', 'whsec_demo_erp_signing_secret_32bytes!', '["order.placed","payment.captured","b2b.quote.converted","return.refunded"]'::jsonb, TRUE, 0, $1, $1, $1)
		RETURNING id
	`, now).Scan(&epERP)
	_ = database.QueryRowContext(ctx, `
		INSERT INTO webhook_endpoints (name, url, secret, subscribed_events, is_active, failure_count, created_at, updated_at)
		VALUES ('Warehouse & Event Bus', 'https://events.example.internal/webhooks/commerce', 'whsec_demo_bus_signing_secret_32bytes!', '["*"]'::jsonb, TRUE, 0, $1, $1)
		RETURNING id
	`, now).Scan(&epBus)
	if epERP > 0 {
		_, _ = database.ExecContext(ctx, `
			INSERT INTO webhook_deliveries (endpoint_id, event_type, idempotency_key, payload, status, response_status, attempts, delivered_at, created_at, updated_at)
			VALUES ($1, 'order.placed', 'seed:order.placed:DEMO01', '{"order_number":"ORD-2026-DEMO01","total_cents":24516}'::jsonb, 'delivered', 200, 1, $2, $2, $2)
			ON CONFLICT (idempotency_key) DO NOTHING
		`, epERP, now.Add(-2*time.Hour))
	}
	if epBus > 0 {
		_, _ = database.ExecContext(ctx, `
			INSERT INTO webhook_deliveries (endpoint_id, event_type, idempotency_key, payload, status, attempts, created_at, updated_at)
			VALUES ($1, 'b2b.quote.submitted', 'seed:b2b.quote:DEMO01', '{"quote_number":"QT-2026-DEMO01","company":"Acme Design Studio"}'::jsonb, 'pending', 0, $2, $2)
			ON CONFLICT (idempotency_key) DO NOTHING
		`, epBus, now.Add(-1*time.Hour))
	}
	if vid, ok := varIDs["AETH-TWS-BLK"]; ok {
		_, _ = database.ExecContext(ctx, `
			INSERT INTO back_in_stock_alerts (user_id, email, variant_id, status, created_at, updated_at)
			VALUES ($1, 'bob@example.com', $2, 'subscribed', $3, $3)
			ON CONFLICT (email, variant_id) DO NOTHING
		`, userIDs["bob"], vid, now)
	}

	// 20. Pre-seed Admin Saved Views (filter tabs) keyed by table/route slug.
	savedViews := []struct {
		id, model, name, nameKey, filters, ordering string
	}{
		{"sv-orders-unpaid", "orders", "Pending Payment", "pending payment", `{"status":"pending_payment"}`, `["-placed_at"]`},
		{"sv-orders-ready", "orders", "Ready to Ship", "ready to ship", `{"status":"paid"}`, `["-placed_at"]`},
		{"sv-orders-delivered", "orders", "Delivered", "delivered", `{"status":"delivered"}`, `["-placed_at"]`},
		{"sv-products-active", "products", "Active Catalog", "active catalog", `{"status":"active"}`, `["-published_at"]`},
		{"sv-products-draft", "products", "Drafts", "drafts", `{"status":"draft"}`, `["-created_at"]`},
		{"sv-rma-open", "return_requests", "Needs Review", "needs review", `{"status":"requested"}`, `["-created_at"]`},
		{"sv-reviews-pending", "reviews", "Pending Moderation", "pending moderation", `{"status":"pending"}`, `["-created_at"]`},
		{"sv-quotes-open", "quote_requests", "Open RFQs", "open rfqs", `{"status":"submitted"}`, `["-created_at"]`},
		{"sv-pos-open", "purchase_orders", "Awaiting Receipt", "awaiting receipt", `{"status":"submitted"}`, `["-created_at"]`},
		{"sv-giftcards-active", "gift_cards", "Active Cards", "active cards", `{"status":"active"}`, `["-created_at"]`},
		{"sv-webhooks-pending", "webhook_deliveries", "Pending Outbox", "pending outbox", `{"status":"pending"}`, `["-created_at"]`},
	}
	adminUserKey := fmt.Sprintf("%d", userIDs["admin"])
	for _, sv := range savedViews {
		_, _ = database.ExecContext(ctx, `
			INSERT INTO gosaz_admin_saved_views (id, user_key, model, name, name_key, filters, ordering, display, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, '[]', $8, $8)
			ON CONFLICT (user_key, model, name_key) DO NOTHING
		`, sv.id, adminUserKey, sv.model, sv.name, sv.nameKey, sv.filters, sv.ordering, now)
	}

	return nil
}
