package layers

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The data layer: go/data writes the tables and internal/reads reads them. SQL anywhere else is a debt held in sqlFilesBaseline, and a
// table has one package that writes it; sharedTables are the tables still written from more than one. Both only shrink.

var dataLayer = []string{"data/", "internal/reads/"}

const sqlFilesBaseline = "testdata/sql-files.txt"

// sharedTables are the tables written from more than one package: the owner every other writer is to call, then those writers.
var sharedTables = map[string]struct {
	owner   string
	writers []string
}{
	"account_switch": {"data/db", []string{"internal/proposalwrites"}},
	"accounts":       {"data/team", []string{"accounts/usage", "data/team/teamtest"}},
	"agent_state": {"data/db", []string{"data/team", "internal/daemon", "internal/hooks", "internal/placement", "internal/proposalwrites", "scheduler/lifecycle",
		"scheduler/worktreepool", "taskboard/taskwrites"}},
	"agents":             {"data/team", []string{"data/team/teamtest"}},
	"cursors":            {"data/db", []string{"data/stream", "internal/hooks", "taskboard/rulesfold", "taskboard/supervisor"}},
	"events":             {"data/db", []string{"internal/hooks", "protocol/rpc", "scheduler/tick", "taskboard/taskwrites"}},
	"meta":               {"data/db", []string{"internal/adminwrites", "internal/cmdruns", "internal/daemon", "taskboard/attachments", "taskboard/taskwrites"}},
	"node_sessions":      {"internal/nodes", []string{"internal/daemon"}},
	"nodes":              {"data/db", []string{"internal/daemon", "internal/nodes", "internal/pausewrites", "protocol/devices"}},
	"operations":         {"data/db", []string{"internal/sessionrpc"}},
	"people":             {"kit/actor", []string{"protocol/devices"}},
	"prompt_blocks":      {"internal/prompts", []string{"internal/hooks"}},
	"requests":           {"data/db", []string{"taskboard/supervisor", "taskboard/taskwrites"}},
	"session_starts":     {"data/db", []string{"internal/hooks"}},
	"task_blocks":        {"data/db", []string{"taskboard/taskwrites"}},
	"task_comments":      {"data/db", []string{"internal/chatwrites", "taskboard/taskwrites"}},
	"task_requests":      {"data/db", []string{"taskboard/taskwrites"}},
	"tasks":              {"data/db", []string{"taskboard/taskwrites"}},
	"workspace_settings": {"data/team", []string{"scheduler/runs"}},
	"workspaces":         {"data/team", []string{"data/team/teamtest", "internal/proposalwrites"}},
}

var (
	sqlStatement = regexp.MustCompile(`\b(SELECT\s[\s\S]*\bFROM|INSERT\s+(OR\s+\w+\s+)?INTO|UPDATE\s+(OR\s+\w+\s+)?\w+\s+SET|DELETE\s+FROM|` +
		`REPLACE\s+INTO|BEGIN\s+(IMMEDIATE|EXCLUSIVE|DEFERRED)|SAVEPOINT\s+\w+|PRAGMA\s+\w+|CREATE\s+(TABLE|INDEX|UNIQUE\s+INDEX|TRIGGER|VIEW)|ALTER\s+TABLE|DROP\s+(TABLE|INDEX|TRIGGER|VIEW))\b`)
	sqlWrite = regexp.MustCompile(`\b(?:INSERT\s+(?:OR\s+\w+\s+)?INTO|REPLACE\s+INTO|DELETE\s+FROM|UPDATE\s+(?:OR\s+\w+\s+)?)\s*(\w+)`)
)

// sqlSources is each non-test Go file under go/ that holds SQL, by its path there, with the tables it writes.
func sqlSources(t *testing.T) map[string][]string {
	t.Helper()
	root := filepath.Join("..", "..")
	out := map[string][]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "vendor" || d.Name() == "testdata") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		holds, writes := false, map[string]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			s, ok := stringOf(n)
			if !ok {
				return true
			}
			if sqlStatement.MatchString(s) {
				holds = true
				for _, m := range sqlWrite.FindAllStringSubmatch(s, -1) {
					if m[1] != "SET" {
						writes[m[1]] = true
					}
				}
			}
			return false
		})
		if holds {
			rel, _ := filepath.Rel(root, path)
			tables := []string{}
			for w := range writes {
				tables = append(tables, w)
			}
			sort.Strings(tables)
			out[filepath.ToSlash(rel)] = tables
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// stringOf is the text of a string literal or of a + chain holding one, each other operand read as a ?: "SELECT " + cols + " FROM". A
// table named by a variable ("DELETE FROM " + table) is not seen as written, nor is SQL in lowercase, built by Sprintf or kept in .sql files.
func stringOf(n ast.Node) (string, bool) {
	switch e := n.(type) {
	case *ast.BasicLit:
		if e.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(e.Value)
		return s, err == nil
	case *ast.BinaryExpr:
		if e.Op != token.ADD {
			return "", false
		}
		l, lok := stringOf(e.X)
		r, rok := stringOf(e.Y)
		if !lok && !rok {
			return "", false
		}
		if !lok {
			l = " ? "
		}
		if !rok {
			r = " ? "
		}
		return l + r, true
	case *ast.ParenExpr:
		return stringOf(e.X)
	}
	return "", false
}

func inDataLayer(file string) bool {
	return slices.ContainsFunc(dataLayer, func(p string) bool { return strings.HasPrefix(file, p) })
}

func readBaseline(t *testing.T) map[string]bool {
	t.Helper()
	f, err := os.Open(sqlFilesBaseline)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if ln := strings.TrimSpace(sc.Text()); ln != "" && !strings.HasPrefix(ln, "#") {
			out[ln] = true
		}
	}
	return out
}

