package schema_test

import (
	"context"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/ecommerce-example/app/orders"
	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/orm"
)

func newMgr[T any](t *testing.T, app *harness.App, table string) *orm.Manager[T] {
	t.Helper()
	mgr, err := orm.NewManagerWithDB[T](table, app.DB)
	if err != nil {
		t.Fatalf("NewManagerWithDB(%s): %v", table, err)
	}
	return mgr
}

func mustCreateCategory(t *testing.T, ctx context.Context, app *harness.App, name, slug string) *catalog.Category {
	t.Helper()
	mgr := newMgr[catalog.Category](t, app, "categories")
	c := &catalog.Category{CategoryGenerated: catalog.CategoryGenerated{Name: name, Slug: slug}}
	if err := mgr.Create(ctx, c); err != nil {
		t.Fatalf("create category: %v", err)
	}
	return c
}

func mustCreateProduct(t *testing.T, ctx context.Context, app *harness.App, catID int64, name, slug, sku string) *catalog.Product {
	t.Helper()
	mgr := newMgr[catalog.Product](t, app, "products")
	p := &catalog.Product{ProductGenerated: catalog.ProductGenerated{
		CategoryId: catID, Name: name, Slug: slug, Sku: sku, Price: 10.0, StockQuantity: 1,
	}}
	if err := mgr.Create(ctx, p); err != nil {
		t.Fatalf("create product: %v", err)
	}
	return p
}

func mustCreateOrder(t *testing.T, ctx context.Context, app *harness.App, number, email string) *orders.Order {
	t.Helper()
	mgr := newMgr[orders.Order](t, app, "orders")
	o := &orders.Order{OrderGenerated: orders.OrderGenerated{
		OrderNumber: number, CustomerId: 1, CustomerEmail: email,
		Subtotal: 10, Total: 10, Status: "pending", PaymentStatus: "pending",
	}}
	if err := mgr.Create(ctx, o); err != nil {
		t.Fatalf("create order: %v", err)
	}
	return o
}

