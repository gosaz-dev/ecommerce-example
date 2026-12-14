package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func scaffoldSimpleProject(t *testing.T) string {
	t.Helper()
	requireSaz(t)
	tmp := t.TempDir()
	mustRunSazCmd(t, tmp, scaffoldEnv(), "new", "shop", "--database", "sqlite", "--template", "simple", "--docker=false")
	return filepath.Join(tmp, "shop")
}

// covers: F-migrations-006
func TestMakeMigrationsFailsOnASTDiagnostic(t *testing.T) {
	shop := scaffoldSimpleProject(t)
	// Add a model whose field metadata the AST parser cannot express (un-evaluable helper call).
	bad := `package app

import "github.com/gosaz-dev/gosaz/schema"

func computeScore() int64 { return 1 }

type Bad struct { schema.BaseSchema }

func (Bad) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.Int64Field("score", schema.Default(computeScore())),
	}
}
func (Bad) Meta() schema.Meta { return schema.Meta{TableName: "bads"} }
func (Bad) Relations() []schema.Relation { return nil }
`
	if err := os.WriteFile(filepath.Join(shop, "app", "bad.go"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}

	migsBefore, _ := os.ReadDir(filepath.Join(shop, "migrations"))

	out, err := runSazCmd(t, shop, scaffoldEnv(), "makemigrations", "--auto", "add_bad", "--models", "./app", "--path", "./migrations")
	if err == nil {
		t.Fatalf("expected makemigrations to fail on AST diagnostic, got success:\n%s", out)
	}
	low := strings.ToLower(out)
	if !strings.Contains(low, "diagnostic") && !strings.Contains(low, "cannot") && !strings.Contains(low, "unsupported") && !strings.Contains(low, "parse") {
		t.Fatalf("expected diagnostic in output, got:\n%s", out)
	}

	migsAfter, _ := os.ReadDir(filepath.Join(shop, "migrations"))
	if len(migsAfter) != len(migsBefore) {
		names := make([]string, 0, len(migsAfter))
		for _, e := range migsAfter {
			names = append(names, e.Name())
		}
		t.Fatalf("makemigrations with diagnostic should not write migration file; before=%d after=%d files=%v\noutput:\n%s", len(migsBefore), len(migsAfter), names, out)
	}
}

// covers: F-migrations-032
func TestMakeMigrationsSQLiteUnsupportedAlterNoRebuild(t *testing.T) {
	requireSaz(t)
	dir := t.TempDir()
	models := filepath.Join(dir, "models")
	migs := filepath.Join(dir, "migrations")
	if err := os.MkdirAll(models, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(migs, 0o755); err != nil {
		t.Fatal(err)
	}
	modelV1 := `package models
import "github.com/gosaz-dev/gosaz/schema"
type Item struct { schema.BaseSchema }
func (Item) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name"),
	}
}
func (Item) Meta() schema.Meta { return schema.Meta{TableName:"items"} }
func (Item) Relations() []schema.Relation { return nil }
`
	if err := os.WriteFile(filepath.Join(models, "item.go"), []byte(modelV1), 0o644); err != nil {
		t.Fatal(err)
	}
	env := sqliteEnvFor(filepath.Join(dir, "db.sqlite"))
	out, err := runSazCmd(t, dir, env, "makemigrations", "--auto", "init", "--models", models, "--path", migs)
	if err != nil {
		t.Fatalf("initial makemigrations failed: %v\n%s", err, out)
	}

	// Change nullable column to NOT NULL (constraint change requiring table rebuild on SQLite).
	modelV2 := `package models
import "github.com/gosaz-dev/gosaz/schema"
type Item struct { schema.BaseSchema }
func (Item) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required()),
	}
}
func (Item) Meta() schema.Meta { return schema.Meta{TableName:"items"} }
func (Item) Relations() []schema.Relation { return nil }
`
	if err := os.WriteFile(filepath.Join(models, "item.go"), []byte(modelV2), 0o644); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadDir(migs)
	out, err = runSazCmd(t, dir, env, "makemigrations", "--auto", "change", "--models", models, "--path", migs)
	if err == nil {
		t.Fatalf("expected makemigrations to fail/refuse unsupported SQLite alter, got success:\n%s", out)
	}
	if !strings.Contains(out, "is not supported on SQLite without rebuilding the table") {
		t.Fatalf("expected SQLite rebuild-not-supported message, got:\n%s", out)
	}
	after, _ := os.ReadDir(migs)
	if len(after) != len(before) {
		names := []string{}
		for _, e := range after {
			names = append(names, e.Name())
		}
		t.Fatalf("makemigrations should not generate a rebuild migration file; before=%d after=%d files=%v\noutput:\n%s", len(before), len(after), names, out)
	}
}

// covers: F-migrations-033
func TestMakeMigrationsParsesHandWrittenSQLiteRebuild(t *testing.T) {
	requireSaz(t)
	dir := t.TempDir()
	models := filepath.Join(dir, "models")
	migs := filepath.Join(dir, "migrations")
	if err := os.MkdirAll(models, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(migs, 0o755); err != nil {
		t.Fatal(err)
	}
	modelV1 := `package models
import "github.com/gosaz-dev/gosaz/schema"
type Item struct { schema.BaseSchema }
func (Item) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name"),
	}
}
func (Item) Meta() schema.Meta { return schema.Meta{TableName:"items"} }
func (Item) Relations() []schema.Relation { return nil }
`
	if err := os.WriteFile(filepath.Join(models, "item.go"), []byte(modelV1), 0o644); err != nil {
		t.Fatal(err)
	}
	env := sqliteEnvFor(filepath.Join(dir, "db.sqlite"))
	out, err := runSazCmd(t, dir, env, "makemigrations", "--auto", "init", "--models", models, "--path", migs)
	if err != nil {
		t.Fatalf("initial makemigrations failed: %v\n%s", err, out)
	}

	// Model change: make name required. Then provide a hand-written SQLite rebuild
	// migration that matches the change (the path docs require).
	modelV2 := `package models
import "github.com/gosaz-dev/gosaz/schema"
type Item struct { schema.BaseSchema }
func (Item) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required()),
	}
}
func (Item) Meta() schema.Meta { return schema.Meta{TableName:"items"} }
func (Item) Relations() []schema.Relation { return nil }
`
	if err := os.WriteFile(filepath.Join(models, "item.go"), []byte(modelV2), 0o644); err != nil {
		t.Fatal(err)
	}
	rebuild := `CREATE TABLE "items__temp" (
    "id" INTEGER PRIMARY KEY AUTOINCREMENT,
    "name" TEXT NOT NULL
);
INSERT INTO "items__temp" ("id", "name") SELECT "id", "name" FROM "items";
DROP TABLE "items";
ALTER TABLE "items__temp" RENAME TO "items";
`
	if err := os.WriteFile(filepath.Join(migs, "000002_rebuild.sql"), []byte(rebuild), 0o644); err != nil {
		t.Fatal(err)
	}

	before, _ := os.ReadDir(migs)
	out, err = runSazCmd(t, dir, env, "makemigrations", "--auto", "check", "--models", models, "--path", migs)
	if err != nil {
		t.Fatalf("makemigrations --auto check failed: %v\n%s", err, out)
	}
	low := strings.ToLower(out)
	if !strings.Contains(low, "no changes") {
		t.Fatalf("expected 'no changes' after hand-written rebuild migration, got:\n%s", out)
	}
	after, _ := os.ReadDir(migs)
	if len(after) != len(before) {
		names := []string{}
		for _, e := range after {
			names = append(names, e.Name())
		}
		t.Fatalf("expected no new migration file; before=%d after=%d files=%v\noutput:\n%s", len(before), len(after), names, out)
	}
}
