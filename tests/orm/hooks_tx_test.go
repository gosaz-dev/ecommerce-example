package orm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gosaz-dev/ecommerce-example/tests/harness"
	gosazdb "github.com/gosaz-dev/gosaz/db"
	gosazerr "github.com/gosaz-dev/gosaz/errors"
	"github.com/gosaz-dev/gosaz/orm"
	"github.com/gosaz-dev/gosaz/schema"
)

// --- in-test model for hook behaviour ---

type HookRec struct {
	schema.BaseSchema
	ID        int64     `db:"id"`
	Name      string    `db:"name"`
	UpdatedAt time.Time `db:"updated_at"`
}

func (HookRec) Meta() schema.Meta { return schema.Meta{TableName: "hook_recs"} }
func (HookRec) Fields() []schema.Field {
	return []schema.Field{
		schema.Int64Field("id", schema.Primary(), schema.AutoIncrement()),
		schema.StringField("name", schema.Required()),
		schema.DateTimeField("updated_at", schema.Optional()),
	}
}

func (HookRec) Relations() []schema.Relation { return nil }

var hookEvents []string
var hookFailAfterCreate error
var hookFailAfterUpdate error
var hookFailBeforeUpdate error

func (HookRec) Hooks() *schema.ModelHooks {
	return schema.NewModelHooks().
		WithAfterCreate(func(ctx context.Context, instance interface{}) error {
			rec := instance.(*HookRec)
			hookEvents = append(hookEvents, fmt.Sprintf("after_create:id=%d", rec.ID))
			return hookFailAfterCreate
		}).
		WithBeforeUpdate(func(ctx context.Context, instance interface{}) error {
			rec := instance.(*HookRec)
			hookEvents = append(hookEvents, fmt.Sprintf("before_update:id=%d:name=%s", rec.ID, rec.Name))
			return hookFailBeforeUpdate
		}).
		WithAfterUpdate(func(ctx context.Context, instance interface{}) error {
			rec := instance.(*HookRec)
			hookEvents = append(hookEvents, fmt.Sprintf("after_update:id=%d:name=%s", rec.ID, rec.Name))
			return hookFailAfterUpdate
		})
}

func setupHookTable(t *testing.T, db *gosazdb.DB) *orm.Manager[HookRec] {
	t.Helper()
	ctx := context.Background()
	stmts := []string{
		`DROP TABLE IF EXISTS hook_recs`,
		`CREATE TABLE hook_recs (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, updated_at TIMESTAMP NULL)`,
	}
	if db.Driver == "postgres" {
		stmts = []string{
			`DROP TABLE IF EXISTS hook_recs`,
			`CREATE TABLE hook_recs (id BIGSERIAL PRIMARY KEY, name TEXT NOT NULL, updated_at TIMESTAMPTZ NULL)`,
		}
	}
	for _, s := range stmts {
		if _, err := db.ExecContext(ctx, s); err != nil {
			t.Fatalf("setup hook_recs: %v (%s)", err, s)
		}
	}
	mgr, err := orm.NewManagerWithDB[HookRec]("hook_recs", db)
	if err != nil {
		t.Fatalf("NewManagerWithDB: %v", err)
	}
	return mgr
}

func resetHooks() {
	hookEvents = nil
	hookFailAfterCreate = nil
	hookFailAfterUpdate = nil
	hookFailBeforeUpdate = nil
}

// covers: F-orm-004, F-orm-005, F-orm-006
func TestModelHooks_CreateUpdateOrder(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()
	mgr := setupHookTable(t, app.DB)
	resetHooks()

	rec := &HookRec{Name: "first"}
	if err := mgr.Create(ctx, rec); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if rec.ID == 0 {
		t.Fatalf("expected ID assigned after insert, got 0")
	}
	wantCreate := fmt.Sprintf("after_create:id=%d", rec.ID)
	if len(hookEvents) != 1 || hookEvents[0] != wantCreate {
		t.Fatalf("after create events=%v want [%s]", hookEvents, wantCreate)
	}

	// confirm row persisted
	got, err := mgr.Get(ctx, rec.ID)
	if err != nil {
		t.Fatalf("Get after create: %v", err)
	}
	if got.Name != "first" {
		t.Fatalf("persisted name=%q want %q", got.Name, "first")
	}

	resetHooks()
	rec.Name = "second"
	rec.UpdatedAt = time.Now().UTC()
	if err := mgr.Update(ctx, rec); err != nil {
		t.Fatalf("Update: %v", err)
	}
	wantBefore := fmt.Sprintf("before_update:id=%d:name=second", rec.ID)
	wantAfter := fmt.Sprintf("after_update:id=%d:name=second", rec.ID)
	if len(hookEvents) != 2 || hookEvents[0] != wantBefore || hookEvents[1] != wantAfter {
		t.Fatalf("update events=%v want [%s %s]", hookEvents, wantBefore, wantAfter)
	}

	got2, err := mgr.Get(ctx, rec.ID)
	if err != nil {
		t.Fatalf("Get after update: %v", err)
	}
	if got2.Name != "second" {
		t.Fatalf("persisted name after update=%q want %q", got2.Name, "second")
	}
}

