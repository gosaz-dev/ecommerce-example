package dbsetup

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/forgego/forge/db"
	"github.com/forgego/forge/stores"
)

var (
	identityColRe = regexp.MustCompile(`(?i)BIGINT\s+PRIMARY\s+KEY\s+GENERATED\s+ALWAYS\s+AS\s+IDENTITY`)
	numericRe     = regexp.MustCompile(`(?i)NUMERIC\(\d+,\s*\d+\)`)
	jsonbRe       = regexp.MustCompile(`(?i)\bJSONB\b`)
	nowRe         = regexp.MustCompile(`(?i)DEFAULT\s+now\(\)`)
	varcharRe     = regexp.MustCompile(`(?i)VARCHAR\(\d+\)`)
	doBlockRe     = regexp.MustCompile(`(?is)DO\s+\$\$.*?END\s+\$\$\s*;`)
	addUniqueRe   = regexp.MustCompile(`(?i)ALTER\s+TABLE\s+(\S+)\s+ADD\s+CONSTRAINT\s+(\S+)\s+UNIQUE\s*\(([^)]+)\)`)
)

// EnsureSchema applies framework store migrations and, for SQLite local/test
// databases, applies the embedded/local SQL migrations adapted for SQLite.
// On PostgreSQL, `forge migrate up` applies the SQL migrations directly, and
// this function still ensures framework stores are migrated.
func EnsureSchema(ctx context.Context, database *db.DB, migrationsDir string) error {
	if database == nil {
		return fmt.Errorf("database is nil")
	}

	if err := stores.Migrate(ctx, database); err != nil {
		return fmt.Errorf("migrate framework stores: %w", err)
	}

	// For PostgreSQL, check if migrations were already applied via `forge migrate up`.
	// If the `products` table does not exist yet (e.g., first `go run .` without manual CLI),
	// apply the .up.sql files idempotently.
	if database.Driver == "sqlite3" {
		return applySQLDir(ctx, database, migrationsDir, true)
	}
	return applySQLDir(ctx, database, migrationsDir, false)
}

func applySQLDir(ctx context.Context, database *db.DB, dir string, sqlite bool) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read migrations dir %s: %w", dir, err)
	}
	var upFiles []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".up.sql") {
			upFiles = append(upFiles, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(upFiles)

	for _, f := range upFiles {
		raw, err := os.ReadFile(f)
		if err != nil {
			return fmt.Errorf("read %s: %w", f, err)
		}
		sqlText := string(raw)
		if sqlite {
			sqlText = adaptPostgresToSQLite(sqlText)
		}
		for _, stmt := range splitSQLStatements(sqlText) {
			if _, err := database.ExecContext(ctx, stmt); err != nil {
				// Ignore benign duplicate index/table errors on re-run
				msg := strings.ToLower(err.Error())
				if strings.Contains(msg, "already exists") {
					continue
				}
				return fmt.Errorf("exec %s: %w\nSQL: %s", filepath.Base(f), err, stmt)
			}
		}
	}
	return nil
}

func adaptPostgresToSQLite(sqlText string) string {
	s := doBlockRe.ReplaceAllString(sqlText, "")
	s = addUniqueRe.ReplaceAllString(s, "CREATE UNIQUE INDEX IF NOT EXISTS $2 ON $1 ($3)")
	s = identityColRe.ReplaceAllString(s, "INTEGER PRIMARY KEY AUTOINCREMENT")
	s = numericRe.ReplaceAllString(s, "REAL")
	s = jsonbRe.ReplaceAllString(s, "TEXT")
	s = nowRe.ReplaceAllString(s, "DEFAULT CURRENT_TIMESTAMP")
	s = varcharRe.ReplaceAllString(s, "TEXT")
	return s
}

func splitSQLStatements(sqlText string) []string {
	lines := strings.Split(sqlText, "\n")
	var cleaned []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") {
			continue
		}
		if idx := strings.Index(line, "--"); idx >= 0 {
			// Keep inline comments out unless inside quotes
			before := line[:idx]
			if strings.Count(before, "'")%2 == 0 {
				line = before
			}
		}
		cleaned = append(cleaned, line)
	}
	rawStmts := strings.Split(strings.Join(cleaned, "\n"), ";")
	var out []string
	for _, st := range rawStmts {
		st = strings.TrimSpace(st)
		if st != "" {
			out = append(out, st)
		}
	}
	return out
}
