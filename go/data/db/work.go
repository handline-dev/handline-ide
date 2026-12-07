package db

import (
	"path"
	"slices"
	"strings"

	"github.com/handline/handline/go/kit/gitrun"
)

// The kinds of work a task's changed files make it.
const (
	WorkContract = "contract" // contract and data: the contract, migrations, a store's schema
	WorkScreen   = "screen"   // the apps and the app packages
	WorkDaemon   = "daemon"   // other code
	WorkDocs     = "docs"     // docs, markdown, or a change of only deletions
)

// Works are the kinds of work in order.
var Works = []string{WorkContract, WorkScreen, WorkDaemon, WorkDocs}

// WorkOf is the kind of work a change to the file at p is.
func WorkOf(p string) string {
	switch top, _, _ := strings.Cut(p, "/"); {
	case top == "contract" || slices.Contains(strings.Split(path.Dir(p), "/"), "migrations") ||
		path.Ext(p) == ".sql" && strings.Contains(path.Base(p), "schema"):
		return WorkContract
	case top == "apps" || top == "packages":
		return WorkScreen
	case top == "docs" || path.Ext(p) == ".md":
		return WorkDocs
	}
	return WorkDaemon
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

// WorksOf are the kinds of work a task that changed files is, in Works order: docs alone for only deletions outside contract and data,
// none for no files.
func WorksOf(files []gitrun.TaskFile) []string {
	seen := map[string]bool{}
	onlyDeleted := len(files) > 0
	for _, f := range files {
		seen[WorkOf(f.Path)] = true
		onlyDeleted = onlyDeleted && f.Deleted
	}
	if onlyDeleted && !seen[WorkContract] {
		return []string{WorkDocs}
	}
	var out []string
	for _, w := range Works {
		if seen[w] {
			out = append(out, w)
		}
	}
	return out
}

// AutoVerdictBy is who an automatic OK is by: no person.
const AutoVerdictBy = "auto"

// TaskServes is the task_new field naming the task whose founder comment the new task serves (task.new request).
const TaskServes = "serves"
