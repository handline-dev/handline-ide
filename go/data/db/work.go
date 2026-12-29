package db

import (
	"encoding/json"
	"path"
	"slices"
	"strings"

	"github.com/handline/handline/go/kit/gitrun"
)

// screenExts are the files that draw a screen whatever project they are in: views, styles, images, shaders and 3D models.
var screenExts = []string{".tsx", ".jsx", ".vue", ".svelte", ".css", ".scss", ".html", ".swift", ".kt", ".dart",
	".png", ".svg", ".jpg", ".jpeg", ".webp", ".gif", ".metal", ".glsl", ".wgsl", ".obj", ".mtl", ".usdz", ".gltf", ".glb"}

// uiFrameworks are the dependencies that make a JavaScript package's code screen code.
var uiFrameworks = []string{"react", "react-dom", "react-native", "vue", "svelte", "preact", "solid-js", "@angular/core", "electron"}

// UIPackages answers whether the JavaScript package the folder dir is in (its nearest package.json) is a UI package.
type UIPackages func(dir string) bool

// IsScreen is whether a change to the file at p is screen work, by what the file is: not under a docs folder or Markdown; a view, style,
// image, shader or 3D file; or JavaScript or TypeScript in a UI package. With nil ui it checks drawing file extensions only.
func IsScreen(p string, ui UIPackages) bool {
	if slices.Contains(strings.Split(strings.ToLower(path.Dir(p)), "/"), "docs") || strings.EqualFold(path.Ext(p), ".md") {
		return false
	}
	switch ext := strings.ToLower(path.Ext(p)); {
	case drawingExt(p):
		return true
	case ext == ".ts" || ext == ".js" || ext == ".mjs":
		return ui != nil && ui(path.Dir(p))
	}
	return false
}

func drawingExt(p string) bool { return slices.Contains(screenExts, strings.ToLower(path.Ext(p))) }

type jsPackage struct {
	Name                                            string
	Dependencies, DevDependencies, PeerDependencies map[string]any
}

// UIPackagesAt is UIPackages for commit rev of repo. A package is UI when it lists a UI framework, or a UI package of the repo lists it
// among its runtime dependencies. A package.json that cannot be read or parsed is UI: the gate fails closed.
func UIPackagesAt(repo, rev string) UIPackages {
	files, err := gitrun.FilesNamed(repo, rev, "package.json")
	if err != nil {
		return func(string) bool { return true }
	}
	dirs := uiDirs(files)
	return func(dir string) bool {
		for {
			if ui, ok := dirs[dir]; ok {
				return ui
			}
			if dir == "." || dir == "/" {
				return false
			}
			dir = path.Dir(dir)
		}
	}
}

// uiDirs is, for each folder holding one of files (package.json text by path), whether its package is UI.
func uiDirs(files map[string]string) map[string]bool {
	pkgs := map[string]jsPackage{}
	byName := map[string]string{}
	ui := map[string]bool{}
	var todo []string
	for p, text := range files {
		var pkg jsPackage
		broken := json.Unmarshal([]byte(text), &pkg) != nil
		pkgs[p] = pkg
		if broken && !ui[p] {
			ui[p] = true
			todo = append(todo, p)
		}
		if pkg.Name != "" {
			byName[pkg.Name] = p
		}
		for _, deps := range []map[string]any{pkg.Dependencies, pkg.DevDependencies, pkg.PeerDependencies} {
			for _, f := range uiFrameworks {
				if _, ok := deps[f]; ok && !ui[p] {
					ui[p] = true
					todo = append(todo, p)
				}
			}
		}
	}
	for len(todo) > 0 { // what a UI package runs with is UI too
		p := todo[0]
		todo = todo[1:]
		for dep := range pkgs[p].Dependencies {
			if q, ok := byName[dep]; ok && !ui[q] {
				ui[q] = true
				todo = append(todo, q)
			}
		}
	}
	out := map[string]bool{}
	for p := range pkgs {
		out[path.Dir(p)] = ui[p]
	}
	return out
}

// TestPath is whether the file at p is a test: under a test folder, or named as one (x_test.go, x.test.ts, x.spec.tsx).
func TestPath(p string) bool {
	for _, d := range strings.Split(path.Dir(p), "/") {
		if d == "test" || d == "tests" || d == "__tests__" || d == "testdata" {
			return true
		}
	}
	base := path.Base(p)
	return strings.HasSuffix(strings.TrimSuffix(base, path.Ext(base)), "_test") || strings.Contains(base, ".test.") || strings.Contains(base, ".spec.")
}
