package testingkit_test

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"

	apitesting "github.com/gosaz-dev/gosaz/api/testing"
	"github.com/gosaz-dev/gosaz/db"
	"github.com/gosaz-dev/gosaz/server"
	"github.com/gosaz-dev/gosaz/stores/storestest"
)

// covers: F-testing-002
func TestNewDBWithDriverInMemorySQLite(t *testing.T) {
	database, err := db.NewDBWithDriver("sqlite3", ":memory:", db.WithMaxOpenConns(1))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if err := database.Ping(context.Background()); err != nil {
		t.Fatalf("ping: %v", err)
	}
	if _, err := database.Exec("CREATE TABLE t(id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatalf("create table: %v", err)
	}
	if _, err := database.Exec("INSERT INTO t(id) VALUES(1)"); err != nil {
		t.Fatalf("insert: %v", err)
	}
	var n int
	if err := database.QueryRow("SELECT COUNT(*) FROM t").Scan(&n); err != nil {
		t.Fatalf("select: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 row, got %d", n)
	}
}

// covers: F-testing-004
func TestAPITestingClientAgainstTinyRouter(t *testing.T) {
	router := server.NewRouter()
	router.Get("/ping", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	router.Post("/echo", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"created":true}`))
	})

	client := apitesting.NewAPIClient(router)
	client.SetHeader("X-Test", "1")

	resp := client.Get("/ping")
	if resp.Status() != http.StatusOK {
		t.Fatalf("GET /ping status=%d body=%s", resp.Status(), string(resp.Body))
	}
	if v, _ := resp.JSON()["ok"].(bool); !v {
		t.Fatalf("expected ok=true, got %v body=%s", resp.JSON(), string(resp.Body))
	}

	resp2 := client.Post("/echo", map[string]any{"name": "x"})
	if resp2.Status() != http.StatusCreated {
		t.Fatalf("POST /echo status=%d body=%s", resp2.Status(), string(resp2.Body))
	}
}

// covers: F-testing-005
func TestStorestestHelpers(t *testing.T) {
	// OpenMemory + Migrate exercise the documented helpers.
	db := storestest.OpenMemory(t)
	storestest.Migrate(t, db)
	// verify a framework store table exists (gosaz_sessions or similar via stores API surface)
	// After migrate, we should be able to query the sessions table name used by stores.
	rows, err := db.QueryContext(context.Background(), `SELECT name FROM sqlite_master WHERE type='table'`)
	if err != nil {
		t.Fatalf("query sqlite_master: %v", err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, n := range names {
		if strings.Contains(n, "gosaz") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected gosaz framework tables after Migrate, got: %v", names)
	}
}

func TestHelperRequireDBInner(t *testing.T) {
	if os.Getenv("GOSAZ_TEST_INNER_REQUIRE_DB") != "1" {
		t.Skip("helper")
	}
	// When inner mode is on, this should fail (not skip) because GOSAZ_REQUIRE_DB=1
	// and no postgres URL is configured.
	storestest.PostgresURL(t)
}

// covers: F-testing-003
func TestRequireDBMakesMissingPostgresFail(t *testing.T) {
	// Run the inner test in a subprocess with GOSAZ_REQUIRE_DB=1 and no DB URL.
	cmd := exec.Command(os.Args[0], "-test.run=TestHelperRequireDBInner$", "-test.count=1")
	cmd.Env = filterEnv(os.Environ(), func(k string) bool {
		return strings.HasPrefix(k, "GOSAZ_TEST_DATABASE_URL") || strings.HasPrefix(k, "DATABASE_URL") || strings.HasPrefix(k, "GOSAZ_REQUIRE_DB") || k == "GOSAZ_TEST_INNER_REQUIRE_DB"
	})
	cmd.Env = append(cmd.Env, "GOSAZ_REQUIRE_DB=1", "GOSAZ_TEST_INNER_REQUIRE_DB=1")
	out, err := cmd.CombinedOutput()
	s := string(out)
	if err == nil {
		t.Fatalf("expected failure when GOSAZ_REQUIRE_DB=1 and no postgres configured, got success:\n%s", s)
	}
	if !strings.Contains(s, "FAIL") {
		t.Fatalf("expected FAIL in output:\n%s", s)
	}
	if strings.Contains(s, "SKIP") && !strings.Contains(s, "FAIL") {
		t.Fatalf("expected failure not skip:\n%s", s)
	}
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
