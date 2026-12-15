package layers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// watchFile holds the layer watch's numbers, beside the counts tools/layer-watch.mjs keeps for the apps: a baseline, which may only fall
// and is rewritten by the commit that lowers its count, or for exported names a ceiling, which a count below leaves alone.
const watchFile = "../../../tools/layer-watch.json"

// The counts this package keeps in watchFile.
const (
	countGoFiles = "go_files_over_400_lines"
	countGoFuncs = "go_functions_over_120_lines"
	countDBNames = "data_db_exported_names"
)

// The size limits of packages/config/eslint/limits.js (fileLines, functionLines), which golangci holds only new Go lines to.
const (
	fileLines     = 400
	functionLines = 120
)

// goSource is one Go file under go/ as the size count reads it: how many lines hold code, and its functions' lengths.
type goSource struct {
	rel   string
	test  bool
	lines int // lines holding a token that is not a comment, as revive's file-length-limit counts them
	funcs []goFunc
}

type goFunc struct {
	name  string
	lines int // as golangci's funlen counts them with ignore-comments: the lines between the func line and the last, less each comment there
}

// readGoSource reads a Go file; generated is true for a file that says it is generated, which no limit holds.
func readGoSource(root, path string) (src goSource, generated bool, err error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return src, false, err
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, b, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return src, false, err
	}
	if ast.IsGenerated(f) {
		return src, true, nil
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return src, false, err
	}
	src = goSource{rel: filepath.ToSlash(rel), test: strings.HasSuffix(path, "_test.go")}
	code := map[int]bool{}
	file := fset.AddFile(path, -1, len(b))
	var sc scanner.Scanner
	sc.Init(file, b, nil, 0) // comments skipped
	for {
		pos, tok, lit := sc.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON && lit == "\n" {
			continue // an inserted semicolon sits on the line it ends
		}
		start := file.Line(pos)
		end := start + bytes.Count([]byte(lit), []byte("\n"))
		for ln := start; ln <= end; ln++ {
			code[ln] = true
		}
	}
	src.lines = len(code)
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		name := fn.Name.Name
		if fn.Recv != nil && len(fn.Recv.List) > 0 {
			name = recvName(fn.Recv.List[0].Type) + "." + name
		}
		start, end := fset.Position(fn.Pos()).Line, fset.Position(fn.End()).Line
		n := end - start - 1
		for _, g := range f.Comments {
			if fset.Position(g.Pos()).Line > start && fset.Position(g.End()).Line < end {
				n -= len(g.List)
			}
		}
		src.funcs = append(src.funcs, goFunc{name: name, lines: n})
	}
	return src, false, nil
}

func recvName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return recvName(t.X)
	case *ast.IndexExpr:
		return recvName(t.X)
	case *ast.IndexListExpr:
		return recvName(t.X)
	case *ast.Ident:
		return t.Name
	}
	return "?"
}

// goSources reads every Go file under root (go/: every module), testdata left out.
func goSources(root string) ([]goSource, error) {
	var out []goSource
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		src, generated, err := readGoSource(root, path)
		if err != nil || generated {
			return err
		}
		out = append(out, src)
		return nil
	})
	return out, err
}

// over is each file over fileLines and each function over functionLines, as "<path> <lines>" and "<path> <func> <lines>", tests left out
// as golangci leaves them out of the file limit.
func over(srcs []goSource) (files, funcs []string) {
	for _, s := range srcs {
		if s.test {
			continue
		}
		if n := s.lines; n > fileLines {
			files = append(files, fmt.Sprintf("%s %d", s.rel, n))
		}
		for _, f := range s.funcs {
			if n := f.lines; n > functionLines {
				funcs = append(funcs, fmt.Sprintf("%s %s %d", s.rel, f.name, n))
			}
		}
	}
	sort.Strings(files)
	sort.Strings(funcs)
	return files, funcs
}

// exportedNames are the package-level names another package can say as pkg.Name (funcs, types, vars, consts; not methods), tests left
// out.
func exportedNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, e.Name()), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		for _, d := range f.Decls {
			names = append(names, exportedOf(d)...)
		}
	}
	sort.Strings(names)
	return names, nil
}

func exportedOf(d ast.Decl) []string {
	var names []string
	switch d := d.(type) {
	case *ast.FuncDecl:
		if d.Recv == nil && d.Name.IsExported() {
			names = append(names, d.Name.Name)
		}
	case *ast.GenDecl:
		for _, spec := range d.Specs {
			switch spec := spec.(type) {
			case *ast.TypeSpec:
				if spec.Name.IsExported() {
					names = append(names, spec.Name.Name)
				}
			case *ast.ValueSpec:
				for _, n := range spec.Names {
					if n.IsExported() {
						names = append(names, n.Name)
					}
				}
			}
		}
	}
	return names
}

func readWatch(t *testing.T) map[string]int {
	t.Helper()
	b, err := os.ReadFile(watchFile)
	if err != nil {
		t.Fatal(err)
	}
	var base map[string]int
	if err := json.Unmarshal(b, &base); err != nil {
		t.Fatalf("%s: %v", watchFile, err)
	}
	return base
}

// checkCount fails a count above its baseline, and one below it, which is written down as the new baseline. shown are what it counts,
// listed when it grows.
func checkCount(t *testing.T, base map[string]int, key string, got int, fix string, shown []string) {
	t.Helper()
	want, ok := base[key]
	switch {
	case !ok:
		t.Errorf("tools/layer-watch.json has no %s: write %d", key, got)
	case got > want:
		t.Errorf("%s is %d, above its baseline of %d: %s. Now:\n\t%s", key, got, want, fix, strings.Join(shown, "\n\t"))
	case got < want:
		t.Errorf("%s fell to %d from %d: write %d for it in tools/layer-watch.json", key, got, want, got)
	}
}

// checkCeiling fails a count above its ceiling; one below it asks for nothing. The count is logged for tools/layer-watch.mjs's table.
func checkCeiling(t *testing.T, base map[string]int, key string, got int, fix string) {
	t.Helper()
	t.Logf("%s=%d", key, got)
	limit, ok := base[key]
	switch {
	case !ok:
		t.Errorf("tools/layer-watch.json has no ceiling for %s: the count is %d", key, got)
	case got > limit:
		t.Errorf("%s is %d, above its ceiling of %d: %s. Only the owner of the layer raises the ceiling: ask with a task", key, got, limit, fix)
	}
}

// The layer watch's Go counts: files over 400 code lines and functions over 120 may only fall, and the names data/db exports stay under
// their ceiling.
func TestLayerWatchGoCounts(t *testing.T) {
	t.Parallel()
	base := readWatch(t)
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	srcs, err := goSources(root)
	if err != nil {
		t.Fatal(err)
	}
	files, funcs := over(srcs)
	checkCount(t, base, countGoFiles, len(files), fmt.Sprintf("split the file by responsibility to %d code lines or fewer", fileLines), files)
	checkCount(t, base, countGoFuncs, len(funcs), fmt.Sprintf("split the function to %d code lines or fewer", functionLines), funcs)
	names, err := exportedNames(filepath.Join(root, "data", "db"))
	if err != nil {
		t.Fatal(err)
	}
	checkCeiling(t, base, countDBNames, len(names), "keep the new name unexported, or take one out")
}
