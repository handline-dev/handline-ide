package layers

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A text the daemon gives a person or an agent names its machine: the board is run from several machines, so "this Mac" or "this machine"
// is read at one it does not mean. These are the files under go/ that may still say it, and why.
var thisMachineAllowed = []struct{ file, why string }{
	{"internal/runner/promote.go", "node.promote's refusals answer the app on the same machine, through its own engine"},
	{"cmd/hl/", "the hl CLI prints on the machine it runs on, of the daemon it talks to there"},
}

var thisMachine = regexp.MustCompile(`\b[Tt]his (Mac|machine)\b`)

// logCall is a call whose text goes to that machine's own log: log.Printf and the like, or a Log or log func.
func logCall(call *ast.CallExpr) bool {
	switch f := call.Fun.(type) {
	case *ast.Ident:
		return f.Name == "log" || f.Name == "logf"
	case *ast.SelectorExpr:
		if x, ok := f.X.(*ast.Ident); ok && x.Name == "log" {
			return true
		}
		switch f.Sel.Name {
		case "Log", "Logf", "log", "logf":
			return true
		}
	}
	return false
}

func TestNoTextSaysThisMachine(t *testing.T) {
	root := filepath.Join("..", "..")
	fset := token.NewFileSet()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() && (d.Name() == "vendor" || d.Name() == "testdata" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		for _, a := range thisMachineAllowed {
			if rel == a.file || strings.HasSuffix(a.file, "/") && strings.HasPrefix(rel, a.file) {
				return nil
			}
		}
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				return !logCall(n)
			case *ast.BasicLit:
				if n.Kind == token.STRING && thisMachine.MatchString(n.Value) {
					t.Errorf("%s:%d says %s: name the machine (sysres.OwnName, nodes.Registry.NodeName)", rel, fset.Position(n.Pos()).Line, n.Value)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
