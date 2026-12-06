package cli_test

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

var (
	moduleRoot string
	serverBin  string
)

func TestMain(m *testing.M) {
	root, err := findModuleRoot()
	if err != nil {
		log.Fatalf("find module root: %v", err)
	}
	moduleRoot = root

	buildDir, err := os.MkdirTemp("", "gosaz-cli-tests-*")
	if err != nil {
		log.Fatalf("create build directory: %v", err)
	}
	serverBin = filepath.Join(buildDir, "server")

	build := exec.Command("go", "build", "-o", serverBin, "./cmd/server")
	build.Dir = moduleRoot
	build.Env = os.Environ()
	if out, err := build.CombinedOutput(); err != nil {
		_ = os.RemoveAll(buildDir)
		log.Fatalf("build server: %v\n%s", err, out)
	}

	code := m.Run()
	_ = os.RemoveAll(buildDir)
	os.Exit(code)
}

func findModuleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if info, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil && !info.IsDir() {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found above %s", dir)
		}
		dir = parent
	}
}

func tempDBPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "db.sqlite")
}

// databaseEnv removes inherited database settings so each command talks to the
// test's isolated SQLite file rather than a developer's configured database.
func databaseEnv(dbPath string) []string {
	env := filterEnv(os.Environ(), func(key string) bool {
		return strings.HasPrefix(key, "GOSAZ_DATABASE_")
	})
	return append(env,
		"GOSAZ_DATABASE_DRIVER=sqlite3",
		"GOSAZ_DATABASE_NAME="+dbPath,
	)
}

func driverEnv(driver, dbPath string) []string {
	env := filterEnv(os.Environ(), func(key string) bool {
		return strings.HasPrefix(key, "GOSAZ_DATABASE_")
	})
	return append(env,
		"GOSAZ_DATABASE_DRIVER="+driver,
		"GOSAZ_DATABASE_NAME="+dbPath,
	)
}

func filterEnv(env []string, drop func(key string) bool) []string {
	out := make([]string, 0, len(env))
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		if drop(key) {
			continue
		}
		out = append(out, entry)
	}
	return out
}

func runServer(t *testing.T, dbPath string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(serverBin, args...)
	cmd.Dir = moduleRoot
	cmd.Env = databaseEnv(dbPath)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func mustRunServer(t *testing.T, dbPath string, args ...string) string {
	t.Helper()
	out, err := runServer(t, dbPath, args...)
	if err != nil {
		t.Fatalf("server %s failed: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

func requireSaz(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("saz"); err != nil {
		t.Skipf("saz CLI not available on PATH: %v", err)
	}
}

func runSaz(t *testing.T, driver, dbPath string, args ...string) (string, error) {
	t.Helper()
	requireSaz(t)
	cmd := exec.Command("saz", args...)
	cmd.Dir = moduleRoot
	cmd.Env = driverEnv(driver, dbPath)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func openDB(t *testing.T, dbPath string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatalf("open sqlite database %s: %v", dbPath, err)
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		t.Fatalf("ping sqlite database %s: %v", dbPath, err)
	}
	return db
}

func queryInt(t *testing.T, dbPath, query string, args ...any) int {
	t.Helper()
	db := openDB(t, dbPath)
	defer db.Close()

	var value int
	if err := db.QueryRow(query, args...).Scan(&value); err != nil {
		t.Fatalf("query %q: %v", query, err)
	}
	return value
}

func execSQL(t *testing.T, dbPath, query string, args ...any) {
	t.Helper()
	db := openDB(t, dbPath)
	defer db.Close()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}

func couponCounts(t *testing.T, dbPath string) map[string]int {
	t.Helper()
	db := openDB(t, dbPath)
	defer db.Close()

	rows, err := db.Query(`SELECT code, COUNT(*) FROM coupons GROUP BY code`)
	if err != nil {
		t.Fatalf("query coupons: %v", err)
	}
	defer rows.Close()

	counts := make(map[string]int)
	for rows.Next() {
		var code string
		var count int
		if err := rows.Scan(&code, &count); err != nil {
			t.Fatalf("scan coupon count: %v", err)
		}
		counts[code] = count
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read coupon counts: %v", err)
	}
	return counts
}

func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	snapshot := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		snapshot[rel] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return snapshot
}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, info.Mode().Perm())
	})
	if err != nil {
		t.Fatalf("copy %s to %s: %v", src, dst, err)
	}
}

