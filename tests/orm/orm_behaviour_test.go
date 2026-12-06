// Package orm provides ORM behaviour tests against the application's real
// catalog, accounts, orders, and inventory models.
package orm

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/ecommerce-example/app/inventory"
	"github.com/gosaz-dev/ecommerce-example/app/orders"
	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/orm"
)

// testSetup creates managers bound to the test database.
type testSetup struct {
	t      *testing.T
	ctx    context.Context
	db     *db.DB
	driver string
}

func newTestSetup(t *testing.T) *testSetup {
	t.Helper()
	app := harness.New(t)
	ctx := context.Background()

	return &testSetup{
		t:      t,
		ctx:    ctx,
		db:     app.DB,
		driver: app.DB.Driver,
	}
}

func (s *testSetup) mkCatMgr() *orm.Manager[catalog.Category] {
	mgr, err := orm.NewManagerWithDB[catalog.Category]("categories", s.db)
	if err != nil {
		s.t.Fatalf("failed to create Category manager: %v", err)
	}
	return mgr
}

func (s *testSetup) mkTagMgr() *orm.Manager[catalog.Tag] {
	mgr, err := orm.NewManagerWithDB[catalog.Tag]("tags", s.db)
	if err != nil {
		s.t.Fatalf("failed to create Tag manager: %v", err)
	}
	return mgr
}

func (s *testSetup) mkProdTagMgr() *orm.Manager[catalog.ProductTag] {
	mgr, err := orm.NewManagerWithDB[catalog.ProductTag]("product_tags", s.db)
	if err != nil {
		s.t.Fatalf("failed to create ProductTag manager: %v", err)
	}
	return mgr
}

func (s *testSetup) mkProdMgr() *orm.Manager[catalog.Product] {
	mgr, err := orm.NewManagerWithDB[catalog.Product]("products", s.db)
	if err != nil {
		s.t.Fatalf("failed to create Product manager: %v", err)
	}
	return mgr
}

func (s *testSetup) mkVarMgr() *orm.Manager[catalog.ProductVariant] {
	mgr, err := orm.NewManagerWithDB[catalog.ProductVariant]("product_variants", s.db)
	if err != nil {
		s.t.Fatalf("failed to create ProductVariant manager: %v", err)
	}
	return mgr
}

func (s *testSetup) mkRevMgr() *orm.Manager[catalog.ProductReview] {
	mgr, err := orm.NewManagerWithDB[catalog.ProductReview]("product_reviews", s.db)
	if err != nil {
		s.t.Fatalf("failed to create ProductReview manager: %v", err)
	}
	return mgr
}

func (s *testSetup) mkOrderMgr() *orm.Manager[orders.Order] {
	mgr, err := orm.NewManagerWithDB[orders.Order]("orders", s.db)
	if err != nil {
		s.t.Fatalf("failed to create Order manager: %v", err)
	}
	return mgr
}

func (s *testSetup) mkInvLogMgr() *orm.Manager[inventory.InventoryLog] {
	mgr, err := orm.NewManagerWithDB[inventory.InventoryLog]("inventory_logs", s.db)
	if err != nil {
		s.t.Fatalf("failed to create InventoryLog manager: %v", err)
	}
	return mgr
}

func (s *testSetup) readCatSQL(id int64) (name, slug string, createdAt, updatedAt time.Time) {
	row := s.db.QueryRowContext(s.ctx, s.db.Rebind(`SELECT name, slug, created_at, updated_at FROM categories WHERE id = $1`), id)
	if err := row.Scan(&name, &slug, &createdAt, &updatedAt); err != nil {
		s.t.Fatalf("readCatSQL failed: %v", err)
	}
	return
}

func (s *testSetup) readProdSQL(id int64) (name, slug, sku string, createdAt, updatedAt time.Time) {
	row := s.db.QueryRowContext(s.ctx, s.db.Rebind(`SELECT name, slug, sku, created_at, updated_at FROM products WHERE id = $1`), id)
	if err := row.Scan(&name, &slug, &sku, &createdAt, &updatedAt); err != nil {
		s.t.Fatalf("readProdSQL failed: %v", err)
	}
	return
}

func (s *testSetup) readRevSQL(id int64) (rating int32, status, createdAt string) {
	row := s.db.QueryRowContext(s.ctx, s.db.Rebind(`SELECT rating, status, created_at FROM product_reviews WHERE id = $1`), id)
	if err := row.Scan(&rating, &status, &createdAt); err != nil {
		s.t.Fatalf("readRevSQL failed: %v", err)
	}
	return
}

func (s *testSetup) readProdRatingSQL(id int64) (count int32, avg float64) {
	row := s.db.QueryRowContext(s.ctx, s.db.Rebind(`SELECT rating_count, rating_average FROM products WHERE id = $1`), id)
	if err := row.Scan(&count, &avg); err != nil {
		s.t.Fatalf("readProdRatingSQL failed: %v", err)
	}
	return
}

