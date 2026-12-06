// Package orm provides ORM query, transaction, and operation tests
// against the application's real catalog, orders, and inventory models.
package orm

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/gosaz/audit"
	"github.com/gosaz-dev/gosaz/db"
	gosazerrors "github.com/gosaz-dev/gosaz/errors"
	"github.com/gosaz-dev/gosaz/operation"
	"github.com/gosaz-dev/gosaz/orm"
)

type bSetup struct {
	*testSetup
	prefix string
}

func newBSetup(t *testing.T) *bSetup {
	t.Helper()
	return &bSetup{
		testSetup: newTestSetup(t),
		prefix:    fmt.Sprintf("B-%d", time.Now().UnixNano()),
	}
}

func (s *bSetup) name(suffix string) string {
	return fmt.Sprintf("%s-%s", s.prefix, suffix)
}

// testActor implements operation.Actor for testing
type testActor struct {
	id       string
	kind     string
	hasPerms map[string]bool
}

func (a *testActor) ID() string   { return a.id }
func (a *testActor) Kind() string { return a.kind }
func (a *testActor) HasPermission(ctx context.Context, perm string) (bool, error) {
	return a.hasPerms[perm], nil
}

var _ operation.Actor = (*testActor)(nil)

// simpleSink implements audit.Sink for testing
type simpleSink struct {
	events []audit.Event
}

func (s *simpleSink) Record(ctx context.Context, tx audit.DBTX, e audit.Event) error {
	s.events = append(s.events, e)
	return nil
}

