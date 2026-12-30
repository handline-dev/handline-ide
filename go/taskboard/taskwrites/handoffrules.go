package taskwrites

import (
	"fmt"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
)

// handoffRefusal is why the task may not go to to, or "" when it may.
func handoffRefusal(t *task, to string, agents []string) string {
	switch {
	case t.done() || t.DiscardedBy.Valid && t.DiscardedBy.String != "":
		return fmt.Sprintf("task T%d is already finished - nothing to hand over", t.ID)
	case !actor.IsPerson(to) && !contains(agents, to):
		return "no agent named " + to
	case to == t.Acting:
		return fmt.Sprintf("T%d is already %s's", t.ID, addr.Ref(to))
	case to == t.Owner:
		return fmt.Sprintf("T%d is %s's already, under its turns: pass or send back the turns above it (`hl task pass` or `hl task back`)", t.ID, addr.Ref(to))
	}
	return ""
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
