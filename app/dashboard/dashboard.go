package dashboard

import (
	"context"
	"fmt"

	"github.com/forgego/ecommerce-example/app/accounts"
	"github.com/forgego/ecommerce-example/app/catalog"
	"github.com/forgego/ecommerce-example/app/orders"
	"github.com/forgego/forge/admin/components"
	"github.com/forgego/forge/admin/core"
	"github.com/forgego/forge/orm"
)

// Refresh queries live ORM aggregates and updates the Forge Admin dashboard.
func Refresh(ctx context.Context) {
	var totalRevenue float64
	var totalOrders int64
	var avgOrder float64

	if orders.OrderObjects.Database() != nil {
		paidQS := orders.OrderObjects.Exclude(orders.OrderFieldsInstance.Status.Eq("cancelled"))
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
	if catalog.ProductObjects.Database() != nil {
		if qs, err := catalog.ProductObjects.Filter(catalog.ProductFieldsInstance.IsActive.Eq(true)); err == nil {
			activeProducts, _ = qs.Count(ctx)
		}
		if qs, err := catalog.ProductObjects.Filter(catalog.ProductFieldsInstance.StockQuantity.Lte(5)); err == nil {
			lowStockCount, _ = qs.Count(ctx)
		}
	}

	var customerCount int64
	if accounts.CustomerProfileObjects.Database() != nil {
		customerCount, _ = accounts.CustomerProfileObjects.QuerySet().Count(ctx)
	}

	statusBreakdown := []map[string]interface{}{}
	for _, st := range []string{"pending", "paid", "processing", "shipped", "delivered", "cancelled"} {
		var c int64
		if orders.OrderObjects.Database() != nil {
			if qs, err := orders.OrderObjects.Filter(orders.OrderFieldsInstance.Status.Eq(st)); err == nil {
				c, _ = qs.Count(ctx)
			}
		}
		statusBreakdown = append(statusBreakdown, map[string]interface{}{"status": st, "count": c})
	}

	core.SetDashboard(core.DashboardConfig{
		Title: "Forge Commerce Overview",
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
