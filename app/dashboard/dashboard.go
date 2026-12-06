package dashboard

import (
	"context"
	"fmt"

	"github.com/gosaz-dev/ecommerce-example/app/accounts"
	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/ecommerce-example/app/orders"
	"github.com/gosaz-dev/gosaz/admin/components"
	"github.com/gosaz-dev/gosaz/admin/core"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/orm"
)

// Refresh queries live ORM aggregates and updates the Gosaz Admin dashboard.
func Refresh(ctx context.Context) {
	RefreshWithDB(ctx, nil)
}

// RefreshWithDB queries live ORM aggregates against database (or package-global
// managers when database is nil) and updates the Gosaz Admin dashboard.
func RefreshWithDB(ctx context.Context, database *db.DB) {
	orderMgr := orders.OrderObjects
	productMgr := catalog.ProductObjects
	customerMgr := accounts.CustomerProfileObjects
	if database != nil {
		if m, err := orm.NewManagerWithDB[orders.Order]("orders", database); err == nil {
			orderMgr = m
		}
		if m, err := orm.NewManagerWithDB[catalog.Product]("products", database); err == nil {
			productMgr = m
		}
		if m, err := orm.NewManagerWithDB[accounts.CustomerProfile]("customer_profiles", database); err == nil {
			customerMgr = m
		}
	}

	var totalRevenue float64
	var totalOrders int64
	var avgOrder float64

	if orderMgr.Database() != nil {
		paidQS := orderMgr.Exclude(orders.OrderFieldsInstance.Status.Eq("cancelled"))
		if agg, err := orm.AggregateValues(ctx, paidQS, orm.Count("id")); err == nil {
			if v, ok := agg["count"].(int64); ok {
				totalOrders = v
			}
		}
		if list, err := paidQS.All(ctx); err == nil && len(list) > 0 {
			for _, o := range list {
				totalRevenue += o.Total
			}
			avgOrder = totalRevenue / float64(len(list))
		}
	}

	var activeProducts int64
	var lowStockCount int64
	if productMgr.Database() != nil {
		if qs, err := productMgr.Filter(catalog.ProductFieldsInstance.IsActive.Eq(true)); err == nil {
			activeProducts, _ = qs.Count(ctx)
		}
		if qs, err := productMgr.Filter(catalog.ProductFieldsInstance.StockQuantity.Lte(5)); err == nil {
			lowStockCount, _ = qs.Count(ctx)
		}
	}

	var customerCount int64
	if customerMgr.Database() != nil {
		customerCount, _ = customerMgr.QuerySet().Count(ctx)
	}

	statusBreakdown := []map[string]interface{}{}
	for _, st := range []string{"pending", "paid", "processing", "shipped", "delivered", "cancelled"} {
		var c int64
		if orderMgr.Database() != nil {
			if qs, err := orderMgr.Filter(orders.OrderFieldsInstance.Status.Eq(st)); err == nil {
				c, _ = qs.Count(ctx)
			}
		}
		statusBreakdown = append(statusBreakdown, map[string]interface{}{"status": st, "count": c})
	}

	core.SetDashboard(core.DashboardConfig{
		Title: "Gosaz Commerce Overview",
		Layout: components.Grid(4).WithChildren(
			components.Stats("Gross Revenue", fmt.Sprintf("$%.2f", totalRevenue), fmt.Sprintf("%d orders", totalOrders)).
				WithColSpan(1),
			components.Stats("Average Order Value", fmt.Sprintf("$%.2f", avgOrder), "Live ORM Aggregate").
				WithColSpan(1),
			components.Stats("Active Catalog", fmt.Sprintf("%d products", activeProducts), fmt.Sprintf("%d customers", customerCount)).
				WithColSpan(1),
			components.Stats("Low Stock Alerts", fmt.Sprintf("%d items", lowStockCount), "<= 5 units").
				WithColSpan(1),
			components.Card("Orders by Status").
				WithColSpan(4).
				WithChildren(
					components.Chart("Orders", "bar", statusBreakdown).
						WithProp("dataKeys", []string{"count"}).
						WithProp("colors", []string{"#2563eb"}).
						WithProp("height", 300),
				),
		),
	})
}