// tableWriters is each table's writing packages (a file's directory under go/).
func tableWriters(src map[string][]string) map[string][]string {
	seen := map[string]map[string]bool{}
	for file, tables := range src {
		pkg := filepath.ToSlash(filepath.Dir(file))
		for _, tb := range tables {
			if seen[tb] == nil {
				seen[tb] = map[string]bool{}
			}
			seen[tb][pkg] = true
		}
	}
	out := map[string][]string{}
	for tb, pkgs := range seen {
		for p := range pkgs {
			out[tb] = append(out[tb], p)
		}
		sort.Strings(out[tb])
	}
	return out
}

func TestNoNewFileHoldsSQLOutsideTheDataLayer(t *testing.T) {
	t.Parallel()
	src, base := sqlSources(t), readBaseline(t)
	if len(src) < 50 {
		t.Fatal("the walk found too little SQL")
	}
	var bad []string
	writers := tableWriters(src)
	for file, tables := range src {
		if inDataLayer(file) || base[file] {
			continue
		}
		call := "internal/reads for a read"
		for _, tb := range tables {
			call += fmt.Sprintf(", %s for a write of %s", ownerOf(tb, writers, filepath.ToSlash(filepath.Dir(file))), tb)
		}
		bad = append(bad, fmt.Sprintf("%s holds SQL outside the data layer (go/data, internal/reads): call %s", file, call))
	}
	for file := range base {
		if _, ok := src[file]; !ok || inDataLayer(file) {
			bad = append(bad, fmt.Sprintf("%s holds no SQL outside the data layer now: take it off %s", file, sqlFilesBaseline))
		}
	}
	sort.Strings(bad)
	if len(bad) > 0 {
		t.Fatalf("\n%s", strings.Join(bad, "\n"))
	}
	t.Logf("files holding SQL outside the data layer: %d", len(base))
}

// ownerOf is the package a write of table from pkg goes through: its named owner when it is shared, else its writer other than pkg.
func ownerOf(table string, writers map[string][]string, pkg string) string {
	if s, ok := sharedTables[table]; ok {
		return s.owner
	}
	for _, w := range writers[table] {
		if w != pkg {
			return w
		}
	}
	return "the data layer (go/data)"
}

func TestEachTableHasOneWriter(t *testing.T) {
	t.Parallel()
	writers := tableWriters(sqlSources(t))
	var bad []string
	for tb, pkgs := range writers {
		shared, ok := sharedTables[tb]
		if !ok {
			if len(pkgs) > 1 {
				bad = append(bad, fmt.Sprintf("%s is written from %s: one package writes a table, the others call it", tb, strings.Join(pkgs, ", ")))
			}
			continue
		}
		allowed := append([]string{shared.owner}, shared.writers...)
		for _, p := range pkgs {
			if !slices.Contains(allowed, p) {
				bad = append(bad, fmt.Sprintf("%s writes %s: call %s, its owner", p, tb, shared.owner))
			}
		}
		if len(pkgs) < 2 {
			bad = append(bad, fmt.Sprintf("%s has one writer now (%s): take it off sharedTables", tb, strings.Join(pkgs, ", ")))
			continue
		}
		for _, p := range allowed {
			if !slices.Contains(pkgs, p) {
				bad = append(bad, fmt.Sprintf("%s no longer writes %s: take it off sharedTables", p, tb))
			}
		}
	}
	for tb := range sharedTables {
		if _, ok := writers[tb]; !ok {
			bad = append(bad, fmt.Sprintf("%s is written nowhere: take it off sharedTables", tb))
		}
	}
	sort.Strings(bad)
	if len(bad) > 0 {
		t.Fatalf("\n%s", strings.Join(bad, "\n"))
	}
	t.Logf("tables written from more than one package: %d", len(sharedTables))
}
