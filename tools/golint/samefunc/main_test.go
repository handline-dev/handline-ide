package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, src string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRun(t *testing.T) {
	root := t.TempDir()
	helper := "func name(m map[string]any) string {\n\tn, _ := m[\"name\"].(string)\n\treturn n\n}\n"
	write(t, filepath.Join(root, "a"), "a.go", "package a\n\n"+helper)
	write(t, filepath.Join(root, "b"), "b.go", "package b\n\n// The same helper under another name.\n"+strings.Replace(helper, "name(", "callerName(", 1))
	write(t, filepath.Join(root, "b"), "b_test.go", "package b\n\n"+helper)
	write(t, filepath.Join(root, "c"), "c.go", "package c\n\nfunc name(m map[string]any) string { return \"\" }\n")
	// One function per platform is one function.
	reap := "func reaped() bool { return true }\n"
	write(t, filepath.Join(root, "d"), "exit_darwin.go", "package d\n\n"+reap)
	write(t, filepath.Join(root, "d"), "exit_linux.go", "package d\n\n"+reap)
	write(t, filepath.Join(root, "d"), "exit_other.go", "//go:build !darwin && !linux\n\npackage d\n\n"+reap)

	var out strings.Builder
	if err := run(&out, []string{root}); err != nil {
		t.Fatal(err)
	}
	want := "2 copies: " + filepath.Join(root, "a", "a.go") + ":3 name " + filepath.Join(root, "b", "b.go") + ":4 callerName\n"
	if out.String() != want {
		t.Fatalf("got\n%s\nwant\n%s", out.String(), want)
	}
}
