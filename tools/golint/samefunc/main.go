// Command samefunc lists the functions declared more than once with the same parameters, results and body under the
// directories given, tests and *_gen.go aside: one line per group, "<copies> copies: <file>:<line> <name> ...". A helper of a
// few tokens is below what dupl can find without flooding, and this finds it with no false hit: the code is the same.
package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: samefunc <dir>...")
		os.Exit(2)
	}
	if err := run(os.Stdout, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "samefunc:", err)
		os.Exit(1)
	}
}

// A file built for one platform only: its function may repeat the one in a sibling file for another platform.
var platformFile = regexp.MustCompile(`_(aix|android|darwin|dragonfly|freebsd|illumos|ios|js|linux|netbsd|openbsd|plan9|solaris|wasip1|windows|unix)(_[a-z0-9]+)?\.go$`)

func run(w io.Writer, dirs []string) error {
	fset := token.NewFileSet()
	groups := map[string][]string{}
	platformSeen := map[string]bool{}
	for _, dir := range dirs {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") ||
				strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, "_gen.go") {
				return err
			}
			f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution|parser.ParseComments)
			if err != nil {
				return err
			}
			platform := platformFile.MatchString(path) || hasBuildLine(f)
			for _, decl := range f.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Body == nil || fn.Recv != nil {
					continue
				}
				var b bytes.Buffer
				anon := &ast.FuncDecl{Name: ast.NewIdent("_"), Type: fn.Type, Body: fn.Body}
				if err := printer.Fprint(&b, token.NewFileSet(), anon); err != nil {
					return err
				}
				if platform {
					key := filepath.Dir(path) + "\x00" + fn.Name.Name + "\x00" + b.String()
					if platformSeen[key] {
						continue
					}
					platformSeen[key] = true
				}
				pos := fmt.Sprintf("%s:%d %s", path, fset.Position(fn.Pos()).Line, fn.Name.Name)
				groups[b.String()] = append(groups[b.String()], pos)
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	var lines []string
	for _, sites := range groups {
		if len(sites) > 1 {
			slices.Sort(sites)
			lines = append(lines, fmt.Sprintf("%d copies: %s", len(sites), strings.Join(sites, " ")))
		}
	}
	slices.Sort(lines)
	for _, l := range lines {
		if _, err := fmt.Fprintln(w, l); err != nil {
			return err
		}
	}
	return nil
}

func hasBuildLine(f *ast.File) bool {
	for _, g := range f.Comments {
		if g.Pos() >= f.Package {
			break
		}
		for _, c := range g.List {
			if strings.HasPrefix(c.Text, "//go:build ") {
				return true
			}
		}
	}
	return false
}
