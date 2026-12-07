package db

import (
	"slices"
	"testing"

	"github.com/handline/handline/go/kit/gitrun"
)

// The kind of work is read from each changed file; a task of several kinds is each of them, only deletions outside contract are docs, no
// files is no kind.
func TestTheKindOfWorkIsReadFromTheChangedFiles(t *testing.T) {
	for p, want := range map[string]string{
		"contract/spec/agents.json":           WorkContract,
		"go/kit/store/migrations/0117_x.sql":  WorkContract,
		"tools/store_schema.sql":              WorkContract,
		"apps/web/src/settings/AgentPage.tsx": WorkScreen,
		"packages/app-data/src/read.ts":       WorkScreen,
		"go/data/db/work.go":                  WorkDaemon,
		"tools/check.sh":                      WorkDaemon,
		"docs/design/turns.md":                WorkDocs,
		"AGENTS.md":                           WorkDocs,
		"go/README.md":                        WorkDocs,
	} {
		if got := WorkOf(p); got != want {
			t.Errorf("%s: %s, want %s", p, got, want)
		}
	}
	for p, want := range map[string]bool{"apps/web/test/app.test.tsx": true, "packages/x/src/a.spec.ts": true, "go/a/b_test.go": true,
		"apps/web/src/__tests__/a.tsx": true, "apps/web/src/latest.tsx": false, "apps/web/src/App.tsx": false, "go/a/contest.go": false} {
		if TestPath(p) != want {
			t.Errorf("%s is a test: %v, want %v", p, !want, want)
		}
	}
	const changed, deleted = false, true
	f := func(p string, gone bool) gitrun.TaskFile { return gitrun.TaskFile{Path: p, Deleted: gone} }
	for _, c := range []struct {
		files []gitrun.TaskFile
		want  []string
	}{
		{nil, nil},
		{[]gitrun.TaskFile{f("docs/a.md", changed), f("contract/x.json", changed), f("apps/a.tsx", changed)}, []string{WorkContract, WorkScreen, WorkDocs}},
		{[]gitrun.TaskFile{f("go/a.go", deleted), f("apps/a.tsx", deleted)}, []string{WorkDocs}},
		{[]gitrun.TaskFile{f("go/a.go", deleted), f("go/b.go", changed)}, []string{WorkDaemon}},
		{[]gitrun.TaskFile{f("contract/x.json", deleted)}, []string{WorkContract}}, // deleting the contract is no cleanup
	} {
		if got := WorksOf(c.files); !slices.Equal(got, c.want) {
			t.Errorf("%v: %v, want %v", c.files, got, c.want)
		}
	}
}
