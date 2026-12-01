package catalog_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"unicode"
)

type catalogEntry struct {
	ID      string `json:"id"`
	Area    string `json:"area"`
	Feature string `json:"feature"`
	Claim   string `json:"claim"`
	Source  string `json:"source"`
	Surface string `json:"surface"`
}

type coverRef struct {
	ID   string
	File string
	Line int
}

type areaSummary struct {
	Area    string
	Total   int
	Covered int
	Waived  int
	Missing []catalogEntry
}

func TestEveryFeatureCovered(t *testing.T) {
	catalogDir, repoRoot := locateDirs(t)

	entries, byID, err := loadCatalog(filepath.Join(catalogDir, "catalog.jsonl"))
	if err != nil {
		t.Fatalf("load catalog.jsonl: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("catalog.jsonl is empty")
	}

	waivers, err := loadWaivers(filepath.Join(catalogDir, "waivers.json"), byID)
	if err != nil {
		t.Fatalf("load waivers.json: %v", err)
	}

	covered, unknownRefs, err := collectCoveredIDs(repoRoot, byID)
	if err != nil {
		t.Fatalf("scan test files for coverage annotations: %v", err)
	}
	if len(unknownRefs) > 0 {
		var b strings.Builder
		b.WriteString("unknown feature ids referenced in test coverage comments:\n")
		for _, ref := range unknownRefs {
			fmt.Fprintf(&b, "  %s:%d: %s\n", ref.File, ref.Line, ref.ID)
		}
		t.Fatal(b.String())
	}

	summaries, totalCovered, totalWaived, totalMissing := summarizeCoverage(entries, covered, waivers)
	report := renderMarkdownReport(summaries, len(entries), totalCovered, totalWaived, totalMissing)

	if os.Getenv("FORGE_COVERAGE_REPORT") == "1" {
		reportPath := filepath.Join(catalogDir, "coverage.md")
		if err := os.WriteFile(reportPath, []byte(report), 0o644); err != nil {
			t.Fatalf("write coverage report %s: %v", reportPath, err)
		}
	}

	if totalMissing > 0 && os.Getenv("FORGE_COVERAGE_STRICT") == "1" {
		t.Fatalf("feature coverage incomplete (%d/%d missing)\n\n%s", totalMissing, len(entries), report)
	}

	t.Logf("\n%s", report)
}

func locateDirs(t *testing.T) (catalogDir, repoRoot string) {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	catalogDir = filepath.Dir(file)
	repoRoot = filepath.Clean(filepath.Join(catalogDir, "..", ".."))
	return catalogDir, repoRoot
}

func loadCatalog(path string) ([]catalogEntry, map[string]catalogEntry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	var entries []catalogEntry
	byID := make(map[string]catalogEntry)
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var entry catalogEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			return nil, nil, fmt.Errorf("line %d: invalid JSON: %w", lineNum, err)
		}
		if entry.ID == "" {
			return nil, nil, fmt.Errorf("line %d: missing id", lineNum)
		}
		if entry.Area == "" {
			return nil, nil, fmt.Errorf("line %d: id %q missing area", lineNum, entry.ID)
		}
		if _, dup := byID[entry.ID]; dup {
			return nil, nil, fmt.Errorf("line %d: duplicate catalog id %q", lineNum, entry.ID)
		}
		byID[entry.ID] = entry
		entries = append(entries, entry)
	}
	if err := scanner.Err(); err != nil {
		return nil, nil, fmt.Errorf("scan %s: %w", path, err)
	}
	return entries, byID, nil
}

func loadWaivers(path string, byID map[string]catalogEntry) (map[string]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var waivers map[string]string
	if err := json.Unmarshal(raw, &waivers); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	for id, reason := range waivers {
		if _, ok := byID[id]; !ok {
			return nil, fmt.Errorf("waiver references unknown catalog id %q", id)
		}
		if strings.TrimSpace(reason) == "" {
			return nil, fmt.Errorf("waiver for %q must provide a non-empty reason", id)
		}
	}
	return waivers, nil
}

