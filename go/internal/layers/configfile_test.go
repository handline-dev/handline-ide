package layers

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// config.yaml is parsed in data/config alone, so a setting's default and range are written once. These are the other files that may name
// the file, and why.
var configFileAllowed = []struct{ file, why string }{
	{"data/config/config.go", "the parse"},
	{"kit/paths/paths.go", "its path"},
	{"data/homeinit/homeinit.go", "makes it in a new home"},
	{"internal/adminwrites/adminwrites.go", "writes it, every other key kept as it stands"},
	{"internal/proposalwrites/run.go", "copies it whole, to put back when a proposal fails"},
}

func TestConfigYAMLIsParsedInOnePlace(t *testing.T) {
	root := filepath.Join("..", "..")
	fset := token.NewFileSet()
	met := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "vendor" || d.Name() == "testdata" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if !namesConfigFile(n) {
				return true
			}
			met[rel] = true
			for _, a := range configFileAllowed {
				if rel == a.file {
					return true
				}
			}
			t.Errorf("%s:%d reaches config.yaml itself: ask its setting in data/config, or config.Load", rel, fset.Position(n.Pos()).Line)
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range configFileAllowed {
		if !met[a.file] {
			t.Errorf("%s no longer names config.yaml: take it off the list", a.file)
		}
	}
}

// namesConfigFile is whether n is paths.ConfigFile, or a text that ends in the file's name.
func namesConfigFile(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.SelectorExpr:
		x, ok := n.X.(*ast.Ident)
		return ok && x.Name == "paths" && n.Sel.Name == "ConfigFile"
	case *ast.BasicLit:
		s, err := strconv.Unquote(n.Value)
		return err == nil && n.Kind == token.STRING && filepath.Base(s) == "config.yaml"
	}
	return false
}