// covers: F-schema-030, F-schema-031, F-schema-064
func TestValidation_MinMaxValue_RatingAndWeight(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()
	db := app.DB.DB
	rebind := app.DB.Rebind

	cat := mustCreateCategory(t, ctx, app, "ValCat", "val-cat")
	prod := mustCreateProduct(t, ctx, app, cat.Id, "ValProd", "val-prod", "SKU-VAL-1")
	// get a customer profile id
	var custID int64
	if err := db.QueryRow(rebind(`SELECT id FROM customer_profiles ORDER BY id LIMIT 1`)).Scan(&custID); err != nil {
		t.Fatalf("select customer: %v", err)
	}

	revMgr := newMgr[catalog.ProductReview](t, app, "product_reviews")

	// rating 0 rejected (MinValue 1)
	r0 := &catalog.ProductReview{ProductReviewGenerated: catalog.ProductReviewGenerated{
		ProductId: prod.Id, CustomerId: custID, Rating: 0, Title: "bad0", Body: "body",
	}}
	if err := revMgr.Create(ctx, r0); err == nil {
		t.Fatalf("expected rating 0 to be rejected")
	}
	var cnt int
	if err := db.QueryRow(rebind(`SELECT COUNT(*) FROM product_reviews WHERE product_id=$1 AND rating=$2`), prod.Id, 0).Scan(&cnt); err != nil {
		t.Fatalf("count: %v", err)
	}
	if cnt != 0 {
		t.Fatalf("rejected rating 0 was persisted (count=%d)", cnt)
	}

	// rating 6 rejected (MaxValue 5)
	r6 := &catalog.ProductReview{ProductReviewGenerated: catalog.ProductReviewGenerated{
		ProductId: prod.Id, CustomerId: custID, Rating: 6, Title: "bad6", Body: "body",
	}}
	if err := revMgr.Create(ctx, r6); err == nil {
		t.Fatalf("expected rating 6 to be rejected")
	}
	if err := db.QueryRow(rebind(`SELECT COUNT(*) FROM product_reviews WHERE product_id=$1 AND rating=$2`), prod.Id, 6).Scan(&cnt); err != nil {
		t.Fatalf("count: %v", err)
	}
	if cnt != 0 {
		t.Fatalf("rejected rating 6 was persisted (count=%d)", cnt)
	}

	// rating 1 accepted
	r1 := &catalog.ProductReview{ProductReviewGenerated: catalog.ProductReviewGenerated{
		ProductId: prod.Id, CustomerId: custID, Rating: 1, Title: "ok1", Body: "body",
	}}
	if err := revMgr.Create(ctx, r1); err != nil {
		t.Fatalf("expected rating 1 accepted: %v", err)
	}

	// rating 5 accepted (different customer to satisfy unique(product_id,customer_id))
	var custID2 int64
	err := db.QueryRow(rebind(`SELECT id FROM customer_profiles WHERE id <> $1 ORDER BY id LIMIT 1`), custID).Scan(&custID2)
	if err != nil {
		// create another profile if needed by inserting via raw SQL is messy (FK to users). Instead use a different product.
		prod2 := mustCreateProduct(t, ctx, app, cat.Id, "ValProd2", "val-prod-2", "SKU-VAL-2")
		r5 := &catalog.ProductReview{ProductReviewGenerated: catalog.ProductReviewGenerated{
			ProductId: prod2.Id, CustomerId: custID, Rating: 5, Title: "ok5", Body: "body",
		}}
		if err := revMgr.Create(ctx, r5); err != nil {
			t.Fatalf("expected rating 5 accepted: %v", err)
		}
	} else {
		r5 := &catalog.ProductReview{ProductReviewGenerated: catalog.ProductReviewGenerated{
			ProductId: prod.Id, CustomerId: custID2, Rating: 5, Title: "ok5", Body: "body",
		}}
		if err := revMgr.Create(ctx, r5); err != nil {
			t.Fatalf("expected rating 5 accepted: %v", err)
		}
	}

	// MinValue(0) on weight_grams: negative rejected, 0 accepted
	prodMgr := newMgr[catalog.Product](t, app, "products")
	pNeg := &catalog.Product{ProductGenerated: catalog.ProductGenerated{
		CategoryId: cat.Id, Name: "NegW", Slug: "neg-w", Sku: "SKU-NEGW", Price: 1, StockQuantity: 0, WeightGrams: float32(-1.0),
	}}
	if err := prodMgr.Create(ctx, pNeg); err == nil {
		t.Fatalf("expected negative weight_grams to be rejected")
	}
	if err := db.QueryRow(rebind(`SELECT COUNT(*) FROM products WHERE slug=$1`), "neg-w").Scan(&cnt); err != nil {
		t.Fatalf("count: %v", err)
	}
	if cnt != 0 {
		t.Fatalf("rejected negative weight product persisted")
	}

	pZero := &catalog.Product{ProductGenerated: catalog.ProductGenerated{
		CategoryId: cat.Id, Name: "ZeroW", Slug: "zero-w", Sku: "SKU-ZEROW", Price: 1, StockQuantity: 0, WeightGrams: float32(0.0),
	}}
	if err := prodMgr.Create(ctx, pZero); err != nil {
		t.Fatalf("expected weight_grams 0 accepted: %v", err)
	}
}

