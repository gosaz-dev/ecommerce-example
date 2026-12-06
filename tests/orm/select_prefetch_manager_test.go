package orm

import (
	"context"
	"testing"
	"time"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	gosazdb "github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/orm"
	"github.com/gosaz-dev/gosaz/schema"
)

// --- models for SelectRelated / PrefetchRelated / custom manager ---

type SRCategory struct {
	schema.BaseSchema
	ID   int64  `db:"id"`
	Name string `db:"name"`
}

func (SRCategory) Meta() schema.Meta { return schema.Meta{TableName: "sr_categories"} }
func (SRCategory) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required()),
	}
}
func (SRCategory) Relations() []schema.Relation { return nil }
func (SRCategory) Hooks() *schema.ModelHooks    { return nil }

type SRProduct struct {
	schema.BaseSchema
	ID         int64       `db:"id"`
	Name       string      `db:"name"`
	CategoryID int64       `db:"category_id"`
	Category   *SRCategory `db:"category"`
	CreatedAt  time.Time   `db:"created_at"`
}

func (SRProduct) Meta() schema.Meta { return schema.Meta{TableName: "sr_products"} }
func (SRProduct) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required()),
		schema.Int64Field("category_id", schema.Required()),
		schema.DateTimeField("created_at", schema.Optional()),
	}
}
func (SRProduct) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("Category", "SRCategory", schema.OnDelete(schema.CascadeCASCADE)),
	}
}
func (SRProduct) Hooks() *schema.ModelHooks { return nil }

type SRTag struct {
	schema.BaseSchema
	ID   int64  `db:"id"`
	Name string `db:"name"`
}

func (SRTag) Meta() schema.Meta { return schema.Meta{TableName: "sr_tags"} }
func (SRTag) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required()),
	}
}
func (SRTag) Relations() []schema.Relation { return nil }
func (SRTag) Hooks() *schema.ModelHooks    { return nil }

type SRArticle struct {
	schema.BaseSchema
	ID    int64   `db:"id"`
	Title string  `db:"title"`
	Tags  []SRTag `db:"tags"`
}

func (SRArticle) Meta() schema.Meta { return schema.Meta{TableName: "sr_articles"} }
func (SRArticle) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("title", schema.Required()),
	}
}
func (SRArticle) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ManyToManyField("Tags", "SRTag", schema.Through("sr_article_tags")),
	}
}
func (SRArticle) Hooks() *schema.ModelHooks { return nil }

func setupSRSchema(t *testing.T, db *gosazdb.DB) {
	t.Helper()
	ctx := context.Background()
	stmts := []string{
		`DROP TABLE IF EXISTS sr_article_tags`,
		`DROP TABLE IF EXISTS sr_articles`,
		`DROP TABLE IF EXISTS sr_tags`,
		`DROP TABLE IF EXISTS sr_products`,
		`DROP TABLE IF EXISTS sr_categories`,
	}
	if db.Driver == "postgres" {
		stmts = append(stmts,
			`CREATE TABLE sr_categories (id BIGSERIAL PRIMARY KEY, name TEXT NOT NULL)`,
			`CREATE TABLE sr_products (id BIGSERIAL PRIMARY KEY, name TEXT NOT NULL, category_id BIGINT NOT NULL REFERENCES sr_categories(id), created_at TIMESTAMPTZ NULL)`,
			`CREATE TABLE sr_tags (id BIGSERIAL PRIMARY KEY, name TEXT NOT NULL)`,
			`CREATE TABLE sr_articles (id BIGSERIAL PRIMARY KEY, title TEXT NOT NULL)`,
			`CREATE TABLE sr_article_tags (sr_article_id BIGINT NOT NULL, sr_tag_id BIGINT NOT NULL, PRIMARY KEY(sr_article_id, sr_tag_id))`,
		)
	} else {
		stmts = append(stmts,
			`CREATE TABLE sr_categories (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL)`,
			`CREATE TABLE sr_products (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, category_id INTEGER NOT NULL REFERENCES sr_categories(id), created_at TIMESTAMP NULL)`,
			`CREATE TABLE sr_tags (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL)`,
			`CREATE TABLE sr_articles (id INTEGER PRIMARY KEY AUTOINCREMENT, title TEXT NOT NULL)`,
			`CREATE TABLE sr_article_tags (sr_article_id INTEGER NOT NULL, sr_tag_id INTEGER NOT NULL, PRIMARY KEY(sr_article_id, sr_tag_id))`,
		)
	}
	for _, s := range stmts {
		if _, err := db.ExecContext(ctx, s); err != nil {
			t.Fatalf("setupSRSchema: %v (%s)", err, s)
		}
	}
}