func copySQLMigrations(t *testing.T, src, dst string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(src, "*.sql"))
	if err != nil {
		t.Fatalf("glob migrations: %v", err)
	}
	if len(files) == 0 {
		t.Fatalf("no SQL migrations found in %s", src)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatalf("create %s: %v", dst, err)
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		if err := os.WriteFile(filepath.Join(dst, filepath.Base(file)), data, 0o644); err != nil {
			t.Fatalf("write migration copy: %v", err)
		}
	}
}

func requireNoPending(t *testing.T, status string) {
	t.Helper()
	if strings.Contains(status, "Pending Migrations") {
		t.Errorf("status unexpectedly lists pending migrations:\n%s", status)
	}
	if strings.Contains(status, "DIRTY") {
		t.Errorf("status unexpectedly reports a dirty ledger:\n%s", status)
	}
}

// covers: F-migrations-014, F-migrations-016, F-migrations-042, F-migrations-024
func TestMigrateUpFreshDatabase(t *testing.T) {
	dbPath := tempDBPath(t)

	upOut := mustRunServer(t, dbPath, "migrate", "up")
	if !strings.Contains(upOut, "Migrations applied successfully") {
		t.Fatalf("migrate up did not report success:\n%s", upOut)
	}
	if !strings.Contains(upOut, "Framework store tables migrated") {
		t.Errorf("migrate up did not report the framework store migration:\n%s", upOut)
	}

	status := mustRunServer(t, dbPath, "migrate", "status")
	for _, want := range []string{
		"Current Version: 3",
		"Status: OK",
		"[000001] initial",
		"[000002] seed_reference_data",
		"[000003] schema_features",
		"Framework store tables:",
	} {
		if !strings.Contains(status, want) {
			t.Errorf("status missing %q:\n%s", want, status)
		}
	}
	if got := strings.Count(status, "status=applied"); got < 3 {
		t.Errorf("status has %d applied ledger entries, want at least 3:\n%s", got, status)
	}
	requireNoPending(t, status)

	if framework := queryInt(t, dbPath, `SELECT COUNT(*) FROM gosaz_framework_migrations`); framework == 0 {
		t.Error("framework migrations were not recorded in gosaz_framework_migrations")
	}
}

// covers: F-migrations-014
func TestMigrateUpIsIdempotent(t *testing.T) {
	dbPath := tempDBPath(t)

	mustRunServer(t, dbPath, "migrate", "up")
	second := mustRunServer(t, dbPath, "migrate", "up")
	if !strings.Contains(second, "Migrations applied successfully") {
		t.Fatalf("second migrate up did not succeed cleanly:\n%s", second)
	}

	status := mustRunServer(t, dbPath, "migrate", "status")
	if !strings.Contains(status, "Current Version: 3") {
		t.Errorf("second up changed the current version:\n%s", status)
	}
	requireNoPending(t, status)
}

// covers: F-migrations-015, F-migrations-043
func TestMigrateRollbackGoDataMigration(t *testing.T) {
	dbPath := tempDBPath(t)
	codes := []string{"GOSAZ20", "SAVE25", "FREESHIP"}

	mustRunServer(t, dbPath, "migrate", "to", "2")
	before := couponCounts(t, dbPath)
	for _, code := range codes {
		if before[code] != 1 {
			t.Fatalf("after up, coupon %s count = %d, want 1 (all: %v)", code, before[code], before)
		}
	}

	rollbackOut := mustRunServer(t, dbPath, "migrate", "rollback")
	if !strings.Contains(rollbackOut, "Rollback completed") {
		t.Errorf("rollback did not report success:\n%s", rollbackOut)
	}

	afterRollback := couponCounts(t, dbPath)
	for _, code := range codes {
		if afterRollback[code] != 0 {
			t.Errorf("after rollback, coupon %s count = %d, want 0 (all: %v)", code, afterRollback[code], afterRollback)
		}
	}

	status := mustRunServer(t, dbPath, "migrate", "status")
	if !strings.Contains(status, "Current Version: 1") {
		t.Errorf("rollback did not leave version 1 applied:\n%s", status)
	}
	for _, want := range []string{"[000002] seed_reference_data"} {
		if !strings.Contains(status, want) {
			t.Errorf("status after rollback missing %q:\n%s", want, status)
		}
	}

	mustRunServer(t, dbPath, "migrate", "up")
	afterUp := couponCounts(t, dbPath)
	for _, code := range codes {
		if afterUp[code] != 1 {
			t.Errorf("after re-up, coupon %s count = %d, want 1 (all: %v)", code, afterUp[code], afterUp)
		}
	}
}

