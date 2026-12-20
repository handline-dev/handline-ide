package taskwrites

import (
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/taskboard/landok"
)

// foldRefusal is why a finish of task tid, its change s as read for the land_by agent (in the folder it was read in), is refused where the task's workspace keeps
// fold_required: a later commit of the task rewrites lines an earlier one added. "" otherwise; what cannot be read passes, as the land
// check still reads the push.
func foldRefusal(q db.Q, tid int64, s screenRead) string {
	if s.change.ID == "" || s.change.Base == "" {
		return ""
	}
	if rules, err := rulesOf(q, tid); err != nil || !landok.Folds(rules) {
		return ""
	}
	if s.repo == "" {
		return ""
	}
	redos, err := gitrun.Redos(s.repo, s.change.Base, s.change.Tip, ownTasks(q, tid, s.found.commits))
	if err != nil {
		return ""
	}
	var lines []string
	for _, r := range redos {
		if r.Task == tid {
			lines = append(lines, r.Line())
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return fmt.Sprintf("T%d's commits redo each other, and its workspace keeps %s:\n%s\nFold them, one commit per separate change "+
		"(e.g. git reset --soft %s and commit again), then hand off again", tid, team.RuleFoldRequired, strings.Join(lines, "\n"),
		shortID(s.change.Base))
}

// ownTasks gives task tid for each key of own (the commits a finish read as the task's, not yet recorded) or of the change recorded for
// it before; no other task, since a finish answers only for its own.
func ownTasks(q db.Q, tid int64, own []gitrun.AuthoredCommit) gitrun.TasksOf {
	return func(keys []gitrun.AuthorKey) (map[gitrun.AuthorKey][]int64, error) {
		mine := map[gitrun.AuthorKey]bool{}
		for _, c := range own {
			mine[c.Key] = true
		}
		recorded, err := db.RecordedKeys(q, []int64{tid})
		if err != nil {
			return nil, err
		}
		for _, k := range recorded[tid] {
			mine[k] = true
		}
		out := map[gitrun.AuthorKey][]int64{}
		for _, k := range keys {
			if mine[k] {
				out[k] = []int64{tid}
			}
		}
		return out, nil
	}
}