// covers: F-schema-028, F-schema-029, F-schema-064
func TestValidation_StringLength_ColorAndMaxLength(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()
	db := app.DB.DB
	rebind := app.DB.Rebind
	tagMgr := newMgr[catalog.Tag](t, app, "tags")

	// MinLength(4) on tags.color: "abc" (len 3) rejected
	badShort := &catalog.Tag{TagGenerated: catalog.TagGenerated{Name: "shortc", Slug: "shortc", Color: "abc"}}
	if err := tagMgr.Create(ctx, badShort); err == nil {
		t.Fatalf("expected color len<4 to be rejected")
	}
	var cnt int
	if err := db.QueryRow(rebind(`SELECT COUNT(*) FROM tags WHERE slug=$1`), "shortc").Scan(&cnt); err != nil {
		t.Fatalf("count: %v", err)
	}
	if cnt != 0 {
		t.Fatalf("rejected short color tag persisted")
	}

	// MaxLength(16) on tags.color in this app schema (migration VARCHAR(16)); len 17 rejected.
	badLong := &catalog.Tag{TagGenerated: catalog.TagGenerated{Name: "longc", Slug: "longc", Color: strings.Repeat("x", 17)}}
	if err := tagMgr.Create(ctx, badLong); err == nil {
		t.Fatalf("expected color len>16 to be rejected")
	}
	if err := db.QueryRow(rebind(`SELECT COUNT(*) FROM tags WHERE slug=$1`), "longc").Scan(&cnt); err != nil {
		t.Fatalf("count: %v", err)
	}
	if cnt != 0 {
		t.Fatalf("rejected long color tag persisted")
	}

	// valid color accepted (len 4 and 7)
	ok4 := &catalog.Tag{TagGenerated: catalog.TagGenerated{Name: "c4", Slug: "c4", Color: "#abc"}}
	if err := tagMgr.Create(ctx, ok4); err != nil {
		t.Fatalf("expected len 4 color accepted: %v", err)
	}
	ok7 := &catalog.Tag{TagGenerated: catalog.TagGenerated{Name: "c7", Slug: "c7", Color: "#aabbcc"}}
	if err := tagMgr.Create(ctx, ok7); err != nil {
		t.Fatalf("expected len 7 color accepted: %v", err)
	}

	// MaxLength on a String field: category.name MaxLength 120
	tooLongName := strings.Repeat("n", 121)
	catMgr := newMgr[catalog.Category](t, app, "categories")
	badCat := &catalog.Category{CategoryGenerated: catalog.CategoryGenerated{Name: tooLongName, Slug: "too-long-name-cat"}}
	if err := catMgr.Create(ctx, badCat); err == nil {
		t.Fatalf("expected name len>120 to be rejected")
	}
	if err := db.QueryRow(rebind(`SELECT COUNT(*) FROM categories WHERE slug=$1`), "too-long-name-cat").Scan(&cnt); err != nil {
		t.Fatalf("count: %v", err)
	}
	if cnt != 0 {
		t.Fatalf("rejected long-name category persisted")
	}
}

// covers: F-schema-008, F-schema-009, F-schema-032, F-schema-053, F-schema-071, F-schema-072
func TestValidation_EmailURLAndChoices(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()
	db := app.DB.DB
	rebind := app.DB.Rebind

	orderMgr := newMgr[orders.Order](t, app, "orders")

	// EmailField bad format rejected
	badEmail := &orders.Order{OrderGenerated: orders.OrderGenerated{
		OrderNumber: "ORD-BAD-EMAIL", CustomerId: 1, CustomerEmail: "not-an-email",
		Subtotal: 1, Total: 1, Status: "pending", PaymentStatus: "pending",
	}}
	if err := orderMgr.Create(ctx, badEmail); err == nil {
		t.Fatalf("expected invalid email to be rejected")
	}
	var cnt int
	if err := db.QueryRow(rebind(`SELECT COUNT(*) FROM orders WHERE order_number=$1`), "ORD-BAD-EMAIL").Scan(&cnt); err != nil {
		t.Fatalf("count: %v", err)
	}
	if cnt != 0 {
		t.Fatalf("rejected bad-email order persisted")
	}

	// EmailField good format accepted
	goodEmail := &orders.Order{OrderGenerated: orders.OrderGenerated{
		OrderNumber: "ORD-GOOD-EMAIL", CustomerId: 1, CustomerEmail: "ok@example.com",
		Subtotal: 1, Total: 1, Status: "pending", PaymentStatus: "pending",
	}}
	if err := orderMgr.Create(ctx, goodEmail); err != nil {
		t.Fatalf("expected valid email accepted: %v", err)
	}

	// URLField bad format rejected
	catMgr := newMgr[catalog.Category](t, app, "categories")
	badURL := &catalog.Category{CategoryGenerated: catalog.CategoryGenerated{
		Name: "BadURLCat", Slug: "bad-url-cat", ImageUrl: "not a url",
	}}
	if err := catMgr.Create(ctx, badURL); err == nil {
		t.Fatalf("expected invalid URL to be rejected")
	}
	if err := db.QueryRow(rebind(`SELECT COUNT(*) FROM categories WHERE slug=$1`), "bad-url-cat").Scan(&cnt); err != nil {
		t.Fatalf("count: %v", err)
	}
	if cnt != 0 {
		t.Fatalf("rejected bad-url category persisted")
	}

	// URLField good format accepted
	goodURL := &catalog.Category{CategoryGenerated: catalog.CategoryGenerated{
		Name: "GoodURLCat", Slug: "good-url-cat", ImageUrl: "https://example.com/img.png",
	}}
	if err := catMgr.Create(ctx, goodURL); err != nil {
		t.Fatalf("expected valid URL accepted: %v", err)
	}

	// ChoicesFromPairsOpts on orders.status: unknown status rejected
	badStatus := &orders.Order{OrderGenerated: orders.OrderGenerated{
		OrderNumber: "ORD-BAD-STATUS", CustomerId: 1, CustomerEmail: "s@example.com",
		Subtotal: 1, Total: 1, Status: "bogus", PaymentStatus: "pending",
	}}
	if err := orderMgr.Create(ctx, badStatus); err == nil {
		t.Fatalf("expected unknown status to be rejected")
	}
	if err := db.QueryRow(rebind(`SELECT COUNT(*) FROM orders WHERE order_number=$1`), "ORD-BAD-STATUS").Scan(&cnt); err != nil {
		t.Fatalf("count: %v", err)
	}
	if cnt != 0 {
		t.Fatalf("rejected bad-status order persisted")
	}
}