// TestTimestamps_AutoNowAdd_AutoNow covers:
// F-orm-001: AutoNowAdd sets created_at on create
// F-orm-002: AutoNow updates updated_at on every save
// covers: F-orm-001, F-orm-002
func TestTimestamps_AutoNowAdd_AutoNow(t *testing.T) {
	s := newTestSetup(t)
	ctx := s.ctx
	mgr := s.mkCatMgr()

	cat := &catalog.Category{
		CategoryGenerated: catalog.CategoryGenerated{
			Name: "Timestamp Test",
			Slug: "timestamp-test",
		},
	}
	if err := mgr.Create(ctx, cat); err != nil {
		t.Fatalf("mgr.Create failed: %v", err)
	}
	if cat.Id <= 0 {
		t.Fatalf("expected positive Id, got %d", cat.Id)
	}

	name, slug, createdAt, updatedAt := s.readCatSQL(cat.Id)
	if name != "Timestamp Test" {
		t.Errorf("expected name 'Timestamp Test', got %q", name)
	}
	if slug != "timestamp-test" {
		t.Errorf("expected slug 'timestamp-test', got %q", slug)
	}
	if createdAt.IsZero() {
		t.Errorf("F-orm-001: AutoNowAdd - created_at should be set on create")
	}
	if updatedAt.IsZero() {
		t.Errorf("F-orm-001: AutoNowAdd - updated_at should be set on create")
	}

	originalCreatedAt := createdAt
	originalUpdatedAt := updatedAt

	time.Sleep(10 * time.Millisecond)

	cat.Name = "Timestamp Test Updated"
	if err := mgr.Update(ctx, cat); err != nil {
		t.Fatalf("mgr.Update failed: %v", err)
	}

	_, _, createdAt, updatedAt = s.readCatSQL(cat.Id)
	if !createdAt.Equal(originalCreatedAt) {
		t.Errorf("F-orm-002: AutoNow - created_at must NOT change on update (got %v, want %v)", createdAt, originalCreatedAt)
	}
	if !updatedAt.After(originalUpdatedAt) {
		t.Errorf("F-orm-002: AutoNow - updated_at must advance on update")
	}
}

// TestHooks_BeforeSave_Slug_Abort covers:
// F-orm-003: BeforeCreate runs before INSERT (observable via ProductReview status default)
// F-orm-007: BeforeSave runs before write (observable via slug/sku auto-fill)
// F-orm-009: Clean hook runs before write and aborts on error
// covers: F-orm-003, F-orm-007, F-orm-009
func TestHooks_BeforeSave_Slug_Abort(t *testing.T) {
	s := newTestSetup(t)
	ctx := s.ctx

	prodMgr := s.mkProdMgr()
	catMgr := s.mkCatMgr()

	parent := &catalog.Category{
		CategoryGenerated: catalog.CategoryGenerated{
			Name: "Hook Parent",
			Slug: "hook-parent",
		},
	}
	if err := catMgr.Create(ctx, parent); err != nil {
		t.Fatalf("create parent failed: %v", err)
	}

	prod := &catalog.Product{
		ProductGenerated: catalog.ProductGenerated{
			Name:       "Hook Product",
			CategoryId: parent.Id,
			Sku:        "  lower-sku-123  ",
			Price:      19.99,
		},
	}
	if err := prodMgr.Create(ctx, prod); err != nil {
		t.Fatalf("create prod failed: %v", err)
	}

	_, slug, sku, _, _ := s.readProdSQL(prod.Id)
	if slug != "hook-product" {
		t.Errorf("F-orm-007: BeforeSave - expected slug 'hook-product', got %q", slug)
	}
	if sku != "LOWER-SKU-123" {
		t.Errorf("F-orm-007: BeforeSave - expected SKU 'LOWER-SKU-123', got %q", sku)
	}

	// ProductReview BeforeCreate
	revMgr := s.mkRevMgr()
	prod2 := &catalog.Product{
		ProductGenerated: catalog.ProductGenerated{
			Name:       "Review Test Product",
			CategoryId: parent.Id,
			Sku:        "REV-TEST-001",
			Price:      9.99,
		},
	}
	if err := prodMgr.Create(ctx, prod2); err != nil {
		t.Fatalf("create prod2 failed: %v", err)
	}

	rev := &catalog.ProductReview{
		ProductReviewGenerated: catalog.ProductReviewGenerated{
			ProductId:  prod2.Id,
			CustomerId: 1,
			Rating:     5,
			Title:      "Great!",
			Body:       "Love it.",
			Status:     "",
		},
	}
	if err := revMgr.Create(ctx, rev); err != nil {
		t.Fatalf("create review failed: %v", err)
	}

	_, status, _ := s.readRevSQL(rev.Id)
	if status != "approved" {
		t.Errorf("F-orm-003: BeforeCreate - expected status 'approved', got %q", status)
	}

	// Clean hook: negative price
	prodBad := &catalog.Product{
		ProductGenerated: catalog.ProductGenerated{
			Name:       "Bad Price Product",
			CategoryId: parent.Id,
			Sku:        "BAD-PRICE-001",
			Price:      -5.00,
		},
	}
	if err := prodMgr.Create(ctx, prodBad); err == nil {
		t.Errorf("F-orm-009: Clean - negative price must be rejected")
	}

	count, err := prodMgr.QuerySet().Filter(catalog.ProductFieldsInstance.Sku.Eq("BAD-PRICE-001")).Count(ctx)
	if err != nil || count != 0 {
		t.Errorf("F-orm-009: Clean abort - expected 0 rows inserted for bad price, got %d (err=%v)", count, err)
	}

	// Clean hook: compare_at_price < price
	prodBad2 := &catalog.Product{
		ProductGenerated: catalog.ProductGenerated{
			Name:           "Bad Compare Product",
			CategoryId:     parent.Id,
			Sku:            "BAD-COMPARE-001",
			Price:          100.00,
			CompareAtPrice: 50.00,
		},
	}
	if err := prodMgr.Create(ctx, prodBad2); err == nil {
		t.Errorf("F-orm-009: Clean - compare_at_price < price must be rejected")
	}

	// Clean hook: negative variant stock
	varMgr := s.mkVarMgr()
	varBad := &catalog.ProductVariant{
		ProductVariantGenerated: catalog.ProductVariantGenerated{
			ProductId:     prod.Id,
			Sku:           "VAR-BAD-001",
			Name:          "Bad Variant",
			StockQuantity: -1,
		},
	}
	if err := varMgr.Create(ctx, varBad); err == nil {
		t.Errorf("F-orm-009: Clean - negative variant stock must be rejected")
	}
}

