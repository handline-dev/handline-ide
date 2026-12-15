package layers

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// oneTeam is what fits only the team that builds this: its person's title, where another has an owner with a name (addr.Ref), and its
// repository's own branch, where another's is gitrun.BaseOf's.
var oneTeam = regexp.MustCompile(`(?i)\b(the|an?|no) founder\b|\borigin/main\b`)

// TestNoTextFitsOnlyThisTeam: no string under go/, nor a text it ships in data, says what only this team would. cmd/hl's help is left out.
func TestNoTextFitsOnlyThisTeam(t *testing.T) {
	root := filepath.Join("..", "..")
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if d.Name() == "vendor" || d.Name() == "testdata" || d.Name() == "node_modules" || rel == "cmd/hl" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(rel, "data/") && strings.HasSuffix(rel, ".md") {
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for i, line := range strings.Split(string(b), "\n") {
				if m := oneTeam.FindString(line); m != "" {
					t.Errorf("%s:%d says %q", rel, i+1, m)
				}
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			s, ok := stringOf(n)
			if !ok {
				return true
			}
			if m := oneTeam.FindString(s); m != "" {
				t.Errorf("%s:%d says %q", rel, fset.Position(n.Pos()).Line, m)
			}
			return false
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
