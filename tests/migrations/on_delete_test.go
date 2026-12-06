package migrations_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	"github.com/gosaz-dev/gosaz/db/migrate/core"
	"github.com/gosaz-dev/gosaz/db/migrate/generate"
)

func renderSQLForModels(t *testing.T, driver core.Driver, src string) string {
	t.Helper()
	dir := t.TempDir()
	modelsDir := filepath.Join(dir, "models")
	migrationsDir := filepath.Join(dir, "migrations")
	if err := os.MkdirAll(modelsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(migrationsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modelsDir, "models.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	gen, err := generate.NewMigrationGeneratorForDriver(modelsDir, migrationsDir, driver)
	if err != nil {
		t.Fatalf("NewMigrationGeneratorForDriver: %v", err)
	}
	if err := gen.GenerateMigrations("init"); err != nil {
		t.Fatalf("GenerateMigrations: %v", err)
	}
	entries, err := os.ReadDir(migrationsDir)
	if err != nil {
		t.Fatal(err)
	}
	var sqlText string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".sql") {
			b, err := os.ReadFile(filepath.Join(migrationsDir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			sqlText += string(b)
		}
	}
	if sqlText == "" {
		t.Fatalf("no .sql migration generated in %s", migrationsDir)
	}
	return sqlText
}

func execStatements(t *testing.T, app *harness.App, sqlText string) {
	t.Helper()
	if app.DB.Driver != "postgres" {
		if _, err := app.DB.Exec(`PRAGMA foreign_keys = ON`); err != nil {
			t.Fatalf("enable foreign_keys: %v", err)
		}
	}
	// Execute whole generated SQL. The generator may emit PG dollar-quoted blocks,
	// so we do not split on semicolons.
	if _, err := app.DB.Exec(sqlText); err != nil {
		t.Fatalf("exec SQL failed: %v\nFULL:\n%s", err, sqlText)
	}
}

func coreDriver(app *harness.App) core.Driver {
	if app.DB.Driver == "postgres" {
		return core.DriverPostgreSQL
	}
	return core.DriverSQLite3
}

// covers: F-migrations-004
func TestOnDeleteSetDefaultGeneratedSQL(t *testing.T) {
	app := harness.New(t)
	driver := coreDriver(app)

	src := `package models

import "github.com/gosaz-dev/gosaz/schema"

type ParentSD struct { schema.BaseSchema }
func (ParentSD) Fields() []schema.Field {
	return []schema.Field{schema.Int64Field("id", schema.Primary(), schema.AutoIncrement())}
}
func (ParentSD) Meta() schema.Meta { return schema.Meta{TableName: "parents_sd"} }
func (ParentSD) Relations() []schema.Relation { return nil }

type ChildSD struct { schema.BaseSchema }
func (ChildSD) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("parent_id", schema.Required(), schema.Default(1)),
	}
}
func (ChildSD) Meta() schema.Meta { return schema.Meta{TableName: "children_sd"} }
func (ChildSD) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("parent_id", "ParentSD", schema.OnDelete(schema.CascadeSET_DEFAULT)),
	}
}
`
	sqlText := renderSQLForModels(t, driver, src)
	upper := strings.ToUpper(sqlText)
	if !strings.Contains(upper, "ON DELETE SET DEFAULT") {
		t.Fatalf("generated SQL missing ON DELETE SET DEFAULT:\n%s", sqlText)
	}

	execStatements(t, app, sqlText)

	// seed: default parent id=1 and another parent id=2
	ins := "INSERT INTO parents_sd (id) VALUES ($1)"
	if app.DB.Driver == "postgres" {
		ins = "INSERT INTO parents_sd (id) OVERRIDING SYSTEM VALUE VALUES ($1)"
	}
	if _, err := app.DB.Exec(app.DB.Rebind(ins), 1); err != nil {
		t.Fatalf("insert parent 1: %v", err)
	}
	if _, err := app.DB.Exec(app.DB.Rebind(ins), 2); err != nil {
		t.Fatalf("insert parent 2: %v", err)
	}
	insChild := "INSERT INTO children_sd (id, parent_id) VALUES ($1,$2)"
	if app.DB.Driver == "postgres" {
		insChild = "INSERT INTO children_sd (id, parent_id) OVERRIDING SYSTEM VALUE VALUES ($1,$2)"
	}
	if _, err := app.DB.Exec(app.DB.Rebind(insChild), 10, 2); err != nil {
		t.Fatalf("insert child: %v", err)
	}
	if _, err := app.DB.Exec(app.DB.Rebind("DELETE FROM parents_sd WHERE id=$1"), 2); err != nil {
		t.Fatalf("delete parent (SET DEFAULT): %v", err)
	}
	var got int64
	if err := app.DB.QueryRow(app.DB.Rebind("SELECT parent_id FROM children_sd WHERE id=$1"), 10).Scan(&got); err != nil {
		t.Fatalf("select child: %v", err)
	}
	if got != 1 {
		t.Fatalf("SET DEFAULT: parent_id=%d want 1", got)
	}
}

// covers: F-migrations-005
func TestOnDeleteDoNothingGeneratedSQL(t *testing.T) {
	app := harness.New(t)
	driver := coreDriver(app)

	src := `package models

import "github.com/gosaz-dev/gosaz/schema"

type ParentDN struct { schema.BaseSchema }
func (ParentDN) Fields() []schema.Field {
	return []schema.Field{schema.Int64Field("id", schema.Primary(), schema.AutoIncrement())}
}
func (ParentDN) Meta() schema.Meta { return schema.Meta{TableName: "parents_dn"} }
func (ParentDN) Relations() []schema.Relation { return nil }

type ChildDN struct { schema.BaseSchema }
func (ChildDN) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("parent_id", schema.Required()),
	}
}
func (ChildDN) Meta() schema.Meta { return schema.Meta{TableName: "children_dn"} }
func (ChildDN) Relations() []schema.Relation {
	return []schema.Relation{
		schema.ForeignKeyField("parent_id", "ParentDN", schema.OnDelete(schema.CascadeDO_NOTHING)),
	}
}
`
	sqlText := renderSQLForModels(t, driver, src)
	upper := strings.ToUpper(sqlText)
	// The generator emits NO ACTION for DO NOTHING (SQL standard spelling).
	if !strings.Contains(upper, "ON DELETE NO ACTION") {
		t.Fatalf("generated SQL missing ON DELETE NO ACTION:\n%s", sqlText)
	}

	execStatements(t, app, sqlText)

	ins := "INSERT INTO parents_dn (id) VALUES ($1)"
	if app.DB.Driver == "postgres" {
		ins = "INSERT INTO parents_dn (id) OVERRIDING SYSTEM VALUE VALUES ($1)"
	}
	if _, err := app.DB.Exec(app.DB.Rebind(ins), 1); err != nil {
		t.Fatalf("insert parent 1: %v", err)
	}
	if _, err := app.DB.Exec(app.DB.Rebind(ins), 2); err != nil {
		t.Fatalf("insert parent 2: %v", err)
	}
	insChild := "INSERT INTO children_dn (id, parent_id) VALUES ($1,$2)"
	if app.DB.Driver == "postgres" {
		insChild = "INSERT INTO children_dn (id, parent_id) OVERRIDING SYSTEM VALUE VALUES ($1,$2)"
	}
	if _, err := app.DB.Exec(app.DB.Rebind(insChild), 20, 2); err != nil {
		t.Fatalf("insert child: %v", err)
	}

	// Deleting an unreferenced parent succeeds (no automatic action taken).
	if _, err := app.DB.Exec(app.DB.Rebind("DELETE FROM parents_dn WHERE id=$1"), 1); err != nil {
		t.Fatalf("delete unreferenced parent should succeed: %v", err)
	}

	// Deleting a referenced parent: no automatic action on the child row, but the
	// database enforces the FK. On PostgreSQL NO ACTION is checked at statement end
	// (and may be deferred to commit when the constraint is deferred); on SQLite it
	// is checked when the statement runs. Either way the delete must fail while the
	// child still references the parent, and the child row must remain unchanged.
	err := func() error {
		if app.DB.Driver == "postgres" {
			tx, err := app.DB.Begin()
			if err != nil {
				return err
			}
			if _, err := tx.Exec(app.DB.Rebind("DELETE FROM parents_dn WHERE id=$1"), 2); err != nil {
				_ = tx.Rollback()
				return err
			}
			return tx.Commit()
		}
		_, err := app.DB.Exec(app.DB.Rebind("DELETE FROM parents_dn WHERE id=$1"), 2)
		return err
	}()
	if err == nil {
		t.Fatalf("delete of referenced parent should fail (NO ACTION / DO NOTHING); no automatic action must occur")
	}

	var got int64
	if err := app.DB.QueryRow(app.DB.Rebind("SELECT parent_id FROM children_dn WHERE id=$1"), 20).Scan(&got); err != nil {
		t.Fatalf("select child: %v", err)
	}
	if got != 2 {
		t.Fatalf("DO NOTHING: child parent_id changed to %d, want 2 (unchanged)", got)
	}
}
