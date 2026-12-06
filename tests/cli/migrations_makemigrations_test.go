package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// covers: F-migrations-013, F-migrations-029, F-migrations-034, F-migrations-046, F-migrations-064, F-migrations-065
func TestMakeMigrationsAutoEmptyWithDownAndRenameGuard(t *testing.T) {
	requireSaz(t)

	t.Run("empty creates numbered single-file sql migration", func(t *testing.T) {
		dir := t.TempDir()
		migs := filepath.Join(dir, "migrations")
		if err := os.MkdirAll(migs, 0o755); err != nil {
			t.Fatal(err)
		}
		// seed with existing file so numbering continues
		if err := os.WriteFile(filepath.Join(migs, "000001_initial.sql"), []byte("CREATE TABLE t1(id INTEGER PRIMARY KEY);\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runSazWithEnv(t, moduleRoot, sqliteEnvFor(filepath.Join(dir, "db.sqlite")), "makemigrations", "custom_data", "--empty", "--path", migs)
		if err != nil {
			t.Fatalf("makemigrations --empty failed: %v\n%s", err, out)
		}
		name := filepath.Join(migs, "000002_custom_data.sql")
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("expected empty migration file %s: %v\noutput:\n%s", name, err, out)
		}
		// Single-file SQL migration exists (content may be empty/comment-only).
		if filepath.Ext(name) != ".sql" {
			t.Errorf("expected .sql file, got %s", name)
		}
		_ = b
	})

	t.Run("auto generates single-file migration with down section when --with-down", func(t *testing.T) {
		dir := t.TempDir()
		migs := filepath.Join(dir, "migrations")
		if err := os.MkdirAll(migs, 0o755); err != nil {
			t.Fatal(err)
		}
		// Only initial migration present; models have extra schema (000003) so auto should diff.
		src, err := os.ReadFile(filepath.Join(moduleRoot, "migrations", "sqlite", "000001_initial.sql"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(migs, "000001_initial.sql"), src, 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runSazWithEnv(t, moduleRoot, sqliteEnvFor(filepath.Join(dir, "db.sqlite")), "makemigrations", "add_features", "--auto", "--models", "./app", "--path", migs, "--with-down")
		if err != nil {
			t.Fatalf("makemigrations --auto --with-down failed: %v\n%s", err, out)
		}
		gen := filepath.Join(migs, "000002_add_features.sql")
		b, err := os.ReadFile(gen)
		if err != nil {
			t.Fatalf("generated migration not found: %v\noutput:\n%s", err, out)
		}
		s := string(b)
		if !strings.Contains(s, "-- gosaz:down") {
			t.Errorf("generated migration missing -- gosaz:down section:\n%s", s)
		}
		if !strings.Contains(strings.ToLower(s), "alter table") && !strings.Contains(strings.ToLower(s), "create") {
			t.Errorf("generated migration missing SQL content:\n%s", s)
		}
	})

	t.Run("auto warns on destructive drop and rename guard works", func(t *testing.T) {
		dir := t.TempDir()
		migs := filepath.Join(dir, "migrations")
		if err := os.MkdirAll(migs, 0o755); err != nil {
			t.Fatal(err)
		}
		src, err := os.ReadFile(filepath.Join(moduleRoot, "migrations", "sqlite", "000001_initial.sql"))
		if err != nil {
			t.Fatal(err)
		}
		// Add an extra table in migration history that is not in models => destructive drop.
		extra := string(src) + "\nCREATE TABLE zzz_extra(id INTEGER PRIMARY KEY);\n"
		if err := os.WriteFile(filepath.Join(migs, "000001_initial.sql"), []byte(extra), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := runSazWithEnv(t, moduleRoot, sqliteEnvFor(filepath.Join(dir, "db.sqlite")), "makemigrations", "drop_extra", "--auto", "--models", "./app", "--path", migs)
		if err != nil {
			t.Fatalf("makemigrations --auto (destructive) failed: %v\n%s", err, out)
		}
		if !strings.Contains(strings.ToLower(out), "warning") || !strings.Contains(out, "destructive") {
			t.Errorf("expected destructive warning in output:\n%s", out)
		}
		gen := filepath.Join(migs, "000002_drop_extra.sql")
		b, err := os.ReadFile(gen)
		if err != nil {
			t.Fatalf("generated migration not found: %v", err)
		}
		if !strings.Contains(strings.ToUpper(string(b)), "DROP TABLE") {
			t.Errorf("expected DROP TABLE in generated migration:\n%s", string(b))
		}
	})

	t.Run("rename guard stops then --rename/--no-rename resolve", func(t *testing.T) {
		// Build a temp app copy with a renamed field.
		makeTmpApp := func(t *testing.T) string {
			t.Helper()
			tmp := t.TempDir()
			for _, app := range []string{"accounts", "catalog", "cart", "orders", "inventory"} {
				copyTree(t, filepath.Join(moduleRoot, "app", app), filepath.Join(tmp, "app", app))
			}
			p := filepath.Join(tmp, "app", "accounts", "models.go")
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			s := strings.Replace(string(b), "recipient_name", "recipient_full_name", 1)
			if s == string(b) {
				t.Fatal("recipient_name not found in accounts model")
			}
			if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
				t.Fatal(err)
			}
			return tmp
		}
		baseMig := func(t *testing.T, dir string) string {
			t.Helper()
			migs := filepath.Join(dir, "migrations")
			if err := os.MkdirAll(migs, 0o755); err != nil {
				t.Fatal(err)
			}
			src, err := os.ReadFile(filepath.Join(moduleRoot, "migrations", "sqlite", "000001_initial.sql"))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(migs, "000001_initial.sql"), src, 0o644); err != nil {
				t.Fatal(err)
			}
			return migs
		}

		// guard stops
		tmp := makeTmpApp(t)
		migs := baseMig(t, tmp)
		out, err := runSazWithEnv(t, moduleRoot, sqliteEnvFor(filepath.Join(tmp, "db.sqlite")), "makemigrations", "rename_probe", "--auto", "--models", filepath.Join(tmp, "app"), "--path", migs)
		if err == nil {
			t.Fatalf("makemigrations did not stop on suspected rename:\n%s", out)
		}
		if !strings.Contains(out, "--rename") || !strings.Contains(out, "recipient_name") {
			t.Errorf("rename guard message missing guidance:\n%s", out)
		}
		if _, err := os.Stat(filepath.Join(migs, "000002_rename_probe.sql")); err == nil {
			t.Error("rename guard should not have written a migration file")
		}

		// --rename confirms
		tmp2 := makeTmpApp(t)
		migs2 := baseMig(t, tmp2)
		out, err = runSazWithEnv(t, moduleRoot, sqliteEnvFor(filepath.Join(tmp2, "db.sqlite")), "makemigrations", "rename_probe", "--auto", "--models", filepath.Join(tmp2, "app"), "--path", migs2, "--rename", "addresses.recipient_name:recipient_full_name")
		if err != nil {
			t.Fatalf("makemigrations --rename failed: %v\n%s", err, out)
		}
		b, err := os.ReadFile(filepath.Join(migs2, "000002_rename_probe.sql"))
		if err != nil {
			t.Fatalf("rename migration not written: %v", err)
		}
		if !strings.Contains(strings.ToUpper(string(b)), "RENAME COLUMN") {
			t.Errorf("expected RENAME COLUMN migration:\n%s", string(b))
		}

		// --no-rename keeps destructive add/drop
		tmp3 := makeTmpApp(t)
		migs3 := baseMig(t, tmp3)
		out, err = runSazWithEnv(t, moduleRoot, sqliteEnvFor(filepath.Join(tmp3, "db.sqlite")), "makemigrations", "rename_probe", "--auto", "--models", filepath.Join(tmp3, "app"), "--path", migs3, "--no-rename")
		if err != nil {
			t.Fatalf("makemigrations --no-rename failed: %v\n%s", err, out)
		}
		if !strings.Contains(strings.ToLower(out), "warning") || !strings.Contains(strings.ToLower(out), "destructive") {
			t.Errorf("--no-rename should warn about destructive change:\n%s", out)
		}
		b, err = os.ReadFile(filepath.Join(migs3, "000002_rename_probe.sql"))
		if err != nil {
			t.Fatalf("no-rename migration not written: %v", err)
		}
		s := strings.ToUpper(string(b))
		if !strings.Contains(s, "ADD COLUMN") || !strings.Contains(s, "DROP COLUMN") {
			t.Errorf("expected destructive add/drop migration:\n%s", string(b))
		}
	})
}

// covers: F-migrations-007, F-migrations-008, F-migrations-010, F-migrations-011
func TestMakeMigrationsSQLEmissionQuotingFKConstraintsDefaults(t *testing.T) {
	requireSaz(t)

	// Assert emitted SQL in the real initial migration has quoting, FKs, constraints, and defaults.
	b, err := os.ReadFile(filepath.Join(moduleRoot, "migrations", "sqlite", "000001_initial.sql"))
	if err != nil {
		t.Fatal(err)
	}
	sql := string(b)
	// Quoting of identifiers.
	for _, want := range []string{`"id"`, `"customer_id"`, `"created_at"`} {
		if !strings.Contains(sql, want) {
			t.Errorf("000001_initial.sql missing quoted identifier %s", want)
		}
	}
	// FK/constraints.
	for _, want := range []string{"FOREIGN KEY", "REFERENCES", "UNIQUE", "PRIMARY KEY"} {
		if !strings.Contains(sql, want) {
			t.Errorf("000001_initial.sql missing %q", want)
		}
	}
	// SQLite inline constraints / CURRENT_TIMESTAMP default.
	if !strings.Contains(sql, "DEFAULT CURRENT_TIMESTAMP") {
		t.Error("000001_initial.sql missing DEFAULT CURRENT_TIMESTAMP")
	}
	if !strings.Contains(sql, "NOT NULL") {
		t.Error("000001_initial.sql missing inline NOT NULL constraint")
	}

	// Regenerate the missing 000003 via makemigrations --auto on a copy and assert quoting/defaults.
	dir := t.TempDir()
	migs := filepath.Join(dir, "migrations")
	copyMigrationsTree(t, filepath.Join(moduleRoot, "migrations", "sqlite"), migs)
	// Remove 000003 so auto-diff must regenerate it.
	if err := os.Remove(filepath.Join(migs, "000003_schema_features.sql")); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(migs, "000003_schema_features.down.sql"))

	out, err := runSazWithEnv(t, moduleRoot, sqliteEnvFor(filepath.Join(dir, "db.sqlite")), "makemigrations", "schema_features", "--auto", "--models", "./app", "--path", migs)
	if err != nil {
		t.Fatalf("makemigrations --auto failed: %v\n%s", err, out)
	}
	gen, err := os.ReadFile(filepath.Join(migs, "000003_schema_features.sql"))
	if err != nil {
		// Some versions may name it differently (next number). Find it.
		matches, _ := filepath.Glob(filepath.Join(migs, "000003_*.sql"))
		if len(matches) == 0 {
			t.Fatalf("generated migration not found: %v\noutput:\n%s", err, out)
		}
		gen, err = os.ReadFile(matches[0])
		if err != nil {
			t.Fatal(err)
		}
	}
	gs := string(gen)
	// Regenerated SQL uses quoted identifiers and includes defaults from the model.
	if !strings.Contains(gs, `"`) {
		t.Errorf("regenerated migration missing quoted identifiers:\n%s", gs)
	}
	if !strings.Contains(strings.ToLower(gs), "default") {
		t.Errorf("regenerated migration missing DEFAULT:\n%s", gs)
	}
}

// covers: F-migrations-055, F-migrations-063, F-migrations-066
func TestGoDataMigrationSeedsAndRollback(t *testing.T) {
	dbPath := tempDBPath(t)
	mustRunServer(t, dbPath, "migrate", "to", "2")

	// 000002 is a Go data migration; it seeds reference coupons.
	for _, code := range []string{"GOSAZ20", "SAVE25", "FREESHIP"} {
		got := queryInt(t, dbPath, `SELECT COUNT(*) FROM coupons WHERE code = ?`, code)
		if got != 1 {
			t.Errorf("coupon %s count after Go data migration = %d, want 1", code, got)
		}
	}
	// Migration recorded as applied in ledger.
	if got := queryInt(t, dbPath, `SELECT COUNT(*) FROM gosaz_migrations WHERE version=2 AND status='applied'`); got != 1 {
		t.Errorf("version 2 ledger rows = %d, want 1", got)
	}

	// Rollback invokes the Go down callback.
	mustRunServer(t, dbPath, "migrate", "rollback")
	for _, code := range []string{"GOSAZ20", "SAVE25", "FREESHIP"} {
		got := queryInt(t, dbPath, `SELECT COUNT(*) FROM coupons WHERE code = ?`, code)
		if got != 0 {
			t.Errorf("coupon %s count after rollback = %d, want 0", code, got)
		}
	}
}