// covers: F-migrations-014
func TestDataMigrationDoesNotDuplicateExistingCoupon(t *testing.T) {
	dbPath := tempDBPath(t)

	mustRunServer(t, dbPath, "migrate", "to", "1")
	if got := queryInt(t, dbPath, `SELECT COUNT(*) FROM coupons`); got != 0 {
		t.Fatalf("migration 1 seeded %d coupons, want 0", got)
	}

	execSQL(t, dbPath, `INSERT INTO coupons
		(code, name, discount_type, discount_value, min_order_amount, usage_limit, usage_count, valid_from, valid_until, is_active)
		VALUES (?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP, 1)`,
		"GOSAZ20", "Hand seeded coupon", "percentage", 20, 50, 500, 0)

	upOut := mustRunServer(t, dbPath, "migrate", "up")
	if !strings.Contains(upOut, "Migrations applied successfully") {
		t.Fatalf("migrate up failed with a pre-existing GOSAZ20 coupon:\n%s", upOut)
	}

	counts := couponCounts(t, dbPath)
	for _, code := range []string{"GOSAZ20", "SAVE25", "FREESHIP"} {
		if counts[code] != 1 {
			t.Errorf("coupon %s count = %d, want exactly 1 (all: %v)", code, counts[code], counts)
		}
	}
	if name := queryInt(t, dbPath, `SELECT COUNT(*) FROM coupons WHERE code = 'GOSAZ20' AND name = 'Hand seeded coupon'`); name != 1 {
		t.Error("data migration replaced the hand-seeded GOSAZ20 row")
	}

	status := mustRunServer(t, dbPath, "migrate", "status")
	if !strings.Contains(status, "Current Version: 3") {
		t.Errorf("data migration did not finish at version 3:\n%s", status)
	}
}

// covers: F-migrations-009, F-migrations-045
func TestMakeMigrationsAutoReportsNoDriftForBothDrivers(t *testing.T) {
	requireSaz(t)
	dbPath := tempDBPath(t)

	sqliteDir := filepath.Join(moduleRoot, "migrations", "sqlite")
	postgresDir := filepath.Join(moduleRoot, "migrations", "postgres")
	beforeSQLite := snapshotTree(t, sqliteDir)
	beforePostgres := snapshotTree(t, postgresDir)

	for _, tc := range []struct {
		name   string
		driver string
		path   string
	}{
		{"sqlite", "sqlite3", "./migrations/sqlite"},
		{"postgres", "postgres", "./migrations/postgres"},
	} {
		out, err := runSaz(t, tc.driver, dbPath, "makemigrations", "drift_probe", "--auto", "--models", "./app", "--path", tc.path)
		if err != nil {
			t.Fatalf("makemigrations drift_probe for %s failed: %v\n%s", tc.name, err, out)
		}
		if !strings.Contains(out, "No changes detected") {
			t.Errorf("makemigrations drift_probe for %s did not report no drift:\n%s", tc.name, out)
		}
	}

	if after := snapshotTree(t, sqliteDir); !reflect.DeepEqual(beforeSQLite, after) {
		t.Error("makemigrations check modified migrations/sqlite")
	}
	if after := snapshotTree(t, postgresDir); !reflect.DeepEqual(beforePostgres, after) {
		t.Error("makemigrations check modified migrations/postgres")
	}
}

