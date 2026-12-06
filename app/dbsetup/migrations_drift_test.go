package dbsetup_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMigrationsMatchModels(t *testing.T) {
	if _, err := exec.LookPath("saz"); err != nil {
		t.Skipf("saz CLI not available on PATH: %v", err)
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	modelsDir := filepath.Join(repoRoot, "app")

	drivers := []struct {
		name   string
		driver string
		path   string
	}{
		{name: "postgres", driver: "postgres", path: filepath.Join(repoRoot, "migrations", "postgres")},
		{name: "sqlite", driver: "sqlite3", path: filepath.Join(repoRoot, "migrations", "sqlite")},
	}

	for _, tc := range drivers {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			// copy committed migrations so auto-detect compares against full history
			entries, err := os.ReadDir(tc.path)
			if err != nil {
				t.Fatalf("read migrations dir: %v", err)
			}
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				b, err := os.ReadFile(filepath.Join(tc.path, e.Name()))
				if err != nil {
					t.Fatalf("read %s: %v", e.Name(), err)
				}
				if err := os.WriteFile(filepath.Join(tmpDir, e.Name()), b, 0o644); err != nil {
					t.Fatalf("write %s: %v", e.Name(), err)
				}
			}

			dbPath := filepath.Join(t.TempDir(), "db.sqlite")
			cmd := exec.Command("saz", "makemigrations", "drift_probe", "--auto", "--models", modelsDir, "--path", tmpDir)
			cmd.Dir = repoRoot
			env := make([]string, 0, len(os.Environ()))
			for _, kv := range os.Environ() {
				if strings.HasPrefix(kv, "GOSAZ_DATABASE_") {
					continue
				}
				env = append(env, kv)
			}
			cmd.Env = append(env, "GOSAZ_DATABASE_DRIVER="+tc.driver, "GOSAZ_DATABASE_NAME="+dbPath)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("makemigrations drift_probe for %s failed: %v\n%s", tc.name, err, out)
			}
			if !strings.Contains(string(out), "No changes detected") {
				t.Fatalf("drift detected for %s:\n%s", tc.name, out)
			}
		})
	}
}