// covers: F-orm-010
func TestModelHooks_AfterHookErrorRollsBackInTx(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()
	mgr := setupHookTable(t, app.DB)
	resetHooks()
	hookFailAfterCreate = errors.New("boom-after-create")

	err := app.DB.WithTx(ctx, func(tx *gosazdb.Tx) error {
		rec := &HookRec{Name: "tx-create"}
		return mgr.WithTx(tx).Create(ctx, rec)
	})
	if err == nil {
		t.Fatalf("expected error from AfterCreate hook")
	}
	if !strings.Contains(err.Error(), "boom-after-create") {
		t.Fatalf("unexpected error: %v", err)
	}
	// row must not exist because tx rolled back
	var n int64
	row := app.DB.QueryRowContext(ctx, app.DB.Rebind("SELECT COUNT(*) FROM hook_recs WHERE name = $1"), "tx-create")
	if scanErr := row.Scan(&n); scanErr != nil {
		t.Fatalf("count: %v", scanErr)
	}
	if n != 0 {
		t.Fatalf("expected rolled back insert, found %d rows", n)
	}

	// Now test AfterUpdate rollback
	resetHooks()
	rec := &HookRec{Name: "before-update"}
	if err := mgr.Create(ctx, rec); err != nil {
		t.Fatalf("seed Create: %v", err)
	}
	resetHooks()
	hookFailAfterUpdate = errors.New("boom-after-update")
	err = app.DB.WithTx(ctx, func(tx *gosazdb.Tx) error {
		rec.Name = "after-update"
		rec.UpdatedAt = time.Now().UTC()
		return mgr.WithTx(tx).Update(ctx, rec)
	})
	if err == nil || !strings.Contains(err.Error(), "boom-after-update") {
		t.Fatalf("expected boom-after-update, got: %v", err)
	}
	got, err := mgr.Get(ctx, rec.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "before-update" {
		t.Fatalf("update should have rolled back, got name=%q", got.Name)
	}
}

// --- in-test model with non-integer primary key ---

type StringPK struct {
	schema.BaseSchema
	ID   string `db:"id"`
	Name string `db:"name"`
}

func (StringPK) Meta() schema.Meta { return schema.Meta{TableName: "string_pks"} }
func (StringPK) Fields() []schema.Field {
	return []schema.Field{
		schema.StringField("id", schema.Primary(), schema.MaxLength(36)),
		schema.StringField("name", schema.Required(), schema.MaxLength(100)),
	}
}
func (StringPK) Relations() []schema.Relation { return nil }
func (StringPK) Hooks() *schema.ModelHooks    { return nil }

// covers: F-orm-072
func TestManagerCreate_NonIntegerPrimaryKey_NotImplemented(t *testing.T) {
	app := harness.New(t)
	ctx := context.Background()
	// Create table for completeness (manager should reject before/around insert)
	stmt := `CREATE TABLE IF NOT EXISTS string_pks (id VARCHAR(36) PRIMARY KEY, name VARCHAR(100) NOT NULL)`
	if _, err := app.DB.ExecContext(ctx, stmt); err != nil {
		t.Fatalf("create table: %v", err)
	}
	mgr, err := orm.NewManagerWithDB[StringPK]("string_pks", app.DB)
	if err != nil {
		t.Fatalf("NewManagerWithDB: %v", err)
	}
	err = mgr.Create(ctx, &StringPK{ID: "abc-123", Name: "x"})
	if err == nil {
		t.Fatalf("expected NotImplemented error for non-integer PK create")
	}
	if !gosazerr.IsNotImplemented(err) {
		// also accept message containing NotImplemented
		t.Fatalf("expected NotImplemented, got: %v", err)
	}
	// ensure no row was inserted
	var n int64
	row := app.DB.QueryRowContext(ctx, app.DB.Rebind("SELECT COUNT(*) FROM string_pks WHERE id = $1"), "abc-123")
	if scanErr := row.Scan(&n); scanErr != nil {
		t.Fatalf("count: %v", scanErr)
	}
	if n != 0 {
		t.Fatalf("expected no row inserted, got %d", n)
	}
}
