package landok

import (
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/gitrun"
)

// Folds is whether a workspace with rules keeps fold_required: commits of one task that redo each other are refused.
func Folds(rules []team.KeptRule) bool {
	for _, r := range rules {
		if r.Key == team.RuleFoldRequired && team.RuleOn(r.Value) {
			return true
		}
	}
	return false
}

// foldLines are the refusal's lines for redos, one per task, its first redo: who to hand the task back to is whoever last handed it to
// agent.
func foldLines(q db.Q, agent string, redos []gitrun.Redo) ([]string, error) {
	var out []string
	seen := map[int64]bool{}
	for _, r := range redos {
		if seen[r.Task] {
			continue
		}
		seen[r.Task] = true
		who := "its maker"
		from, err := db.LastHandoffFrom(q, r.Task, agent)
		if err != nil {
			return nil, err
		}
		if from != "" {
			who = addr.For(q, agent, from)
		}
		out = append(out, fmt.Sprintf("T%d: %s: hand T%d back to %s to fold", r.Task, r.Line(), r.Task, who))
	}
	return out, nil
}
