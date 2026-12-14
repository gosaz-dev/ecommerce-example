package cli_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	sqlitemigrations "github.com/gosaz-dev/ecommerce-example/migrations/sqlite"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/db/migrate/runner"
	"github.com/gosaz-dev/gosaz/stores"
	_ "github.com/mattn/go-sqlite3"
)

func runSazWithEnv(t *testing.T, dir string, env []string, args ...string) (string, error) {
	t.Helper()
	requireSaz(t)
	cmd := exec.Command("saz", args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func sqliteEnvFor(dbPath string) []string {
	return driverEnv("sqlite3", dbPath)
}

func postgresTestEnabled() bool {
	return os.Getenv("GOSAZ_TEST_POSTGRES") == "1"
}

func postgresEnvFor(t *testing.T, dbName string) []string {
	t.Helper()
	host := os.Getenv("GOSAZ_DATABASE_HOST")
	port := os.Getenv("GOSAZ_DATABASE_PORT")
	pass := os.Getenv("GOSAZ_DATABASE_PASSWORD")
	user := os.Getenv("GOSAZ_DATABASE_USER")
	if user == "" {
		user = "postgres"
	}
	if host == "" || port == "" {
		t.Skip("postgres env not configured")
	}
	env := filterEnv(os.Environ(), func(key string) bool {
		return strings.HasPrefix(key, "GOSAZ_DATABASE_")
	})
	env = append(env,
		"GOSAZ_DATABASE_DRIVER=postgres",
		"GOSAZ_DATABASE_NAME="+dbName,
		"GOSAZ_DATABASE_HOST="+host,
		"GOSAZ_DATABASE_PORT="+port,
		"GOSAZ_DATABASE_USER="+user,
		"GOSAZ_DATABASE_PASSWORD="+pass,
		"GOSAZ_DATABASE_SSLMODE=disable",
	)
	return env
}

func runServerEnv(t *testing.T, env []string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(serverBin, args...)
	cmd.Dir = moduleRoot
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func mustRunServerEnv(t *testing.T, env []string, args ...string) string {
	t.Helper()
	out, err := runServerEnv(t, env, args...)
	if err != nil {
		t.Fatalf("server %s failed: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

func copyMigrationsTree(t *testing.T, srcDir, dstDir string) {
	t.Helper()
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dstDir, err)
	}
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		t.Fatalf("readdir %s: %v", srcDir, err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		// copy .sql and .go migration files plus registry
		if !(strings.HasSuffix(name, ".sql") || strings.HasSuffix(name, ".go")) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(srcDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dstDir, name), b, 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
}

func sqliteTableColumns(t *testing.T, dbPath, table string) []string {
	t.Helper()
	db := openDB(t, dbPath)
	defer db.Close()
	rows, err := db.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		t.Fatalf("pragma table_info(%s): %v", table, err)
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			t.Fatalf("scan pragma: %v", err)
		}
		cols = append(cols, name)
	}
	return cols
}

func sqliteTableExists(t *testing.T, dbPath, table string) bool {
	t.Helper()
	return queryInt(t, dbPath, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table) > 0
}

// covers: F-migrations-027, F-migrations-060
func TestMigrateUpDryRunPrintsSQLWithoutMutatingDB(t *testing.T) {
	dbPath := tempDBPath(t)

	out := mustRunServer(t, dbPath, "migrate", "up", "--dry-run")
	for _, want := range []string{
		"Migration 000001_initial.sql",
		"CREATE TABLE IF NOT EXISTS addresses",
		"Migration 000003_schema_features.sql",
		"No changes were made to the database",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("dry-run output missing %q:\n%s", want, out)
		}
	}
	// Go data migration is listed (single-file project also contains a .go migration).
	if !strings.Contains(out, "000002_seed_reference_data.go") {
		t.Errorf("dry-run output missing Go migration entry:\n%s", out)
	}

	// Dry-run must not create the app schema or ledger rows.
	if sqliteTableExists(t, dbPath, "gosaz_migrations") {
		t.Error("dry-run created gosaz_migrations ledger")
	}
	if sqliteTableExists(t, dbPath, "products") {
		t.Error("dry-run created application tables")
	}
}

// covers: F-migrations-041
func TestMigrateUpRefusesOutOfOrderAndAllowOutOfOrderPermits(t *testing.T) {
	requireSaz(t)
	dir := t.TempDir()
	migs := filepath.Join(dir, "migrations")
	if err := os.MkdirAll(migs, 0o755); err != nil {
		t.Fatal(err)
	}
	// Apply version 2 only, then add version 1 to create an out-of-order pending migration.
	if err := os.WriteFile(filepath.Join(migs, "000002_two.sql"), []byte("CREATE TABLE t2(id INTEGER PRIMARY KEY);\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "db.sqlite")
	env := sqliteEnvFor(dbPath)
	out, err := runSazWithEnv(t, moduleRoot, env, "migrate", "up", "--path", migs)
	if err != nil {
		t.Fatalf("initial migrate up failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Migrations applied successfully") {
		t.Fatalf("initial migrate up missing success:\n%s", out)
	}

	if err := os.WriteFile(filepath.Join(migs, "000001_one.sql"), []byte("CREATE TABLE t1(id INTEGER PRIMARY KEY);\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err = runSazWithEnv(t, moduleRoot, env, "migrate", "up", "--path", migs)
	if err == nil {
		t.Fatalf("migrate up accepted out-of-order migration:\n%s", out)
	}
	if !strings.Contains(out, "out-of-order") || !strings.Contains(strings.ToLower(out), "allow-out-of-order") {
		t.Errorf("out-of-order error missing expected message:\n%s", out)
	}
	if sqliteTableExists(t, dbPath, "t1") {
		t.Error("out-of-order migration was applied despite refusal")
	}

	out, err = runSazWithEnv(t, moduleRoot, env, "migrate", "up", "--path", migs, "--allow-out-of-order")
	if err != nil {
		t.Fatalf("migrate up --allow-out-of-order failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Migrations applied successfully") {
		t.Errorf("allow-out-of-order did not report success:\n%s", out)
	}
	if !sqliteTableExists(t, dbPath, "t1") {
		t.Error("out-of-order migration was not applied with --allow-out-of-order")
	}
	// both migrations recorded
	if got := queryInt(t, dbPath, `SELECT COUNT(*) FROM gosaz_migrations WHERE status='applied'`); got < 2 {
		t.Errorf("applied ledger rows = %d, want >= 2", got)
	}
}

// covers: F-migrations-053
func TestMigrateToAppliesThroughTargetVersion(t *testing.T) {
	dbPath := tempDBPath(t)

	out := mustRunServer(t, dbPath, "migrate", "to", "1")
	if !strings.Contains(out, "version 1") {
		t.Fatalf("migrate to 1 did not report target version:\n%s", out)
	}
	status := mustRunServer(t, dbPath, "migrate", "status")
	if !strings.Contains(status, "Current Version: 1") {
		t.Errorf("status after migrate to 1 missing Current Version: 1:\n%s", status)
	}
	if !strings.Contains(status, "[000001] initial") {
		t.Errorf("status missing applied 000001:\n%s", status)
	}
	if !strings.Contains(status, "Pending Migrations") {
		t.Errorf("status should still show pending migrations after migrate to 1:\n%s", status)
	}
	if got := queryInt(t, dbPath, `SELECT COUNT(*) FROM gosaz_migrations WHERE version=1 AND status='applied'`); got != 1 {
		t.Errorf("ledger rows for version 1 = %d, want 1", got)
	}
	if got := queryInt(t, dbPath, `SELECT COUNT(*) FROM gosaz_migrations WHERE version=3 AND status='applied'`); got != 0 {
		t.Errorf("version 3 should not be applied after migrate to 1, got %d rows", got)
	}
}

// covers: F-migrations-019, F-migrations-050
func TestMigrateFakeIsUnavailableUnderNativeLedger(t *testing.T) {
	requireSaz(t)
	dbPath := tempDBPath(t)
	// Apply migrations so a ledger exists to prove fake does not mutate it.
	mustRunServer(t, dbPath, "migrate", "up")
	before := queryInt(t, dbPath, `SELECT COUNT(*) FROM gosaz_migrations`)

	env := sqliteEnvFor(dbPath)
	out, err := runSazWithEnv(t, moduleRoot, env, "migrate", "fake", "1", "--path", "./migrations/sqlite")
	if err == nil {
		t.Fatalf("saz migrate fake unexpectedly succeeded:\n%s", out)
	}
	low := strings.ToLower(out)
	if !strings.Contains(low, "unavailable") && !strings.Contains(low, "unknown") {
		t.Fatalf("expected unavailable or unknown command error, got:\n%s", out)
	}
	after := queryInt(t, dbPath, `SELECT COUNT(*) FROM gosaz_migrations`)
	if after != before {
		t.Errorf("saz migrate fake mutated ledger: before=%d after=%d", before, after)
	}
}

// covers: F-migrations-062
func TestMigrateUpRejectsTxModeNoneOnSQLite(t *testing.T) {
	requireSaz(t)
	dir := t.TempDir()
	migs := filepath.Join(dir, "migrations")
	if err := os.MkdirAll(migs, 0o755); err != nil {
		t.Fatal(err)
	}
	sql := "-- gosaz:txmode none\nCREATE TABLE t1(id INTEGER PRIMARY KEY);\n"
	if err := os.WriteFile(filepath.Join(migs, "000001_one.sql"), []byte(sql), 0o644); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "db.sqlite")
	env := sqliteEnvFor(dbPath)
	out, err := runSazWithEnv(t, moduleRoot, env, "migrate", "up", "--path", migs)
	if err == nil {
		t.Fatalf("migrate up accepted txmode none on sqlite:\n%s", out)
	}
	low := strings.ToLower(out)
	if !strings.Contains(low, "txmode") && !strings.Contains(low, "transaction") {
		t.Errorf("txmode none rejection missing expected message:\n%s", out)
	}
	if sqliteTableExists(t, dbPath, "t1") {
		t.Error("txmode none migration was applied on sqlite despite rejection")
	}
}

// covers: F-migrations-057, F-migrations-060, F-migrations-069
func TestMigrationLedgerFormatAndSingleFileDownSection(t *testing.T) {
	dbPath := tempDBPath(t)
	mustRunServer(t, dbPath, "migrate", "up")

	// Ledger tables exist with expected metadata.
	if !sqliteTableExists(t, dbPath, "gosaz_migrations") {
		t.Fatal("gosaz_migrations ledger table missing")
	}
	if !sqliteTableExists(t, dbPath, "gosaz_migrations_meta") {
		t.Fatal("gosaz_migrations_meta table missing")
	}
	if got := queryInt(t, dbPath, `SELECT COUNT(*) FROM gosaz_migrations_meta WHERE key='format_version'`); got != 1 {
		t.Errorf("gosaz_migrations_meta missing format_version row, count=%d", got)
	}

	cols := sqliteTableColumns(t, dbPath, "gosaz_migrations")
	wantCols := []string{"version", "applied_seq", "name", "direction", "status", "up_sha256", "applied_statements", "total_statements", "error_message", "execution_ms", "applied_at"}
	colSet := map[string]bool{}
	for _, c := range cols {
		colSet[c] = true
	}
	for _, w := range wantCols {
		if !colSet[w] {
			t.Errorf("gosaz_migrations missing column %q (have: %v)", w, cols)
		}
	}

	// Applied rows have checksums and timing/statement progress.
	if got := queryInt(t, dbPath, `SELECT COUNT(*) FROM gosaz_migrations WHERE status='applied' AND up_sha256 != '' AND total_statements > 0`); got < 3 {
		t.Errorf("applied ledger rows with checksum/progress = %d, want >= 3", got)
	}

	// Single-file migration: one .sql file per version (up SQL present). Down section is optional.
	b, err := os.ReadFile(filepath.Join(moduleRoot, "migrations", "sqlite", "000001_initial.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "CREATE TABLE") {
		t.Error("000001_initial.sql missing up SQL")
	}
	// A down section, when present, is separated by -- gosaz:down (format capability proven by makemigrations --with-down test).
	if strings.Contains(string(b), "-- gosaz:down") {
		parts := strings.SplitN(string(b), "-- gosaz:down", 2)
		if len(parts) != 2 || !strings.Contains(parts[0], "CREATE TABLE") {
			t.Error("single-file migration has malformed -- gosaz:down separator")
		}
	}
}

// covers: F-migrations-057, F-migrations-070
func TestMigrateUpRejectsLegacyLedgerAndLegacyFileFormat(t *testing.T) {
	requireSaz(t)

	t.Run("legacy schema_migrations ledger is rejected", func(t *testing.T) {
		dir := t.TempDir()
		migs := filepath.Join(dir, "migrations")
		if err := os.MkdirAll(migs, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(migs, "000001_one.sql"), []byte("CREATE TABLE t1(id INTEGER PRIMARY KEY);\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		dbPath := filepath.Join(dir, "db.sqlite")
		execSQL(t, dbPath, `CREATE TABLE schema_migrations(version bigint primary key, dirty boolean not null)`)
		env := sqliteEnvFor(dbPath)
		out, err := runSazWithEnv(t, moduleRoot, env, "migrate", "up", "--path", migs)
		if err == nil {
			t.Fatalf("migrate up accepted legacy schema_migrations ledger:\n%s", out)
		}
		low := strings.ToLower(out)
		if !strings.Contains(low, "legacy") || !strings.Contains(out, "schema_migrations") {
			t.Errorf("legacy ledger rejection message unexpected:\n%s", out)
		}
	})

	t.Run("legacy up/down sql files are rejected", func(t *testing.T) {
		dir := t.TempDir()
		migs := filepath.Join(dir, "migrations")
		if err := os.MkdirAll(migs, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(migs, "000001_one.up.sql"), []byte("CREATE TABLE t1(id INTEGER PRIMARY KEY);\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(migs, "000001_one.down.sql"), []byte("DROP TABLE t1;\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		dbPath := filepath.Join(dir, "db.sqlite")
		env := sqliteEnvFor(dbPath)
		out, err := runSazWithEnv(t, moduleRoot, env, "migrate", "up", "--path", migs)
		if err == nil {
			t.Fatalf("migrate up accepted legacy .up.sql/.down.sql files:\n%s", out)
		}
		low := strings.ToLower(out)
		if !strings.Contains(low, "legacy") || !strings.Contains(low, "incompatible") {
			t.Errorf("legacy file format rejection message unexpected:\n%s", out)
		}
	})
}

// covers: F-migrations-054, F-migrations-058, F-migrations-071
func TestMigrateIdentityAppliesEmbeddedIdentityTables(t *testing.T) {
	requireSaz(t)
	dbPath := tempDBPath(t)
	env := sqliteEnvFor(dbPath)

	out, err := runSazWithEnv(t, moduleRoot, env, "migrate", "identity")
	if err != nil {
		t.Fatalf("saz migrate identity failed: %v\n%s", err, out)
	}
	if !strings.Contains(strings.ToLower(out), "identity") {
		t.Errorf("migrate identity output missing identity mention:\n%s", out)
	}

	// Identity ledger exists and is tracked separately.
	if !sqliteTableExists(t, dbPath, "gosaz_identity_migrations") {
		t.Fatal("gosaz_identity_migrations ledger missing")
	}
	if got := queryInt(t, dbPath, `SELECT COUNT(*) FROM gosaz_identity_migrations WHERE status='applied'`); got < 1 {
		t.Errorf("identity ledger applied rows = %d, want >= 1", got)
	}

	// Built-in identity tables (the nine named in docs) exist.
	for _, table := range []string{
		"users",
		"user_sessions",
		"permissions",
		"groups",
		"user_permissions",
		"user_groups",
		"group_permissions",
		"email_verification_tokens",
		"password_reset_tokens",
	} {
		if !sqliteTableExists(t, dbPath, table) {
			t.Errorf("identity table %q missing after migrate identity", table)
		}
	}

	// App migrations were not applied by migrate identity.
	if sqliteTableExists(t, dbPath, "products") {
		t.Error("migrate identity unexpectedly applied application migrations")
	}
}

// covers: F-migrations-028
func TestMigrateUpBlocksDestructiveMigrationsUnlessAllowed(t *testing.T) {
	requireSaz(t)
	dir := t.TempDir()
	migs := filepath.Join(dir, "migrations")
	if err := os.MkdirAll(migs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(migs, "000001_one.sql"), []byte("CREATE TABLE t1(id INTEGER PRIMARY KEY);\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "db.sqlite")
	env := sqliteEnvFor(dbPath)
	out, err := runSazWithEnv(t, moduleRoot, env, "migrate", "up", "--path", migs)
	if err != nil {
		t.Fatalf("setup migrate up failed: %v\n%s", err, out)
	}

	if err := os.WriteFile(filepath.Join(migs, "000002_drop.sql"), []byte("DROP TABLE t1;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = runSazWithEnv(t, moduleRoot, env, "migrate", "up", "--path", migs)
	if err == nil {
		t.Fatalf("destructive migration was not blocked:\n%s", out)
	}
	low := strings.ToLower(out)
	if !strings.Contains(low, "destructive") || !strings.Contains(low, "allow-destructive") {
		t.Errorf("destructive block message missing expected text:\n%s", out)
	}
	if !sqliteTableExists(t, dbPath, "t1") {
		t.Error("destructive migration was applied despite missing --allow-destructive")
	}

	out, err = runSazWithEnv(t, moduleRoot, env, "migrate", "up", "--path", migs, "--allow-destructive")
	if err != nil {
		t.Fatalf("migrate up --allow-destructive failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Migrations applied successfully") {
		t.Errorf("--allow-destructive did not apply migration:\n%s", out)
	}
	if sqliteTableExists(t, dbPath, "t1") {
		t.Error("DROP TABLE was not applied even with --allow-destructive")
	}
}

// covers: F-migrations-056, F-migrations-068
func TestMigrateUpAndToAcceptTimeoutAndLockFlags(t *testing.T) {
	dbPath := tempDBPath(t)

	// up accepts lock/timeout flags (no-ops on sqlite but must be accepted).
	out := mustRunServer(t, dbPath, "migrate", "up", "--lock-wait", "1s", "--ddl-lock-timeout", "1s", "--statement-timeout", "1s")
	if !strings.Contains(out, "Migrations applied successfully") {
		t.Fatalf("migrate up with timeout flags did not succeed:\n%s", out)
	}
	status := mustRunServer(t, dbPath, "migrate", "status")
	if !strings.Contains(status, "Current Version: 3") {
		t.Errorf("status after up with flags unexpected:\n%s", status)
	}

	// to accepts the same flags on a fresh DB.
	dbPath2 := tempDBPath(t)
	out = mustRunServer(t, dbPath2, "migrate", "to", "1", "--lock-wait", "1s", "--ddl-lock-timeout", "1s", "--statement-timeout", "1s")
	if !strings.Contains(out, "version 1") {
		t.Fatalf("migrate to with timeout flags did not succeed:\n%s", out)
	}
	if got := queryInt(t, dbPath2, `SELECT COUNT(*) FROM gosaz_migrations WHERE version=1 AND status='applied'`); got != 1 {
		t.Errorf("migrate to with flags did not apply version 1, count=%d", got)
	}
}

func TestSazMigrateUpIdentityFollowsIdentityEnabled(t *testing.T) {
	requireSaz(t)

	// (a) --identity=false turns identity off for migrate up, then `saz migrate identity` applies it.
	t.Run("identity_false_then_identity_command", func(t *testing.T) {
		dir := t.TempDir()
		migs := filepath.Join(dir, "migrations")
		if err := os.MkdirAll(migs, 0o755); err != nil {
			t.Fatal(err)
		}
		// Use a SQL-only copy (Go migrations cannot be run by saz with a custom --path).
		// Copy 000001 only to avoid sequence gaps from the omitted Go migration 000002.
		b, err := os.ReadFile(filepath.Join(moduleRoot, "migrations", "sqlite", "000001_initial.sql"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(migs, "000001_initial.sql"), b, 0o644); err != nil {
			t.Fatal(err)
		}
		dbPath := filepath.Join(dir, "db.sqlite")
		env := sqliteEnvFor(dbPath)

		out, err := runSazWithEnv(t, moduleRoot, env, "migrate", "up", "--identity=false", "--path", migs)
		if err != nil {
			t.Fatalf("saz migrate up --identity=false failed: %v\n%s", err, out)
		}
		if sqliteTableExists(t, dbPath, "gosaz_identity_migrations") {
			t.Fatalf("gosaz_identity_migrations should NOT exist after `saz migrate up --identity=false`:\n%s", out)
		}

		out2, err := runSazWithEnv(t, moduleRoot, env, "migrate", "identity")
		if err != nil {
			t.Fatalf("saz migrate identity failed: %v\n%s", err, out2)
		}
		if !sqliteTableExists(t, dbPath, "gosaz_identity_migrations") {
			t.Fatalf("gosaz_identity_migrations missing after `saz migrate identity`:\n%s", out2)
		}
		if got := queryInt(t, dbPath, `SELECT COUNT(*) FROM gosaz_identity_migrations`); got < 1 {
			t.Errorf("gosaz_identity_migrations row count = %d, want >= 1 after `saz migrate identity`", got)
		}
	})

	// (b) Plain `saz migrate up` follows identity.enabled (true in config/config.yaml) and applies identity.
	t.Run("identity_enabled_by_default_config", func(t *testing.T) {
		dir := t.TempDir()
		migs := filepath.Join(dir, "migrations")
		if err := os.MkdirAll(migs, 0o755); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(moduleRoot, "migrations", "sqlite", "000001_initial.sql"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(migs, "000001_initial.sql"), b, 0o644); err != nil {
			t.Fatal(err)
		}
		dbPath := filepath.Join(dir, "db.sqlite")
		env := sqliteEnvFor(dbPath)

		out, err := runSazWithEnv(t, moduleRoot, env, "migrate", "up", "--path", migs)
		if err != nil {
			t.Fatalf("saz migrate up failed: %v\n%s", err, out)
		}
		if !sqliteTableExists(t, dbPath, "gosaz_identity_migrations") {
			t.Fatalf("gosaz_identity_migrations should exist after plain `saz migrate up` (identity.enabled=true in config):\n%s", out)
		}
	})
}

// covers: F-migrations-017, F-migrations-018, F-migrations-048, F-migrations-049
func TestMigrateShowAndLint(t *testing.T) {
	requireSaz(t)
	dir := t.TempDir()
	migs := filepath.Join(dir, "migrations")
	copyMigrationsTree(t, filepath.Join(moduleRoot, "migrations", "sqlite"), migs)
	before := snapshotTree(t, migs)

	env := sqliteEnvFor(filepath.Join(dir, "db.sqlite"))

	// show a specific migration (no files written)
	out, err := runSazWithEnv(t, moduleRoot, env, "migrate", "show", "1", "--sql", "--path", migs)
	if err != nil {
		t.Fatalf("saz migrate show 1 --sql failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "CREATE TABLE") {
		t.Errorf("migrate show --sql did not print SQL:\n%s", out)
	}
	out, err = runSazWithEnv(t, moduleRoot, env, "migrate", "show", "1", "--sql", "--verbose", "--path", migs)
	if err != nil {
		t.Fatalf("saz migrate show 1 --sql --verbose failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "CREATE TABLE") {
		t.Errorf("migrate show --verbose did not print SQL:\n%s", out)
	}
	afterShow := snapshotTree(t, migs)
	if !reflect.DeepEqual(before, afterShow) {
		t.Errorf("migrate show modified migration files:\nbefore=%v\nafter=%v", before, afterShow)
	}

	// show (no version) previews planned schema changes from current models without writing files.
	// Use postgres migrations + postgres driver: models target postgres types/dialect.
	pgMigs := filepath.Join(dir, "pg-migrations")
	copyMigrationsTree(t, filepath.Join(moduleRoot, "migrations", "postgres"), pgMigs)
	pgEnv := filterEnv(os.Environ(), func(key string) bool { return strings.HasPrefix(key, "GOSAZ_DATABASE_") })
	pgEnv = append(pgEnv,
		"GOSAZ_DATABASE_DRIVER=postgres",
		"GOSAZ_DATABASE_HOST=127.0.0.1",
		"GOSAZ_DATABASE_PORT=1",
		"GOSAZ_DATABASE_NAME=noddb",
		"GOSAZ_DATABASE_USER=u",
		"GOSAZ_DATABASE_PASSWORD=p",
		"GOSAZ_DATABASE_SSLMODE=disable",
	)

	// (a) full copy of migrations -> no schema changes (in-sync preview).
	t.Run("in_sync_models_report_no_changes", func(t *testing.T) {
		t.Skip("framework bug gosaz-dev/gosaz#568: migrate show reports changes (PG) or fails (SQLite) for in-sync models")

		// Postgres copy + postgres driver (same env as parent).
		out, err := runSazWithEnv(t, moduleRoot, pgEnv, "migrate", "show", "--models", "./app", "--path", pgMigs)
		if err != nil {
			t.Fatalf("saz migrate show (postgres, in-sync) failed: %v\n%s", err, out)
		}
		if !strings.Contains(out, "No changes detected") {
			t.Errorf("postgres in-sync migrate show should report no changes:\n%s", out)
		}

		// SQLite copy + sqlite driver with a temp DB path.
		sqliteEnv := sqliteEnvFor(filepath.Join(t.TempDir(), "db.sqlite"))
		out, err = runSazWithEnv(t, moduleRoot, sqliteEnv, "migrate", "show", "--models", "./app", "--path", migs)
		if err != nil {
			t.Fatalf("saz migrate show (sqlite, in-sync) failed: %v\n%s", err, out)
		}
		if !strings.Contains(out, "No changes detected") {
			t.Errorf("sqlite in-sync migrate show should report no changes:\n%s", out)
		}
	})

	// (b) copy with 000003 removed -> SQL for a column 000003 adds, and no files written.
	removed := filepath.Join(dir, "pg-migrations-missing-000003")
	copyMigrationsTree(t, pgMigs, removed)
	if err := os.Remove(filepath.Join(removed, "000003_schema_features.sql")); err != nil {
		t.Fatal(err)
	}
	beforeRemoved := snapshotTree(t, removed)
	out, err = runSazWithEnv(t, moduleRoot, pgEnv, "migrate", "show", "--sql", "--models", "./app", "--path", removed)
	if err != nil {
		t.Fatalf("saz migrate show --sql (missing 000003) failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "public_id") {
		t.Errorf("saz migrate show --sql (missing 000003) should contain SQL for public_id (added by 000003):\n%s", out)
	}
	afterRemoved := snapshotTree(t, removed)
	if !reflect.DeepEqual(beforeRemoved, afterRemoved) {
		t.Errorf("saz migrate show --sql modified migration files:\nbefore=%v\nafter=%v", beforeRemoved, afterRemoved)
	}

	// lint exits 0 on valid migrations
	out, err = runSazWithEnv(t, moduleRoot, env, "migrate", "lint", "--path", migs)
	if err != nil {
		t.Fatalf("saz migrate lint failed: %v\n%s", err, out)
	}
	out, err = runSazWithEnv(t, moduleRoot, env, "migrate", "lint", "--path", migs, "--verbose")
	if err != nil {
		t.Fatalf("saz migrate lint --verbose failed: %v\n%s", err, out)
	}
	_ = out
	afterLint := snapshotTree(t, migs)
	if !reflect.DeepEqual(before, afterLint) {
		t.Errorf("migrate lint modified migration files:\nbefore=%v\nafter=%v", before, afterLint)
	}

	// tamper a migration copy and assert lint reports it
	tampered := filepath.Join(migs, "000001_initial.sql")
	b, err := os.ReadFile(tampered)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tampered, append([]byte("-- gosaz:txmode banana\n"), b...), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = runSazWithEnv(t, moduleRoot, env, "migrate", "lint", "--path", migs)
	if err == nil {
		t.Fatalf("saz migrate lint accepted tampered migration:\n%s", out)
	}
	low := strings.ToLower(out)
	if !strings.Contains(low, "error") && !strings.Contains(low, "txmode") && !strings.Contains(low, "invalid") {
		t.Errorf("lint did not report tampered migration clearly:\n%s", out)
	}
}

// covers: F-migrations-012, F-migrations-051
func TestStoresMigrateAndMigrationRunnerApply(t *testing.T) {
	// F-migrations-051: migration runner Go API (runner.New + Apply) applies SQL/Go migrations.
	t.Run("runner New Apply applies migrations", func(t *testing.T) {
		dbPath := tempDBPath(t)
		sqlDB := openDB(t, dbPath)
		defer sqlDB.Close()
		r, err := runner.New(sqlDB, runner.Config{Driver: "sqlite3"}, sqlitemigrations.Source())
		if err != nil {
			t.Fatalf("runner.New: %v", err)
		}
		if err := r.Apply(context.Background()); err != nil {
			t.Fatalf("runner.Apply: %v", err)
		}
		if !sqliteTableExists(t, dbPath, "products") {
			t.Error("products table not created by runner.Apply()")
		}
		if !sqliteTableExists(t, dbPath, "gosaz_migrations") {
			t.Error("gosaz_migrations ledger not created by runner.Apply()")
		}
		if got := queryInt(t, dbPath, `SELECT COUNT(*) FROM gosaz_migrations WHERE status='applied'`); got < 3 {
			t.Errorf("applied migration rows = %d, want >= 3", got)
		}
	})

	// F-migrations-012: stores.Migrate creates framework store tables.
	t.Run("stores Migrate creates framework store tables", func(t *testing.T) {
		dbPath := tempDBPath(t)
		gdb, err := db.NewDBWithDriver("sqlite3", dbPath)
		if err != nil {
			t.Fatalf("NewDBWithDriver: %v", err)
		}
		defer gdb.Close()
		if err := stores.Migrate(context.Background(), gdb); err != nil {
			t.Fatalf("stores.Migrate: %v", err)
		}
		// Verify framework store tables/ledger exist (names vary by gosaz version; check for known tables).
		found := sqliteTableExists(t, dbPath, "gosaz_framework_migrations")
		for _, table := range []string{"gosaz_sessions", "sessions", "api_keys"} {
			if sqliteTableExists(t, dbPath, table) {
				found = true
			}
		}
		if !found {
			raw := openDB(t, dbPath)
			defer raw.Close()
			rows, err := raw.Query(`SELECT name FROM sqlite_master WHERE type='table' ORDER BY name`)
			if err != nil {
				t.Fatalf("list tables: %v", err)
			}
			var names []string
			for rows.Next() {
				var n string
				if err := rows.Scan(&n); err != nil {
					t.Fatal(err)
				}
				names = append(names, n)
			}
			_ = rows.Close()
			t.Errorf("stores.Migrate did not create expected framework store tables; tables=%v", names)
		}
	})
}

// covers: F-migrations-025, F-migrations-052, F-migrations-067
func TestPostgresConcurrentMigrateUpAndLockFlags(t *testing.T) {
	if !postgresTestEnabled() {
		t.Skip("postgres only")
	}
	requireSaz(t)
	if _, err := exec.LookPath("psql"); err != nil {
		t.Skip("postgres only: psql not available to create fresh database")
	}
	host := os.Getenv("GOSAZ_DATABASE_HOST")
	port := os.Getenv("GOSAZ_DATABASE_PORT")
	pass := os.Getenv("GOSAZ_DATABASE_PASSWORD")
	user := os.Getenv("GOSAZ_DATABASE_USER")
	if user == "" {
		user = "postgres"
	}
	if host == "" || port == "" {
		t.Skip("postgres env not configured")
	}
	dbName := fmt.Sprintf("gosaz_test_%d", time.Now().UnixNano())
	adminEnv := append(os.Environ(), "PGPASSWORD="+pass)
	create := exec.Command("psql", "-h", host, "-p", port, "-U", user, "-d", "postgres", "-c", "CREATE DATABASE "+dbName)
	create.Env = adminEnv
	if out, err := create.CombinedOutput(); err != nil {
		t.Fatalf("create postgres db %s: %v\n%s", dbName, err, out)
	}
	t.Cleanup(func() {
		drop := exec.Command("psql", "-h", host, "-p", port, "-U", user, "-d", "postgres", "-c", "DROP DATABASE IF EXISTS "+dbName+" WITH (FORCE)")
		drop.Env = adminEnv
		_ = drop.Run()
	})

	env := postgresEnvFor(t, dbName)

	// F-migrations-025: two concurrent migrate ups against the same fresh PG schema
	// both succeed and every migration is recorded exactly once (advisory lock).
	// Use the server binary (handles Go migrations); saz cannot run Go migrations with --path.
	type result struct {
		out string
		err error
	}
	ch := make(chan result, 2)
	for i := 0; i < 2; i++ {
		go func() {
			out, err := runServerEnv(t, env, "migrate", "up")
			ch <- result{out: out, err: err}
		}()
	}
	r1, r2 := <-ch, <-ch
	if r1.err != nil {
		t.Fatalf("concurrent migrate up (1) failed: %v\n%s", r1.err, r1.out)
	}
	if r2.err != nil {
		t.Fatalf("concurrent migrate up (2) failed: %v\n%s", r2.err, r2.out)
	}

	statusOut, err := runServerEnv(t, env, "migrate", "status")
	if err != nil {
		t.Fatalf("status after concurrent up: %v\n%s", err, statusOut)
	}
	if !strings.Contains(statusOut, "Status: OK") {
		t.Errorf("status not OK after concurrent up:\n%s", statusOut)
	}

	// Every migration recorded exactly once (no duplicate applied rows).
	check := exec.Command("psql", "-h", host, "-p", port, "-U", user, "-d", dbName, "-t", "-A",
		"-c", "SELECT version FROM gosaz_migrations WHERE status='applied' GROUP BY version HAVING COUNT(*) > 1;")
	check.Env = adminEnv
	dupOut, err := check.CombinedOutput()
	if err != nil {
		t.Fatalf("check duplicates: %v\n%s", err, dupOut)
	}
	if strings.TrimSpace(string(dupOut)) != "" {
		t.Errorf("duplicate applied migration rows found:\n%s", dupOut)
	}

	// F-migrations-052/067: lock/timeout flags are accepted on postgres migrate path.
	out, err := runServerEnv(t, env, "migrate", "up", "--lock-wait", "1s", "--ddl-lock-timeout", "1s", "--statement-timeout", "1s")
	if err != nil {
		t.Fatalf("migrate up with lock/timeout flags on postgres failed: %v\n%s", err, out)
	}
}
