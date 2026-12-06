package deployment_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/gosaz-dev/gosaz/stores"
)

func findModuleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if info, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil && !info.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

func gosazModCache(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("go", "env", "GOMODCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// covers: F-deployment-001
func TestStoresDefaultQueryTimeout(t *testing.T) {
	if stores.DefaultQueryTimeout != 2*time.Second {
		t.Fatalf("expected DefaultQueryTimeout 2s, got %v", stores.DefaultQueryTimeout)
	}
	// API surface: throttle and lockout stores expose WithTimeout (used by stores to bound queries).
	var _ interface {
		WithTimeout(time.Duration) *stores.RateLimiter
	} = (*stores.RateLimiter)(nil)
	var _ interface {
		WithTimeout(time.Duration) *stores.LoginAttempts
	} = (*stores.LoginAttempts)(nil)
}

// covers: F-deployment-004
func TestBuildCmdServerCGOEnabled0(t *testing.T) {
	root := findModuleRoot(t)
	outBin := filepath.Join(t.TempDir(), "server")
	cmd := exec.Command("go", "build", "-o", outBin, "./cmd/server")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("CGO_ENABLED=0 go build ./cmd/server failed: %v\n%s", err, out)
	}
	st, err := os.Stat(outBin)
	if err != nil {
		t.Fatalf("built binary missing: %v", err)
	}
	if st.Size() == 0 {
		t.Fatalf("built binary is empty")
	}
	_ = runtime.GOOS
}

// covers: F-deployment-005, F-deployment-006
func TestGosazGoDirective(t *testing.T) {
	cache := gosazModCache(t)
	// use module version from go.mod require line
	root := findModuleRoot(t)
	gomod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	version := ""
	for _, line := range strings.Split(string(gomod), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "github.com/gosaz-dev/gosaz ") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				version = fields[1]
				break
			}
		}
	}
	if version == "" {
		t.Fatalf("could not find gosaz version in go.mod")
	}
	modGoMod := filepath.Join(cache, "github.com/gosaz-dev/gosaz@"+version, "go.mod")
	b, err := os.ReadFile(modGoMod)
	if err != nil {
		t.Fatalf("read gosaz go.mod: %v", err)
	}
	goLine := ""
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "go ") {
			goLine = strings.TrimPrefix(line, "go ")
			break
		}
	}
	if goLine == "" {
		t.Fatalf("go directive not found in %s", modGoMod)
	}
	// expect >= 1.26.11
	if !goVersionAtLeast(goLine, "1.26.11") {
		t.Fatalf("gosaz go directive is %q, want >= 1.26.11", goLine)
	}
}

func goVersionAtLeast(have, want string) bool {
	parse := func(v string) (int, int, int) {
		v = strings.TrimPrefix(v, "go")
		parts := strings.Split(v, ".")
		num := func(i int) int {
			if i >= len(parts) {
				return 0
			}
			n := 0
			for _, c := range parts[i] {
				if c < '0' || c > '9' {
					break
				}
				n = n*10 + int(c-'0')
			}
			return n
		}
		return num(0), num(1), num(2)
	}
	h1, h2, h3 := parse(have)
	w1, w2, w3 := parse(want)
	if h1 != w1 {
		return h1 > w1
	}
	if h2 != w2 {
		return h2 > w2
	}
	return h3 >= w3
}
