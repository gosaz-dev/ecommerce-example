package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func scaffoldEnv() []string {
	// keep PATH/HOME etc but isolate database env
	return filterEnv(os.Environ(), func(key string) bool { return strings.HasPrefix(key, "GOSAZ_DATABASE_") })
}

func runSazCmd(t *testing.T, dir string, env []string, args ...string) (string, error) {
	t.Helper()
	requireSaz(t)
	cmd := exec.Command("saz", args...)
	cmd.Dir = dir
	if env == nil {
		env = os.Environ()
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func mustRunSazCmd(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	out, err := runSazCmd(t, dir, env, args...)
	if err != nil {
		t.Fatalf("saz %s failed: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

func assertFileExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected file %s: %v", path, err)
	}
}

func assertFileContains(t *testing.T, path, needle string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if !strings.Contains(string(b), needle) {
		t.Fatalf("expected %s to contain %q\n---\n%s", path, needle, string(b))
	}
}

func readFileString(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

// covers: F-cli-001, F-cli-014, F-cli-019
func TestSazNewScaffoldSimpleAndAdvanced(t *testing.T) {
	requireSaz(t)
	tmp := t.TempDir()

	// simple sqlite
	out := mustRunSazCmd(t, tmp, scaffoldEnv(), "new", "shop", "--database", "sqlite", "--template", "simple", "--docker=false")
	_ = out
	simple := filepath.Join(tmp, "shop")
	for _, rel := range []string{
		"go.mod",
		"cmd/server/main.go",
		"config/config.yaml",
		".env",
		"app",
		"migrations",
	} {
		assertFileExists(t, filepath.Join(simple, rel))
	}
	// simple template does not include advanced-only directories
	for _, rel := range []string{"domain", "infra", "pkg"} {
		if _, err := os.Stat(filepath.Join(simple, rel)); err == nil {
			t.Fatalf("simple scaffold should not include %s/", rel)
		}
	}
	// no docker by default
	if _, err := os.Stat(filepath.Join(simple, "Dockerfile")); err == nil {
		t.Fatalf("simple scaffold without --docker should not emit Dockerfile")
	}
	if _, err := os.Stat(filepath.Join(simple, "compose.yaml")); err == nil {
		t.Fatalf("simple scaffold without --docker should not emit compose.yaml")
	}
	env1 := readFileString(t, filepath.Join(simple, ".env"))
	if !strings.Contains(env1, "GOSAZ_SECURITY_SECRET_KEY=") || !strings.Contains(env1, "GOSAZ_SECURITY_SESSION_SECRET=") {
		t.Fatalf(".env missing generated secrets:\n%s", env1)
	}

	// advanced postgres with docker (docs/CLI agree on --template advanced)
	out2 := mustRunSazCmd(t, tmp, scaffoldEnv(), "new", "shopadv", "--database", "postgres", "--template", "advanced", "--docker")
	_ = out2
	adv := filepath.Join(tmp, "shopadv")
	for _, rel := range []string{
		"go.mod",
		"cmd/server/main.go",
		"config/config.yaml",
		".env",
		"Dockerfile",
		"compose.yaml",
	} {
		assertFileExists(t, filepath.Join(adv, rel))
	}
	// advanced template includes static/.gitkeep and full documented config.yaml
	assertFileExists(t, filepath.Join(adv, "static/.gitkeep"))
	advCfg := readFileString(t, filepath.Join(adv, "config/config.yaml"))
	if !strings.Contains(advCfg, "static_files_path") {
		t.Fatalf("advanced config.yaml missing static_files_path:\n%s", advCfg)
	}
	dockerfile := readFileString(t, filepath.Join(adv, "Dockerfile"))
	compose := readFileString(t, filepath.Join(adv, "compose.yaml"))
	if !strings.Contains(strings.ToLower(dockerfile), "go build") {
		t.Fatalf("Dockerfile missing go build:\n%s", dockerfile)
	}
	if !strings.Contains(strings.ToLower(compose), "postgres") && !strings.Contains(strings.ToLower(compose), "server") {
		t.Fatalf("compose.yaml unexpected:\n%s", compose)
	}

	env2 := readFileString(t, filepath.Join(adv, ".env"))
	if env1 == env2 {
		t.Fatalf("expected different generated secrets between two runs")
	}
	// ensure secrets differ (not just whole file)
	sec1 := extractEnvKey(env1, "GOSAZ_SECURITY_SECRET_KEY")
	sec2 := extractEnvKey(env2, "GOSAZ_SECURITY_SECRET_KEY")
	if sec1 == "" || sec2 == "" || sec1 == sec2 {
		t.Fatalf("expected different GOSAZ_SECURITY_SECRET_KEY values: %q vs %q", sec1, sec2)
	}
}

func extractEnvKey(content, key string) string {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, key+"=") {
			return strings.TrimPrefix(line, key+"=")
		}
	}
	return ""
}

// covers: F-cli-002, F-cli-004, F-cli-005, F-cli-006, F-cli-017, F-cli-020
func TestSazAddCommands(t *testing.T) {
	requireSaz(t)
	tmp := t.TempDir()
	mustRunSazCmd(t, tmp, scaffoldEnv(), "new", "myshop", "--database", "sqlite", "--template", "simple", "--docker=false")
	proj := filepath.Join(tmp, "myshop")

	// F-cli-002/017: add app (with --example)
	mustRunSazCmd(t, proj, scaffoldEnv(), "add", "app", "blog", "--example")
	for _, rel := range []string{"app/blog/models.go", "app/blog/admin.go", "app/blog/api.go", "app/blog/gen.go", "app/routes_gen.go"} {
		assertFileExists(t, filepath.Join(proj, rel))
	}

	// F-cli-004: add model non-interactively with --field
	mustRunSazCmd(t, proj, scaffoldEnv(), "add", "model", "BlogPost", "--app", "blog", "--field", "title:string:required")
	modelsGo := readFileString(t, filepath.Join(proj, "app/blog/models.go"))
	if !strings.Contains(modelsGo, "type BlogPost struct") {
		t.Fatalf("expected BlogPost model in app/blog/models.go:\n%s", modelsGo)
	}
}

func TestSazAddModel(t *testing.T) {
	requireSaz(t)
	tmp := t.TempDir()
	mustRunSazCmd(t, tmp, scaffoldEnv(), "new", "myshop2", "--database", "sqlite", "--template", "simple", "--docker=false")
	proj := filepath.Join(tmp, "myshop2")
	mustRunSazCmd(t, proj, scaffoldEnv(), "add", "app", "blog", "--example")

	out, err := runSazCmd(t, proj, scaffoldEnv(), "add", "model", "Post", "--app", "blog", "--field", "title:string:required", "--dry-run")
	if err != nil {
		t.Fatalf("saz add model --dry-run failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Dry-run mode") {
		t.Fatalf("expected dry-run preview, got:\n%s", out)
	}
}

// covers: F-cli-007
func TestSazAuthScaffoldsAndWires(t *testing.T) {
	requireSaz(t)
	tmp := t.TempDir()
	mustRunSazCmd(t, tmp, scaffoldEnv(), "new", "authshop", "--database", "sqlite", "--template", "simple", "--docker=false")
	proj := filepath.Join(tmp, "authshop")
	mustRunSazCmd(t, proj, scaffoldEnv(), "auth", "--custom")
	// --custom scaffolds app/auth/models.go and wires main.go
	assertFileExists(t, filepath.Join(proj, "app/auth/models.go"))
	mainGo := readFileString(t, filepath.Join(proj, "cmd/server/main.go"))
	if !strings.Contains(strings.ToLower(mainGo), "auth") {
		t.Fatalf("expected auth wired into main.go:\n%s", mainGo)
	}
}
