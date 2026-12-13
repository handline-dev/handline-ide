package taskwrites

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
)

// heldForOwner is the person who runs a task by from gives agent before it goes out, "" when it goes out as it is: with
// hold_others_tasks on in agent's workspace, a task another person (or another person's agent) gives the agent waits as a draft until
// the agent's owner runs it. A task the daemon opens is never held.
func heldForOwner(tx *sql.Tx, by, agent string) (string, error) {
	if k := actor.KindOf(by); actor.KindOf(agent) != actor.Agent || (k != actor.Agent && k != actor.Person) || !holdsOthersTasks(tx, agent) {
		return "", nil
	}
	owner, err := addr.OwnerOf(tx, agent)
	if err != nil {
		return "", err
	}
	from, err := addr.OwnerOf(tx, by)
	if err != nil || from == owner {
		return "", err
	}
	return owner, nil
}

// holdsOthersTasks is whether hold_others_tasks is on for agent's workspace. One that cannot be read is off: a rule never stalls work.
func holdsOthersTasks(tx *sql.Tx, agent string) bool {
	rules, _, err := team.AgentRules(tx, agent)
	if err != nil {
		return false
	}
	for _, r := range rules {
		if r.Key == team.RuleHoldOthersTasks && team.RuleOn(r.Value) {
			return true
		}
	}
	return false
}

// heldRefusal refuses running task t, held for its agent's owner (heldForOwner), to anyone but that owner themself.
func heldRefusal(tx *sql.Tx, t *task, by string) error {
	owner, err := heldForOwner(tx, t.OpenedBy, t.Owner)
	if err != nil || owner == "" || by == owner {
		return err
	}
	return refusal(fmt.Sprintf("task T%d waits for %s to run it: it is another person's task for their agent", t.ID, addr.Name(tx, addr.Who{}, owner)))
}

// openedAsDraft is what opening task tid for owner as a draft answers: held for heldFor to run it, or a draft anyone queues.
func openedAsDraft(tid int64, owner, heldFor string) *Asked {
	if heldFor != "" {
		return &Asked{OK: true, Msg: fmt.Sprintf("held: %s takes it once %s runs it", addr.Ref(owner), addr.Ref(heldFor))}
	}
	return &Asked{OK: true, Msg: fmt.Sprintf("a draft: %s is not asked until it is queued (`hl task queue T%d`)", addr.Ref(owner), tid)}
}
