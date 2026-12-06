package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// covers: F-migrations-021, F-migrations-026
func TestMigrateRecoverVerifyChecksums(t *testing.T) {
	dbPath := tempDBPath(t)
	mustRunServer(t, dbPath, "migrate", "up")

	out := mustRunServer(t, dbPath, "migrate", "recover", "--verify")
	if !strings.Contains(out, "Verified") || !strings.Contains(out, "checksum") {
		t.Errorf("recover --verify did not report checksum verification:\n%s", out)
	}
	// 3 app migrations applied
	if !strings.Contains(out, "3") {
		t.Errorf("recover --verify did not report applied migration count:\n%s", out)
	}

	execSQL(t, dbPath, `UPDATE gosaz_migrations SET up_sha256 = ? WHERE version = ?`, "deadbeef", 1)
	out, err := runServer(t, dbPath, "migrate", "recover", "--verify")
	if err == nil {
		t.Fatalf("recover --verify accepted tampered checksum:\n%s", out)
	}
	for _, want := range []string{"checksum mismatch", "version 1"} {
		if !strings.Contains(out, want) {
			t.Errorf("recover --verify mismatch missing %q:\n%s", want, out)
		}
	}
}

// covers: F-migrations-021, F-migrations-035, F-migrations-036
func TestDirtyMigrationBlocksUpAndRecoverInspects(t *testing.T) {
	requireSaz(t)
	dir := t.TempDir()
	migs := filepath.Join(dir, "migrations")
	if err := os.MkdirAll(migs, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(migs, "000001_ok.sql"), []byte("CREATE TABLE t1(id INTEGER PRIMARY KEY);\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dir, "db.sqlite")
	env := sqliteEnvFor(dbPath)
	out, err := runSazWithEnv(t, moduleRoot, env, "migrate", "up", "--path", migs)
	if err != nil {
		t.Fatalf("setup migrate up failed: %v\n%s", err, out)
	}

	// Simulate a failed/incomplete migration entry (dirty ledger).
	execSQL(t, dbPath, `INSERT INTO gosaz_migrations(version,applied_seq,name,direction,status,up_sha256,applied_statements,total_statements,error_message,execution_ms)
		VALUES(2,2,'broken','up','failed','deadbeef',0,1,'boom',1)`)

	// Subsequent migrate up must be blocked.
	out, err = runSazWithEnv(t, moduleRoot, env, "migrate", "up", "--path", migs)
	if err == nil {
		t.Fatalf("migrate up was not blocked by dirty ledger:\n%s", out)
	}
	if !strings.Contains(strings.ToLower(out), "recover") && !strings.Contains(strings.ToLower(out), "failed") {
		t.Errorf("blocked migrate up did not mention recovery/failed state:\n%s", out)
	}

	// recover inspects the dirty entry and gives resolution guidance.
	out, err = runSazWithEnv(t, moduleRoot, env, "migrate", "recover", "--path", migs)
	if err != nil {
		t.Fatalf("migrate recover inspect failed: %v\n%s", err, out)
	}
	for _, want := range []string{"000002", "broken", "failed", "--mark-applied", "--delete-failed"} {
		if !strings.Contains(out, want) {
			t.Errorf("recover inspect missing %q:\n%s", want, out)
		}
	}
}

// covers: F-migrations-021, F-migrations-036, F-migrations-038
func TestMigrateRecoverDeleteFailedAndMarkApplied(t *testing.T) {
	requireSaz(t)

	t.Run("delete-failed removes absent failed entry", func(t *testing.T) {
		dir := t.TempDir()
		migs := filepath.Join(dir, "migrations")
		if err := os.MkdirAll(migs, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(migs, "000001_ok.sql"), []byte("CREATE TABLE t1(id INTEGER PRIMARY KEY);\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		dbPath := filepath.Join(dir, "db.sqlite")
		env := sqliteEnvFor(dbPath)
		mustOut, err := runSazWithEnv(t, moduleRoot, env, "migrate", "up", "--path", migs)
		if err != nil {
			t.Fatalf("setup failed: %v\n%s", err, mustOut)
		}
		execSQL(t, dbPath, `INSERT INTO gosaz_migrations(version,applied_seq,name,direction,status,up_sha256,applied_statements,total_statements,error_message,execution_ms)
			VALUES(2,2,'broken','up','failed','deadbeef',0,1,'boom',1)`)

		out, err := runSazWithEnv(t, moduleRoot, env, "migrate", "recover", "--path", migs, "--version", "2", "--delete-failed")
		if err != nil {
			t.Fatalf("recover --delete-failed failed: %v\n%s", err, out)
		}
		if !strings.Contains(strings.ToLower(out), "removed") || !strings.Contains(out, "2") {
			t.Errorf("delete-failed output unexpected:\n%s", out)
		}
		if got := queryInt(t, dbPath, `SELECT COUNT(*) FROM gosaz_migrations WHERE version=2`); got != 0 {
			t.Errorf("failed ledger entry still present, count=%d", got)
		}
		statusOut, err := runSazWithEnv(t, moduleRoot, env, "migrate", "status", "--path", migs)
		if err != nil {
			t.Fatalf("status after delete-failed failed: %v\n%s", err, statusOut)
		}
		if !strings.Contains(statusOut, "Status: OK") {
			t.Errorf("status not clean after delete-failed:\n%s", statusOut)
		}
	})

	t.Run("mark-applied verifies checksum and marks completed migration", func(t *testing.T) {
		dir := t.TempDir()
		migs := filepath.Join(dir, "migrations")
		if err := os.MkdirAll(migs, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(migs, "000001_ok.sql"), []byte("CREATE TABLE t1(id INTEGER PRIMARY KEY);\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(migs, "000002_two.sql"), []byte("CREATE TABLE t2(id INTEGER PRIMARY KEY);\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		dbPath := filepath.Join(dir, "db.sqlite")
		env := sqliteEnvFor(dbPath)
		mustOut, err := runSazWithEnv(t, moduleRoot, env, "migrate", "up", "--path", migs)
		if err != nil {
			t.Fatalf("setup failed: %v\n%s", err, mustOut)
		}
		// Simulate dirty state for an actually-applied migration (changes present).
		execSQL(t, dbPath, `UPDATE gosaz_migrations SET status='failed', applied_statements=0, error_message='boom' WHERE version=2`)

		out, err := runSazWithEnv(t, moduleRoot, env, "migrate", "recover", "--path", migs, "--version", "2", "--mark-applied")
		if err != nil {
			t.Fatalf("recover --mark-applied failed: %v\n%s", err, out)
		}
		if !strings.Contains(strings.ToLower(out), "marked") || !strings.Contains(strings.ToLower(out), "applied") {
			t.Errorf("mark-applied output unexpected:\n%s", out)
		}
		if got := queryInt(t, dbPath, `SELECT COUNT(*) FROM gosaz_migrations WHERE version=2 AND status='applied'`); got != 1 {
			t.Errorf("version 2 not marked applied, count=%d", got)
		}
		statusOut, err := runSazWithEnv(t, moduleRoot, env, "migrate", "status", "--path", migs)
		if err != nil {
			t.Fatalf("status after mark-applied failed: %v\n%s", err, statusOut)
		}
		if !strings.Contains(statusOut, "Status: OK") {
			t.Errorf("status not clean after mark-applied:\n%s", statusOut)
		}
	})
}