// covers: F-migrations-009, F-migrations-045
func TestMakeMigrationsNoopWritesNoFile(t *testing.T) {
	requireSaz(t)
	dbPath := tempDBPath(t)

	tmpDir := t.TempDir()
	copySQLMigrations(t, filepath.Join(moduleRoot, "migrations", "sqlite"), tmpDir)
	before := snapshotTree(t, tmpDir)

	out, err := runSaz(t, "sqlite3", dbPath, "makemigrations", "noop", "--auto", "--models", "./app", "--path", tmpDir)
	if err != nil {
		t.Fatalf("makemigrations noop failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "No changes detected") {
		t.Errorf("makemigrations noop did not report no changes:\n%s", out)
	}

	after := snapshotTree(t, tmpDir)
	if !reflect.DeepEqual(before, after) {
		t.Errorf("makemigrations noop changed files: before=%v after=%v", before, after)
	}
}

// covers: F-codegen-004, F-codegen-005, F-codegen-010
func TestGenerateMatchesCommittedFiles(t *testing.T) {
	requireSaz(t)
	dbPath := tempDBPath(t)

	tmpRoot := t.TempDir()
	copyTree(t, filepath.Join(moduleRoot, "app"), filepath.Join(tmpRoot, "app"))
	catalogDir := filepath.Join(tmpRoot, "app", "catalog")

	for _, name := range []string{"gen.go", "api_gen.go"} {
		if err := os.Remove(filepath.Join(catalogDir, name)); err != nil && !os.IsNotExist(err) {
			t.Fatalf("remove copied %s: %v", name, err)
		}
	}

	out, err := runSaz(t, "sqlite3", dbPath, "generate", "--api", "--models", catalogDir, "--output", catalogDir)
	if err != nil {
		t.Fatalf("generate failed: %v\n%s", err, out)
	}

	for _, name := range []string{"gen.go", "api_gen.go"} {
		committed, err := os.ReadFile(filepath.Join(moduleRoot, "app", "catalog", name))
		if err != nil {
			t.Fatalf("read committed %s: %v", name, err)
		}
		generated, err := os.ReadFile(filepath.Join(catalogDir, name))
		if err != nil {
			t.Fatalf("read generated %s: %v", name, err)
		}
		if !bytes.Equal(committed, generated) {
			t.Errorf("generated %s differs from the committed file", name)
		}
	}
}

// covers: F-codegen-009
func TestGenerateRefusesHandwrittenFile(t *testing.T) {
	requireSaz(t)
	dbPath := tempDBPath(t)

	tmpRoot := t.TempDir()
	copyTree(t, filepath.Join(moduleRoot, "app"), filepath.Join(tmpRoot, "app"))
	catalogDir := filepath.Join(tmpRoot, "app", "catalog")
	apiPath := filepath.Join(catalogDir, "api_gen.go")

	if err := os.Remove(filepath.Join(catalogDir, "gen.go")); err != nil && !os.IsNotExist(err) {
		t.Fatalf("remove copied gen.go: %v", err)
	}
	handwritten := []byte("package catalog\n\n// Handwritten API file, not generated.\n")
	if err := os.WriteFile(apiPath, handwritten, 0o644); err != nil {
		t.Fatalf("write handwritten api_gen.go: %v", err)
	}

	out, err := runSaz(t, "sqlite3", dbPath, "generate", "--api", "--models", catalogDir, "--output", catalogDir)
	if err == nil {
		t.Fatalf("generate overwrote a handwritten api_gen.go:\n%s", out)
	}
	if !strings.Contains(out, "handwritten") || !strings.Contains(out, "api_gen.go") {
		t.Errorf("generate did not explain the handwritten-file refusal:\n%s", out)
	}

	after, readErr := os.ReadFile(apiPath)
	if readErr != nil {
		t.Fatalf("read api_gen.go after failed generate: %v", readErr)
	}
	if !bytes.Equal(handwritten, after) {
		t.Error("failed generate modified the handwritten api_gen.go")
	}
}

// covers: F-migrations-040
func TestMigrateUpRefusesChecksumDrift(t *testing.T) {
	dbPath := tempDBPath(t)

	mustRunServer(t, dbPath, "migrate", "up")
	execSQL(t, dbPath, `UPDATE gosaz_migrations SET up_sha256 = ? WHERE version = ?`, "deadbeef", 1)

	out, err := runServer(t, dbPath, "migrate", "up")
	if err == nil {
		t.Fatalf("migrate up accepted a tampered migration checksum:\n%s", out)
	}
	for _, want := range []string{"checksum mismatch", "version 1"} {
		if !strings.Contains(out, want) {
			t.Errorf("migrate up error missing %q:\n%s", want, out)
		}
	}
}

// covers: F-migrations-014, F-migrations-024, F-migrations-061
func TestMigrateUp_IdentityStreamAppliedOnce(t *testing.T) {
	dbPath := tempDBPath(t)

	out1 := mustRunServer(t, dbPath, "migrate", "up")
	if !strings.Contains(out1, "Identity tables migrated") {
		t.Fatalf("first migrate up did not apply identity stream:\n%s", out1)
	}

	out2 := mustRunServer(t, dbPath, "migrate", "up")
	if !strings.Contains(out2, "Identity tables already up to date") {
		t.Fatalf("second migrate up was not a no-op for identity stream:\n%s", out2)
	}
}
