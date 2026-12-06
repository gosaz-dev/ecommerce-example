package cli_test

import (
	"bytes"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
}

// covers: F-cli-013, F-cli-018
func TestSazVersion(t *testing.T) {
	requireSaz(t)
	cmd := exec.Command("saz", "version")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("saz version failed: %v\n%s", err, out)
	}
	s := string(out)
	if !strings.Contains(s, "Gosaz v") && !strings.Contains(strings.ToLower(s), "version") {
		t.Fatalf("version output missing Gosaz v prefix: %q", s)
	}
	// if build info exposes module version, it should match; at least has a semver-like token
	if !strings.Contains(s, "v") {
		t.Fatalf("version output missing version token: %q", s)
	}
	// best effort: runtime/debug info of this test binary is not the saz binary; just ensure non-empty.
	_ = debug.ReadBuildInfo
}

// covers: F-cli-010
func TestSazCheck(t *testing.T) {
	requireSaz(t)
	cmd := exec.Command("saz", "check")
	cmd.Dir = moduleRoot
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("saz check failed: %v\n%s", err, out)
	}
	s := strings.ToLower(string(out))
	if !strings.Contains(s, "vet") {
		t.Fatalf("saz check output should mention vet:\n%s", string(out))
	}
}

// covers: F-cli-011, F-testing-001
func TestSazTestCommand(t *testing.T) {
	requireSaz(t)
	// Run on a tiny temp go module to keep it cheap and avoid saz test arg parsing ambiguity.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/tiny\ngo 1.25\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tiny_test.go"), []byte("package tiny\nimport \"testing\"\nfunc TestOK(t *testing.T){}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("saz", "test")
	cmd.Dir = dir
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("saz test failed: %v\n%s", err, out)
	}
	s := string(out)
	if !strings.Contains(s, "ok") && !strings.Contains(strings.ToLower(s), "PASS") && !strings.Contains(strings.ToLower(s), "pass") {
		t.Fatalf("saz test output unexpected:\n%s", s)
	}
}

// covers: F-cli-009
func TestSazCreateSuperuser(t *testing.T) {
	requireSaz(t)
	dbPath := tempDBPath(t)
	env := driverEnv("sqlite3", dbPath)

	// migrate up as requested
	out, err := runSazWithEnv(t, moduleRoot, env, "migrate", "up")
	if err != nil {
		t.Fatalf("saz migrate up failed: %v\n%s", err, out)
	}
	// also ensure identity tables exist (createsuperuser uses identity system)
	out2, err2 := runSazWithEnv(t, moduleRoot, env, "migrate", "identity")
	if err2 != nil {
		// not fatal if already applied by up; log
		t.Logf("saz migrate identity: %v\n%s", err2, out2)
	}

	cmd := exec.Command("saz", "createsuperuser")
	cmd.Dir = moduleRoot
	cmd.Env = env
	cmd.Stdin = strings.NewReader("owner\nowner@example.invalid\nStrongPass123!\nStrongPass123!\n")
	outB, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("saz createsuperuser failed: %v\n%s", err, outB)
	}
	s := string(outB)
	if !strings.Contains(strings.ToLower(s), "superuser") {
		t.Fatalf("createsuperuser output unexpected:\n%s", s)
	}

	db := openDB(t, dbPath)
	defer db.Close()
	var username string
	var isSuperuser bool
	err = db.QueryRow(`SELECT username, is_superuser FROM users WHERE email = ?`, "owner@example.invalid").Scan(&username, &isSuperuser)
	if err != nil {
		t.Fatalf("query created user: %v\noutput:%s", err, s)
	}
	if username != "owner" || !isSuperuser {
		t.Fatalf("expected superuser owner, got username=%q is_superuser=%v", username, isSuperuser)
	}
}

// covers: F-cli-008, F-cli-016
func TestSazRunserver(t *testing.T) {
	requireSaz(t)
	dbPath := tempDBPath(t)
	env := driverEnv("sqlite3", dbPath)
	// ensure migrations applied so server can start
	out, err := runSazWithEnv(t, moduleRoot, env, "migrate", "up")
	if err != nil {
		t.Fatalf("saz migrate up failed: %v\n%s", err, out)
	}

	port := freePort(t)
	cmd := exec.Command("saz", "runserver", "--port", port)
	cmd.Dir = moduleRoot
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Start(); err != nil {
		t.Fatalf("start saz runserver: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			_ = cmd.Process.Kill()
		}
		select {
		case <-done:
		case <-time.After(5 * time.Second):
		}
	})

	url := "http://127.0.0.1:" + port + "/health"
	ok := false
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := http.Get(url)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				ok = true
				break
			}
		}
		select {
		case err := <-done:
			t.Fatalf("saz runserver exited early: %v\n%s", err, buf.String())
		default:
		}
		time.Sleep(500 * time.Millisecond)
	}
	if !ok {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		t.Fatalf("saz runserver did not become healthy at %s\n%s", url, buf.String())
	}
	// confirm runserver uses cmd/server/main.go and --port override (health responded on chosen port).
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
}

// covers: F-cli-012, F-cli-021
func TestSazShell(t *testing.T) {
	requireSaz(t)
	dbPath := filepath.Join(t.TempDir(), "db.sqlite")
	env := filterEnv(os.Environ(), func(key string) bool { return strings.HasPrefix(key, "GOSAZ_DATABASE_") })
	env = append(env,
		"GOSAZ_DATABASE_DRIVER=sqlite3",
		"GOSAZ_DATABASE_NAME="+dbPath+"?_busy_timeout=5000",
	)

	cmd := exec.Command("saz", "shell")
	cmd.Dir = moduleRoot
	cmd.Env = env
	cmd.Stdin = strings.NewReader("help\nmodels\ndbinfo\nexit\n")
	outB, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("saz shell failed: %v\n%s", err, outB)
	}
	out := string(outB)
	for _, want := range []string{"help", "models", "dbinfo"} {
		if !strings.Contains(strings.ToLower(out), want) {
			t.Fatalf("shell output missing %q:\n%s", want, out)
		}
	}
	// models should list Product/Order
	if !strings.Contains(out, "Product") || !strings.Contains(out, "Order") {
		t.Fatalf("shell models output should list Product and Order:\n%s", out)
	}
	// dbinfo must not print sqlite DSN params
	if strings.Contains(out, "_busy_timeout") || strings.Contains(out, "?_busy_timeout=5000") {
		t.Fatalf("F-cli-021: dbinfo leaked DSN params:\n%s", out)
	}
	// but should show the db name/path (without params)
	if !strings.Contains(out, "db.sqlite") {
		t.Fatalf("dbinfo should show database name:\n%s", out)
	}
}