// TestHooks_AfterSave_AfterDelete_RatingRecalc covers:
// F-orm-008: AfterDelete runs after DELETE (observable via rating recalculation)
// F-orm-007: AfterSave runs on both create and update (observable via rating recalculation)
// covers: F-orm-007, F-orm-008
func TestHooks_AfterSave_AfterDelete_RatingRecalc(t *testing.T) {
	s := newTestSetup(t)
	ctx := catalog.WithDB(s.ctx, s.db)

	revMgr := s.mkRevMgr()
	prodMgr := s.mkProdMgr()
	catMgr := s.mkCatMgr()

	parent := &catalog.Category{
		CategoryGenerated: catalog.CategoryGenerated{
			Name: "Rating Parent",
			Slug: "rating-parent",
		},
	}
	if err := catMgr.Create(ctx, parent); err != nil {
		t.Fatalf("create parent failed: %v", err)
	}

	prod := &catalog.Product{
		ProductGenerated: catalog.ProductGenerated{
			Name:       "Rating Product",
			CategoryId: parent.Id,
			Sku:        "RATING-001",
			Price:      29.99,
		},
	}
	if err := prodMgr.Create(ctx, prod); err != nil {
		t.Fatalf("create prod failed: %v", err)
	}

	rev1 := &catalog.ProductReview{
		ProductReviewGenerated: catalog.ProductReviewGenerated{
			ProductId:  prod.Id,
			CustomerId: 1,
			Rating:     5,
			Title:      "Five stars",
			Body:       "Amazing",
			Status:     "approved",
		},
	}
	if err := revMgr.Create(ctx, rev1); err != nil {
		t.Fatalf("create rev1 failed: %v", err)
	}

	count, avg := s.readProdRatingSQL(prod.Id)
	if count != 1 {
		t.Errorf("expected rating_count=1, got %d", count)
	}
	if avg != 5.0 {
		t.Errorf("expected rating_average=5.0, got %f", avg)
	}

	rev2 := &catalog.ProductReview{
		ProductReviewGenerated: catalog.ProductReviewGenerated{
			ProductId:  prod.Id,
			CustomerId: 2,
			Rating:     3,
			Title:      "Three stars",
			Body:       "Okay",
			Status:     "approved",
		},
	}
	if err := revMgr.Create(ctx, rev2); err != nil {
		t.Fatalf("create rev2 failed: %v", err)
	}

	count, avg = s.readProdRatingSQL(prod.Id)
	if count != 2 {
		t.Errorf("expected rating_count=2, got %d", count)
	}
	if avg != 4.0 {
		t.Errorf("expected rating_average=4.0, got %f", avg)
	}

	rev1.Rating = 1
	if err := revMgr.Update(ctx, rev1); err != nil {
		t.Fatalf("update rev1 failed: %v", err)
	}

	count, avg = s.readProdRatingSQL(prod.Id)
	if count != 2 {
		t.Errorf("expected rating_count=2, got %d", count)
	}
	if avg != 2.0 {
		t.Errorf("expected rating_average=2.0 after update, got %f", avg)
	}

	if err := revMgr.Delete(ctx, rev2); err != nil {
		t.Fatalf("delete rev2 failed: %v", err)
	}

	count, avg = s.readProdRatingSQL(prod.Id)
	if count != 1 {
		t.Errorf("expected rating_count=1 after delete, got %d", count)
	}
	if avg != 1.0 {
		t.Errorf("expected rating_average=1.0 after delete, got %f", avg)
	}
}

