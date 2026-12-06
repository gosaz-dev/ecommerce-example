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
	// advanced template adds domain/infra/pkg over simple
	for _, rel := range []string{"domain", "infra", "pkg"} {
		assertFileExists(t, filepath.Join(adv, rel))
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
	for _, rel := range []string{"app/blog/models.go", "app/blog/admin.go", "app/blog/api.go"} {
		assertFileExists(t, filepath.Join(proj, rel))
	}
	// F-cli-020: example model not registered with admin site
	adminGo := readFileString(t, filepath.Join(proj, "app/blog/admin.go"))
	if strings.Contains(adminGo, "RegisterWithSite") {
		// allow only comments? No - claim says does not register.
		t.Fatalf("F-cli-020: example app admin.go should not register model with admin site:\n%s", adminGo)
	}

	// F-cli-004 kebab-case name gives valid Go identifier
	mustRunSazCmd(t, proj, scaffoldEnv(), "add", "api", "blog-post", "--app", "blog", "--model", "BlogPost")
	// api may be added to api.go or a new file
	candidates, _ := filepath.Glob(filepath.Join(proj, "app/blog/*.go"))
	foundIdent := false
	for _, m := range candidates {
		b := readFileString(t, m)
		if strings.Contains(b, "BlogPost") || strings.Contains(b, "blogPost") {
			foundIdent = true
			for _, line := range strings.Split(b, "\n") {
				if strings.HasPrefix(strings.TrimSpace(line), "func ") || strings.HasPrefix(strings.TrimSpace(line), "type ") {
					if strings.Contains(line, "blog-post") {
						t.Fatalf("kebab-case leaked into Go identifier: %s", line)
					}
				}
			}
		}
	}
	if !foundIdent {
		t.Fatalf("expected Go identifier derived from blog-post in app/blog/*.go: %v", candidates)
	}

	// F-cli-005
	mustRunSazCmd(t, proj, scaffoldEnv(), "add", "handler", "healthz", "--app", "blog", "--method", "GET", "--path", "/healthz")
	foundHandler := false
	for _, m := range candidates {
		b := readFileString(t, m)
		if strings.Contains(strings.ToLower(b), "healthz") {
			foundHandler = true
			break
		}
	}
	// re-glob in case new file was created
	if !foundHandler {
		c2, _ := filepath.Glob(filepath.Join(proj, "app/blog/*.go"))
		for _, m := range c2 {
			b := readFileString(t, m)
			if strings.Contains(strings.ToLower(b), "healthz") {
				foundHandler = true
				break
			}
		}
	}
	if !foundHandler {
		c2, _ := filepath.Glob(filepath.Join(proj, "app/blog/*.go"))
		t.Fatalf("expected handler healthz in app/blog, got %v", c2)
	}

	// F-cli-006
	mustRunSazCmd(t, proj, scaffoldEnv(), "add", "service", "Notifier", "--app", "blog")
	foundSvc := false
	c2, _ := filepath.Glob(filepath.Join(proj, "app/blog/*.go"))
	for _, m := range c2 {
		b := readFileString(t, m)
		if strings.Contains(b, "Notifier") {
			foundSvc = true
			break
		}
	}
	if !foundSvc {
		t.Fatalf("expected service Notifier in app/blog, got files %v", c2)
	}
}

func TestSazAddModel(t *testing.T) {
	requireSaz(t)
	tmp := t.TempDir()
	mustRunSazCmd(t, tmp, scaffoldEnv(), "new", "myshop2", "--database", "sqlite", "--template", "simple", "--docker=false")
	proj := filepath.Join(tmp, "myshop2")
	mustRunSazCmd(t, proj, scaffoldEnv(), "add", "app", "blog", "--example")

	// Dry-run is non-interactive but does not create the model (preview only).
	out, err := runSazCmd(t, proj, scaffoldEnv(), "add", "model", "Post", "--app", "blog", "--dry-run")
	if err != nil {
		t.Fatalf("saz add model --dry-run failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Dry-run mode") {
		t.Fatalf("expected dry-run preview, got:\n%s", out)
	}
	// Non-dry-run requires interactive field prompts (survey); no non-interactive flag.
	t.Skip("framework bug gosaz-dev/gosaz#570: saz add model needs a TTY for field prompts")
}

// covers: F-cli-007
func TestSazAuthScaffoldsAndWires(t *testing.T) {
	requireSaz(t)
	tmp := t.TempDir()
	mustRunSazCmd(t, tmp, scaffoldEnv(), "new", "authshop", "--database", "sqlite", "--template", "simple", "--docker=false")
	proj := filepath.Join(tmp, "authshop")
	mustRunSazCmd(t, proj, scaffoldEnv(), "auth")
	// should scaffold app/auth
	assertFileExists(t, filepath.Join(proj, "app/auth"))
	// main.go should be wired (contains auth reference)
	mainGo := readFileString(t, filepath.Join(proj, "cmd/server/main.go"))
	if !strings.Contains(strings.ToLower(mainGo), "auth") {
		t.Fatalf("expected auth wired into main.go:\n%s", mainGo)
	}

	// silently skip if root main.go does not exist (must be inside a project root)
	nomain := filepath.Join(tmp, "nomain")
	if err := os.MkdirAll(filepath.Join(nomain, "cmd", "server"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nomain, "go.mod"), []byte("module example.com/nomain\n\ngo 1.25\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// run in dir without root main.go
	out2, err := runSazCmd(t, nomain, scaffoldEnv(), "auth")
	if err != nil {
		// docs claim says silently skipping if root main.go does not exist.
		if strings.Contains(string(out2), "project root not found") {
			t.Fatalf("saz auth errors when main.go missing (claims silent skip) but also needs project root context; got: %s", strings.TrimSpace(string(out2)))
		}
		t.Fatalf("F-cli-007: saz auth should silently skip when root main.go missing, got err=%v\n%s", err, out2)
	}
}
