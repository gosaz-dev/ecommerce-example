package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// covers: F-codegen-012
func TestSazGenerateRollsBackOnFailure(t *testing.T) {
	requireSaz(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/tmp\n\ngo 1.25\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	model1 := `package models

import "github.com/gosaz-dev/gosaz/schema"

type Item struct {
	schema.BaseSchema
	ID int64
}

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
	if err := os.WriteFile(filepath.Join(dir, "models.go"), []byte(model1), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := runSazCmd(t, dir, os.Environ(), "generate", "--models", ".", "--output", ".", "--api")
	if err != nil {
		t.Fatalf("baseline saz generate --api failed: %v\n%s", err, out)
	}
	genBefore, err := os.ReadFile(filepath.Join(dir, "gen.go"))
	if err != nil {
		t.Fatalf("read baseline gen.go: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "api_gen.go")); err != nil {
		t.Fatalf("baseline api_gen.go missing: %v", err)
	}

	// Change the model so a successful regenerate would write different content.
	model2 := strings.Replace(model1, `schema.StringField("name", schema.Required(), schema.MaxLength(100)),`, `schema.StringField("name", schema.Required(), schema.MaxLength(100)),
		schema.StringField("color", schema.Optional()),`, 1)
	if model2 == model1 {
		t.Fatal("model mutation did not apply")
	}
	if err := os.WriteFile(filepath.Join(dir, "models.go"), []byte(model2), 0o644); err != nil {
		t.Fatal(err)
	}

	// Make api_gen.go un-replaceable: remove it and create a directory with that name.
	if err := os.Remove(filepath.Join(dir, "api_gen.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "api_gen.go"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "api_gen.go", "keep.txt"), []byte("blocker"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err = runSazCmd(t, dir, os.Environ(), "generate", "--models", ".", "--output", ".", "--api")
	if err == nil {
		t.Fatalf("expected saz generate to fail when api_gen.go target is un-replaceable, got success:\n%s", out)
	}
	if !strings.Contains(out, "api_gen.go") {
		t.Fatalf("expected failure output to mention api_gen.go, got:\n%s", out)
	}

	genAfter, err := os.ReadFile(filepath.Join(dir, "gen.go"))
	if err != nil {
		t.Fatalf("read gen.go after failed generate: %v", err)
	}
	if string(genAfter) != string(genBefore) {
		t.Fatalf("saz generate did not roll back gen.go after api_gen.go replacement failure")
	}

	// Prove rollback was not vacuous: the model change must produce different gen.go.
	if err := os.RemoveAll(filepath.Join(dir, "api_gen.go")); err != nil {
		t.Fatal(err)
	}
	out, err = runSazCmd(t, dir, os.Environ(), "generate", "--models", ".", "--output", ".", "--api")
	if err != nil {
		t.Fatalf("saz generate after removing blocker failed: %v\n%s", err, out)
	}
	genAfterRetry, err := os.ReadFile(filepath.Join(dir, "gen.go"))
	if err != nil {
		t.Fatalf("read gen.go after retry: %v", err)
	}
	if string(genAfterRetry) == string(genBefore) {
		t.Fatalf("expected model change to produce different gen.go on retry; rollback check would be vacuous")
	}

	// No staged temp files left behind.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if strings.Contains(name, ".tmp") || strings.HasPrefix(name, ".saz-generate") || strings.HasSuffix(name, ".bak") {
			t.Fatalf("leftover staged/temp file after failed generate: %s", name)
		}
	}
}
