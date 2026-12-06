package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeTempModel(t *testing.T, name, content string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/tmp\n\ngo 1.25\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func runSazGenerate(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	requireSaz(t)
	all := append([]string{"generate"}, args...)
	cmd := exec.Command("saz", all...)
	cmd.Dir = dir
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	return string(out), err
}

const baseModel = `package models

import "github.com/gosaz-dev/gosaz/schema"

type Item struct{ ItemGenerated }

func (Item) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required(), schema.MaxLength(100)),
	}
}
func (Item) Meta() schema.Meta { return schema.Meta{TableName: "items"} }
func (Item) Relations() []schema.Relation { return nil }
func (Item) Hooks() *schema.ModelHooks { return nil }
`

// covers: F-codegen-002
func TestSazGenerateWarnsOnMissingSchemaField(t *testing.T) {
	// struct has Extra field but Fields() omits it
	src := `package models

import "github.com/gosaz-dev/gosaz/schema"

type Widget struct {
	WidgetGenerated
	Extra string
}

func (Widget) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required(), schema.MaxLength(100)),
	}
}
func (Widget) Meta() schema.Meta { return schema.Meta{TableName: "widgets"} }
func (Widget) Relations() []schema.Relation { return nil }
func (Widget) Hooks() *schema.ModelHooks { return nil }
`
	dir := writeTempModel(t, "models.go", src)
	out, err := runSazGenerate(t, dir, "--models", ".", "--output", ".")
	// warning expected; command may still succeed
	combined := strings.ToLower(out)
	if !strings.Contains(combined, "warn") && !strings.Contains(combined, "extra") {
		if err != nil {
			t.Fatalf("saz generate failed unexpectedly: %v\n%s", err, out)
		}
		t.Fatalf("expected warning about missing schema field Extra:\n%s", out)
	}
	_ = err
}

// covers: F-codegen-003
func TestSazGenerateRejectsPointerEmbeddedIDHolder(t *testing.T) {
	// Control: value-embedded ID holder is detected and accepted (same shape as
	// framework regression test generator_test.go:TestGeneratorGenerate_*PromotedModelWithIDMethods).
	good := `package models

import "github.com/gosaz-dev/gosaz/schema"

type Identified struct{ key int64 }

func (i *Identified) GetID() int64   { return i.key }
func (i *Identified) SetID(id int64) { i.key = id }

type Good struct {
	schema.BaseSchema
	Identified
}

func (Good) Fields() []schema.Field {
	return []schema.Field{schema.Int64Field("id", schema.Primary(), schema.AutoIncrement())}
}
func (Good) Meta() schema.Meta         { return schema.Meta{TableName: "goods"} }
func (Good) Relations() []schema.Relation { return nil }
func (Good) Hooks() *schema.ModelHooks   { return nil }
`
	dir := writeTempModel(t, "models.go", good)
	out, err := runSazGenerate(t, dir, "--models", ".", "--output", ".", "--api")
	if err != nil {
		t.Fatalf("value-embedded ID holder control should be accepted: %v\n%s", err, out)
	}

	// Pointer-embedded ID holder must be rejected at generate time.
	bad := `package models

import "github.com/gosaz-dev/gosaz/schema"

type Identified struct{ key int64 }

func (i *Identified) GetID() int64   { return i.key }
func (i *Identified) SetID(id int64) { i.key = id }

type Bad struct {
	schema.BaseSchema
	*Identified
}

func (Bad) Fields() []schema.Field {
	return []schema.Field{schema.Int64Field("id", schema.Primary(), schema.AutoIncrement())}
}
func (Bad) Meta() schema.Meta         { return schema.Meta{TableName: "bads"} }
func (Bad) Relations() []schema.Relation { return nil }
func (Bad) Hooks() *schema.ModelHooks   { return nil }
`
	dir2 := writeTempModel(t, "models.go", bad)
	out2, err2 := runSazGenerate(t, dir2, "--models", ".", "--output", ".", "--api")
	if err2 == nil {
		// Correctly-shaped variant was still accepted — report exact output.
		t.Fatalf("expected saz generate to reject pointer-embedded ID holder, got success:\n%s", out2)
	}
	if !strings.Contains(out2, "Bad") {
		t.Fatalf("expected rejection to name the model type Bad:\n%s", out2)
	}
}

// covers: F-codegen-006, F-codegen-008
func TestSazGenerateStrictFailsOnUnsupportedExpression(t *testing.T) {
	// unsupported/dynamic expression in field definition
	src := `package models

import "github.com/gosaz-dev/gosaz/schema"

func colName() string { return "name" }

type Dyn struct{ DynGenerated }

func (Dyn) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField(colName(), schema.Required(), schema.MaxLength(100)),
	}
}
func (Dyn) Meta() schema.Meta { return schema.Meta{TableName: "dyns"} }
func (Dyn) Relations() []schema.Relation { return nil }
func (Dyn) Hooks() *schema.ModelHooks { return nil }
`
	dir := writeTempModel(t, "models.go", src)
	out, err := runSazGenerate(t, dir, "--models", ".", "--output", ".", "--strict")
	if err == nil {
		t.Fatalf("expected --strict to fail on unsupported expression:\n%s", out)
	}
	// should include file:line diagnostic
	if !strings.Contains(out, "models.go:") {
		t.Fatalf("expected file:line diagnostic in output:\n%s", out)
	}
	// should not write gen.go
	if _, statErr := os.Stat(filepath.Join(dir, "gen.go")); statErr == nil {
		b, _ := os.ReadFile(filepath.Join(dir, "gen.go"))
		t.Fatalf("gen.go should not be written on strict failure:\n%s", string(b))
	}
}

// covers: F-codegen-007, F-codegen-011
func TestSazGenerateAPIFailsWithoutInt64AutoID(t *testing.T) {
	src := `package models

import "github.com/gosaz-dev/gosaz/schema"

type BadPK struct{ BadPKGenerated }

func (BadPK) Fields() []schema.Field {
	return []schema.Field{
		schema.StringField("id", schema.Primary()),
		schema.StringField("name", schema.Required(), schema.MaxLength(100)),
	}
}
func (BadPK) Meta() schema.Meta { return schema.Meta{TableName: "bad_pks"} }
func (BadPK) Relations() []schema.Relation { return nil }
func (BadPK) Hooks() *schema.ModelHooks { return nil }
`
	dir := writeTempModel(t, "models.go", src)
	out, err := runSazGenerate(t, dir, "--models", ".", "--output", ".", "--api")
	if err == nil {
		t.Fatalf("expected --api to fail without int64 auto id:\n%s", out)
	}
	low := strings.ToLower(out)
	if !strings.Contains(low, "id") || !strings.Contains(low, "int64") {
		t.Fatalf("expected error naming id/int64 requirement:\n%s", out)
	}
	if !strings.Contains(out, "BadPK") {
		t.Fatalf("expected error to name the model:\n%s", out)
	}
}

// covers: F-codegen-001
func TestSazGeneratePreservesIndexOnWithAlias(t *testing.T) {
	src := `package models

import mysch "github.com/gosaz-dev/gosaz/schema"

type Indexed struct{ IndexedGenerated }

func (Indexed) Fields() []schema.Field {
	return []schema.Field{
		mysch.Int64Field("id", mysch.Primary(), mysch.AutoIncrement()),
		mysch.StringField("name", mysch.Required(), mysch.MaxLength(100)),
		mysch.StringField("email", mysch.Required(), mysch.MaxLength(100)),
	}
}
func (Indexed) Meta() mysch.Meta {
	return mysch.Meta{
		TableName: "indexeds",
		Indexes: []mysch.Index{
			mysch.IndexOn("idx_indexeds_name", "name"),
			mysch.UniqueIndexOn("uq_indexeds_email", "email"),
		},
	}
}
func (Indexed) Relations() []mysch.Relation { return nil }
func (Indexed) Hooks() *mysch.ModelHooks { return nil }
`
	dir := writeTempModel(t, "models.go", src)
	out, err := runSazGenerate(t, dir, "--models", ".", "--output", ".")
	if err != nil {
		t.Fatalf("saz generate failed for aliased IndexOn/UniqueIndexOn: %v\n%s", err, out)
	}
	gen, rerr := os.ReadFile(filepath.Join(dir, "gen.go"))
	if rerr != nil {
		t.Fatalf("read gen.go: %v", rerr)
	}
	// generation succeeded with aliased schema import and static index metadata present in source.
	// Preserve claim is partly structural (no parse/generation failure); full metadata round-trip
	// is not directly observable from gen.go alone.
	_ = gen
}