// covers: F-schema-019, F-schema-061
func TestValidation_Required(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()
	db := app.DB.DB
	rebind := app.DB.Rebind

	// Category.Name is Required. Provide slug but empty name.
	catMgr := newMgr[catalog.Category](t, app, "categories")
	bad := &catalog.Category{CategoryGenerated: catalog.CategoryGenerated{
		Name: "", Slug: "req-missing-name",
	}}
	if err := catMgr.Create(ctx, bad); err == nil {
		t.Fatalf("expected required name to be rejected")
	}
	var cnt int
	if err := db.QueryRow(rebind(`SELECT COUNT(*) FROM categories WHERE slug=$1`), "req-missing-name").Scan(&cnt); err != nil {
		t.Fatalf("count: %v", err)
	}
	if cnt != 0 {
		t.Fatalf("rejected required-missing-name category persisted")
	}
}

// covers: F-schema-063
func TestValidation_DefaultAndEditableFalse_ViewCount_And_PublicIDBeforeSave(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()
	db := app.DB.DB
	rebind := app.DB.Rebind

	cat := mustCreateCategory(t, ctx, app, "DefCat", "def-cat")
	prodMgr := newMgr[catalog.Product](t, app, "products")

	// Default(0) on view_count: not set explicitly (zero value) should end up as 0.
	p := &catalog.Product{ProductGenerated: catalog.ProductGenerated{
		CategoryId: cat.Id, Name: "DefProd", Slug: "def-prod", Sku: "SKU-DEFPROD", Price: 5, StockQuantity: 1,
	}}
	if err := prodMgr.Create(ctx, p); err != nil {
		t.Fatalf("create product: %v", err)
	}
	var viewCount int
	if err := db.QueryRow(rebind(`SELECT view_count FROM products WHERE id=$1`), p.Id).Scan(&viewCount); err != nil {
		t.Fatalf("select view_count: %v", err)
	}
	if viewCount != 0 {
		t.Fatalf("view_count default=%d, want 0", viewCount)
	}

	// BeforeSave fill of orders.public_id (a UUID string after Create; two orders get different values)
	o1 := mustCreateOrder(t, ctx, app, "ORD-PUB-1", "pub1@example.com")
	o2 := mustCreateOrder(t, ctx, app, "ORD-PUB-2", "pub2@example.com")
	var pub1, pub2 string
	if err := db.QueryRow(rebind(`SELECT public_id FROM orders WHERE id=$1`), o1.Id).Scan(&pub1); err != nil {
		t.Fatalf("select public_id 1: %v", err)
	}
	if err := db.QueryRow(rebind(`SELECT public_id FROM orders WHERE id=$1`), o2.Id).Scan(&pub2); err != nil {
		t.Fatalf("select public_id 2: %v", err)
	}
	if pub1 == "" || pub2 == "" {
		t.Fatalf("public_id should be filled by BeforeSave, got %q %q", pub1, pub2)
	}
	if pub1 == pub2 {
		t.Fatalf("two orders got same public_id %q", pub1)
	}
	// basic UUID shape check (8-4-4-4-12)
	parts := strings.Split(pub1, "-")
	if len(parts) != 5 {
		t.Fatalf("public_id %q not UUID-shaped", pub1)
	}
}
