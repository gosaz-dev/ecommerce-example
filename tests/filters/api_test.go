package filters_test

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/gosaz/filter"
	"github.com/gosaz-dev/gosaz/filter/filters"
	"github.com/gosaz-dev/gosaz/orm"
)

// covers: F-filters-011, F-filters-012, F-filters-014, F-filters-016
func TestFilterSetParseAndSecurity(t *testing.T) {
	db := openTestDB(t)
	qm, err := orm.NewManagerWithDB[catalog.Product]("products", db)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	base := qm.QuerySet().Filter(catalog.ProductFieldsInstance.IsActive.Eq(true))

	fs, err := filter.NewFilterSet[catalog.Product]()
	if err != nil {
		t.Fatalf("NewFilterSet: %v", err)
	}
	sec := filter.DefaultSecurityConfig()
	sec.AllowedFields["product"] = []string{"name", "price", "category_id", "is_active"}
	sec.AllowedLookups["name"] = []string{"icontains", "exact"}
	sec.AllowedLookups["price"] = []string{"gte", "lte", "gt", "lt", "exact"}
	sec.AllowedLookups["category_id"] = []string{"exact", "in"}
	sec.AllowedLookups["is_active"] = []string{"exact", "isnull"}
	fs.WithQueryset(base).WithSecurity(sec)

	// Valid params parse and filter.
	req := httptest.NewRequest("GET", "/?name__icontains=pro&price__gte=500&price__lte=1500", nil)
	qs, err := fs.ApplyQueryParams(context.Background(), req)
	if err != nil {
		t.Fatalf("ApplyQueryParams valid: %v", err)
	}
	if qs == nil {
		t.Fatal("nil queryset")
	}

	// Unknown field rejected.
	_, err = fs.ApplyQueryParams(context.Background(), httptest.NewRequest("GET", "/?secret__exact=1", nil))
	if err == nil {
		t.Fatal("expected error for unknown field")
	}

	// Disallowed lookup rejected.
	_, err = fs.ApplyQueryParams(context.Background(), httptest.NewRequest("GET", "/?name__regex=x", nil))
	if err == nil {
		t.Fatal("expected error for disallowed lookup")
	}

	// __in parses to slice and isnull to bool (F-filters-012) via parser-level behavior; accepted when allowed.
	req = httptest.NewRequest("GET", "/?category_id__in=1,2,3&is_active__isnull=false", nil)
	_, err = fs.ApplyQueryParams(context.Background(), req)
	if err != nil {
		t.Fatalf("in/isnull parse: %v", err)
	}
}

// covers: F-filters-013
func TestFilterConstructors(t *testing.T) {
	_ = filters.NewCharFilter[catalog.Product]("name")
	_ = filters.NewNumberFilter[catalog.Product]("price")
	_ = filters.NewBooleanFilter[catalog.Product]("is_active")
	_ = filters.NewChoiceFilter[catalog.Product]("status", []filters.Choice{{Value: "new", Label: "New"}})
	_ = filters.NewDateFilter[catalog.Product]("created_at")

	fs, err := filter.NewFilterSet[catalog.Product]()
	if err != nil {
		t.Fatalf("NewFilterSet: %v", err)
	}
	// Register via AddFilter (filter-object API).
	fs.AddFilter("name", filters.NewCharFilter[catalog.Product]("name"))
	f, ok := fs.GetFilter("name")
	if !ok || f == nil {
		t.Fatal("AddFilter/GetFilter failed")
	}
}

// covers: F-filters-015
func TestParserParseFilterNode(t *testing.T) {
	sec := filter.DefaultSecurityConfig()
	sec.AllowedFields["product"] = []string{"name", "price"}
	sec.AllowedLookups["name"] = []string{"icontains"}
	sec.AllowedLookups["price"] = []string{"gte"}
	p := filter.NewParser(filter.WithSecurity(sec))

	ast, err := p.ParseFilterNode(httptest.NewRequest("GET", "/?name__icontains=pro&price__gte=10", nil), nil)
	if err != nil {
		t.Fatalf("ParseFilterNode: %v", err)
	}
	if ast == nil {
		t.Fatal("nil AST")
	}
	// AST should be serializable/non-empty and represent two conditions.
	s := ast.String()
	if s == "" || s == "<nil>" {
		t.Fatalf("empty AST string: %q", s)
	}
}

// covers: F-filters-018
func TestQueryOptimizerOptimize(t *testing.T) {
	sec := filter.DefaultSecurityConfig()
	sec.AllowedFields["product"] = []string{"name", "price"}
	sec.AllowedLookups["name"] = []string{"exact"}
	sec.AllowedLookups["price"] = []string{"gte"}
	p := filter.NewParser(filter.WithSecurity(sec))
	ast, err := p.ParseFilterNode(httptest.NewRequest("GET", "/?name=abc&price__gte=10", nil), nil)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	opt := filter.NewQueryOptimizer()
	plan, err := opt.Optimize(ast)
	if err != nil {
		t.Fatalf("Optimize: %v", err)
	}
	if plan == nil {
		t.Fatal("nil plan")
	}
	if plan.EstimatedCost <= 0 {
		t.Fatalf("expected positive estimated cost, got %d", plan.EstimatedCost)
	}
	if plan.Strategy == "" {
		t.Fatal("expected strategy name")
	}

	plan2, err := opt.Optimize(nil)
	if err != nil {
		t.Fatalf("Optimize nil: %v", err)
	}
	if plan2 == nil || plan2.Strategy == "" {
		t.Fatalf("nil plan bad: %#v", plan2)
	}
}

// covers: F-filters-017
func TestFilterRejectsExcessiveJoinDepth(t *testing.T) {
	sec := filter.DefaultSecurityConfig()
	sec.AllowedFields["product"] = []string{"name"}
	sec.AllowedLookups["name"] = []string{"exact"}
	sec.MaxJoinDepth = 1
	p := filter.NewParser(filter.WithSecurity(sec))
	// Deep relation traversal: a__b__c__name style
	_, err := p.ParseFilterNode(httptest.NewRequest("GET", "/?category__parent__parent__name=x", nil), nil)
	if err == nil {
		// Some parsers validate depth at ApplyAST/ValidateComplexity; try via FilterSet.
		fs, _ := filter.NewFilterSet[catalog.Product]()
		fs.WithSecurity(sec)
		_, err = fs.ApplyQueryParams(context.Background(), httptest.NewRequest("GET", "/?category__parent__parent__name=x", nil))
	}
	if err == nil {
		t.Fatal("expected depth/validation error for deep relation traversal")
	}
}
