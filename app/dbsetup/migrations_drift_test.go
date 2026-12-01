package dbsetup_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/forgego/forge/db/migrate/core"
	"github.com/forgego/forge/db/migrate/generate"
)

func TestMigrationsMatchModels(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	modelsDir := filepath.Join(repoRoot, "app")
	migrationsRoot := filepath.Join(repoRoot, "migrations")

	drivers := []struct {
		name   string
		driver core.Driver
	}{
		{name: "postgres", driver: core.DriverPostgreSQL},
		{name: "sqlite", driver: core.DriverSQLite},
	}

	for _, tc := range drivers {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			gen, err := generate.NewMigrationGeneratorForDriver(modelsDir, tmpDir, tc.driver)
			if err != nil {
				t.Fatalf("create migration generator for %s: %v", tc.name, err)
			}
			if err := gen.GenerateMigrations("initial"); err != nil {
				t.Fatalf("generate %s migrations: %v", tc.name, err)
			}

			committedDir := filepath.Join(migrationsRoot, tc.name)
			for _, suffix := range []string{"_initial.up.sql", "_initial.down.sql"} {
				wantPath := singleMatch(t, tmpDir, "*"+suffix)
				gotPath := singleMatch(t, committedDir, "*"+suffix)

				wantBytes, err := os.ReadFile(wantPath)
				if err != nil {
					t.Fatalf("read generated %s: %v", wantPath, err)
				}
				gotBytes, err := os.ReadFile(gotPath)
				if err != nil {
					t.Fatalf("read committed %s: %v", gotPath, err)
				}

				if string(gotBytes) != string(wantBytes) {
					t.Fatalf(
						"committed %s migration %s drifted from models in ./app.\n"+
							"To regenerate, remove the stale initial migration and run:\n"+
							"  go run ./cmd/makemigrations -driver %s -out migrations/%s",
						tc.name,
						filepath.Base(gotPath),
						tc.name,
						tc.name,
					)
				}
			}
		})
	}
}

func singleMatch(t *testing.T, dir, pattern string) string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, pattern))
	if err != nil {
		t.Fatalf("glob %s in %s: %v", pattern, dir, err)
	}
	if len(matches) != 1 {
		t.Fatalf("expected exactly 1 file matching %s in %s, got %d (%v)", pattern, dir, len(matches), matches)
	}
	return matches[0]
}
