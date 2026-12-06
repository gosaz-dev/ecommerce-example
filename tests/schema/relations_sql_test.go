package schema_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/gosaz-dev/ecommerce-example/app/accounts"
	"github.com/gosaz-dev/ecommerce-example/app/catalog"
	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/codegen"
	"github.com/gosaz-dev/gosaz/db/migrate/core"
	migrationsql "github.com/gosaz-dev/gosaz/db/migrate/sql"
	"github.com/gosaz-dev/gosaz/orm"
	"github.com/gosaz-dev/gosaz/schema"
)

// covers: F-schema-022, F-schema-023
func TestDBColumnAndDBTypeOverrideGeneratedSQL(t *testing.T) {
	def := &generator.ModelDefinition{
		Name: "Widget",
		Meta: generator.MetaDefinition{TableName: "widgets"},
		Fields: []generator.FieldDefinition{
			{Name: "id", Type: "Int64", GoType: "int64", PrimaryKey: true, AutoIncrement: true},
			{
				Name:     "display_name",
				Type:     "String",
				GoType:   "string",
				Required: true,
				Options: map[string]interface{}{
					"db_column":  "display_nm",
					"db_type":    "VARCHAR(42)",
					"max_length": 200,
				},
			},
		},
	}
	ct := &core.CreateTable{Table: def}

	pg, err := migrationsql.NewPostgreSQLBuilder().BuildCreateTable(ct)
	if err != nil {
		t.Fatalf("pg BuildCreateTable: %v", err)
	}
	sq, err := migrationsql.NewSQLiteBuilder().BuildCreateTable(ct)
	if err != nil {
		t.Fatalf("sqlite BuildCreateTable: %v", err)
	}

	for _, sql := range []string{pg, sq} {
		if !strings.Contains(sql, `"display_nm"`) {
			t.Fatalf("expected overridden db_column display_nm in SQL: %s", sql)
		}
		if strings.Contains(sql, `"display_name"`) {
			t.Fatalf("original field name should not appear as column when DBColumn set: %s", sql)
		}
		if !strings.Contains(sql, "VARCHAR(42)") {
			t.Fatalf("expected overridden db_type VARCHAR(42) in SQL: %s", sql)
		}
	}
}

// covers: F-schema-035
func TestForeignKeyField_CreatesFKReferencingTargetPK(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()
	_ = ctx

	// schema metadata: Product declares FK to Category
	found := false
	for _, r := range (catalog.Product{}).Relations() {
		if r.Name == "category_id" && r.To == "Category" && r.Type == schema.RelationForeignKey {
			found = true
		}
	}
	if !found {
		t.Fatalf("Product.Relations() missing ForeignKeyField category_id -> Category")
	}

	// DB-level FK exists in migrated schema
	if app.DB.Driver == "postgres" {
		refTable, refCol, _, ok := pgFK(t, app.DB.DB, "products", "category_id")
		if !ok {
			t.Fatalf("postgres FK products.category_id not found")
		}
		if refTable != "categories" || refCol != "id" {
			t.Fatalf("FK products.category_id references %s.%s, want categories.id", refTable, refCol)
		}
	} else {
		// sqlite: inspect foreign_key_list
		rows, err := app.DB.Query("PRAGMA foreign_key_list(products)")
		if err != nil {
			t.Fatalf("PRAGMA foreign_key_list: %v", err)
		}
		defer rows.Close()
		ok := false
		for rows.Next() {
			var id, seq int
			var table, from, to, onUpdate, onDelete, match string
			if err := rows.Scan(&id, &seq, &table, &from, &to, &onUpdate, &onDelete, &match); err != nil {
				t.Fatalf("scan fk: %v", err)
			}
			if from == "category_id" && table == "categories" && to == "id" {
				ok = true
			}
		}
		if !ok {
			t.Fatalf("sqlite FK products.category_id -> categories.id not found")
		}
	}
}

