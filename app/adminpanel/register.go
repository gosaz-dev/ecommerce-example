package adminpanel

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"github.com/gosaz-dev/ecommerce-example/app/auth"
	"github.com/gosaz-dev/ecommerce-example/app/b2b"
	"github.com/gosaz-dev/ecommerce-example/app/cart"
	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/ecommerce-example/app/engagement"
	"github.com/gosaz-dev/ecommerce-example/app/fulfillment"
	"github.com/gosaz-dev/ecommerce-example/app/giftcards"
	"github.com/gosaz-dev/ecommerce-example/app/inventory"
	"github.com/gosaz-dev/ecommerce-example/app/loyalty"
	"github.com/gosaz-dev/ecommerce-example/app/notifications"
	"github.com/gosaz-dev/ecommerce-example/app/orders"
	"github.com/gosaz-dev/ecommerce-example/app/payments"
	"github.com/gosaz-dev/ecommerce-example/app/promotions"
	"github.com/gosaz-dev/ecommerce-example/app/suppliers"
	"github.com/gosaz-dev/gosaz/admin"
	"github.com/gosaz-dev/gosaz/admin/components"
	"github.com/gosaz-dev/gosaz/admin/core"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/operation"
)

//go:embed ext/*
var extAssets embed.FS

// RegisterAll delegates admin model registration to all 14 domain apps, registers
// server-driven plugins and the embedded Enterprise Ops Command Center UI extension,
// and configures a per-request live executive dashboard via core.SetDashboardFunc (Gosaz v0.7.0).
func RegisterAll(site *admin.Site, database *db.DB, runner *operation.Runner) error {
	registrars := []func() error{
		func() error { return auth.RegisterAdmin(site) },
		func() error { return catalog.RegisterAdmin(site) },
		func() error { return inventory.RegisterAdmin(site, runner) },
		func() error { return suppliers.RegisterAdmin(site, runner) },
		func() error { return b2b.RegisterAdmin(site, runner) },
		func() error { return promotions.RegisterAdmin(site) },
		func() error { return giftcards.RegisterAdmin(site) },
		func() error { return loyalty.RegisterAdmin(site) },
		func() error { return cart.RegisterAdmin(site) },
		func() error { return orders.RegisterAdmin(site, runner) },
		func() error { return payments.RegisterAdmin(site) },
		func() error { return fulfillment.RegisterAdmin(site, runner) },
		func() error { return engagement.RegisterAdmin(site) },
		func() error { return notifications.RegisterAdmin(site) },
	}
	for _, register := range registrars {
		if err := register(); err != nil {
			return err
		}
	}

	ctx := context.Background()

	// Register server-driven plugins (Analytics, Warehouse/Procurement, Enterprise B2B Desk).
	if err := site.RegisterPlugin(ctx, NewAnalyticsPlugin(database)); err != nil {
		return fmt.Errorf("register analytics plugin: %w", err)
	}
	if err := site.RegisterPlugin(ctx, NewWarehouseOpsPlugin(database)); err != nil {
		return fmt.Errorf("register warehouse-ops plugin: %w", err)
	}
	if err := site.RegisterPlugin(ctx, NewEnterpriseB2BPlugin(database)); err != nil {
		return fmt.Errorf("register b2b-desk plugin: %w", err)
	}

	// Register embedded Admin UI Extension (Live Ops Command Center + Pulse widget + field editors + action forms).
	distFS, err := fs.Sub(extAssets, "ext")
	if err != nil {
		return fmt.Errorf("sub ext fs: %w", err)
	}
	if err := site.RegisterExtension(admin.Extension{
		Name:    "commerce-ops",
		Assets:  distFS,
		Version: admin.ExtensionAPIVersion,
	}); err != nil {
		return fmt.Errorf("register commerce-ops extension: %w", err)
	}

	// Gosaz v0.7.0 per-request dynamic dashboard provider — always reflects live database state.
	core.SetDashboardFunc(func(reqCtx context.Context) (core.DashboardConfig, error) {
		var orderCount, pendingPay, readyToShip, lowStockCount, openRMAs int64
		var gmvCents, openQuotes, openPOs, giftCardLiability, b2bCreditUsed int64

		_ = database.QueryRowContext(reqCtx, `
			SELECT count(*),
			       COALESCE(SUM(total_cents), 0),
			       COUNT(*) FILTER (WHERE status = 'pending_payment'),
			       COUNT(*) FILTER (WHERE status IN ('paid', 'processing', 'partially_shipped'))
			FROM orders WHERE status <> 'cancelled'
		`).Scan(&orderCount, &gmvCents, &pendingPay, &readyToShip)
		_ = database.QueryRowContext(reqCtx, `SELECT count(*) FROM stock_items WHERE (on_hand - reserved) <= safety_stock`).Scan(&lowStockCount)
		_ = database.QueryRowContext(reqCtx, `SELECT count(*) FROM return_requests WHERE status IN ('requested', 'approved')`).Scan(&openRMAs)
		_ = database.QueryRowContext(reqCtx, `SELECT count(*) FROM quote_requests WHERE status IN ('submitted', 'approved')`).Scan(&openQuotes)
		_ = database.QueryRowContext(reqCtx, `SELECT count(*) FROM purchase_orders WHERE status IN ('submitted', 'partially_received')`).Scan(&openPOs)
		_ = database.QueryRowContext(reqCtx, `SELECT COALESCE(SUM(balance_cents), 0) FROM gift_cards WHERE status = 'active'`).Scan(&giftCardLiability)
		_ = database.QueryRowContext(reqCtx, `SELECT COALESCE(SUM(credit_used_cents), 0) FROM company_accounts WHERE status = 'approved'`).Scan(&b2bCreditUsed)

		dailySales := queryDailySales(reqCtx, database)
		whStock := queryWarehouseStock(reqCtx, database)

		statusBreakdown := []map[string]any{}
		if rows, err := database.QueryContext(reqCtx, `SELECT status, count(*) FROM orders GROUP BY status ORDER BY count(*) DESC`); err == nil {
			for rows.Next() {
				var st string
				var cnt int64
				if err := rows.Scan(&st, &cnt); err == nil {
					statusBreakdown = append(statusBreakdown, map[string]any{"name": st, "orders": cnt})
				}
			}
			_ = rows.Close()
		}

		return core.DashboardConfig{
			Title: "Gosaz Shop Enterprise Executive Dashboard",
			Layout: components.Grid(12).WithChildren(
				components.Stats("Gross Merchandise Value", fmt.Sprintf("$%.2f", float64(gmvCents)/100.0), fmt.Sprintf("%d active orders", orderCount)).WithColSpan(3),
				components.Stats("Fulfillment Queue", fmt.Sprintf("%d", pendingPay+readyToShip), fmt.Sprintf("%d unpaid · %d to ship", pendingPay, readyToShip)).WithColSpan(3),
				components.Stats("Inventory & Inbound", fmt.Sprintf("%d low / %d POs", lowStockCount, openPOs), fmt.Sprintf("%d open RMAs", openRMAs)).WithColSpan(3),
				components.Stats("B2B & Gift Cards", fmt.Sprintf("$%.2f", float64(b2bCreditUsed+giftCardLiability)/100.0), fmt.Sprintf("%d open RFQs · $%.0f GC", openQuotes, float64(giftCardLiability)/100.0)).WithColSpan(3),

				components.Chart("7-Day Revenue Trend ($)", "area", dailySales).WithColSpan(8),
				components.Chart("Orders by Status", "bar", statusBreakdown).WithColSpan(4),

				components.Chart("Multi-Warehouse Stock (On Hand vs Reserved)", "bar", whStock).WithColSpan(7),
				components.Card("Enterprise Operations Launchpad").WithColSpan(5).WithChildren(
					components.Text("Live operational queues across B2C fulfillment, multi-warehouse procurement, B2B RFQs, and customer storefront."),
					components.Button("Open Live Ops Command Center", "/ext/commerce-ops/ops-center"),
					components.Button("Sales & Revenue Analytics", "/plugins/analytics/pages/overview"),
					components.Button("Warehouse & Procurement", "/plugins/warehouse-ops/pages/overview"),
					components.Button("B2B & Wholesale Desk", "/plugins/b2b-desk/pages/overview"),
					components.Button("Open Storefront", "/"),
				),
			),
		}, nil
	})

	return nil
}
