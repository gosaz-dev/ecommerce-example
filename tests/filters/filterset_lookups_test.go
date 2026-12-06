package filters_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/orm"
)

func TestFilterSet_HTTP_CommonLookupFamilies(t *testing.T) {
	// F-filters-010: text/numeric/between/bool/null/in proved below; date/time blocked by #561.
	app := harness.New(t)
	ctx := context.Background()
	_ = ctx

	id10 := insertProduct(t, app, "FL10-A1", "Alpha Widget", 10.00, 1, true)
	id20 := insertProduct(t, app, "FL10-B2", "Beta Widget", 20.00, 1, true)
	id30 := insertProduct(t, app, "FL10-C3", "Gamma Gadget", 30.00, 2, false)

	get := func(q string) page {
		t.Helper()
		status, p, body := getProducts(t, app, q)
		if status != http.StatusOK {
			t.Fatalf("status=%d body=%s", status, string(body))
		}
		return p
	}
	mustHave := func(p page, id int64) {
		t.Helper()
		if !hasID(p, id) {
			t.Fatalf("missing id %d in %v", id, ids(p))
		}
	}
	mustNot := func(p page, id int64) {
		t.Helper()
		if hasID(p, id) {
			t.Fatalf("unexpected id %d in %v", id, ids(p))
		}
	}

	// text lookups: contains/starts-with/ends-with
	p := get("name__icontains=beta")
	mustHave(p, id20)
	mustNot(p, id10)
	p = get("name__startswith=Alpha")
	mustHave(p, id10)
	mustNot(p, id20)
	p = get("name__endswith=Gadget")
	mustHave(p, id30)
	mustNot(p, id10)

	// numeric comparisons and between (range expressed as gte+lte)
	p = get("price__gt=20&price__lt=40")
	mustHave(p, id30)
	mustNot(p, id20)
	p = get("price__gte=10&price__lte=20")
	mustHave(p, id10)
	mustHave(p, id20)
	mustNot(p, id30)

	// boolean
	p = get("is_active=false&name__icontains=Gamma")
	mustHave(p, id30)
	mustNot(p, id10)

	// null checks (isnull)
	p = get("name__isnull=false&name__icontains=Gamma")
	mustHave(p, id30)
	p = get("name__isnull=true&name__icontains=Gamma")
	mustNot(p, id30)

	// in / not-in sets
	p = get("price__in=10,30")
	mustHave(p, id10)
	mustHave(p, id30)
	mustNot(p, id20)
	// notin: use FilterSet-level proof via viewset if supported; fall back to ORM query
	// (product viewset may not expose notin for price). Prove not-in via direct queryset.
	mgr, err := orm.NewManagerWithDB[catalog.Product]("products", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	res2, err := mgr.QuerySet().Filter(catalog.ProductFieldsInstance.Price.NotIn(10.0, 30.0)).All(context.Background())
	if err != nil {
		t.Fatalf("NotIn: %v", err)
	}
	found20, found10 := false, false
	for _, r := range res2 {
		if r.Id == id20 {
			found20 = true
		}
		if r.Id == id10 || r.Id == id30 {
			found10 = true
		}
	}
	if !found20 || found10 {
		t.Fatalf("NotIn result wrong: found20=%v found10or30=%v", found20, found10)
	}

	// date/time lookups (blocked by known bug #561 on Date/DateTime field lookups)
	past := time.Now().UTC().Add(-1 * time.Hour)
	future := time.Now().UTC().Add(24 * time.Hour)
	_, err = mgr.QuerySet().Filter(catalog.ProductFieldsInstance.CreatedAt.Gte(past)).Filter(catalog.ProductFieldsInstance.CreatedAt.Lte(future)).All(context.Background())
	if err != nil {
		if strings.Contains(err.Error(), "has type interface {}") {
			t.Skip("framework bug gosaz-dev/gosaz#561: ORM lookups on Date/DateTime fields fail the type check (date/time part of F-filters-010)")
		}
		t.Fatalf("date filter: %v", err)
	}
	res3, err := mgr.QuerySet().Filter(catalog.ProductFieldsInstance.CreatedAt.Gt(future)).Filter(catalog.ProductFieldsInstance.Id.Eq(id10)).All(context.Background())
	if err != nil {
		if strings.Contains(err.Error(), "has type interface {}") {
			t.Skip("framework bug gosaz-dev/gosaz#561: ORM lookups on Date/DateTime fields fail the type check (date/time part of F-filters-010)")
		}
		t.Fatalf("date gt future: %v", err)
	}
	if len(res3) != 0 {
		t.Fatalf("future gt should be empty, got %d", len(res3))
	}
}
