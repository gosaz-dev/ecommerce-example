package identity_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gosaz-dev/gosaz/config"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/identity"
)

func findModuleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if info, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil && !info.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("go.mod not found above %s", dir)
		}
		dir = parent
	}
}

func runSaz(t *testing.T, moduleRoot, dbPath string, args ...string) string {
	t.Helper()
	cmd := exec.Command("saz", args...)
	cmd.Dir = moduleRoot
	env := make([]string, 0, len(os.Environ())+2)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GOSAZ_DATABASE_") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env,
		"GOSAZ_DATABASE_DRIVER=sqlite3",
		"GOSAZ_DATABASE_NAME="+dbPath,
	)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("saz %s failed: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// covers: F-identity-027
func TestIdentityMigrateStatusCLI(t *testing.T) {
	if _, err := exec.LookPath("saz"); err != nil {
		t.Skipf("saz CLI not available on PATH: %v", err)
	}

	dbPath := filepath.Join(t.TempDir(), "db.sqlite")
	moduleRoot := findModuleRoot(t)

	// Apply identity migrations via CLI.
	out1 := runSaz(t, moduleRoot, dbPath, "migrate", "identity")
	_ = out1

	// Verify via Go API that schema is up to date.
	cfg := config.NewConfig()
	cfg.Set("database.driver", "sqlite3")
	cfg.Set("database.name", dbPath)
	database, err := db.NewDBFromConfig(cfg)
	if err != nil {
		t.Fatalf("open sqlite db: %v", err)
	}
	ctx := context.Background()
	version, dirty, err := identity.Version(ctx, database)
	if err != nil {
		_ = database.Close()
		t.Fatalf("identity.Version: %v", err)
	}
	if dirty || version == 0 {
		_ = database.Close()
		t.Fatalf("identity version=%d dirty=%v, want applied non-zero", version, dirty)
	}
	var rowCountBefore int
	if err := database.QueryRowContext(ctx, "SELECT COUNT(*) FROM gosaz_identity_migrations").Scan(&rowCountBefore); err != nil {
		_ = database.Close()
		t.Fatalf("count identity migrations: %v", err)
	}
	if err := database.Close(); err != nil {
		t.Fatalf("close db: %v", err)
	}

	// `saz migrate identity` is idempotent.
	out2 := runSaz(t, moduleRoot, dbPath, "migrate", "identity")
	_ = out2

	database2, err := db.NewDBFromConfig(cfg)
	if err != nil {
		t.Fatalf("reopen sqlite db: %v", err)
	}
	version2, dirty2, err := identity.Version(ctx, database2)
	if err != nil {
		_ = database2.Close()
		t.Fatalf("identity.Version after second cli migrate: %v", err)
	}
	var rowCountAfter int
	if err := database2.QueryRowContext(ctx, "SELECT COUNT(*) FROM gosaz_identity_migrations").Scan(&rowCountAfter); err != nil {
		_ = database2.Close()
		t.Fatalf("count identity migrations after second cli migrate: %v", err)
	}
	_ = database2.Close()
	if dirty2 || version2 != version {
		t.Fatalf("version after second saz migrate identity = (%d, dirty=%v), want (%d,false)", version2, dirty2, version)
	}
	if rowCountAfter != rowCountBefore {
		t.Fatalf("row count changed after second saz migrate identity: before=%d after=%d", rowCountBefore, rowCountAfter)
	}

	// `saz migrate status` includes the identity migration version in its output.
	statusOut := runSaz(t, moduleRoot, dbPath, "migrate", "status")
	if !strings.Contains(statusOut, "Identity tables") {
		t.Fatalf("saz migrate status missing identity section:\n%s", statusOut)
	}
	wantVersion := fmt.Sprintf("version %d", version)
	if !strings.Contains(statusOut, wantVersion) {
		t.Fatalf("saz migrate status missing identity migration version %q:\n%s", wantVersion, statusOut)
	}
}