// covers: F-orm-019
func TestManagerSelectRelated_EagerLoadsSingleValuedRelation(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()
	setupSRSchema(t, app.DB)

	catMgr, err := orm.NewManagerWithDB[SRCategory]("sr_categories", app.DB)
	if err != nil {
		t.Fatalf("cat mgr: %v", err)
	}
	prodMgr, err := orm.NewManagerWithDB[SRProduct]("sr_products", app.DB)
	if err != nil {
		t.Fatalf("prod mgr: %v", err)
	}
	// ensure schemas registered for relation resolution
	if _, err := orm.GetModelSchema[SRCategory](); err != nil {
		t.Fatalf("GetModelSchema SRCategory: %v", err)
	}
	if _, err := orm.GetModelSchema[SRProduct](); err != nil {
		t.Fatalf("GetModelSchema SRProduct: %v", err)
	}

	cat := &SRCategory{Name: "Electronics"}
	if err := catMgr.Create(ctx, cat); err != nil {
		t.Fatalf("create category: %v", err)
	}
	prod := &SRProduct{Name: "Phone", CategoryID: cat.ID, CreatedAt: time.Now().UTC()}
	if err := prodMgr.Create(ctx, prod); err != nil {
		t.Fatalf("create product: %v", err)
	}

	// Manager.SelectRelated (not QuerySet.SelectRelated) must return eager-loaded relation.
	products, err := prodMgr.SelectRelated("Category").All(ctx)
	if err != nil {
		t.Fatalf("Manager.SelectRelated.All: %v", err)
	}
	if len(products) != 1 {
		t.Fatalf("expected 1 product, got %d", len(products))
	}
	if products[0].Category == nil {
		t.Fatalf("expected Category to be populated by Manager.SelectRelated")
	}
	if products[0].Category.ID != cat.ID || products[0].Category.Name != "Electronics" {
		t.Fatalf("populated category mismatch: %+v", products[0].Category)
	}
	if products[0].CategoryID != cat.ID {
		t.Fatalf("fk not preserved: got %d want %d", products[0].CategoryID, cat.ID)
	}
}

// covers: F-orm-038
func TestQuerySetPrefetchRelated_ManyToManyStitchesInMemory(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()
	setupSRSchema(t, app.DB)

	tagMgr, err := orm.NewManagerWithDB[SRTag]("sr_tags", app.DB)
	if err != nil {
		t.Fatalf("tag mgr: %v", err)
	}
	artMgr, err := orm.NewManagerWithDB[SRArticle]("sr_articles", app.DB)
	if err != nil {
		t.Fatalf("article mgr: %v", err)
	}
	if _, err := orm.GetModelSchema[SRTag](); err != nil {
		t.Fatalf("GetModelSchema SRTag: %v", err)
	}
	if _, err := orm.GetModelSchema[SRArticle](); err != nil {
		t.Fatalf("GetModelSchema SRArticle: %v", err)
	}

	t1 := &SRTag{Name: "go"}
	t2 := &SRTag{Name: "orm"}
	if err := tagMgr.Create(ctx, t1); err != nil {
		t.Fatalf("create tag1: %v", err)
	}
	if err := tagMgr.Create(ctx, t2); err != nil {
		t.Fatalf("create tag2: %v", err)
	}
	art := &SRArticle{Title: "prefetch"}
	if err := artMgr.Create(ctx, art); err != nil {
		t.Fatalf("create article: %v", err)
	}
	// link tags via through table
	if _, err := app.DB.ExecContext(ctx, app.DB.Rebind("INSERT INTO sr_article_tags (sr_article_id, sr_tag_id) VALUES ($1,$2), ($1,$3)"), art.ID, t1.ID, t2.ID); err != nil {
		t.Fatalf("insert through rows: %v", err)
	}

	got, err := artMgr.QuerySet().PrefetchRelated("Tags").All(ctx)
	if err != nil {
		t.Fatalf("PrefetchRelated.All: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 article, got %d", len(got))
	}
	if len(got[0].Tags) != 2 {
		t.Fatalf("expected 2 prefetched tags, got %d (%+v)", len(got[0].Tags), got[0].Tags)
	}
	names := map[string]bool{}
	for _, tg := range got[0].Tags {
		names[tg.Name] = true
	}
	if !names["go"] || !names["orm"] {
		t.Fatalf("prefetched tag names=%v", names)
	}
}

// --- custom manager embedding ---

type SRCategoryManager struct {
	*orm.Manager[SRCategory]
}

func NewSRCategoryManager(db *gosazdb.DB) (*SRCategoryManager, error) {
	base, err := orm.NewManagerWithDB[SRCategory]("sr_categories", db)
	if err != nil {
		return nil, err
	}
	return &SRCategoryManager{Manager: base}, nil
}

func (m *SRCategoryManager) ByName(ctx context.Context, name string) (*SRCategory, error) {
	return m.QuerySet().Filter(orm.NewField[string]("name", "sr_categories").Eq(name)).Get(ctx)
}

// covers: F-orm-022
func TestCustomManagerEmbedding_ExposesCustomAndBuiltinMethods(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()
	setupSRSchema(t, app.DB)

	mgr, err := NewSRCategoryManager(app.DB)
	if err != nil {
		t.Fatalf("NewSRCategoryManager: %v", err)
	}
	// built-in method from embedded *orm.Manager[T]
	c := &SRCategory{Name: "Books"}
	if err := mgr.Create(ctx, c); err != nil {
		t.Fatalf("embedded Create: %v", err)
	}
	if c.ID == 0 {
		t.Fatalf("expected ID from embedded Create")
	}
	// custom domain method
	got, err := mgr.ByName(ctx, "Books")
	if err != nil {
		t.Fatalf("custom ByName: %v", err)
	}
	if got.ID != c.ID || got.Name != "Books" {
		t.Fatalf("ByName result mismatch: %+v", got)
	}
	// another built-in method works too
	all, err := mgr.All(ctx)
	if err != nil {
		t.Fatalf("embedded All: %v", err)
	}
	if len(all) != 1 || all[0].Name != "Books" {
		t.Fatalf("embedded All mismatch: %+v", all)
	}
}
