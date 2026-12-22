package adminpanel

import (
	"context"
	"fmt"

	"github.com/gosaz-dev/gosaz/admin/components"
	"github.com/gosaz-dev/gosaz/admin/core"
	"github.com/gosaz-dev/gosaz/db"
)

// AnalyticsPlugin provides a server-driven Sales & Revenue Analytics page in the Admin sidebar.
type AnalyticsPlugin struct {
	core.BasePlugin
	db *db.DB
}

func NewAnalyticsPlugin(database *db.DB) *AnalyticsPlugin {
	return &AnalyticsPlugin{db: database}
}

func (*AnalyticsPlugin) ID() string   { return "analytics" }
func (*AnalyticsPlugin) Name() string { return "Sales Analytics" }

func (*AnalyticsPlugin) GetMenuItems() []core.MenuItem {
	return []core.MenuItem{
		{Label: "Sales Analytics", Path: "/plugins/analytics/pages/overview"},
	}
}

func (p *AnalyticsPlugin) GetPages() map[string]components.Component {
	ctx := context.Background()

	var totalOrders, paidOrders, customerCount, reviewCount int64
	var gmvCents, avgOrderCents int64
	_ = p.db.QueryRowContext(ctx, `
		SELECT count(*),
		       COUNT(*) FILTER (WHERE payment_status = 'paid'),
		       COALESCE(SUM(total_cents), 0),
		       COALESCE(AVG(total_cents)::bigint, 0)
		FROM orders WHERE status <> 'cancelled'
	`).Scan(&totalOrders, &paidOrders, &gmvCents, &avgOrderCents)
	_ = p.db.QueryRowContext(ctx, `SELECT count(*) FROM users WHERE is_staff = FALSE`).Scan(&customerCount)
	_ = p.db.QueryRowContext(ctx, `SELECT count(*) FROM reviews WHERE status = 'published'`).Scan(&reviewCount)

	catPoints := []map[string]any{}
	if rows, err := p.db.QueryContext(ctx, `
		SELECT c.name, COALESCE(SUM(oi.line_total_cents), 0) / 100.0 AS revenue
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id AND o.status <> 'cancelled'
		JOIN product_variants pv ON pv.id = oi.variant_id
		JOIN products pr ON pr.id = pv.product_id
		JOIN categories c ON c.id = pr.category_id
		GROUP BY c.name
		ORDER BY revenue DESC
	`); err == nil {
		for rows.Next() {
			var name string
			var rev float64
			if err := rows.Scan(&name, &rev); err == nil {
				catPoints = append(catPoints, map[string]any{"name": name, "revenue": rev})
			}
		}
		_ = rows.Close()
	}

	dailyPoints := queryDailySales(ctx, p.db)

	page := components.Page("Sales & Revenue Analytics").WithChildren(
		components.Grid(12).WithChildren(
			components.Stats("Gross Merchandise Value", fmt.Sprintf("$%.2f", float64(gmvCents)/100.0), fmt.Sprintf("%d active orders", totalOrders)).WithColSpan(3),
			components.Stats("Average Order Value", fmt.Sprintf("$%.2f", float64(avgOrderCents)/100.0), fmt.Sprintf("%d paid", paidOrders)).WithColSpan(3),
			components.Stats("Registered Customers", fmt.Sprintf("%d", customerCount), "storefront accounts").WithColSpan(3),
			components.Stats("Published Reviews", fmt.Sprintf("%d", reviewCount), "verified feedback").WithColSpan(3),
			components.Chart("Daily GMV Trend ($)", "line", dailyPoints).WithColSpan(7),
			components.Chart("Revenue by Category ($)", "bar", catPoints).WithColSpan(5),
		),
	)

	return map[string]components.Component{"overview": page}
}

// WarehouseOpsPlugin provides a server-driven Multi-Warehouse Fulfillment & Procurement Overview page.
type WarehouseOpsPlugin struct {
	core.BasePlugin
	db *db.DB
}

func NewWarehouseOpsPlugin(database *db.DB) *WarehouseOpsPlugin {
	return &WarehouseOpsPlugin{db: database}
}

func (*WarehouseOpsPlugin) ID() string   { return "warehouse-ops" }
func (*WarehouseOpsPlugin) Name() string { return "Warehouse & Procurement" }

func (*WarehouseOpsPlugin) GetMenuItems() []core.MenuItem {
	return []core.MenuItem{
		{Label: "Warehouse & Procurement", Path: "/plugins/warehouse-ops/pages/overview"},
	}
}

