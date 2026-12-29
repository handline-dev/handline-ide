package db

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestDrawingFilesExcludeDocsAndTests(t *testing.T) {
	for name, want := range map[string]bool{"src/view.tsx": true, "src/image.PNG": true, "src/view.swift": true, "docs/view.svg": false, "src/view.test.tsx": false, "test/view.swift": false, "src/state.ts": false} {
		if got := IsScreen(name, nil) && !TestPath(name); got != want {
			t.Errorf("drawing file %q = %v", name, got)
		}
	}
	if !IsScreen("test/view.tsx", func(string) bool { return false }) {
		t.Fatal("screen work still includes test views")
	}
}

// commitTree makes a repository whose one commit holds files (path to text) and returns its path.
func commitTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for p, text := range files {
		full := filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.email=git@example.com", "-c", "user.name=n", "commit", "-q", "--allow-empty", "-m", "x"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	return dir
}

// Screen work is read from what a file is: docs are never screen, a view, style, image or shader always is, and script is when its
// package is a UI package: one that lists a UI framework, or that a UI package runs with.
func TestScreenWorkIsWhatTheFileIs(t *testing.T) {
	repo := commitTree(t, map[string]string{
		"apps/web/package.json":          `{"name":"web","dependencies":{"react":"19","tokens":"*"},"devDependencies":{"fake":"*"}}`,
		"apps/shell/package.json":        `{"name":"shell","devDependencies":{"electron":"30"}}`,
		"packages/tokens/package.json":   `{"name":"tokens","dependencies":{"words":"*"}}`,
		"packages/words/package.json":    `{"name":"words"}`,
		"packages/fake/package.json":     `{"name":"fake","dependencies":{"zod":"3"}}`,
		"packages/ui/package.json":       `{"peerDependencies":{"vue":"3"}}`,
		"packages/broken/package.json":   `{`,
		"apps/web/plain/package.json":    `{"type":"module"}`,
		"apps/web/src/town/moves.ts":     "",
		"apps/web/plain/x.ts":            "",
		"apps/shell/src/tray.ts":         "",
		"packages/tokens/src/palette.ts": "",
		"packages/words/src/w.ts":        "",
		"packages/fake/src/tasks.ts":     "",
		"packages/ui/lib/deep/a.mjs":     "",
		"packages/broken/b.ts":           "",
		"apps/web/docs/shot.png":         "",
		"apps/web/src/App.tsx":           "",
	})
	ui := UIPackagesAt(repo, "HEAD")
	screen := []string{
		"apps/web/src/App.tsx", "assets/boat.PNG", "shaders/sea.metal",
		"apps/web/src/town/moves.ts",     // a React package
		"apps/shell/src/tray.ts",         // an electron package
		"packages/tokens/src/palette.ts", // a UI package runs with it
		"packages/words/src/w.ts",        // two steps on
		"packages/ui/lib/deep/a.mjs",     // its package.json two folders up
		"apps/web/src/sw.js",
		"packages/broken/b.ts", // a package.json that does not parse fails closed
	}
	notScreen := []string{
		"apps/web/docs/shot.png", "Docs/guide/a.png", "apps/web/README.MD", "go/data/db/reviewlevel.go",
		"packages/fake/src/tasks.ts", // only a dev dependency of one
		"apps/web/plain/x.ts",        // the nearest package.json counts
		"tools/x.js",                 // no package.json above it
	}
	for _, p := range screen {
		if !IsScreen(p, ui) {
			t.Errorf("%s is not screen work", p)
		}
	}
	for _, p := range notScreen {
		if IsScreen(p, ui) {
			t.Errorf("%s is screen work", p)
		}
	}
	root := commitTree(t, map[string]string{"package.json": `{"dependencies":{"preact":"10"}}`, "App/Boat.swift": ""})
	plain := commitTree(t, map[string]string{"package.json": `{"name":"tool"}`})
	for _, r := range []string{root, plain} {
		for _, args := range [][]string{{"config", "grep.lineNumber", "true"}, {"config", "grep.column", "true"}} { // a user's grep settings
			if out, err := exec.Command("git", append([]string{"-C", r}, args...)...).CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v %s", args, err, out)
			}
		}
	}
	if !IsScreen("src/a.ts", UIPackagesAt(root, "HEAD")) || IsScreen("src/a.ts", UIPackagesAt(plain, "HEAD")) {
		t.Error("a root package.json, with and without a UI framework")
	}
	swift := commitTree(t, map[string]string{"App/Boat.swift": "", "App/Model.ts": ""})
	ui = UIPackagesAt(swift, "HEAD")
	if !IsScreen("App/Boat.swift", ui) || IsScreen("App/Model.ts", ui) {
		t.Error("a repository with no package.json")
	}
	if !IsScreen("App/Model.ts", UIPackagesAt(swift, "no-such-rev")) {
		t.Error("package.json files that cannot be read must count as screen")
	}
}
