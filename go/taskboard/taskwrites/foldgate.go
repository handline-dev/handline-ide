package taskwrites

import (
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/taskboard/landok"
)

// foldRefusal is why agent's finish of task tid, its change s as read for the land_by agent, is refused where the task's workspace keeps
// fold_required: a later commit of the task rewrites lines an earlier one added. "" otherwise; what cannot be read passes, as the land
// check still reads the push.
func foldRefusal(q db.Q, home, agent string, tid int64, s screenRead) string {
	if s.change.ID == "" || s.change.Base == "" {
		return ""
	}
	if rules, err := rulesOf(q, tid); err != nil || !landok.Folds(rules) {
		return ""
	}
	cfg, err := team.NewRoster(home).Read(agent)
	repo, _ := cfg["repo"].(string)
	if err != nil || repo == "" {
		return ""
	}
	redos, err := gitrun.Redos(repo, s.change.Base, s.change.Tip)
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