func collectCoveredIDs(root string, byID map[string]catalogEntry) (map[string][]coverRef, []coverRef, error) {
	covered := make(map[string][]coverRef)
	var unknown []coverRef

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			rel = path
		}

		refs, err := parseCoversFromFile(path, rel)
		if err != nil {
			return err
		}
		for _, ref := range refs {
			if _, ok := byID[ref.ID]; !ok {
				unknown = append(unknown, ref)
				continue
			}
			covered[ref.ID] = append(covered[ref.ID], ref)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}

	sort.Slice(unknown, func(i, j int) bool {
		if unknown[i].File != unknown[j].File {
			return unknown[i].File < unknown[j].File
		}
		if unknown[i].Line != unknown[j].Line {
			return unknown[i].Line < unknown[j].Line
		}
		return unknown[i].ID < unknown[j].ID
	})

	return covered, unknown, nil
}

func parseCoversFromFile(path, displayPath string) ([]coverRef, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", displayPath, err)
	}

	var refs []coverRef
	for _, group := range file.Comments {
		for _, comment := range group.List {
			startLine := fset.Position(comment.Pos()).Line
			lines := commentLines(comment.Text)
			for idx, line := range lines {
				ids := extractCoversIDs(line)
				for _, id := range ids {
					refs = append(refs, coverRef{
						ID:   id,
						File: displayPath,
						Line: startLine + idx,
					})
				}
			}
		}
	}
	return refs, nil
}

func commentLines(text string) []string {
	if strings.HasPrefix(text, "//") {
		return []string{strings.TrimPrefix(text, "//")}
	}
	text = strings.TrimPrefix(text, "/*")
	text = strings.TrimSuffix(text, "*/")
	rawLines := strings.Split(text, "\n")
	out := make([]string, 0, len(rawLines))
	for _, l := range rawLines {
		l = strings.TrimSpace(l)
		l = strings.TrimPrefix(l, "*")
		out = append(out, l)
	}
	return out
}

func extractCoversIDs(commentLine string) []string {
	trimmed := strings.TrimSpace(commentLine)
	const prefix = "covers:"
	if len(trimmed) < len(prefix) || !strings.EqualFold(trimmed[:len(prefix)], prefix) {
		return nil
	}
	rest := strings.TrimSpace(trimmed[len(prefix):])
	if rest == "" {
		return nil
	}
	return strings.FieldsFunc(rest, func(r rune) bool {
		return r == ',' || unicode.IsSpace(r)
	})
}

func summarizeCoverage(
	entries []catalogEntry,
	covered map[string][]coverRef,
	waivers map[string]string,
) (summaries []areaSummary, totalCovered, totalWaived, totalMissing int) {
	byArea := make(map[string]*areaSummary)
	for _, e := range entries {
		s, ok := byArea[e.Area]
		if !ok {
			s = &areaSummary{Area: e.Area}
			byArea[e.Area] = s
		}
		s.Total++
		if len(covered[e.ID]) > 0 {
			s.Covered++
			totalCovered++
		} else if _, waived := waivers[e.ID]; waived {
			s.Waived++
			totalWaived++
		} else {
			s.Missing = append(s.Missing, e)
			totalMissing++
		}
	}

	areas := make([]string, 0, len(byArea))
	for area := range byArea {
		areas = append(areas, area)
	}
	sort.Strings(areas)

	summaries = make([]areaSummary, 0, len(areas))
	for _, area := range areas {
		s := byArea[area]
		sort.Slice(s.Missing, func(i, j int) bool {
			return s.Missing[i].ID < s.Missing[j].ID
		})
		summaries = append(summaries, *s)
	}
	return summaries, totalCovered, totalWaived, totalMissing
}