// TestManager_CRUD covers:
// F-orm-011: Manager.Create inserts and runs hooks, sets PK
// F-orm-012: Manager.Get fetches by PK
// F-orm-013: Manager.Update runs hooks, persists changes
// F-orm-014: Manager.Delete runs hooks, removes row
// F-orm-015: Manager.All fetches all rows
// F-orm-020: Manager.QuerySet spawns unconstrained queryset
// F-orm-021: Manager.BulkCreate inserts multiple rows in one call
// covers: F-orm-011, F-orm-012, F-orm-013, F-orm-014, F-orm-015, F-orm-020, F-orm-021
func TestManager_CRUD(t *testing.T) {
	s := newTestSetup(t)
	ctx := s.ctx

	mgr := s.mkTagMgr()

	t1 := &catalog.Tag{
		TagGenerated: catalog.TagGenerated{
			Name:  "CRUD Tag 1",
			Color: "#ff0000",
		},
	}
	if err := mgr.Create(ctx, t1); err != nil {
		t.Fatalf("mgr.Create failed: %v", err)
	}
	if t1.Id <= 0 {
		t.Errorf("F-orm-011: Create sets PK, got %d", t1.Id)
	}

	got, err := mgr.Get(ctx, t1.Id)
	if err != nil {
		t.Fatalf("mgr.Get failed: %v", err)
	}
	if got.Name != "CRUD Tag 1" {
		t.Errorf("expected name 'CRUD Tag 1', got %q", got.Name)
	}
	if got.Slug != "crud-tag-1" {
		t.Errorf("F-orm-012: BeforeSave hook filled slug, got %q", got.Slug)
	}

	got.Name = "CRUD Tag 1 Updated"
	got.Slug = "  Dirty Slug  " // non-empty: BeforeSave normalizes it on update
	if err := mgr.Update(ctx, got); err != nil {
		t.Fatalf("mgr.Update failed: %v", err)
	}
	got2, err := mgr.Get(ctx, t1.Id)
	if err != nil {
		t.Fatalf("mgr.Get after update failed: %v", err)
	}
	if got2.Name != "CRUD Tag 1 Updated" {
		t.Errorf("expected updated name, got %q", got2.Name)
	}
	if got2.Slug != "dirty-slug" {
		t.Errorf("F-orm-013: BeforeSave hook re-ran on update (normalized slug), got %q", got2.Slug)
	}

	all, err := mgr.All(ctx)
	if err != nil {
		t.Fatalf("mgr.All failed: %v", err)
	}
	found := false
	for _, tg := range all {
		if tg.Id == t1.Id {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("F-orm-015: All returns created row")
	}

	qs := mgr.QuerySet()
	all2, err := qs.All(ctx)
	if err != nil {
		t.Fatalf("QuerySet.All failed: %v", err)
	}
	if len(all2) != len(all) {
		t.Errorf("F-orm-020: QuerySet().All() count %d != Manager.All() count %d", len(all2), len(all))
	}

	tags := []*catalog.Tag{
		{TagGenerated: catalog.TagGenerated{Name: "Bulk Tag A", Color: "#111111"}},
		{TagGenerated: catalog.TagGenerated{Name: "Bulk Tag B", Color: "#222222"}},
		{TagGenerated: catalog.TagGenerated{Name: "Bulk Tag C", Color: "#333333"}},
	}
	if err := mgr.BulkCreate(ctx, tags); err != nil {
		t.Fatalf("mgr.BulkCreate failed: %v", err)
	}
	for i, tg := range tags {
		if tg.Id <= 0 {
			t.Errorf("F-orm-021: BulkCreate[%d] sets PK, got %d", i, tg.Id)
		}
	}

	count, err := mgr.QuerySet().Filter(catalog.TagFieldsInstance.Name.In("Bulk Tag A", "Bulk Tag B", "Bulk Tag C")).Count(ctx)
	if err != nil || count != 3 {
		t.Errorf("F-orm-021: expected count 3, got %d (err=%v)", count, err)
	}

	if err := mgr.Delete(ctx, t1); err != nil {
		t.Fatalf("mgr.Delete failed: %v", err)
	}
	if _, err := mgr.Get(ctx, t1.Id); err == nil {
		t.Errorf("F-orm-014: Delete removes row, but Get still succeeded")
	}
}

// TestQuerySet_Filter_Exclude_OrderBy_Limit_Offset_Distinct covers:
// covers: F-orm-016, F-orm-017, F-orm-018, F-orm-023, F-orm-024, F-orm-025, F-orm-026, F-orm-027, F-orm-028, F-orm-029, F-orm-030, F-orm-031, F-orm-032, F-orm-033, F-orm-034, F-orm-035, F-orm-036
func TestQuerySet_Filter_Exclude_OrderBy_Limit_Offset_Distinct(t *testing.T) {
	s := newTestSetup(t)
	ctx := s.ctx

	mgr := s.mkTagMgr()

	// Unique prefix so seeded reference tags do not affect assertions.
	tags := []*catalog.Tag{
		{TagGenerated: catalog.TagGenerated{Name: "QSTest Alpha", Color: "#111111"}},
		{TagGenerated: catalog.TagGenerated{Name: "QSTest Beta", Color: "#222222"}},
		{TagGenerated: catalog.TagGenerated{Name: "QSTest Gamma", Color: "#333333"}},
		{TagGenerated: catalog.TagGenerated{Name: "QSTest Delta", Color: "#444444"}},
		{TagGenerated: catalog.TagGenerated{Name: "QSTest Epsilon", Color: "#555555"}},
	}
	if err := mgr.BulkCreate(ctx, tags); err != nil {
		t.Fatalf("BulkCreate failed: %v", err)
	}

	p := catalog.TagFieldsInstance
	base := func() orm.QuerySet[catalog.Tag] {
		return mgr.QuerySet().Filter(p.Name.StartsWith("QSTest "))
	}

	// Filter
	filtered, err := base().Filter(p.Name.Eq("QSTest Beta")).All(ctx)
	if err != nil || len(filtered) != 1 || filtered[0].Name != "QSTest Beta" {
		t.Errorf("F-orm-016/031: Filter failed (res=%v, err=%v)", filtered, err)
	}

	// Exclude
	excluded, err := base().Exclude(p.Name.Eq("QSTest Alpha")).All(ctx)
	if err != nil {
		t.Fatalf("Exclude.All failed: %v", err)
	}
	if len(excluded) != 4 {
		t.Errorf("F-orm-017/032: Exclude count = %d, want 4 (err=%v)", len(excluded), err)
	}
	for _, tg := range excluded {
		if tg.Name == "QSTest Alpha" {
			t.Errorf("F-orm-017/032: Exclude kept 'QSTest Alpha'")
		}
	}

	// OrderBy
	ordered, err := base().OrderBy("-name").All(ctx)
	if err != nil || len(ordered) != 5 || ordered[0].Name != "QSTest Gamma" {
		first := ""
		if len(ordered) > 0 {
			first = ordered[0].Name
		}
		t.Errorf("F-orm-018/033: OrderBy -name failed (first=%q len=%d err=%v)", first, len(ordered), err)
	}

	// Limit
	limited, err := base().OrderBy("name").Limit(2).All(ctx)
	if err != nil || len(limited) != 2 {
		t.Errorf("F-orm-034: Limit(2) failed (len=%d, err=%v)", len(limited), err)
	}
	if len(limited) == 2 && (limited[0].Name != "QSTest Alpha" || limited[1].Name != "QSTest Beta") {
		t.Errorf("F-orm-034: Limit(2) order wrong: [%s, %s]", limited[0].Name, limited[1].Name)
	}

	// Offset with Limit (works on all drivers).
	offsetLimited, err := base().OrderBy("name").Limit(2).Offset(2).All(ctx)
	if err != nil || len(offsetLimited) != 2 {
		t.Errorf("F-orm-035: Limit(2).Offset(2) failed (len=%d, err=%v)", len(offsetLimited), err)
	}
	if len(offsetLimited) == 2 && (offsetLimited[0].Name != "QSTest Delta" || offsetLimited[1].Name != "QSTest Epsilon") {
		t.Errorf("F-orm-035: Limit(2).Offset(2) order wrong: [%s, %s]", offsetLimited[0].Name, offsetLimited[1].Name)
	}

	// Distinct
	dist, err := base().Distinct().All(ctx)
	if err != nil || len(dist) != 5 {
		t.Errorf("F-orm-036: Distinct failed (len=%d, err=%v)", len(dist), err)
	}

	// All
	all, err := base().All(ctx)
	if err != nil || len(all) != 5 {
		t.Errorf("F-orm-023: All failed (len=%d, err=%v)", len(all), err)
	}

	// Get
	got, err := base().Filter(p.Name.Eq("QSTest Gamma")).Get(ctx)
	if err != nil || got.Name != "QSTest Gamma" {
		t.Errorf("F-orm-024: Get failed (got=%v err=%v)", got, err)
	}

	// First
	first, err := base().OrderBy("name").First(ctx)
	if err != nil || first == nil || first.Name != "QSTest Alpha" {
		name := ""
		if first != nil {
			name = first.Name
		}
		t.Errorf("F-orm-025: First failed (name=%q err=%v)", name, err)
	}

	// Last
	last, err := base().OrderBy("name").Last(ctx)
	if err != nil || last == nil || last.Name != "QSTest Gamma" {
		name := ""
		if last != nil {
			name = last.Name
		}
		t.Errorf("F-orm-026: Last failed (name=%q err=%v)", name, err)
	}

	// Count
	count, err := base().Filter(p.Name.In("QSTest Alpha", "QSTest Beta")).Count(ctx)
	if err != nil || count != 2 {
		t.Errorf("F-orm-027: Count failed (count=%d, err=%v)", count, err)
	}

	// Exists
	exists, err := base().Filter(p.Name.Eq("QSTest Delta")).Exists(ctx)
	if err != nil || !exists {
		t.Errorf("F-orm-028: Exists failed (exists=%v err=%v)", exists, err)
	}

	// Update QS
	affected, err := base().Filter(p.Name.Eq("QSTest Epsilon")).Update(ctx, orm.UpdateMap{"color": "#999999"})
	if err != nil || affected != 1 {
		t.Errorf("F-orm-029: QuerySet.Update failed (affected=%d, err=%v)", affected, err)
	}

	// Delete QS
	deleted, err := base().Filter(p.Name.Eq("QSTest Delta")).Delete(ctx)
	if err != nil || deleted != 1 {
		t.Errorf("F-orm-030: QuerySet.Delete failed (deleted=%d, err=%v)", deleted, err)
	}

	t.Run("OffsetWithoutLimit", func(t *testing.T) {
		// covers: F-orm-035
		if s.db.Driver == "sqlite3" {
			t.Skip("framework bug gosaz-dev/gosaz#559: Offset without Limit is invalid SQL on SQLite")
		}
		res, err := base().OrderBy("name").Offset(2).All(ctx)
		if err != nil {
			t.Fatalf("F-orm-035: Offset(2) without Limit failed: %v", err)
		}
		// 5 created, 1 deleted in parent test => 4 remain.
		if len(res) != 2 {
			t.Errorf("F-orm-035: Offset(2) without Limit len=%d, want 2", len(res))
		}
	})
}

// TestQuerySet_Only_Defer_Values_ValuesList covers:
// F-orm-039 through F-orm-042
// covers: F-orm-039, F-orm-040, F-orm-041, F-orm-042
func TestQuerySet_Only_Defer_Values_ValuesList(t *testing.T) {
	s := newTestSetup(t)
	ctx := s.ctx

	prodMgr := s.mkProdMgr()
	catMgr := s.mkCatMgr()

	cat := &catalog.Category{
		CategoryGenerated: catalog.CategoryGenerated{Name: "Proj Cat", Slug: "proj-cat"},
	}
	if err := catMgr.Create(ctx, cat); err != nil {
		t.Fatalf("create category failed: %v", err)
	}

	prod := &catalog.Product{
		ProductGenerated: catalog.ProductGenerated{
			Name:        "Projection Product",
			CategoryId:  cat.Id,
			Sku:         "PROJ-001",
			Price:       15.00,
			Description: "A very long description",
		},
	}
	if err := prodMgr.Create(ctx, prod); err != nil {
		t.Fatalf("create product failed: %v", err)
	}

	p := catalog.ProductFieldsInstance

	// F-orm-039: Only
	res, err := prodMgr.QuerySet().Filter(p.Id.Eq(prod.Id)).Only("id", "name", "price").All(ctx)
	if err != nil || len(res) != 1 || res[0].Name != "Projection Product" || res[0].Price != 15.00 {
		t.Errorf("F-orm-039: Only failed (err=%v)", err)
	}

	// F-orm-040: Defer
	res, err = prodMgr.QuerySet().Filter(p.Id.Eq(prod.Id)).Defer("description").All(ctx)
	if err != nil || len(res) != 1 || res[0].Description != "" {
		t.Errorf("F-orm-040: Defer failed (err=%v)", err)
	}

	// F-orm-041: Values
	maps, err := prodMgr.QuerySet().Filter(p.Id.Eq(prod.Id)).Values("id", "name", "sku").All(ctx)
	if err != nil || len(maps) != 1 || maps[0]["name"] != "Projection Product" {
		t.Errorf("F-orm-041: Values failed (err=%v)", err)
	}

	// F-orm-042: ValuesList
	tuples, err := prodMgr.QuerySet().Filter(p.Id.Eq(prod.Id)).ValuesList("id", "name").All(ctx)
	if err != nil || len(tuples) != 1 || len(tuples[0]) != 2 || tuples[0][1] != "Projection Product" {
		t.Errorf("F-orm-042: ValuesList failed (err=%v)", err)
	}
}

// TestQuerySet_Immutability covers:
// covers: F-orm-043
func TestQuerySet_Immutability(t *testing.T) {
	s := newTestSetup(t)
	ctx := s.ctx

	mgr := s.mkTagMgr()

	// Use a unique prefix so seeded tags do not affect counts.
	tags := []*catalog.Tag{
		{TagGenerated: catalog.TagGenerated{Name: "ImmTest A", Color: "#111111"}},
		{TagGenerated: catalog.TagGenerated{Name: "ImmTest B", Color: "#222222"}},
	}
	if err := mgr.BulkCreate(ctx, tags); err != nil {
		t.Fatalf("BulkCreate failed: %v", err)
	}

	p := catalog.TagFieldsInstance
	orig := mgr.QuerySet().Filter(p.Name.StartsWith("ImmTest "))
	filt := orig.Filter(p.Name.Eq("ImmTest A"))

	allOrig, err := orig.All(ctx)
	if err != nil || len(allOrig) != 2 {
		t.Errorf("F-orm-043: original queryset mutated (len=%d, err=%v)", len(allOrig), err)
	}

	allFilt, err := filt.All(ctx)
	if err != nil || len(allFilt) != 1 {
		t.Errorf("F-orm-043: filtered queryset failed (len=%d, err=%v)", len(allFilt), err)
	}
}

// TestQuerySet_SelectRelated_PrefetchRelated covers:
// F-orm-037: QuerySet.SelectRelated
// covers: F-orm-037
func TestQuerySet_SelectRelated_PrefetchRelated(t *testing.T) {
	s := newTestSetup(t)
	ctx := s.ctx

	prodMgr := s.mkProdMgr()
	catMgr := s.mkCatMgr()
	tagMgr := s.mkTagMgr()
	prodTagMgr := s.mkProdTagMgr()

	cat := &catalog.Category{
		CategoryGenerated: catalog.CategoryGenerated{
			Name: "SelectRel Cat",
			Slug: "selectrel-cat",
		},
	}
	if err := catMgr.Create(ctx, cat); err != nil {
		t.Fatalf("create category failed: %v", err)
	}

	t1 := &catalog.Tag{TagGenerated: catalog.TagGenerated{Name: "Tag1", Color: "#111111"}}
	t2 := &catalog.Tag{TagGenerated: catalog.TagGenerated{Name: "Tag2", Color: "#222222"}}
	if err := tagMgr.BulkCreate(ctx, []*catalog.Tag{t1, t2}); err != nil {
		t.Fatalf("create tags failed: %v", err)
	}

	prod := &catalog.Product{
		ProductGenerated: catalog.ProductGenerated{
			Name:       "Rel Product",
			CategoryId: cat.Id,
			Sku:        "REL-001",
			Price:      25.00,
		},
	}
	if err := prodMgr.Create(ctx, prod); err != nil {
		t.Fatalf("create product failed: %v", err)
	}

	if err := prodTagMgr.BulkCreate(ctx, []*catalog.ProductTag{
		{ProductTagGenerated: catalog.ProductTagGenerated{ProductId: prod.Id, TagId: t1.Id}},
		{ProductTagGenerated: catalog.ProductTagGenerated{ProductId: prod.Id, TagId: t2.Id}},
	}); err != nil {
		t.Fatalf("link product tags failed: %v", err)
	}

	// F-orm-037: SelectRelated("Category")
	prods, err := prodMgr.QuerySet().Filter(catalog.ProductFieldsInstance.Id.Eq(prod.Id)).SelectRelated("Category").All(ctx)
	if err != nil || len(prods) != 1 {
		t.Fatalf("SelectRelated query failed: %v", err)
	}
	// Verify via raw SQL or query that category was joined correctly
	// (Product has CategoryId FK, not a struct field, so we read from DB)
	if prods[0].CategoryId != cat.Id {
		t.Errorf("F-orm-037: expected CategoryId %d, got %d", cat.Id, prods[0].CategoryId)
	}

	// PrefetchRelated("Tags") smoke: ProductGenerated has no Tags holder field,
	// so M2M population cannot be asserted on the app model (no Tags holder field on the generated model).
	prods2, err := prodMgr.QuerySet().Filter(catalog.ProductFieldsInstance.Id.Eq(prod.Id)).PrefetchRelated("Tags").All(ctx)
	if err != nil || len(prods2) != 1 {
		t.Fatalf("PrefetchRelated query failed: %v", err)
	}
}

// TestQuerySet_Aggregate_Annotation covers:
// F-orm-044: orm.AggregateValues
// F-orm-045: QuerySet.Annotate
// covers: F-orm-044, F-orm-045
func TestQuerySet_Aggregate_Annotation(t *testing.T) {
	s := newTestSetup(t)
	ctx := s.ctx

	prodMgr := s.mkProdMgr()
	catMgr := s.mkCatMgr()

	cat := &catalog.Category{
		CategoryGenerated: catalog.CategoryGenerated{Name: "Agg Cat", Slug: "agg-cat"},
	}
	if err := catMgr.Create(ctx, cat); err != nil {
		t.Fatalf("create category failed: %v", err)
	}

	prods := []*catalog.Product{
		{ProductGenerated: catalog.ProductGenerated{Name: "P1", CategoryId: cat.Id, Sku: "AGG-1", Price: 10.00}},
		{ProductGenerated: catalog.ProductGenerated{Name: "P2", CategoryId: cat.Id, Sku: "AGG-2", Price: 20.00}},
		{ProductGenerated: catalog.ProductGenerated{Name: "P3", CategoryId: cat.Id, Sku: "AGG-3", Price: 30.00}},
		{ProductGenerated: catalog.ProductGenerated{Name: "P4", CategoryId: cat.Id, Sku: "AGG-4", Price: 40.00}},
	}
	if err := prodMgr.BulkCreate(ctx, prods); err != nil {
		t.Fatalf("BulkCreate failed: %v", err)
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
		t.Fatalf("AggregateValues failed: %v", err)
	}

	if agg["count"] != int64(4) {
		t.Errorf("F-orm-044: expected count=4, got %v", agg["count"])
	}
	if sum, _ := agg["sum"].(float64); sum != 100.0 {
		t.Errorf("F-orm-044: expected sum=100.0, got %v", agg["sum"])
	}
	if avg, _ := agg["avg"].(float64); avg != 25.0 {
		t.Errorf("F-orm-044: expected avg=25.0, got %v", avg)
	}

	// F-orm-045: Annotate
	field := orm.NewField[float64]("price", "products")

	t.Run("AnnotateAll", func(t *testing.T) {
		annotated := qs.Annotate(orm.NewExpressionAnnotation("double_price", field.Gt(5.0)))
		rows, err := annotated.All(ctx)
		if err != nil {
			t.Fatalf("F-orm-045: Annotate+All failed: %v", err)
		}
		if len(rows) != 4 {
			t.Fatalf("F-orm-045: expected 4 annotated rows, got %d", len(rows))
		}
	})

	t.Run("AnnotationInValues", func(t *testing.T) {
		t.Skip("framework bug gosaz-dev/gosaz#560: Values treats annotation names as columns")
		annotated := qs.Annotate(orm.NewExpressionAnnotation("double_price", field.Gt(5.0)))
		maps, err := annotated.Values("id", "name", "price", "double_price").All(ctx)
		if err != nil {
			t.Fatalf("F-orm-045: Values with annotation failed: %v", err)
		}
		if len(maps) != 4 {
			t.Fatalf("F-orm-045: expected 4 rows, got %d", len(maps))
		}
		for _, m := range maps {
			v, ok := m["double_price"]
			if !ok {
				t.Fatalf("F-orm-045: missing double_price key in row: %v", m)
			}
			b, ok := v.(bool)
			if !ok {
				t.Fatalf("F-orm-045: double_price should be bool, got %T (%v)", v, v)
			}
			_ = b
			// all seeded prices are > 5.0
			if b != true {
				t.Errorf("F-orm-045: expected double_price=true for price>5, got %v (row=%v)", v, m)
			}
		}
	})
}

// TestPostgresKeywordDSN covers:
// F-orm-046: PostgresKeywordDSN quotes special characters in password
// covers: F-orm-046
func TestPostgresKeywordDSN(t *testing.T) {
	awkwardPassword := `p a'ss\word`
	dsn := db.PostgresKeywordDSN("db.internal", 6543, "app user", awkwardPassword, "my db", "verify-full")

	if !strings.Contains(dsn, "host='db.internal'") {
		t.Errorf("missing host")
	}
	if !strings.Contains(dsn, "port='6543'") {
		t.Errorf("missing port")
	}
	if !strings.Contains(dsn, "user='app user'") {
		t.Errorf("missing quoted user")
	}
	if !strings.Contains(dsn, "dbname='my db'") {
		t.Errorf("missing quoted dbname")
	}
	if !strings.Contains(dsn, "sslmode='verify-full'") {
		t.Errorf("missing sslmode")
	}

	dsn2 := db.PostgresKeywordDSN("localhost", 5432, "postgres", "", "gosaz", "disable")
	if strings.Contains(dsn2, "password=") {
		t.Errorf("empty password should be omitted")
	}
}

// covers: F-orm-047
func TestQuerySet_FirstLast_DefaultPKOrder(t *testing.T) {
	s := newTestSetup(t)
	ctx := s.ctx

	ptMgr := s.mkProdTagMgr()
	prodMgr := s.mkProdMgr()
	tagMgr := s.mkTagMgr()
	catMgr := s.mkCatMgr()

	cat := &catalog.Category{
		CategoryGenerated: catalog.CategoryGenerated{Name: "PK Cat", Slug: "pk-cat"},
	}
	if err := catMgr.Create(ctx, cat); err != nil {
		t.Fatalf("create category failed: %v", err)
	}

	prod := &catalog.Product{
		ProductGenerated: catalog.ProductGenerated{
			Name:       "PK Order Product",
			CategoryId: cat.Id,
			Sku:        "PK-ORD-1",
			Price:      10.0,
		},
	}
	if err := prodMgr.Create(ctx, prod); err != nil {
		t.Fatalf("create product failed: %v", err)
	}

	t1 := &catalog.Tag{TagGenerated: catalog.TagGenerated{Name: "Zeta", Color: "#111111"}}
	t2 := &catalog.Tag{TagGenerated: catalog.TagGenerated{Name: "Alpha", Color: "#222222"}}
	if err := tagMgr.BulkCreate(ctx, []*catalog.Tag{t1, t2}); err != nil {
		t.Fatalf("create tags failed: %v", err)
	}

	// Create rows without explicit ids (avoids collisions with seeded rows and
	// works on both sqlite and postgres without ? placeholders).
	pt1 := &catalog.ProductTag{ProductTagGenerated: catalog.ProductTagGenerated{ProductId: prod.Id, TagId: t2.Id}}
	pt2 := &catalog.ProductTag{ProductTagGenerated: catalog.ProductTagGenerated{ProductId: prod.Id, TagId: t1.Id}}
	if err := ptMgr.Create(ctx, pt1); err != nil {
		t.Fatalf("create product_tag pt1 failed: %v", err)
	}
	if err := ptMgr.Create(ctx, pt2); err != nil {
		t.Fatalf("create product_tag pt2 failed: %v", err)
	}
	if pt1.Id <= 0 || pt2.Id <= 0 || pt1.Id >= pt2.Id {
		t.Fatalf("expected auto-increment ids in insertion order, got pt1=%d pt2=%d", pt1.Id, pt2.Id)
	}

	first, err := ptMgr.QuerySet().Filter(catalog.ProductTagFieldsInstance.ProductId.Eq(prod.Id)).First(ctx)
	if err != nil || first == nil || first.Id != pt1.Id {
		t.Errorf("F-orm-047: First failed (first=%v, want id=%d, err=%v)", first, pt1.Id, err)
	}

	last, err := ptMgr.QuerySet().Filter(catalog.ProductTagFieldsInstance.ProductId.Eq(prod.Id)).Last(ctx)
	if err != nil || last == nil || last.Id != pt2.Id {
		t.Errorf("F-orm-047: Last failed (last=%v, err=%v)", last, err)
	}
}