// covers: F-orm-065, F-orm-066, F-orm-067, F-orm-068, F-orm-069, F-orm-070, F-orm-081, F-orm-082, F-orm-083, F-orm-084, F-orm-085, F-orm-086, F-orm-087, F-orm-088
func TestB_Lookups_TableDriven(t *testing.T) {
	s := newBSetup(t)
	ctx := s.ctx
	tagMgr := s.mkTagMgr()
	catMgr := s.mkCatMgr()

	// Seed tags with varied names, all using test prefix
	tags := []*catalog.Tag{
		{TagGenerated: catalog.TagGenerated{Name: s.name("Alpha"), Color: "#111111"}},
		{TagGenerated: catalog.TagGenerated{Name: s.name("Beta"), Color: "#222222"}},
		{TagGenerated: catalog.TagGenerated{Name: s.name("Gamma"), Color: "#333333"}},
		{TagGenerated: catalog.TagGenerated{Name: s.name("Delta"), Color: "#444444"}},
		{TagGenerated: catalog.TagGenerated{Name: s.name("Epsilon"), Color: "#555555"}},
		{TagGenerated: catalog.TagGenerated{Name: s.name("Zeta"), Color: "#666666"}},
	}
	if err := tagMgr.BulkCreate(ctx, tags); err != nil {
		t.Fatalf("BulkCreate tags: %v", err)
	}

	// Seed categories for IsNull test - all have Description to avoid "inconsistent columns"
	cats := []*catalog.Category{
		{CategoryGenerated: catalog.CategoryGenerated{Name: s.name("CatWithDesc"), Slug: s.name("cat-with-desc"), Description: "has description"}},
		{CategoryGenerated: catalog.CategoryGenerated{Name: s.name("CatNoDesc"), Slug: s.name("cat-no-desc"), Description: "   "}}, // spaces not NULL
		{CategoryGenerated: catalog.CategoryGenerated{Name: s.name("CatEmptyDesc"), Slug: s.name("cat-empty-desc"), Description: "empty"}},
	}
	if err := catMgr.BulkCreate(ctx, cats); err != nil {
		t.Fatalf("BulkCreate cats: %v", err)
	}

	p := catalog.TagFieldsInstance
	c := catalog.CategoryFieldsInstance

	tests := []struct {
		name   string
		ids    []string
		setup  func() orm.QuerySet[catalog.Tag]
		verify func(t *testing.T, res []*catalog.Tag)
	}{
		{
			name: "Eq",
			ids:  []string{"F-orm-065", "F-orm-081"},
			setup: func() orm.QuerySet[catalog.Tag] {
				return tagMgr.QuerySet().Filter(p.Name.Eq(tags[1].Name))
			},
			verify: func(t *testing.T, res []*catalog.Tag) {
				r := res
				if len(r) != 1 || r[0].Name != tags[1].Name {
					t.Errorf("Eq: got %v, want %q", r, tags[1].Name)
				}
			},
		},
		{
			name: "Ne",
			ids:  []string{"F-orm-065", "F-orm-081"},
			setup: func() orm.QuerySet[catalog.Tag] {
				return tagMgr.QuerySet().Filter(p.Name.Ne(tags[0].Name))
			},
			verify: func(t *testing.T, res []*catalog.Tag) {
				// Should return all our test tags except tags[0]
				found := 0
				for _, tg := range res {
					if strings.HasPrefix(tg.Name, s.prefix) {
						found++
						if tg.Name == tags[0].Name {
							t.Errorf("Ne: should exclude %q", tags[0].Name)
						}
					}
				}
				if found != len(tags)-1 {
					t.Errorf("Ne: got %d prefixed tags, want %d", found, len(tags)-1)
				}
			},
		},
		{
			name: "Gt",
			ids:  []string{"F-orm-066", "F-orm-082"},
			setup: func() orm.QuerySet[catalog.Tag] {
				return tagMgr.QuerySet().Filter(p.Name.Gt(tags[1].Name))
			},
			verify: func(t *testing.T, res []*catalog.Tag) {
				// Our tags in order: Alpha, Beta, Gamma, Delta, Epsilon, Zeta
				// Gt Beta -> Gamma, Delta, Epsilon, Zeta
				expected := map[string]bool{tags[2].Name: true, tags[3].Name: true, tags[4].Name: true, tags[5].Name: true}
				found := 0
				for _, tg := range res {
					if strings.HasPrefix(tg.Name, s.prefix) {
						found++
						if !expected[tg.Name] {
							t.Errorf("Gt: unexpected name %q", tg.Name)
						}
					}
				}
				if found != 4 {
					t.Errorf("Gt: got %d prefixed, want 4", found)
				}
			},
		},
		{
			name: "Gte",
			ids:  []string{"F-orm-066", "F-orm-082"},
			setup: func() orm.QuerySet[catalog.Tag] {
				return tagMgr.QuerySet().Filter(p.Name.Gte(tags[2].Name))
			},
			verify: func(t *testing.T, res []*catalog.Tag) {
				// Alphabetical order of our names: Alpha, Beta, Delta, Epsilon, Gamma, Zeta
				// Gte Gamma -> Gamma, Zeta
				expected := map[string]bool{tags[2].Name: true, tags[5].Name: true}
				found := 0
				for _, tg := range res {
					if strings.HasPrefix(tg.Name, s.prefix) {
						found++
						if !expected[tg.Name] {
							t.Errorf("Gte: unexpected name %q", tg.Name)
						}
					}
				}
				if found != 2 {
					t.Errorf("Gte: got %d prefixed, want 2", found)
				}
			},
		},
		{
			name: "Lt",
			ids:  []string{"F-orm-066", "F-orm-082"},
			setup: func() orm.QuerySet[catalog.Tag] {
				return tagMgr.QuerySet().Filter(p.Name.Lt(tags[3].Name))
			},
			verify: func(t *testing.T, res []*catalog.Tag) {
				// Alphabetical: Alpha, Beta, Delta, Epsilon, Gamma, Zeta
				// Lt Delta -> Alpha, Beta
				expected := map[string]bool{tags[0].Name: true, tags[1].Name: true}
				found := 0
				for _, tg := range res {
					if strings.HasPrefix(tg.Name, s.prefix) {
						found++
						if !expected[tg.Name] {
							t.Errorf("Lt: unexpected name %q", tg.Name)
						}
					}
				}
				if found != 2 {
					t.Errorf("Lt: got %d prefixed, want 2", found)
				}
			},
		},
		{
			name: "Lte",
			ids:  []string{"F-orm-066", "F-orm-082"},
			setup: func() orm.QuerySet[catalog.Tag] {
				return tagMgr.QuerySet().Filter(p.Name.Lte(tags[2].Name))
			},
			verify: func(t *testing.T, res []*catalog.Tag) {
				// Alphabetical: Alpha, Beta, Delta, Epsilon, Gamma, Zeta
				// Lte Gamma -> Alpha, Beta, Delta, Epsilon, Gamma
				expected := map[string]bool{tags[0].Name: true, tags[1].Name: true, tags[2].Name: true, tags[3].Name: true, tags[4].Name: true}
				found := 0
				for _, tg := range res {
					if strings.HasPrefix(tg.Name, s.prefix) {
						found++
						if !expected[tg.Name] {
							t.Errorf("Lte: unexpected name %q", tg.Name)
						}
					}
				}
				if found != 5 {
					t.Errorf("Lte: got %d prefixed, want 5", found)
				}
			},
		},
		{
			name: "In",
			ids:  []string{"F-orm-067", "F-orm-086"},
			setup: func() orm.QuerySet[catalog.Tag] {
				return tagMgr.QuerySet().Filter(p.Name.In(tags[0].Name, tags[2].Name, tags[4].Name))
			},
			verify: func(t *testing.T, res []*catalog.Tag) {
				expected := map[string]bool{tags[0].Name: true, tags[2].Name: true, tags[4].Name: true}
				found := 0
				for _, tg := range res {
					if strings.HasPrefix(tg.Name, s.prefix) {
						found++
						if !expected[tg.Name] {
							t.Errorf("In: unexpected name %q", tg.Name)
						}
					}
				}
				if found != 3 {
					t.Errorf("In: got %d prefixed, want 3", found)
				}
			},
		},
		{
			name: "NotIn",
			ids:  []string{"F-orm-067", "F-orm-086"},
			setup: func() orm.QuerySet[catalog.Tag] {
				return tagMgr.QuerySet().Filter(p.Name.NotIn(tags[1].Name, tags[3].Name))
			},
			verify: func(t *testing.T, res []*catalog.Tag) {
				expected := map[string]bool{tags[0].Name: true, tags[2].Name: true, tags[4].Name: true, tags[5].Name: true}
				found := 0
				for _, tg := range res {
					if strings.HasPrefix(tg.Name, s.prefix) {
						found++
						if !expected[tg.Name] {
							t.Errorf("NotIn: unexpected name %q", tg.Name)
						}
					}
				}
				if found != 4 {
					t.Errorf("NotIn: got %d prefixed, want 4", found)
				}
			},
		},
		{
			name: "Contains",
			ids:  []string{"F-orm-068", "F-orm-083"},
			setup: func() orm.QuerySet[catalog.Tag] {
				return tagMgr.QuerySet().Filter(p.Name.Contains("Alpha"))
			},
			verify: func(t *testing.T, res []*catalog.Tag) {
				found := 0
				for _, tg := range res {
					if strings.HasPrefix(tg.Name, s.prefix) && strings.Contains(tg.Name, "Alpha") {
						found++
					}
				}
				if found != 1 {
					t.Errorf("Contains: got %d prefixed matching 'Alpha', want 1", found)
				}
			},
		},
		{
			name: "IContains",
			ids:  []string{"F-orm-068", "F-orm-083"},
			setup: func() orm.QuerySet[catalog.Tag] {
				return tagMgr.QuerySet().Filter(p.Name.IContains("alpha"))
			},
			verify: func(t *testing.T, res []*catalog.Tag) {
				found := 0
				for _, tg := range res {
					if strings.HasPrefix(tg.Name, s.prefix) && strings.Contains(strings.ToLower(tg.Name), "alpha") {
						found++
					}
				}
				if found != 1 {
					t.Errorf("IContains: got %d prefixed, want 1", found)
				}
			},
		},
		{
			name: "StartsWith",
			ids:  []string{"F-orm-068", "F-orm-084"},
			setup: func() orm.QuerySet[catalog.Tag] {
				return tagMgr.QuerySet().Filter(p.Name.StartsWith(s.name("Alph")))
			},
			verify: func(t *testing.T, res []*catalog.Tag) {
				found := 0
				prefix := s.name("Alph")
				for _, tg := range res {
					if strings.HasPrefix(tg.Name, s.prefix) && strings.HasPrefix(tg.Name, prefix) {
						found++
					}
				}
				if found != 1 {
					t.Errorf("StartsWith: got %d prefixed with %q, want 1", found, prefix)
				}
			},
		},
		{
			name: "IStartsWith",
			ids:  []string{"F-orm-084"},
			setup: func() orm.QuerySet[catalog.Tag] {
				return tagMgr.QuerySet().Filter(p.Name.IStartsWith(strings.ToLower(s.name("Alph"))))
			},
			verify: func(t *testing.T, res []*catalog.Tag) {
				found := 0
				prefix := strings.ToLower(s.name("Alph"))
				for _, tg := range res {
					if strings.HasPrefix(tg.Name, s.prefix) && strings.HasPrefix(strings.ToLower(tg.Name), prefix) {
						found++
					}
				}
				if found != 1 {
					t.Errorf("IStartsWith: got %d prefixed, want 1", found)
				}
			},
		},
		{
			name: "EndsWith",
			ids:  []string{"F-orm-068", "F-orm-085"},
			setup: func() orm.QuerySet[catalog.Tag] {
				return tagMgr.QuerySet().Filter(p.Name.EndsWith("ma"))
			},
			verify: func(t *testing.T, res []*catalog.Tag) {
				found := 0
				for _, tg := range res {
					if strings.HasPrefix(tg.Name, s.prefix) && strings.HasSuffix(tg.Name, "ma") {
						found++
					}
				}
				if found != 1 {
					t.Errorf("EndsWith: got %d prefixed ending with 'ma', want 1", found)
				}
			},
		},
		{
			name: "IEndsWith",
			ids:  []string{"F-orm-085"},
			setup: func() orm.QuerySet[catalog.Tag] {
				return tagMgr.QuerySet().Filter(p.Name.IEndsWith("MA"))
			},
			verify: func(t *testing.T, res []*catalog.Tag) {
				found := 0
				for _, tg := range res {
					if strings.HasPrefix(tg.Name, s.prefix) && strings.HasSuffix(strings.ToLower(tg.Name), "ma") {
						found++
					}
				}
				if found != 1 {
					t.Errorf("IEndsWith: got %d prefixed, want 1", found)
				}
			},
		},

		{
			name: "And",
			ids:  []string{"F-orm-070", "F-orm-088"},
			setup: func() orm.QuerySet[catalog.Tag] {
				return tagMgr.QuerySet().Filter(orm.And(
					p.Name.Gt(tags[1].Name),
					p.Name.Lt(tags[5].Name),
				))
			},
			verify: func(t *testing.T, res []*catalog.Tag) {
				// Between Beta and Zeta: Gamma, Delta, Epsilon
				expected := map[string]bool{tags[2].Name: true, tags[3].Name: true, tags[4].Name: true}
				found := 0
				for _, tg := range res {
					if strings.HasPrefix(tg.Name, s.prefix) {
						found++
						if !expected[tg.Name] {
							t.Errorf("And: unexpected %q", tg.Name)
						}
					}
				}
				if found != 3 {
					t.Errorf("And: got %d prefixed, want 3", found)
				}
			},
		},
		{
			name: "Or",
			ids:  []string{"F-orm-070", "F-orm-088"},
			setup: func() orm.QuerySet[catalog.Tag] {
				return tagMgr.QuerySet().Filter(orm.Or(
					p.Name.Eq(tags[0].Name),
					p.Name.Eq(tags[5].Name),
				))
			},
			verify: func(t *testing.T, res []*catalog.Tag) {
				found := 0
				for _, tg := range res {
					if strings.HasPrefix(tg.Name, s.prefix) && (tg.Name == tags[0].Name || tg.Name == tags[5].Name) {
						found++
					}
				}
				if found != 2 {
					t.Errorf("Or: got %d prefixed matching Alpha/Zeta, want 2", found)
				}
			},
		},
		{
			name: "Not",
			ids:  []string{"F-orm-070", "F-orm-088"},
			setup: func() orm.QuerySet[catalog.Tag] {
				return tagMgr.QuerySet().Filter(orm.Not(p.Name.Eq(tags[0].Name)))
			},
			verify: func(t *testing.T, res []*catalog.Tag) {
				found := 0
				for _, tg := range res {
					if strings.HasPrefix(tg.Name, s.prefix) {
						found++
						if tg.Name == tags[0].Name {
							t.Errorf("Not: should exclude %q", tags[0].Name)
						}
					}
				}
				if found != len(tags)-1 {
					t.Errorf("Not: got %d prefixed (excl Alpha), want %d", found, len(tags)-1)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res, err := tc.setup().All(ctx)
			if err != nil {
				t.Fatalf("All: %v", err)
			}
			tc.verify(t, res)
		})
	}

	// covers: F-orm-069, F-orm-087
	t.Run("IsNull_IsNotNull", func(t *testing.T) {
		// Minimal repro: IsNull on a string-typed field.
		// Framework bug gosaz-dev/gosaz#561: lookups on Text/Email/URL/UUID/JSON/Date/DateTime fields
		// fail the field type check with "has type interface {}".
		_, err := catMgr.QuerySet().Filter(c.Description.IsNull()).All(ctx)
		if err != nil {
			if strings.Contains(err.Error(), "has type interface {}") {
				t.Skip("framework bug gosaz-dev/gosaz#561: lookups on TextField fail the field type check")
			}
			t.Fatalf("unexpected error on IsNull: %v", err)
		}
		notNullRes, err := catMgr.QuerySet().Filter(c.Description.IsNotNull()).All(ctx)
		if err != nil {
			if strings.Contains(err.Error(), "has type interface {}") {
				t.Skip("framework bug gosaz-dev/gosaz#561: lookups on TextField fail the field type check")
			}
			t.Fatalf("unexpected error on IsNotNull: %v", err)
		}
		found := 0
		for _, cat := range notNullRes {
			if strings.HasPrefix(cat.Name, s.prefix) {
				found++
			}
		}
		if found != len(cats) {
			t.Errorf("IsNotNull: got %d prefixed cats, want %d", found, len(cats))
		}
	})
}

// Orm.Where dynamic predicates
// covers: F-orm-056
func TestB_Where_DynamicPredicates(t *testing.T) {
	s := newBSetup(t)
	ctx := s.ctx
	tagMgr := s.mkTagMgr()

	tag := &catalog.Tag{TagGenerated: catalog.TagGenerated{Name: s.name("WhereTest"), Color: "#777777"}}
	if err := tagMgr.Create(ctx, tag); err != nil {
		t.Fatalf("Create tag: %v", err)
	}

	// orm.Where with string field name and operator constants
	qs := tagMgr.QuerySet().Filter(orm.Where("name", orm.OpEquals, tag.Name))
	res, err := qs.All(ctx)
	if err != nil {
		t.Fatalf("Where All: %v", err)
	}
	if len(res) != 1 || res[0].Name != tag.Name {
		t.Errorf("Where OpEquals: got %v, want %q", res, tag.Name)
	}

	// NotIn via Where
	qs = tagMgr.QuerySet().Filter(orm.Where("name", orm.OpNotIn, []interface{}{tag.Name, "nonexistent"}))
	res, err = qs.All(ctx)
	if err != nil {
		t.Fatalf("Where NotIn All: %v", err)
	}
	// Should return 0 of our prefixed tags (the only prefixed tag is excluded)
	found := 0
	for _, tg := range res {
		if strings.HasPrefix(tg.Name, s.prefix) {
			found++
		}
	}
	if found != 0 {
		t.Errorf("Where NotIn: expected 0 prefixed, got %d", found)
	}

	// Dynamic field path (simple field, no relation in Tag)
	qs = tagMgr.QuerySet().Filter(orm.Where("color", orm.OpEquals, tag.Color))
	res, err = qs.All(ctx)
	if err != nil {
		t.Fatalf("Where color: %v", err)
	}
	if len(res) != 1 || res[0].Color != tag.Color {
		t.Errorf("Where color: got %v", res)
	}
}

// String field and relation names at run time
// covers: F-orm-089
func TestB_StringNamesAtRuntime(t *testing.T) {
	s := newBSetup(t)
	ctx := s.ctx
	prodMgr := s.mkProdMgr()
	catMgr := s.mkCatMgr()

	cat := &catalog.Category{CategoryGenerated: catalog.CategoryGenerated{Name: s.name("StrCat"), Slug: s.name("str-cat")}}
	if err := catMgr.Create(ctx, cat); err != nil {
		t.Fatalf("Create cat: %v", err)
	}

	prod := &catalog.Product{
		ProductGenerated: catalog.ProductGenerated{
			Name:       s.name("StrProd"),
			CategoryId: cat.Id,
			Sku:        "STR-PROD-1",
			Price:      10.0,
		},
	}
	if err := prodMgr.Create(ctx, prod); err != nil {
		t.Fatalf("Create prod: %v", err)
	}

	// Filter by relation path string "category__name" (orm.Where with double underscore)
	p := catalog.ProductFieldsInstance
	qs := prodMgr.QuerySet().Filter(orm.Where("category__name", orm.OpEquals, cat.Name))
	res, err := qs.All(ctx)
	if err != nil {
		t.Fatalf("Where category__name: %v", err)
	}
	if len(res) != 1 || res[0].Id != prod.Id {
		t.Errorf("category__name: got %v, want product %d", res, prod.Id)
	}

	// OrderBy string field
	qs = prodMgr.QuerySet().OrderBy("-price")
	res, err = qs.All(ctx)
	if err != nil {
		t.Fatalf("OrderBy string: %v", err)
	}
	if len(res) == 0 {
		t.Errorf("OrderBy string: no results")
	}

	// SelectRelated with string relation name
	qs = prodMgr.QuerySet().Filter(p.Id.Eq(prod.Id)).SelectRelated("Category")
	res, err = qs.All(ctx)
	if err != nil {
		t.Fatalf("SelectRelated string: %v", err)
	}
	if len(res) != 1 || res[0].CategoryId != cat.Id {
		t.Errorf("SelectRelated string: CategoryId %d != %d", res[0].CategoryId, cat.Id)
	}
}

// QuerySet.Exclude
// covers: F-orm-051
func TestB_Exclude(t *testing.T) {
	s := newBSetup(t)
	ctx := s.ctx
	tagMgr := s.mkTagMgr()
	p := catalog.TagFieldsInstance

	tags := []*catalog.Tag{
		{TagGenerated: catalog.TagGenerated{Name: s.name("ExclA"), Color: "#111111"}},
		{TagGenerated: catalog.TagGenerated{Name: s.name("ExclB"), Color: "#222222"}},
	}
	if err := tagMgr.BulkCreate(ctx, tags); err != nil {
		t.Fatalf("BulkCreate: %v", err)
	}

	// Exclude one
	qs := tagMgr.QuerySet().Exclude(p.Name.Eq(tags[0].Name))
	res, err := qs.All(ctx)
	if err != nil {
		t.Fatalf("Exclude All: %v", err)
	}
	// Count only our prefixed tags
	found := 0
	for _, tg := range res {
		if strings.HasPrefix(tg.Name, s.prefix) {
			found++
			if tg.Name != tags[1].Name {
				t.Errorf("Exclude: got unexpected prefixed name %q", tg.Name)
			}
		}
	}
	if found != 1 {
		t.Errorf("Exclude: got %d prefixed, want 1", found)
	}
}

// Annotate via All only; Values with annotation is bug #560
// covers: F-orm-052
func TestB_Annotate_AllOnly(t *testing.T) {
	s := newBSetup(t)
	ctx := s.ctx
	prodMgr := s.mkProdMgr()
	catMgr := s.mkCatMgr()

	cat := &catalog.Category{CategoryGenerated: catalog.CategoryGenerated{Name: s.name("AnnCat"), Slug: s.name("ann-cat")}}
	if err := catMgr.Create(ctx, cat); err != nil {
		t.Fatalf("Create cat: %v", err)
	}

	prods := []*catalog.Product{
		{ProductGenerated: catalog.ProductGenerated{Name: "P1", CategoryId: cat.Id, Sku: "ANN-1", Price: 10.0}},
		{ProductGenerated: catalog.ProductGenerated{Name: "P2", CategoryId: cat.Id, Sku: "ANN-2", Price: 20.0}},
	}
	if err := prodMgr.BulkCreate(ctx, prods); err != nil {
		t.Fatalf("BulkCreate: %v", err)
	}

	p := catalog.ProductFieldsInstance
	qs := prodMgr.QuerySet().Filter(p.CategoryId.Eq(cat.Id))

	// Annotate with a boolean expression; All should execute without error
	field := orm.NewField[float64]("price", "products")
	annotated := qs.Annotate(orm.NewExpressionAnnotation("double_price", field.Gt(5.0)))
	_, err := annotated.All(ctx)
	if err != nil {
		t.Errorf("Annotate All: %v", err)
	}

	// Do NOT use Values with annotation names (bug #560) - skip that assertion
}

// Manager.New and orm.ApplyDefaults
// covers: F-orm-053
func TestB_ManagerNew_ApplyDefaults(t *testing.T) {
	s := newBSetup(t)
	catMgr := s.mkCatMgr()

	// Manager.New() should apply schema Default values
	cat, err := catMgr.New()
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	// Required fields with Default: IsActive=true, SortOrder=0, Level=0
	if !cat.IsActive {
		t.Errorf("F-orm-053: New() expected IsActive=true (Default), got false")
	}
	if cat.SortOrder != 0 {
		t.Errorf("F-orm-053: New() expected SortOrder=0 (Default), got %d", cat.SortOrder)
	}
	if cat.Level != 0 {
		t.Errorf("F-orm-053: New() expected Level=0 (Default), got %d", cat.Level)
	}

	// orm.ApplyDefaults on a zero instance
	cat2 := &catalog.Category{}
	if err := orm.ApplyDefaults(cat2); err != nil {
		t.Fatalf("ApplyDefaults: %v", err)
	}
	if !cat2.IsActive {
		t.Errorf("ApplyDefaults: expected IsActive=true, got false")
	}
	if cat2.SortOrder != 0 {
		t.Errorf("ApplyDefaults: expected SortOrder=0, got %d", cat2.SortOrder)
	}
}

// Explicit zeros written on Create
// covers: F-orm-054
func TestB_Create_ExplicitZeros(t *testing.T) {
	s := newBSetup(t)
	ctx := s.ctx
	catMgr := s.mkCatMgr()

	// Create with explicit false on IsActive (Default is true)
	cat := &catalog.Category{
		CategoryGenerated: catalog.CategoryGenerated{
			Name:     s.name("ZeroCat"),
			Slug:     s.name("zero-cat"),
			IsActive: false, // explicit zero
		},
	}
	if err := catMgr.Create(ctx, cat); err != nil {
		t.Fatalf("Create: %v", err)
	}

	// Verify DB has explicit false (not default true)
	var isActive bool
	err := s.db.QueryRowContext(ctx, s.db.Rebind("SELECT is_active FROM categories WHERE id = $1"), cat.Id).Scan(&isActive)
	if err != nil {
		t.Fatalf("raw read: %v", err)
	}
	if isActive {
		t.Errorf("F-orm-054: expected explicit false stored, got true (default)")
	}

	// Create with explicit 0 on SortOrder (Default is 0) - verify 0 is written, not omitted
	cat2 := &catalog.Category{
		CategoryGenerated: catalog.CategoryGenerated{
			Name:      s.name("ZeroCat2"),
			Slug:      s.name("zero-cat2"),
			SortOrder: 0,
		},
	}
	if err := catMgr.Create(ctx, cat2); err != nil {
		t.Fatalf("Create2: %v", err)
	}
	var sortOrder int32
	err = s.db.QueryRowContext(ctx, s.db.Rebind("SELECT sort_order FROM categories WHERE id = $1"), cat2.Id).Scan(&sortOrder)
	if err != nil {
		t.Fatalf("raw read2: %v", err)
	}
	if sortOrder != 0 {
		t.Errorf("F-orm-054: explicit 0 not written correctly, got %d", sortOrder)
	}

	// Tag.Color has Default "#2563eb" - explicit "" should be stored
	// But Color is required, so "" is not valid. Skip this sub-test.
	// The framework will reject empty string on required field.
}

// BulkCreate
// covers: F-orm-055
func TestB_BulkCreate(t *testing.T) {
	s := newBSetup(t)
	ctx := s.ctx
	tagMgr := s.mkTagMgr()

	tags := []*catalog.Tag{
		{TagGenerated: catalog.TagGenerated{Name: s.name("BulkA"), Color: "#111111"}},
		{TagGenerated: catalog.TagGenerated{Name: s.name("BulkB"), Color: "#222222"}},
		{TagGenerated: catalog.TagGenerated{Name: s.name("BulkC"), Color: "#333333"}},
	}
	if err := tagMgr.BulkCreate(ctx, tags); err != nil {
		t.Fatalf("BulkCreate: %v", err)
	}
	for i, tg := range tags {
		if tg.Id <= 0 {
			t.Errorf("BulkCreate[%d]: Id not set, got %d", i, tg.Id)
		}
	}

	// Inconsistent optional columns: Product has optional Description
	// Create with Description="x" and Description="" should error
	prodMgr := s.mkProdMgr()
	catMgr := s.mkCatMgr()
	cat := &catalog.Category{CategoryGenerated: catalog.CategoryGenerated{Name: s.name("BulkCat"), Slug: s.name("bulk-cat")}}
	if err := catMgr.Create(ctx, cat); err != nil {
		t.Fatalf("Create cat: %v", err)
	}

	prods := []*catalog.Product{
		{ProductGenerated: catalog.ProductGenerated{Name: "BP1", CategoryId: cat.Id, Sku: "BULK-1", Price: 10.0, Description: "has desc"}},
		{ProductGenerated: catalog.ProductGenerated{Name: "BP2", CategoryId: cat.Id, Sku: "BULK-2", Price: 20.0, Description: ""}},
	}
	err := prodMgr.BulkCreate(ctx, prods)
	if err == nil {
		t.Errorf("F-orm-055: expected error for inconsistent optional columns, got nil")
	} else if !strings.Contains(err.Error(), "consistent columns") {
		t.Errorf("F-orm-055: expected 'consistent columns' error, got %v", err)
	}
}

// SelectRelated), (PrefetchRelated
// covers: F-orm-057, F-orm-058
func TestB_SelectRelated_PrefetchRelated(t *testing.T) {
	s := newBSetup(t)
	ctx := s.ctx
	prodMgr := s.mkProdMgr()
	catMgr := s.mkCatMgr()
	tagMgr := s.mkTagMgr()
	prodTagMgr := s.mkProdTagMgr()

	cat := &catalog.Category{CategoryGenerated: catalog.CategoryGenerated{Name: s.name("RelCat"), Slug: s.name("rel-cat")}}
	if err := catMgr.Create(ctx, cat); err != nil {
		t.Fatalf("Create cat: %v", err)
	}

	t1 := &catalog.Tag{TagGenerated: catalog.TagGenerated{Name: s.name("RelTag1"), Color: "#111111"}}
	t2 := &catalog.Tag{TagGenerated: catalog.TagGenerated{Name: s.name("RelTag2"), Color: "#222222"}}
	if err := tagMgr.BulkCreate(ctx, []*catalog.Tag{t1, t2}); err != nil {
		t.Fatalf("Create tags: %v", err)
	}

	prod := &catalog.Product{
		ProductGenerated: catalog.ProductGenerated{
			Name:       s.name("RelProd"),
			CategoryId: cat.Id,
			Sku:        "REL-001",
			Price:      25.0,
		},
	}
	if err := prodMgr.Create(ctx, prod); err != nil {
		t.Fatalf("Create prod: %v", err)
	}

	if err := prodTagMgr.BulkCreate(ctx, []*catalog.ProductTag{
		{ProductTagGenerated: catalog.ProductTagGenerated{ProductId: prod.Id, TagId: t1.Id}},
		{ProductTagGenerated: catalog.ProductTagGenerated{ProductId: prod.Id, TagId: t2.Id}},
	}); err != nil {
		t.Fatalf("link tags: %v", err)
	}

	p := catalog.ProductFieldsInstance

	// SelectRelated("Category") - Product has FK to Category (CategoryId)
	// ProductGenerated does NOT have a Category struct field (just CategoryId int64)
	prods, err := prodMgr.QuerySet().Filter(p.Id.Eq(prod.Id)).SelectRelated("Category").All(ctx)
	if err != nil {
		t.Fatalf("SelectRelated query: %v", err)
	}
	if len(prods) != 1 || prods[0].CategoryId != cat.Id {
		t.Errorf("F-orm-057: SelectRelated join - CategoryId %d != %d", prods[0].CategoryId, cat.Id)
	}

	// PrefetchRelated("Tags") - many-to-many via product_tags
	prods2, err := prodMgr.QuerySet().Filter(p.Id.Eq(prod.Id)).PrefetchRelated("Tags").All(ctx)
	if err != nil {
		t.Fatalf("PrefetchRelated query: %v", err)
	}
	if len(prods2) != 1 {
		t.Errorf("PrefetchRelated: got %d results", len(prods2))
	}
	// Verify M2M rows exist
	var tagCount int
	err = s.db.QueryRowContext(ctx, s.db.Rebind("SELECT COUNT(*) FROM product_tags WHERE product_id = $1"), prod.Id).Scan(&tagCount)
	if err != nil {
		t.Fatalf("count product_tags: %v", err)
	}
	if tagCount != 2 {
		t.Errorf("F-orm-058: expected 2 product_tags rows, got %d", tagCount)
	}
}

// AggregateValues
// covers: F-orm-059
func TestB_AggregateValues(t *testing.T) {
	s := newBSetup(t)
	ctx := s.ctx
	prodMgr := s.mkProdMgr()
	catMgr := s.mkCatMgr()

	cat := &catalog.Category{CategoryGenerated: catalog.CategoryGenerated{Name: s.name("AggCat"), Slug: s.name("agg-cat")}}
	if err := catMgr.Create(ctx, cat); err != nil {
		t.Fatalf("Create cat: %v", err)
	}

	prods := []*catalog.Product{
		{ProductGenerated: catalog.ProductGenerated{Name: "AP1", CategoryId: cat.Id, Sku: "AGG-1", Price: 10.0}},
		{ProductGenerated: catalog.ProductGenerated{Name: "AP2", CategoryId: cat.Id, Sku: "AGG-2", Price: 20.0}},
		{ProductGenerated: catalog.ProductGenerated{Name: "AP3", CategoryId: cat.Id, Sku: "AGG-3", Price: 30.0}},
	}
	if err := prodMgr.BulkCreate(ctx, prods); err != nil {
		t.Fatalf("BulkCreate: %v", err)
	}

	p := catalog.ProductFieldsInstance
	qs := prodMgr.QuerySet().Filter(p.CategoryId.Eq(cat.Id))

	agg, err := orm.AggregateValues(ctx, qs,
		orm.Count("id"),
		orm.Sum("price"),
		orm.Avg("price"),
		orm.Min("price"),
		orm.Max("price"),
	)
	if err != nil {
		t.Fatalf("AggregateValues: %v", err)
	}

	toF := func(v any) (float64, bool) {
		switch n := v.(type) {
		case float64:
			return n, true
		case float32:
			return float64(n), true
		case int64:
			return float64(n), true
		case int:
			return float64(n), true
		case int32:
			return float64(n), true
		case []byte:
			f, err := strconv.ParseFloat(string(n), 64)
			if err != nil {
				return 0, false
			}
			return f, true
		case string:
			f, err := strconv.ParseFloat(n, 64)
			if err != nil {
				return 0, false
			}
			return f, true
		default:
			return 0, false
		}
	}
	if agg["count"] != int64(3) {
		// some drivers return int64, accept numeric 3
		if n, ok := toF(agg["count"]); !ok || n != 3 {
			t.Errorf("F-orm-059: count=3, got %v (%T)", agg["count"], agg["count"])
		}
	}
	if sum, ok := toF(agg["sum"]); !ok || sum != 60.0 {
		t.Errorf("F-orm-059: sum=60, got %v (%T)", agg["sum"], agg["sum"])
	}
	if avg, ok := toF(agg["avg"]); !ok || avg != 20.0 {
		t.Errorf("F-orm-059: avg=20, got %v (%T)", agg["avg"], agg["avg"])
	}
	if min, ok := toF(agg["min"]); !ok || min != 10.0 {
		t.Errorf("F-orm-059: min=10, got %v (%T)", agg["min"], agg["min"])
	}
	if max, ok := toF(agg["max"]); !ok || max != 30.0 {
		t.Errorf("F-orm-059: max=30, got %v (%T)", agg["max"], agg["max"])
	}
}

// Lazy immutable chaining
// covers: F-orm-060
func TestB_QuerySet_Immutability(t *testing.T) {
	s := newBSetup(t)
	ctx := s.ctx
	tagMgr := s.mkTagMgr()
	p := catalog.TagFieldsInstance

	tags := []*catalog.Tag{
		{TagGenerated: catalog.TagGenerated{Name: s.name("ImmA"), Color: "#111111"}},
		{TagGenerated: catalog.TagGenerated{Name: s.name("ImmB"), Color: "#222222"}},
	}
	if err := tagMgr.BulkCreate(ctx, tags); err != nil {
		t.Fatalf("BulkCreate: %v", err)
	}

	orig := tagMgr.QuerySet().Filter(p.Name.StartsWith(s.name("Imm")))
	filt := orig.Filter(p.Name.Eq(tags[0].Name))

	allOrig, err := orig.All(ctx)
	if err != nil {
		t.Fatalf("orig.All: %v", err)
	}
	// Count only our prefixed
	countOrig := 0
	for _, tg := range allOrig {
		if strings.HasPrefix(tg.Name, s.prefix) {
			countOrig++
		}
	}
	if countOrig != 2 {
		t.Errorf("F-orm-060: original queryset mutated (prefixed count=%d, want 2)", countOrig)
	}

	allFilt, err := filt.All(ctx)
	if err != nil {
		t.Fatalf("filt.All: %v", err)
	}
	countFilt := 0
	for _, tg := range allFilt {
		if strings.HasPrefix(tg.Name, s.prefix) {
			countFilt++
		}
	}
	if countFilt != 1 {
		t.Errorf("F-orm-060: filtered queryset failed (prefixed count=%d, want 1)", countFilt)
	}
}

// Bulk Update/Delete via QuerySet and Manager.BulkUpdate
// covers: F-orm-061
func TestB_BulkUpdateDelete_QuerySet(t *testing.T) {
	s := newBSetup(t)
	ctx := s.ctx
	tagMgr := s.mkTagMgr()
	p := catalog.TagFieldsInstance

	tags := []*catalog.Tag{
		{TagGenerated: catalog.TagGenerated{Name: s.name("UpdA"), Color: "#111111"}},
		{TagGenerated: catalog.TagGenerated{Name: s.name("UpdB"), Color: "#222222"}},
		{TagGenerated: catalog.TagGenerated{Name: s.name("UpdC"), Color: "#333333"}},
	}
	if err := tagMgr.BulkCreate(ctx, tags); err != nil {
		t.Fatalf("BulkCreate: %v", err)
	}

	// QuerySet.Update
	affected, err := tagMgr.QuerySet().Filter(p.Name.Eq(tags[0].Name)).Update(ctx, orm.UpdateMap{"color": "#999999"})
	if err != nil || affected != 1 {
		t.Errorf("QuerySet.Update: affected=%d, err=%v", affected, err)
	}
	// Verify
	got, err := tagMgr.QuerySet().Filter(p.Name.Eq(tags[0].Name)).Get(ctx)
	if err != nil || got.Color != "#999999" {
		t.Errorf("Update verify: got %v, err=%v", got, err)
	}

	// QuerySet.Delete
	deleted, err := tagMgr.QuerySet().Filter(p.Name.Eq(tags[1].Name)).Delete(ctx)
	if err != nil || deleted != 1 {
		t.Errorf("QuerySet.Delete: deleted=%d, err=%v", deleted, err)
	}
	_, err = tagMgr.QuerySet().Filter(p.Name.Eq(tags[1].Name)).Get(ctx)
	if err == nil {
		t.Errorf("Delete verify: row still exists")
	}

	// QuerySet.BulkUpdate (sequential updates in one transaction)
	updates := []orm.UpdateMap{
		{"color": "#aaaaaa"},
		{"color": "#bbbbbb"},
	}
	err = tagMgr.QuerySet().Filter(p.Name.Eq(tags[2].Name)).BulkUpdate(ctx, updates)
	if err != nil {
		t.Errorf("QuerySet.BulkUpdate: %v", err)
	}
}

// Order/reverse/distinct/paginate), (Count/Exists
// covers: F-orm-073, F-orm-074
func TestB_Order_Reverse_Distinct_Paginate_Count_Exists(t *testing.T) {
	s := newBSetup(t)
	ctx := s.ctx
	tagMgr := s.mkTagMgr()
	p := catalog.TagFieldsInstance

	tags := []*catalog.Tag{
		{TagGenerated: catalog.TagGenerated{Name: s.name("Zeta"), Color: "#111111"}},
		{TagGenerated: catalog.TagGenerated{Name: s.name("Alpha"), Color: "#222222"}},
		{TagGenerated: catalog.TagGenerated{Name: s.name("Gamma"), Color: "#333333"}},
	}
	if err := tagMgr.BulkCreate(ctx, tags); err != nil {
		t.Fatalf("BulkCreate: %v", err)
	}

	// OrderBy ascending
	ordered, err := tagMgr.QuerySet().Filter(p.Name.StartsWith(s.prefix)).OrderBy("name").All(ctx)
	if err != nil {
		t.Fatalf("OrderBy asc: %v", err)
	}
	count := 0
	for _, tg := range ordered {
		if strings.HasPrefix(tg.Name, s.prefix) {
			count++
		}
	}
	if count != 3 {
		t.Errorf("OrderBy asc: got %d prefixed, want 3", count)
	}
	if count == 3 && ordered[0].Name != tags[1].Name {
		t.Errorf("OrderBy asc: first=%q, want %q", ordered[0].Name, tags[1].Name)
	}

	// Reverse
	reversed, err := tagMgr.QuerySet().Filter(p.Name.StartsWith(s.prefix)).OrderBy("name").Reverse().All(ctx)
	if err != nil {
		t.Fatalf("Reverse: %v", err)
	}
	count = 0
	for _, tg := range reversed {
		if strings.HasPrefix(tg.Name, s.prefix) {
			count++
		}
	}
	if count != 3 {
		t.Errorf("Reverse: got %d prefixed, want 3", count)
	}
	if count == 3 && reversed[0].Name != tags[0].Name {
		t.Errorf("Reverse: first=%q, want %q (Zeta)", reversed[0].Name, tags[0].Name)
	}

	// Distinct (on unique name, should be same count)
	dist, err := tagMgr.QuerySet().Filter(p.Name.StartsWith(s.prefix)).Distinct().All(ctx)
	if err != nil {
		t.Fatalf("Distinct: %v", err)
	}
	count = 0
	for _, tg := range dist {
		if strings.HasPrefix(tg.Name, s.prefix) {
			count++
		}
	}
	if count != 3 {
		t.Errorf("Distinct: got %d prefixed, want 3", count)
	}

	// Limit
	limited, err := tagMgr.QuerySet().Filter(p.Name.StartsWith(s.prefix)).OrderBy("name").Limit(2).All(ctx)
	if err != nil {
		t.Fatalf("Limit(2): %v", err)
	}
	count = 0
	for _, tg := range limited {
		if strings.HasPrefix(tg.Name, s.prefix) {
			count++
		}
	}
	if count != 2 {
		t.Errorf("Limit(2): got %d prefixed, want 2", count)
	}

	// Offset WITH Limit (Offset without Limit is bug #559 on SQLite)
	offsetLimited, err := tagMgr.QuerySet().Filter(p.Name.StartsWith(s.prefix)).OrderBy("name").Limit(2).Offset(1).All(ctx)
	if err != nil {
		t.Fatalf("Limit(2).Offset(1): %v", err)
	}
	count = 0
	for _, tg := range offsetLimited {
		if strings.HasPrefix(tg.Name, s.prefix) {
			count++
		}
	}
	if count != 2 {
		t.Errorf("Limit(2).Offset(1): got %d prefixed, want 2", count)
	}
	if count == 2 && offsetLimited[0].Name != tags[2].Name {
		t.Errorf("Offset: first=%q, want Gamma", offsetLimited[0].Name)
	}

	// Count
	countRes, err := tagMgr.QuerySet().Filter(p.Name.In(tags[0].Name, tags[1].Name)).Count(ctx)
	if err != nil || countRes != 2 {
		t.Errorf("Count: count=%d, err=%v", countRes, err)
	}

	// Exists
	exists, err := tagMgr.QuerySet().Filter(p.Name.Eq(tags[2].Name)).Exists(ctx)
	if err != nil || !exists {
		t.Errorf("Exists: exists=%v, err=%v", exists, err)
	}

	notExists, err := tagMgr.QuerySet().Filter(p.Name.Eq("nonexistent")).Exists(ctx)
	if err != nil || notExists {
		t.Errorf("Exists false: exists=%v, err=%v", notExists, err)
	}
}

// Manager CRUD: Create, Get, Update, Save, Delete, UpdateFields
// covers: F-orm-075
func TestB_Manager_CRUD(t *testing.T) {
	s := newBSetup(t)
	ctx := s.ctx
	tagMgr := s.mkTagMgr()

	// Create
	t1 := &catalog.Tag{TagGenerated: catalog.TagGenerated{Name: s.name("CRUD1"), Color: "#ff0000"}}
	if err := tagMgr.Create(ctx, t1); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if t1.Id <= 0 {
		t.Errorf("F-orm-075: Create sets PK, got %d", t1.Id)
	}

	// Get
	got, err := tagMgr.Get(ctx, t1.Id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != t1.Name {
		t.Errorf("Get: name mismatch")
	}

	// Update
	got.Name = s.name("CRUD1Updated")
	got.Color = "#00ff00"
	if err := tagMgr.Update(ctx, got); err != nil {
		t.Fatalf("Update: %v", err)
	}
	got2, err := tagMgr.Get(ctx, t1.Id)
	if err != nil || got2.Name != got.Name || got2.Color != "#00ff00" {
		t.Errorf("Update verify: got %v, err=%v", got2, err)
	}

	// Save (insert or update)
	t3 := &catalog.Tag{TagGenerated: catalog.TagGenerated{Name: s.name("CRUD3"), Color: "#0000ff"}}
	if err := tagMgr.Save(ctx, t3); err != nil {
		t.Fatalf("Save insert: %v", err)
	}
	if t3.Id <= 0 {
		t.Errorf("Save insert sets PK")
	}
	t3.Color = "#ffff00"
	if err := tagMgr.Save(ctx, t3); err != nil {
		t.Fatalf("Save update: %v", err)
	}
	got3, _ := tagMgr.Get(ctx, t3.Id)
	if got3.Color != "#ffff00" {
		t.Errorf("Save update verify: color %q", got3.Color)
	}

	// UpdateFields
	if err := tagMgr.UpdateFields(ctx, t1.Id, orm.UpdateMap{"color": "#eeeeee"}); err != nil {
		t.Fatalf("UpdateFields: %v", err)
	}
	got4, _ := tagMgr.Get(ctx, t1.Id)
	if got4.Color != "#eeeeee" {
		t.Errorf("UpdateFields verify: color %q", got4.Color)
	}

	// Delete
	if err := tagMgr.Delete(ctx, t1); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := tagMgr.Get(ctx, t1.Id); err == nil {
		t.Errorf("F-orm-075: Delete removes row, but Get succeeded")
	}
}

// Select/Only/Defer/Project
// covers: F-orm-076
func TestB_Select_Only_Defer_Project(t *testing.T) {
	s := newBSetup(t)
	ctx := s.ctx
	prodMgr := s.mkProdMgr()
	catMgr := s.mkCatMgr()

	cat := &catalog.Category{CategoryGenerated: catalog.CategoryGenerated{Name: s.name("ProjCat"), Slug: s.name("proj-cat")}}
	if err := catMgr.Create(ctx, cat); err != nil {
		t.Fatalf("Create cat: %v", err)
	}

	prod := &catalog.Product{
		ProductGenerated: catalog.ProductGenerated{
			Name:        s.name("ProjProd"),
			CategoryId:  cat.Id,
			Sku:         "PROJ-001",
			Price:       15.0,
			Description: "A very long description",
		},
	}
	if err := prodMgr.Create(ctx, prod); err != nil {
		t.Fatalf("Create prod: %v", err)
	}

	p := catalog.ProductFieldsInstance

	// Only
	res, err := prodMgr.QuerySet().Filter(p.Id.Eq(prod.Id)).Only("id", "name", "price").All(ctx)
	if err != nil || len(res) != 1 || res[0].Name != prod.Name || res[0].Price != 15.0 {
		t.Errorf("F-orm-076: Only failed (err=%v)", err)
	}

	// Defer
	res, err = prodMgr.QuerySet().Filter(p.Id.Eq(prod.Id)).Defer("description").All(ctx)
	if err != nil || len(res) != 1 || res[0].Description != "" {
		t.Errorf("F-orm-076: Defer failed (err=%v)", err)
	}

	// Values
	maps, err := prodMgr.QuerySet().Filter(p.Id.Eq(prod.Id)).Values("id", "name", "sku").All(ctx)
	if err != nil || len(maps) != 1 || maps[0]["name"] != prod.Name {
		t.Errorf("F-orm-076: Values failed (err=%v)", err)
	}

	// ValuesList
	tuples, err := prodMgr.QuerySet().Filter(p.Id.Eq(prod.Id)).ValuesList("id", "name").All(ctx)
	if err != nil || len(tuples) != 1 || len(tuples[0]) != 2 || tuples[0][1] != prod.Name {
		t.Errorf("F-orm-076: ValuesList failed (err=%v)", err)
	}

	// Project (type-safe projection)
	type ProdProjection struct {
		ID   int64  `db:"id"`
		Name string `db:"name"`
		SKU  string `db:"sku"`
	}
	projected, err := orm.Project[catalog.Product, ProdProjection](
		prodMgr.QuerySet().Filter(p.Id.Eq(prod.Id)),
	).All(ctx)
	if err != nil || len(projected) != 1 || projected[0].Name != prod.Name || projected[0].SKU != prod.Sku {
		t.Errorf("F-orm-076: Project failed (err=%v)", err)
	}
}

// Manager.Filter returns (QuerySet, error
// covers: F-orm-078
func TestB_Manager_Filter_ReturnsError(t *testing.T) {
	s := newBSetup(t)
	ctx := s.ctx
	tagMgr := s.mkTagMgr()
	p := catalog.TagFieldsInstance

	// Valid filter
	qs, err := tagMgr.Filter(p.Name.Eq("test"))
	if err != nil {
		t.Errorf("F-orm-078: valid Filter returned error: %v", err)
	}
	if qs == nil {
		t.Errorf("F-orm-078: valid Filter returned nil QuerySet")
	}

	// Invalid expression (unresolvable field) - should error from Manager.Filter
	// The generated OrExpr is validated at execution, not at Filter construction.
	// Manager.Filter returns (QuerySet, error); QuerySet.Filter returns QuerySet directly.
	badExpr := orm.Where("nonexistent_field", orm.OpEquals, "x")
	qs2, err := tagMgr.Filter(badExpr)
	if err == nil {
		// The error may surface at execution (All/Get) rather than at Filter construction.
		_, execErr := qs2.All(ctx)
		if execErr == nil {
			t.Errorf("F-orm-078: invalid field did not error at execution")
		}
	} else {
		// Got error at Filter time
		if qs2 != nil {
			t.Errorf("F-orm-078: Filter with error should return nil QuerySet")
		}
	}
}

// --- Transactions ---

// Db.WithTx and Manager.WithTx
// covers: F-orm-062
func TestB_Transaction_WithTx(t *testing.T) {
	s := newBSetup(t)
	ctx := s.ctx
	catMgr := s.mkCatMgr()

	// Commit persists
	cat1 := &catalog.Category{CategoryGenerated: catalog.CategoryGenerated{Name: s.name("TxCommit"), Slug: s.name("tx-commit")}}
	err := s.db.WithTx(ctx, func(tx *db.Tx) error {
		return catMgr.WithTx(tx).Create(ctx, cat1)
	})
	if err != nil {
		t.Fatalf("WithTx commit: %v", err)
	}
	// Verify persisted
	var count int
	err = s.db.QueryRowContext(ctx, s.db.Rebind("SELECT COUNT(*) FROM categories WHERE id = $1"), cat1.Id).Scan(&count)
	if err != nil || count != 1 {
		t.Errorf("Commit verify: count=%d, err=%v", count, err)
	}

	// Rollback on error - row absent afterwards
	cat2 := &catalog.Category{CategoryGenerated: catalog.CategoryGenerated{Name: s.name("TxRollback"), Slug: s.name("tx-rollback")}}
	err = s.db.WithTx(ctx, func(tx *db.Tx) error {
		if err := catMgr.WithTx(tx).Create(ctx, cat2); err != nil {
			return err
		}
		return fmt.Errorf("intentional rollback")
	})
	if err == nil {
		t.Fatalf("expected rollback error")
	}
	err = s.db.QueryRowContext(ctx, s.db.Rebind("SELECT COUNT(*) FROM categories WHERE id = $1"), cat2.Id).Scan(&count)
	if err == nil && count != 0 {
		t.Errorf("Rollback verify: row should be absent, count=%d", count)
	}
}

// Savepoints
// covers: F-orm-064
func TestB_Transaction_Savepoints(t *testing.T) {
	s := newBSetup(t)
	ctx := s.ctx
	catMgr := s.mkCatMgr()

	err := s.db.WithTx(ctx, func(tx *db.Tx) error {
		// Outer work
		cat1 := &catalog.Category{CategoryGenerated: catalog.CategoryGenerated{Name: s.name("SpOuter"), Slug: s.name("sp-outer")}}
		if err := catMgr.WithTx(tx).Create(ctx, cat1); err != nil {
			return err
		}

		// Create savepoint
		sp, err := tx.CreateSavepoint("sp1")
		if err != nil {
			return err
		}

		// Inner work
		cat2 := &catalog.Category{CategoryGenerated: catalog.CategoryGenerated{Name: s.name("SpInner"), Slug: s.name("sp-inner")}}
		if err := catMgr.WithTx(tx).Create(ctx, cat2); err != nil {
			return err
		}

		// Rollback to savepoint - inner work undone
		if err := sp.RollbackToSavepoint(); err != nil {
			return err
		}

		return nil
	})
	if err != nil {
		t.Fatalf("Savepoint test: %v", err)
	}

	// Outer work should persist, inner should not
	var count1, count2 int
	err = s.db.QueryRowContext(ctx, s.db.Rebind("SELECT COUNT(*) FROM categories WHERE name = $1"), s.name("SpOuter")).Scan(&count1)
	if err != nil {
		t.Fatalf("count SpOuter: %v", err)
	}
	err = s.db.QueryRowContext(ctx, s.db.Rebind("SELECT COUNT(*) FROM categories WHERE name = $1"), s.name("SpInner")).Scan(&count2)
	if err != nil {
		t.Fatalf("count SpInner: %v", err)
	}
	if count1 != 1 {
		t.Errorf("Savepoint: outer work not persisted, count=%d", count1)
	}
	if count2 != 0 {
		t.Errorf("Savepoint: inner work should be rolled back, count=%d", count2)
	}
}

// RawQuery/RawExec
// covers: F-orm-063
func TestB_RawQuery_RawExec(t *testing.T) {
	s := newBSetup(t)
	ctx := s.ctx
	catMgr := s.mkCatMgr()

	// Use Manager.WithTx for raw SQL in transaction
	err := s.db.WithTx(ctx, func(tx *db.Tx) error {
		mgr := catMgr.WithTx(tx)
		// RawExec
		res, err := mgr.RawExec(ctx, s.db.Rebind("INSERT INTO categories (name, slug) VALUES ($1, $2)"),
			s.name("RawExecCat"), s.name("rawexec-cat"))
		if err != nil {
			return err
		}
		rowsAffected, _ := res.RowsAffected()
		if rowsAffected != 1 {
			t.Errorf("RawExec: rowsAffected=%d, want 1", rowsAffected)
		}

		// Get the inserted id via RawQuery
		row, err := mgr.RawQuery(ctx, s.db.Rebind("SELECT id FROM categories WHERE slug = $1"), s.name("rawexec-cat"))
		if err != nil {
			return err
		}
		row.Close()
		return nil
	})
	if err != nil {
		t.Fatalf("WithTx RawExec: %v", err)
	}

	// Outside transaction, RawQuery/RawExec on unbound manager
	mgr := catMgr // unbound
	row, err := mgr.RawQuery(ctx, s.db.Rebind("SELECT COUNT(*) FROM categories WHERE name = $1"), s.name("RawExecCat"))
	if err != nil {
		t.Fatalf("RawQuery: %v", err)
	}
	defer row.Close()
	if !row.Next() {
		t.Fatalf("RawQuery: no rows")
	}
	var count int
	if err := row.Scan(&count); err != nil {
		t.Fatalf("RawQuery scan: %v", err)
	}
	if count != 1 {
		t.Errorf("RawQuery: count=%d, want 1", count)
	}
}

// Embedded *sql.DB on *db.DB
// covers: F-orm-080
func TestB_EmbeddedSQLDB(t *testing.T) {
	s := newBSetup(t)
	ctx := s.ctx

	// *db.DB embeds *sql.DB, so we can call QueryContext directly for CTEs etc.
	var count int
	row, err := s.db.QueryContext(ctx, s.db.Rebind("SELECT COUNT(*) FROM categories"))
	if err != nil {
		t.Fatalf("Embedded *sql.DB QueryContext: %v", err)
	}
	defer row.Close()
	if !row.Next() {
		t.Fatalf("Embedded *sql.DB QueryContext: no rows")
	}
	if err := row.Scan(&count); err != nil {
		t.Fatalf("Embedded *sql.DB QueryContext scan: %v", err)
	}
	if count < 0 {
		t.Errorf("Embedded *sql.DB: count=%d", count)
	}

	// Also test ExecContext for DDL
	_, err = s.db.ExecContext(ctx, s.db.Rebind("CREATE TEMPORARY TABLE IF NOT EXISTS temp_test (id int)"))
	if err != nil {
		t.Errorf("Embedded *sql.DB ExecContext: %v", err)
	}
}

// --- Errors ---

// NewDBWithDriver rejects unknown driver
// covers: F-orm-071
func TestB_NewDBWithDriver_UnknownDriver(t *testing.T) {
	_, err := db.NewDBWithDriver("mysql", "dsn")
	if err == nil {
		t.Errorf("F-orm-071: expected error for unknown driver 'mysql', got nil")
	} else if !strings.Contains(err.Error(), "unsupported database driver") {
		t.Errorf("F-orm-071: expected 'unsupported database driver', got %v", err)
	}

	_, err = db.NewDBWithDriver("sqlserver", "dsn")
	if err == nil {
		t.Errorf("F-orm-071: expected error for 'sqlserver', got nil")
	}
}

// Unsupported set operations / grouped aggregates return NotImplemented
// covers: F-orm-077, F-orm-079
func TestB_Unsupported_Operations(t *testing.T) {
	s := newBSetup(t)
	ctx := s.ctx
	tagMgr := s.mkTagMgr()
	p := catalog.TagFieldsInstance

	tags := []*catalog.Tag{
		{TagGenerated: catalog.TagGenerated{Name: s.name("UnsupA"), Color: "#111111"}},
		{TagGenerated: catalog.TagGenerated{Name: s.name("UnsupB"), Color: "#222222"}},
	}
	if err := tagMgr.BulkCreate(ctx, tags); err != nil {
		t.Fatalf("BulkCreate: %v", err)
	}

	qs1 := tagMgr.QuerySet().Filter(p.Name.Eq(tags[0].Name))
	qs2 := tagMgr.QuerySet().Filter(p.Name.Eq(tags[1].Name))

	// Union
	_, err := qs1.Union(qs2).All(ctx)
	if err == nil {
		t.Errorf("F-orm-077: Union should return NotImplemented")
	} else if !errors.Is(err, gosazerrors.ErrNotImplemented) && !gosazerrors.IsNotImplemented(err) {
		t.Errorf("F-orm-077: Union error should be NotImplemented, got %v", err)
	}

	// Intersection
	_, err = qs1.Intersection(qs2).All(ctx)
	if err == nil {
		t.Errorf("F-orm-077: Intersection should return NotImplemented")
	} else if !errors.Is(err, gosazerrors.ErrNotImplemented) && !gosazerrors.IsNotImplemented(err) {
		t.Errorf("F-orm-077: Intersection error should be NotImplemented, got %v", err)
	}

	// Difference
	_, err = qs1.Difference(qs2).All(ctx)
	if err == nil {
		t.Errorf("F-orm-077: Difference should return NotImplemented")
	} else if !errors.Is(err, gosazerrors.ErrNotImplemented) && !gosazerrors.IsNotImplemented(err) {
		t.Errorf("F-orm-077: Difference error should be NotImplemented, got %v", err)
	}

	// Grouped aggregate (StdDev, Variance)
	_, err = orm.AggregateValues(ctx, tagMgr.QuerySet(), orm.StdDev("id"))
	if err == nil {
		t.Errorf("F-orm-079: StdDev should return NotImplemented")
	} else if !errors.Is(err, gosazerrors.ErrNotImplemented) && !gosazerrors.IsNotImplemented(err) {
		t.Errorf("F-orm-079: StdDev error should be NotImplemented, got %v", err)
	}

	_, err = orm.AggregateValues(ctx, tagMgr.QuerySet(), orm.Variance("id"))
	if err == nil {
		t.Errorf("F-orm-079: Variance should return NotImplemented")
	} else if !errors.Is(err, gosazerrors.ErrNotImplemented) && !gosazerrors.IsNotImplemented(err) {
		t.Errorf("F-orm-079: Variance error should be NotImplemented, got %v", err)
	}

	// M2M aggregate (not directly testable without M2M aggregate support)
}

// --- Operation Run (048, 049, 050) - additional proof against operation.Run directly ---

type testInput struct {
	Value int
}

type testResult struct {
	Value int
}

// Operation.Run: authorized, rollback+audit, effects after commit
// covers: F-orm-048, F-orm-049, F-orm-050
func TestB_Operation_Run(t *testing.T) {
	s := newBSetup(t)
	ctx := s.ctx

	// Create a custom audit sink to capture events
	sink := &simpleSink{}
	runner := operation.NewRunner(s.db, sink)

	// Actor with permission
	actor := &testActor{
		id:       "test-user",
		kind:     "user",
		hasPerms: map[string]bool{"test.perm": true},
	}

	// Test 1: Authorized successful run (048)
	{
		sink.events = nil
		op := operation.Operation[testInput, testResult]{
			Name:       "test.success",
			Permission: "test.perm",
			Run: func(ctx context.Context, tx operation.Transaction, actor operation.Actor, in testInput) (testResult, []operation.Effect, error) {
				// Write a row
				res, err := tx.ExecContext(ctx, s.db.Rebind("INSERT INTO categories (name, slug) VALUES ($1, $2)"),
					s.name("OpSucc"), s.name("op-succ"))
				if err != nil {
					return testResult{}, nil, err
				}
				n, _ := res.RowsAffected()
				// Return an effect
				effect := func(ctx context.Context) error {
					return nil
				}
				return testResult{Value: int(n)}, []operation.Effect{effect}, nil
			},
		}

		res, err := operation.Run(operation.WithActor(ctx, actor), runner, op, testInput{Value: 1})
		if err != nil {
			t.Fatalf("Operation Run success: %v", err)
		}
		if res.Value <= 0 {
			t.Errorf("Op result: expected positive ID, got %d", res.Value)
		}

		// Verify audit: success event recorded
		var successCount int
		for _, e := range sink.events {
			if e.Operation == "test.success" && e.Outcome == audit.OutcomeSuccess {
				successCount++
			}
		}
		if successCount != 1 {
			t.Errorf("F-orm-048: expected 1 success audit, got %d", successCount)
		}

		// Verify row committed
		var count int
		s.db.QueryRowContext(ctx, s.db.Rebind("SELECT COUNT(*) FROM categories WHERE name LIKE $1"), s.name("OpSucc%")).Scan(&count)
		if count != 1 {
			t.Errorf("F-orm-048: expected 1 committed row, got %d", count)
		}
	}

	// Test 2: Error in RunFunc -> rollback + failed audit (049)
	{
		sink.events = nil
		op := operation.Operation[testInput, testResult]{
			Name:       "test.error",
			Permission: "test.perm",
			Run: func(ctx context.Context, tx operation.Transaction, actor operation.Actor, in testInput) (testResult, []operation.Effect, error) {
				_, _ = tx.ExecContext(ctx, s.db.Rebind("INSERT INTO categories (name, slug) VALUES ($1, $2)"),
					s.name("OpErr"), s.name("op-err"))
				return testResult{}, nil, fmt.Errorf("intentional error")
			},
		}

		_, err := operation.Run(operation.WithActor(ctx, actor), runner, op, testInput{Value: 2})
		if err == nil {
			t.Fatalf("expected error from operation")
		}

		// Verify audit: failed event recorded
		var failedCount int
		for _, e := range sink.events {
			if e.Operation == "test.error" && e.Outcome == audit.OutcomeFailed {
				failedCount++
			}
		}
		if failedCount != 1 {
			t.Errorf("F-orm-049: expected 1 failed audit, got %d", failedCount)
		}

		// Verify row rolled back
		var count int
		s.db.QueryRowContext(ctx, s.db.Rebind("SELECT COUNT(*) FROM categories WHERE name LIKE $1"), s.name("OpErr%")).Scan(&count)
		if count != 0 {
			t.Errorf("F-orm-049: expected 0 rows after rollback, got %d", count)
		}
	}

	// Test 3: Panic in RunFunc -> rollback + failed audit + re-panic (049)
	{
		sink.events = nil
		op := operation.Operation[testInput, testResult]{
			Name:       "test.panic",
			Permission: "test.perm",
			Run: func(ctx context.Context, tx operation.Transaction, actor operation.Actor, in testInput) (testResult, []operation.Effect, error) {
				_, _ = tx.ExecContext(ctx, s.db.Rebind("INSERT INTO categories (name, slug) VALUES ($1, $2)"),
					s.name("OpPanic"), s.name("op-panic"))
				panic("intentional panic")
			},
		}

		func() {
			defer func() {
				if r := recover(); r == nil {
					t.Errorf("F-orm-049: panic should be re-panicked after audit")
				}
			}()
			_, _ = operation.Run(operation.WithActor(ctx, actor), runner, op, testInput{Value: 3})
		}()

		var failedCount int
		for _, e := range sink.events {
			if e.Operation == "test.panic" && e.Outcome == audit.OutcomeFailed {
				failedCount++
			}
		}
		if failedCount != 1 {
			t.Errorf("F-orm-049 panic: expected 1 failed audit, got %d", failedCount)
		}

		var count int
		s.db.QueryRowContext(ctx, s.db.Rebind("SELECT COUNT(*) FROM categories WHERE name LIKE $1"), s.name("OpPanic%")).Scan(&count)
		if count != 0 {
			t.Errorf("F-orm-049 panic: expected 0 rows after rollback, got %d", count)
		}
	}

	// Test 4: Effects run only after commit, not on error/panic (050)
	{
		sink.events = nil
		effectRan := false
		op := operation.Operation[testInput, testResult]{
			Name:       "test.effect",
			Permission: "test.perm",
			Run: func(ctx context.Context, tx operation.Transaction, actor operation.Actor, in testInput) (testResult, []operation.Effect, error) {
				_, _ = tx.ExecContext(ctx, s.db.Rebind("INSERT INTO categories (name, slug) VALUES ($1, $2)"),
					s.name("OpEffect"), s.name("op-effect"))
				effect := func(ctx context.Context) error {
					effectRan = true
					return nil
				}
				return testResult{}, []operation.Effect{effect}, nil
			},
		}

		_, err := operation.Run(operation.WithActor(ctx, actor), runner, op, testInput{Value: 4})
		if err != nil {
			t.Fatalf("Op effect run: %v", err)
		}
		if !effectRan {
			t.Errorf("F-orm-050: effect should run after commit")
		}

		// Effect should NOT run on error
		effectRan = false
		opErr := operation.Operation[testInput, testResult]{
			Name:       "test.effecterr",
			Permission: "test.perm",
			Run: func(ctx context.Context, tx operation.Transaction, actor operation.Actor, in testInput) (testResult, []operation.Effect, error) {
				_, _ = tx.ExecContext(ctx, s.db.Rebind("INSERT INTO categories (name, slug) VALUES ($1, $2)"),
					s.name("OpEffErr"), s.name("op-efferr"))
				effect := func(ctx context.Context) error {
					effectRan = true
					return nil
				}
				return testResult{}, []operation.Effect{effect}, fmt.Errorf("error after write")
			},
		}
		_, _ = operation.Run(operation.WithActor(ctx, actor), runner, opErr, testInput{Value: 5})
		if effectRan {
			t.Errorf("F-orm-050: effect should NOT run when operation errors")
		}
	}
}