func renderMarkdownReport(
	summaries []areaSummary,
	total, totalCovered, totalWaived, totalMissing int,
) string {
	var b strings.Builder
	b.WriteString("# Feature Coverage Report\n\n")
	b.WriteString("| Area | Total | Covered | Waived | Missing |\n")
	b.WriteString("| --- | ---: | ---: | ---: | ---: |\n")
	for _, s := range summaries {
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %d |\n", s.Area, s.Total, s.Covered, s.Waived, len(s.Missing))
	}
	fmt.Fprintf(&b, "| **Total** | **%d** | **%d** | **%d** | **%d** |\n", total, totalCovered, totalWaived, totalMissing)

	if totalMissing > 0 {
		b.WriteString("\n## Missing Features by Area\n")
		for _, s := range summaries {
			if len(s.Missing) == 0 {
				continue
			}
			fmt.Fprintf(&b, "\n### %s (%d missing)\n", s.Area, len(s.Missing))
			for _, e := range s.Missing {
				fmt.Fprintf(&b, "- `%s`: %s\n", e.ID, e.Feature)
			}
		}
	}

	return b.String()
}

func TestCatalogMatrixHelpers(t *testing.T) {
	t.Run("rejects duplicate ids and bad json", func(t *testing.T) {
		tmp := t.TempDir()

		dupPath := filepath.Join(tmp, "dup.jsonl")
		dupData := `{"id":"F-api-001","area":"api","feature":"a","claim":"c","source":"s","surface":"http"}` + "\n" +
			`{"id":"F-api-001","area":"api","feature":"b","claim":"c","source":"s","surface":"http"}` + "\n"
		if err := os.WriteFile(dupPath, []byte(dupData), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := loadCatalog(dupPath); err == nil {
			t.Fatal("expected duplicate id error, got nil")
		}

		badPath := filepath.Join(tmp, "bad.jsonl")
		if err := os.WriteFile(badPath, []byte("{not-json}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := loadCatalog(badPath); err == nil {
			t.Fatal("expected bad JSON error, got nil")
		}
	})

	t.Run("collects covers comments, skips .git, flags unknown ids", func(t *testing.T) {
		tmp := t.TempDir()
		byID := map[string]catalogEntry{
			"F-api-001": {ID: "F-api-001", Area: "api", Feature: "first"},
			"F-api-002": {ID: "F-api-002", Area: "api", Feature: "second"},
			"F-orm-001": {ID: "F-orm-001", Area: "orm", Feature: "third"},
		}

		goodTest := "package sample_test\n\n// " + "covers: F-api-001, F-api-002\n// " + "covers: F-bad-999\nfunc TestSample() {}\n"
		if err := os.WriteFile(filepath.Join(tmp, "sample_test.go"), []byte(goodTest), 0o644); err != nil {
			t.Fatal(err)
		}

		// File inside .git must be skipped even though it ends in _test.go.
		gitDir := filepath.Join(tmp, ".git")
		if err := os.MkdirAll(gitDir, 0o755); err != nil {
			t.Fatal(err)
		}
		ignoredTest := "package ignored_test\n\n// " + "covers: F-ignored-001\nfunc TestIgnored() {}\n"
		if err := os.WriteFile(filepath.Join(gitDir, "ignored_test.go"), []byte(ignoredTest), 0o644); err != nil {
			t.Fatal(err)
		}

		covered, unknown, err := collectCoveredIDs(tmp, byID)
		if err != nil {
			t.Fatalf("collectCoveredIDs: %v", err)
		}
		if len(covered["F-api-001"]) != 1 || len(covered["F-api-002"]) != 1 {
			t.Fatalf("expected F-api-001 and F-api-002 to be covered, got %v", covered)
		}
		if len(unknown) != 1 || unknown[0].ID != "F-bad-999" {
			t.Fatalf("expected single unknown id F-bad-999, got %+v", unknown)
		}

		entries := []catalogEntry{byID["F-api-001"], byID["F-api-002"], byID["F-orm-001"]}
		waivers := map[string]string{"F-orm-001": "requires external infra"}
		summaries, totalCovered, totalWaived, totalMissing := summarizeCoverage(entries, covered, waivers)
		if totalCovered != 2 || totalWaived != 1 || totalMissing != 0 || len(summaries) != 2 {
			t.Fatalf("unexpected summary counts: covered=%d waived=%d missing=%d areas=%d",
				totalCovered, totalWaived, totalMissing, len(summaries))
		}
	})
}
