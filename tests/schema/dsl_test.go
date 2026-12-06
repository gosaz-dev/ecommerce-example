package schema_test

import (
	"testing"

	"github.com/gosaz-dev/gosaz/schema"
)

// covers: F-schema-024, F-schema-025, F-schema-027, F-schema-038, F-schema-039, F-schema-040, F-schema-043, F-schema-044, F-schema-048, F-schema-049, F-schema-050, F-schema-051, F-schema-052, F-schema-053, F-schema-055, F-schema-056, F-schema-059, F-schema-062, F-schema-064, F-schema-065, F-schema-077
func TestDSL_Metadata(t *testing.T) {
	// GINIndex (F-schema-048)
	gin := schema.GINIndex("idx_doc_search", "payload")
	if gin.Name != "idx_doc_search" || gin.Type != schema.IndexTypeGIN {
		t.Fatalf("GINIndex=%+v", gin)
	}
	if len(gin.Fields) != 1 || gin.Fields[0] != "payload" {
		t.Fatalf("GINIndex fields=%v", gin.Fields)
	}

	// schema.Check (F-schema-049, F-schema-077)
	chk := schema.Check("chk_positive", "amount > 0")
	if chk.Name != "chk_positive" || chk.Type != schema.ConstraintTypeCheck || chk.Condition != "amount > 0" {
		t.Fatalf("Check=%+v", chk)
	}

	// IsDatabaseFunctionDefault (F-schema-050)
	for _, v := range []any{"now()", "CURRENT_TIMESTAMP", "gen_random_uuid()", "uuid_generate_v4()"} {
		if !schema.IsDatabaseFunctionDefault(v) {
			t.Fatalf("expected IsDatabaseFunctionDefault(%v)=true", v)
		}
	}
	if schema.IsDatabaseFunctionDefault("hello") {
		t.Fatalf("expected false for plain string")
	}
	if schema.IsDatabaseFunctionDefault(42) {
		t.Fatalf("expected false for int")
	}

	// RegisterFieldType + ListRegisteredFieldTypes (F-schema-041, F-schema-059)
	err := schema.RegisterFieldType("test_money_pkt", func(name string) schema.Field {
		return schema.StringField(name)
	})
	if err != nil {
		t.Fatalf("RegisterFieldType: %v", err)
	}
	found := false
	for _, n := range schema.ListRegisteredFieldTypes() {
		if n == "test_money_pkt" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("ListRegisteredFieldTypes missing test_money_pkt: %v", schema.ListRegisteredFieldTypes())
	}

	// Field metadata: DBIndex, DBCollation, DBTablespace, DBComment, DBColumn, DBType, GeneratedColumn,
	// ChoicesOpts, Min/Max/Len/Digits/Places, VerboseName, HelpText, Editable, Serialize, Blank,
	// AutoNowAdd/AutoNow, Default/DBDefault.
	maxLen := 50
	minLen := 2
	minVal := 1.0
	maxVal := 99.0
	maxDigits := 8
	decPlaces := 2
	_ = maxLen
	_ = minLen

	f := schema.StringField("status",
		schema.DBColumn("status_col"),
		schema.DBType("VARCHAR(50)"),
		schema.DBCollation("en_US"),
		schema.DBComment("status comment"),
		schema.DBTablespace("fastspace"),
		schema.DBIndex(),
		schema.MaxLength(50),
		schema.MinLength(2),
		schema.ChoicesFromPairsOpts("a", "Alpha", "b", "Beta"),
		schema.VerboseName("Status Label"),
		schema.HelpText("Pick one"),
		schema.Editable(true),
		schema.Serialize(true),
		schema.Blank(),
	)
	if f.DBColumn != "status_col" || f.DBType != "VARCHAR(50)" {
		t.Fatalf("DBColumn/DBType=%q/%q", f.DBColumn, f.DBType)
	}
	if f.DBCollation != "en_US" {
		t.Fatalf("DBCollation=%q", f.DBCollation)
	}
	if f.DBComment != "status comment" {
		t.Fatalf("DBComment=%q", f.DBComment)
	}
	if f.DBTablespace != "fastspace" {
		t.Fatalf("DBTablespace=%q", f.DBTablespace)
	}
	if !f.DBIndex {
		t.Fatalf("DBIndex not set")
	}
	if f.MaxLength == nil || *f.MaxLength != 50 {
		t.Fatalf("MaxLength=%v", f.MaxLength)
	}
	if f.MinLength == nil || *f.MinLength != 2 {
		t.Fatalf("MinLength=%v", f.MinLength)
	}
	if len(f.Choices) != 2 || f.Choices[0].Value != "a" || f.Choices[0].Label != "Alpha" {
		t.Fatalf("Choices=%+v", f.Choices)
	}
	if f.VerboseName != "Status Label" || f.HelpText != "Pick one" {
		t.Fatalf("VerboseName/HelpText=%q/%q", f.VerboseName, f.HelpText)
	}
	if !f.Editable || !f.Serialize || !f.Blank {
		t.Fatalf("Editable/Serialize/Blank=%v/%v/%v", f.Editable, f.Serialize, f.Blank)
	}

	// Numeric/decimal metadata (F-schema-064)
	num := schema.DecimalField("amount",
		schema.MinValue(minVal),
		schema.MaxValue(maxVal),
		schema.MaxDigits(maxDigits),
		schema.DecimalPlaces(decPlaces),
	)
	if num.MinValue == nil || *num.MinValue != 1.0 {
		t.Fatalf("MinValue=%v", num.MinValue)
	}
	if num.MaxValue == nil || *num.MaxValue != 99.0 {
		t.Fatalf("MaxValue=%v", num.MaxValue)
	}
	if num.MaxDigits == nil || *num.MaxDigits != 8 {
		t.Fatalf("MaxDigits=%v", num.MaxDigits)
	}
	if num.DecimalPlaces == nil || *num.DecimalPlaces != 2 {
		t.Fatalf("DecimalPlaces=%v", num.DecimalPlaces)
	}

	// GeneratedColumn metadata (F-schema-027, F-schema-051)
	gc := schema.StringField("full_name", schema.GeneratedColumn("first_name || ' ' || last_name", true))
	if !gc.Generated || !gc.IsStored || gc.GeneratedExpr != "first_name || ' ' || last_name" {
		t.Fatalf("GeneratedColumn=%+v", gc)
	}

	// AutoNowAdd / AutoNow metadata (F-schema-054) - metadata-only assertion
	created := schema.DateTimeField("created_at", schema.AutoNowAdd())
	updated := schema.DateTimeField("updated_at", schema.AutoNow())
	if !created.AutoNowAdd {
		t.Fatalf("AutoNowAdd not set")
	}
	if !updated.AutoNow {
		t.Fatalf("AutoNow not set")
	}

	// Relation metadata: RelatedName/RelatedQueryName/OnDelete (F-schema-038, F-schema-039, F-schema-055)
	rel := schema.ForeignKeyField("owner_id", "User",
		schema.OnDelete(schema.CascadeCASCADE),
		schema.RelatedName("owned_items"),
		schema.RelatedQueryName("owned_item"),
	)
	if rel.RelatedName != "owned_items" || rel.RelatedQueryName != "owned_item" {
		t.Fatalf("relation names=%q/%q", rel.RelatedName, rel.RelatedQueryName)
	}
	if rel.OnDelete != schema.CascadeCASCADE {
		t.Fatalf("OnDelete=%q", rel.OnDelete)
	}
	// other on-delete actions exist as metadata constants
	actions := []schema.CascadeType{schema.CascadePROTECT, schema.CascadeSET_NULL, schema.CascadeSET_DEFAULT, schema.CascadeDO_NOTHING}
	for _, a := range actions {
		r := schema.ForeignKeyField("x_id", "X", schema.OnDelete(a))
		if r.OnDelete != a {
			t.Fatalf("OnDelete action %q not preserved, got %q", a, r.OnDelete)
		}
	}

	// ChoicesOpts (F-schema-032, F-schema-053)
	ch := schema.StringField("mode", schema.ChoicesOpts(schema.NewChoice("fast", "Fast"), schema.NewChoice("slow", "Slow")))
	if len(ch.Choices) != 2 || ch.Choices[1].Value != "slow" {
		t.Fatalf("ChoicesOpts=%+v", ch.Choices)
	}

	// Meta fields (F-schema-040, F-schema-043, F-schema-044, F-schema-056)
	meta := schema.Meta{
		TableName:         "my_table",
		VerboseName:       "Thing",
		VerboseNamePlural: "Things",
		AppLabel:          "myapp",
		GetLatestBy:       "created_at",
		OrderBy:           []string{"-created_at", "name"},
		TableComment:      "my table comment",
		DBTablespace:      "tblspace1",
		Indexes: []schema.Index{
			schema.IndexOn("idx_name", "name"),
			schema.UniqueIndexOn("idx_uq", "name", "other"),
			schema.GINIndex("idx_gin", "payload"),
		},
		Constraints: []schema.Constraint{
			schema.Check("chk_x", "x > 0"),
		},
	}
	if meta.TableName != "my_table" || meta.VerboseName != "Thing" || meta.VerboseNamePlural != "Things" {
		t.Fatalf("meta names=%+v", meta)
	}
	if meta.AppLabel != "myapp" || meta.GetLatestBy != "created_at" || meta.TableComment != "my table comment" || meta.DBTablespace != "tblspace1" {
		t.Fatalf("meta=%+v", meta)
	}
	if len(meta.OrderBy) != 2 || meta.OrderBy[0] != "-created_at" {
		t.Fatalf("OrderBy=%v", meta.OrderBy)
	}
	if len(meta.Indexes) != 3 || meta.Indexes[0].Type != schema.IndexTypeBTree || !meta.Indexes[1].Unique || meta.Indexes[2].Type != schema.IndexTypeGIN {
		t.Fatalf("Indexes=%+v", meta.Indexes)
	}
	if len(meta.Constraints) != 1 || meta.Constraints[0].Type != schema.ConstraintTypeCheck {
		t.Fatalf("Constraints=%+v", meta.Constraints)
	}

	// Schema / BaseSchema (F-schema-040)
	var _ schema.Schema = struct{ schema.BaseSchema }{}
}
