package layers

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// sqlHome is where SQL may live, keyed by folder under go/. A file elsewhere with a statement is in sql_baseline.json, which only shrinks.
var sqlHome = map[string]struct {
	writes bool
	why    string
}{
	"data":           {true, "the tables and every write live here"},
	"internal/reads": {false, "the views' queries: reads only"},
	"kit/store":      {true, "the store engine (open, migrate, schema_version), below data in the module graph"},
}

var (
	sqlStart = regexp.MustCompile(`^(SELECT|WITH|INSERT|UPDATE|DELETE|REPLACE|CREATE|ALTER|DROP|PRAGMA)\s`)
	sqlWrite = regexp.MustCompile(`\b(INSERT|UPDATE|DELETE)\b`)
)

type sqlCount struct {
	Reads  int `json:"reads"`
	Writes int `json:"writes"`
}

// sqlStatements counts the string literals in a Go file that start an SQL statement, a Sprintf format included.
func sqlStatements(path string) (sqlCount, error) {
	var c sqlCount
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		return c, err
	}
	ast.Inspect(f, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		s, err := strconv.Unquote(lit.Value)
		if err != nil {
			return true
		}
		s = strings.TrimSpace(s)
		m := sqlStart.FindStringSubmatch(s)
		switch {
		case m == nil:
		case m[1] == "SELECT" || m[1] == "PRAGMA" || m[1] == "WITH" && !sqlWrite.MatchString(s):
			c.Reads++
		default:
			c.Writes++
		}
		return true
	})
	return c, nil
}

func sqlHomeOf(rel string) (string, bool) {
	for dir := filepath.ToSlash(filepath.Dir(rel)); dir != "."; dir = filepath.ToSlash(filepath.Dir(dir)) {
		if _, ok := sqlHome[dir]; ok {
			return dir, true
		}
	}
	return "", false
}

// sqlCounts walks go/ and counts the statements of each non-test file outside a home, and the writes inside a read-only home.
func sqlCounts(root string) (outside map[string]sqlCount, homeWrites map[string]int, err error) {
	outside, homeWrites = map[string]sqlCount{}, map[string]int{}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (d.Name() == "testdata" || strings.HasSuffix(d.Name(), "test") || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		c, err := sqlStatements(path)
		if err != nil || c == (sqlCount{}) {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if home, ok := sqlHomeOf(rel); ok {
			if !sqlHome[home].writes && c.Writes > 0 {
				homeWrites[rel] = c.Writes
			}
			return nil
		}
		outside[rel] = c
		return nil
	})
	return outside, homeWrites, err
}

// SQL stays in its homes: a file outside them holds no more statements than sql_baseline.json allows, and the baseline only shrinks.
func TestSQLStaysInItsHomes(t *testing.T) {
	root, _ := filepath.Abs("../..")
	outside, homeWrites, err := sqlCounts(root)
	if err != nil {
		t.Fatal(err)
	}
	for rel, n := range homeWrites {
		home, _ := sqlHomeOf(rel)
		t.Errorf("%s holds %d write statement(s), but %s is a read-only home (%s): move the write to go/data", rel, n, home, sqlHome[home].why)
	}
	b, err := os.ReadFile("sql_baseline.json")
	if err != nil {
		t.Fatal(err)
	}
	var base map[string]sqlCount
	if err := json.Unmarshal(b, &base); err != nil {
		t.Fatal(err)
	}
	var paths []string
	for rel := range outside {
		paths = append(paths, rel)
	}
	for rel := range base {
		if _, ok := outside[rel]; !ok {
			paths = append(paths, rel)
		}
	}
	sort.Strings(paths)
	for _, rel := range paths {
		got := outside[rel]
		want, listed := base[rel]
		switch {
		case !listed:
			t.Errorf("%s holds %s outside the SQL homes (%s): put it in go/data, or a read of a view in internal/reads", rel, sqlDesc(got), homeList())
		case got.Reads > want.Reads || got.Writes > want.Writes:
			t.Errorf("%s holds %s, more than its baseline's %s: put the new statement in go/data, or a read of a view in internal/reads", rel, sqlDesc(got), sqlDesc(want))
		case got == (sqlCount{}):
			t.Errorf("%s holds no statement now: remove its entry from internal/layers/sql_baseline.json", rel)
		case got != want:
			t.Errorf("%s holds fewer statements than its baseline: write {\"reads\": %d, \"writes\": %d} for it in internal/layers/sql_baseline.json", rel, got.Reads, got.Writes)
		}
	}
}

func sqlDesc(c sqlCount) string {
	return fmt.Sprintf("%d read(s) and %d write(s)", c.Reads, c.Writes)
}

func homeList() string {
	var h []string
	for dir := range sqlHome {
		h = append(h, dir)
	}
	sort.Strings(h)
	return strings.Join(h, ", ")
}