func (p *WarehouseOpsPlugin) GetPages() map[string]components.Component {
	ctx := context.Background()

	var totalOnHand, totalReserved, lowStock, pendingShipments, openPOs, inTransitTransfers int64
	_ = p.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(on_hand),0), COALESCE(SUM(reserved),0) FROM stock_items`).Scan(&totalOnHand, &totalReserved)
	_ = p.db.QueryRowContext(ctx, `SELECT count(*) FROM stock_items WHERE (on_hand - reserved) <= safety_stock`).Scan(&lowStock)
	_ = p.db.QueryRowContext(ctx, `SELECT count(*) FROM orders WHERE status IN ('paid', 'processing', 'partially_shipped')`).Scan(&pendingShipments)
	_ = p.db.QueryRowContext(ctx, `SELECT count(*) FROM purchase_orders WHERE status IN ('submitted', 'partially_received')`).Scan(&openPOs)
	_ = p.db.QueryRowContext(ctx, `SELECT count(*) FROM stock_transfers WHERE status = 'in_transit'`).Scan(&inTransitTransfers)

	whPoints := queryWarehouseStock(ctx, p.db)

	page := components.Page("Warehouse, Fulfillment & Procurement Overview").WithChildren(
		components.Grid(12).WithChildren(
			components.Stats("Total Units On Hand", fmt.Sprintf("%d", totalOnHand), fmt.Sprintf("%d reserved", totalReserved)).WithColSpan(3),
			components.Stats("Low-Stock Alerts", fmt.Sprintf("%d", lowStock), "at or below safety stock").WithColSpan(3),
			components.Stats("Orders Ready to Ship", fmt.Sprintf("%d", pendingShipments), "paid & unfulfilled").WithColSpan(3),
			components.Stats("Inbound Supply", fmt.Sprintf("%d POs · %d Trf", openPOs, inTransitTransfers), "open replenishment & transfers").WithColSpan(3),
			components.Chart("Inventory by Warehouse (On Hand vs Reserved)", "bar", whPoints).WithColSpan(8),
			components.Card("Fulfillment & Procurement Shortcuts").WithColSpan(4).WithChildren(
				components.Text("Jump directly to operational queues or manage live receiving in the Ops Command Center."),
				components.Button("Open Live Ops Command Center", "/ext/commerce-ops/ops-center"),
				components.Button("View Stock Levels", "/stock_items"),
				components.Button("View Purchase Orders", "/purchase_orders"),
				components.Button("View Stock Transfers", "/stock_transfers"),
				components.Button("View Shipments", "/shipments"),
				components.Button("View Return Requests", "/return_requests"),
			),
		),
	)

	return map[string]components.Component{"overview": page}
}

// EnterpriseB2BPlugin provides a server-driven B2B Accounts, Contract Pricing & Gift Card Desk page.
type EnterpriseB2BPlugin struct {
	core.BasePlugin
	db *db.DB
}

func NewEnterpriseB2BPlugin(database *db.DB) *EnterpriseB2BPlugin {
	return &EnterpriseB2BPlugin{db: database}
}

func (*EnterpriseB2BPlugin) ID() string   { return "b2b-desk" }
func (*EnterpriseB2BPlugin) Name() string { return "B2B & Wholesale Desk" }

func (*EnterpriseB2BPlugin) GetMenuItems() []core.MenuItem {
	return []core.MenuItem{
		{Label: "B2B & Wholesale Desk", Path: "/plugins/b2b-desk/pages/overview"},
	}
}

func (p *EnterpriseB2BPlugin) GetPages() map[string]components.Component {
	ctx := context.Background()

	var approvedAccounts, openQuotes, activePriceLists int64
	var creditLimitCents, creditUsedCents, giftCardLiability, pendingWebhooks int64
	_ = p.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FILTER (WHERE status = 'approved'),
		       COALESCE(SUM(credit_limit_cents) FILTER (WHERE status = 'approved'), 0),
		       COALESCE(SUM(credit_used_cents) FILTER (WHERE status = 'approved'), 0)
		FROM company_accounts
	`).Scan(&approvedAccounts, &creditLimitCents, &creditUsedCents)
	_ = p.db.QueryRowContext(ctx, `SELECT count(*) FROM quote_requests WHERE status IN ('submitted', 'approved')`).Scan(&openQuotes)
	_ = p.db.QueryRowContext(ctx, `SELECT count(*) FROM price_lists WHERE is_active = TRUE`).Scan(&activePriceLists)
	_ = p.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(balance_cents), 0) FROM gift_cards WHERE status = 'active'`).Scan(&giftCardLiability)
	_ = p.db.QueryRowContext(ctx, `SELECT count(*) FROM webhook_deliveries WHERE status = 'pending'`).Scan(&pendingWebhooks)

	creditPoints := []map[string]any{}
	if rows, err := p.db.QueryContext(ctx, `
		SELECT name, credit_limit_cents / 100.0, credit_used_cents / 100.0
		FROM company_accounts
		ORDER BY credit_limit_cents DESC LIMIT 8
	`); err == nil {
		for rows.Next() {
			var name string
			var lim, used float64
			if err := rows.Scan(&name, &lim, &used); err == nil {
				creditPoints = append(creditPoints, map[string]any{"name": name, "limit_usd": lim, "used_usd": used})
			}
		}
		_ = rows.Close()
	}

	page := components.Page("Enterprise B2B, Gift Cards & Integrations Desk").WithChildren(
		components.Grid(12).WithChildren(
			components.Stats("Approved B2B Accounts", fmt.Sprintf("%d", approvedAccounts), fmt.Sprintf("%d active price lists", activePriceLists)).WithColSpan(3),
			components.Stats("B2B Credit Utilization", fmt.Sprintf("$%.2f", float64(creditUsedCents)/100.0), fmt.Sprintf("of $%.2f total limit", float64(creditLimitCents)/100.0)).WithColSpan(3),
			components.Stats("Open B2B Quotes (RFQs)", fmt.Sprintf("%d", openQuotes), "submitted or approved").WithColSpan(3),
			components.Stats("Gift Card Liability", fmt.Sprintf("$%.2f", float64(giftCardLiability)/100.0), fmt.Sprintf("%d pending webhooks", pendingWebhooks)).WithColSpan(3),
			components.Chart("B2B Credit Limit vs Exposure ($)", "bar", creditPoints).WithColSpan(8),
			components.Card("B2B & Platform Shortcuts").WithColSpan(4).WithChildren(
				components.Text("Manage enterprise B2B accounts, volume pricing, gift cards, and webhook outbox records."),
				components.Button("Company Accounts", "/company_accounts"),
				components.Button("Quote Requests (RFQs)", "/quote_requests"),
				components.Button("Contract Price Lists", "/price_lists"),
				components.Button("Gift Cards", "/gift_cards"),
				components.Button("Webhook Outbox", "/webhook_deliveries"),
			),
		),
	)

	return map[string]components.Component{"overview": page}
}

func queryDailySales(ctx context.Context, database *db.DB) []map[string]any {
	points := []map[string]any{}
	rows, err := database.QueryContext(ctx, `
		SELECT TO_CHAR(d::date, 'Mon DD') AS day_label,
		       COALESCE(SUM(o.total_cents), 0) / 100.0 AS revenue
		FROM generate_series(CURRENT_DATE - INTERVAL '6 days', CURRENT_DATE, INTERVAL '1 day') AS d
		LEFT JOIN orders o ON o.placed_at::date = d::date AND o.status <> 'cancelled'
		GROUP BY d
		ORDER BY d ASC
	`)
	if err != nil {
		return points
	}
	defer rows.Close()
	for rows.Next() {
		var label string
		var rev float64
		if err := rows.Scan(&label, &rev); err == nil {
			points = append(points, map[string]any{"name": label, "revenue": rev})
		}
	}
	return points
}

func queryWarehouseStock(ctx context.Context, database *db.DB) []map[string]any {
	points := []map[string]any{}
	rows, err := database.QueryContext(ctx, `
		SELECT w.code, COALESCE(SUM(si.on_hand), 0), COALESCE(SUM(si.reserved), 0)
		FROM warehouses w
		LEFT JOIN stock_items si ON si.warehouse_id = w.id
		GROUP BY w.code, w.priority
		ORDER BY w.priority ASC
	`)
	if err != nil {
		return points
	}
	defer rows.Close()
	for rows.Next() {
		var code string
		var onHand, reserved int64
		if err := rows.Scan(&code, &onHand, &reserved); err == nil {
			points = append(points, map[string]any{"name": code, "on_hand": onHand, "reserved": reserved})
		}
	}
	return points
}