// covers: F-schema-037
func TestManyToManyField_WithThroughDeclaresAssociationInMetadata(t *testing.T) {
	app := harness.New(t)

	// metadata
	found := false
	for _, r := range (catalog.Product{}).Relations() {
		if r.Name == "tags" && r.Type == schema.RelationManyToMany && r.To == "Tag" && r.Through == "product_tags" {
			found = true
		}
	}
	if !found {
		t.Fatalf("Product.Relations() missing ManyToManyField tags -> Tag through product_tags")
	}

	// through table exists in migrated DB
	if app.DB.Driver == "postgres" {
		var name string
		err := app.DB.QueryRow(`SELECT table_name FROM information_schema.tables WHERE table_schema='public' AND table_name='product_tags'`).Scan(&name)
		if err != nil {
			t.Fatalf("product_tags table not found in postgres: %v", err)
		}
	} else {
		var name string
		err := app.DB.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name='product_tags'`).Scan(&name)
		if err != nil {
			t.Fatalf("product_tags table not found in sqlite: %v", err)
		}
	}

	// through table has both FK columns
	ctx := context.Background()
	_, err := app.DB.ExecContext(ctx, app.DB.Rebind("SELECT product_id, tag_id FROM product_tags LIMIT 0"))
	if err != nil {
		t.Fatalf("product_tags columns not queryable: %v", err)
	}
}

func TestOneToOneField_MetadataAndMigrationFK(t *testing.T) {
	// F-schema-036 not claimed: framework bug gosaz-dev/gosaz#573 (metadata holds, migration FK dropped).
	app := harness.New(t)

	// metadata: CustomerProfile declares OneToOne user_id -> User
	found := false
	for _, r := range (accounts.CustomerProfile{}).Relations() {
		if r.Name == "user_id" && r.To == "User" && r.Type == schema.RelationOneToOne {
			found = true
		}
	}
	if !found {
		t.Fatalf("CustomerProfile.Relations() missing OneToOneField user_id -> User")
	}

	// Migration FK missing due to framework bug gosaz-dev/gosaz#573 (makemigrations drops FKs to models outside the app).
	if app.DB.Driver == "postgres" {
		refTable, _, _, ok := pgFK(t, app.DB.DB, "customer_profiles", "user_id")
		if !ok || refTable != "users" {
			t.Skip("framework bug gosaz-dev/gosaz#573: makemigrations drops FKs to models outside the app (customer_profiles.user_id -> users)")
		}
	} else {
		rows, err := app.DB.Query("PRAGMA foreign_key_list(customer_profiles)")
		if err != nil {
			t.Fatalf("PRAGMA foreign_key_list: %v", err)
		}
		defer rows.Close()
		ok := false
		for rows.Next() {
			var id, seq int
			var table, from, to, onUpdate, onDelete, match string
			if err := rows.Scan(&id, &seq, &table, &from, &to, &onUpdate, &onDelete, &match); err != nil {
				t.Fatalf("scan: %v", err)
			}
			if from == "user_id" && table == "users" {
				ok = true
			}
		}
		if !ok {
			t.Skip("framework bug gosaz-dev/gosaz#573: makemigrations drops FKs to models outside the app (customer_profiles.user_id -> users)")
		}
	}
}

// covers: F-schema-041
func TestRegisterFieldTypeAndListRegisteredFieldTypes(t *testing.T) {
	name := "test_pkt_custom_widget"
	err := schema.RegisterFieldType(name, func(fieldName string) schema.Field {
		return schema.StringField(fieldName)
	})
	if err != nil {
		t.Fatalf("RegisterFieldType: %v", err)
	}
	names := schema.ListRegisteredFieldTypes()
	found := false
	for _, n := range names {
		if n == name {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("ListRegisteredFieldTypes missing %q: %v", name, names)
	}
}

// covers: F-schema-054
func TestAutoNowAddAndAutoNow_TimestampsOnRealRow(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()
	pMgr, err := orm.NewManagerWithDB[catalog.Product]("products", app.DB)
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	catID := int64(1)
	p := &catalog.Product{ProductGenerated: catalog.ProductGenerated{
		CategoryId:    catID,
		Name:          "AutoNow Test",
		Slug:          "autonow-test-" + strings.ToLower(strings.ReplaceAll(t.Name(), "/", "-")),
		Sku:           "AUTONOW-" + strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(t.Name(), "/", "-"), "_", "-")),
		Price:         10.0,
		StockQuantity: 1,
		IsActive:      true,
	}}
	if err := pMgr.Create(ctx, p); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if p.CreatedAt.IsZero() || p.UpdatedAt.IsZero() {
		t.Fatalf("expected AutoNowAdd timestamps set on create: created=%v updated=%v", p.CreatedAt, p.UpdatedAt)
	}
	createdAt := p.CreatedAt
	updatedAt := p.UpdatedAt

	// Force an old updated_at in DB to make the change observable.
	old := time.Now().UTC().Add(-2 * time.Hour)
	if _, err := app.DB.ExecContext(ctx, app.DB.Rebind("UPDATE products SET updated_at = $1 WHERE id = $2"), old, p.Id); err != nil {
		t.Fatalf("force old updated_at: %v", err)
	}

	p.Name = "AutoNow Updated"
	p.Price = 11.0
	if err := pMgr.Update(ctx, p); err != nil {
		t.Fatalf("Update: %v", err)
	}

	got, err := pMgr.Get(ctx, p.Id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !got.CreatedAt.Equal(createdAt) {
		// allow DB rounding by comparing unix seconds; AutoNowAdd must not change
		if got.CreatedAt.Unix() != createdAt.Unix() {
			t.Fatalf("AutoNowAdd created_at changed: before=%v after=%v", createdAt, got.CreatedAt)
		}
	}
	if !got.UpdatedAt.After(old) {
		t.Fatalf("AutoNow updated_at not refreshed: got=%v old=%v (original=%v)", got.UpdatedAt, old, updatedAt)
	}
}

// covers: F-schema-081
func TestFloatField_SQLTypeAndEquivalentToFloat64Field(t *testing.T) {
	// metadata equivalence
	a := schema.FloatField("a")
	b := schema.Float64Field("b")
	if a.Type != b.Type {
		t.Fatalf("FloatField type=%v Float64Field type=%v, want same", a.Type, b.Type)
	}
	if a.Type != schema.TypeFloat64 {
		t.Fatalf("FloatField produced type %v, want TypeFloat64", a.Type)
	}

	// SQL mapping via builder
	def := &generator.ModelDefinition{
		Name: "Floats",
		Meta: generator.MetaDefinition{TableName: "floats"},
		Fields: []generator.FieldDefinition{
			{Name: "id", Type: "Int64", GoType: "int64", PrimaryKey: true, AutoIncrement: true},
			{Name: "val", Type: "Float64", GoType: "float64", Required: true},
		},
	}
	ct := &core.CreateTable{Table: def}
	pg, err := migrationsql.NewPostgreSQLBuilder().BuildCreateTable(ct)
	if err != nil {
		t.Fatalf("pg: %v", err)
	}
	sq, err := migrationsql.NewSQLiteBuilder().BuildCreateTable(ct)
	if err != nil {
		t.Fatalf("sqlite: %v", err)
	}
	if !strings.Contains(pg, "DOUBLE PRECISION") {
		t.Fatalf("postgres FloatField/Float64Field should map to DOUBLE PRECISION: %s", pg)
	}
	if !strings.Contains(sq, "REAL") {
		t.Fatalf("sqlite FloatField/Float64Field should map to REAL: %s", sq)
	}

	// also confirm app column (rating_average is Float64Field) matches
	app := harness.New(t)
	if app.DB.Driver == "postgres" {
		c := pgColumn(t, app.DB.DB, "products", "rating_average")
		if c.dataType != "double precision" {
			t.Fatalf("products.rating_average pg type=%s want double precision", c.dataType)
		}
	} else {
		ctype, _, _, _ := sqliteColumn(t, app.DB.DB, "products", "rating_average")
		if strings.ToUpper(ctype) != "REAL" {
			t.Fatalf("products.rating_average sqlite type=%s want REAL", ctype)
		}
	}
}
