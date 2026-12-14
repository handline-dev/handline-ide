package taskwrites

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
)

// heldFor is the person task t waits for before it goes from by to agent `to`, "" when it goes on as it is: with hold_others_tasks on
// in to's workspace, a task given to another person's agent (by a person or an agent, on a task none of that person's side opened) waits
// for the agent's owner. t is nil for a task being opened, which by opens. The workspace's land_by agent, which takes everyone's
// finishes, is never held, nor a task the owner already let reach one of their agents. A task the daemon moves is never held.
func heldFor(tx *sql.Tx, t *task, by, to string) (string, error) {
	if k := actor.KindOf(by); actor.KindOf(to) != actor.Agent || (k != actor.Agent && k != actor.Person) {
		return "", nil
	}
	rules, _, err := team.AgentRules(tx, to)
	if err != nil || !ruleIsOn(rules, team.RuleHoldOthersTasks) {
		return "", nil // a rule that cannot be read is off: a rule never stalls work
	}
	var tid int64
	opener := by
	if t != nil {
		tid, opener = t.ID, t.OpenedBy
	}
	if landBy := ruleText(rules, team.RuleLandBy); landBy != "" {
		if dest, err := paths.TakesTask(tx, to, tid); err != nil || dest == landBy {
			return "", err
		}
	}
	agent, err := paths.KnowsAs(tx, to) // a seat's work is held for its agent's owner
	if err != nil {
		return "", err
	}
	owner, err := addr.OwnerOf(tx, agent)
	if err != nil {
		return "", err
	}
	for _, who := range []string{by, opener} {
		if from, err := addr.OwnerOf(tx, who); err != nil || from == owner {
			return "", err
		}
	}
	if tid == 0 {
		return owner, nil
	}
	if let, err := reachedOwnersAgent(tx, tid, owner); err != nil || let {
		return "", err
	}
	return owner, nil
}

// reachedOwnersAgent is whether a request linked to task tid already landed at an agent of owner: the owner let the task run once.
func reachedOwnersAgent(tx *sql.Tx, tid int64, owner string) (bool, error) {
	reqs, err := taskRequests(tx, tid)
	if err != nil {
		return false, err
	}
	for _, r := range reqs {
		if actor.KindOf(r.Target) != actor.Agent || !r.LandedAt.Valid && r.State != "landed" {
			continue
		}
		if o, err := addr.OwnerOf(tx, r.Target); err != nil || o == owner {
			return err == nil, err
		}
	}
	return false, nil
}

func ruleIsOn(rules []team.KeptRule, key string) bool {
	for _, r := range rules {
		if r.Key == key && team.RuleOn(r.Value) {
			return true
		}
	}
	return false
}

func ruleText(rules []team.KeptRule, key string) string {
	for _, r := range rules {
		if r.Key == key {
			s, _ := r.Value.(string)
			return s
		}
	}
	return ""
}

// heldRefusal refuses running task t, held for its agent's owner (heldFor), to anyone but that owner themself.
func heldRefusal(tx *sql.Tx, t *task, by string) error {
	owner, err := heldFor(tx, t, t.OpenedBy, t.Owner)
	if err != nil || owner == "" || by == owner {
		return err
	}
	return refusal(fmt.Sprintf("task T%d waits for %s to run it: it is another person's task for their agent", t.ID, addr.Name(tx, addr.Who{}, owner)))
}

// reassignRefusal refuses by moving asked task t to agent `to` with task.edit when heldFor holds it there: a handoff waits for the
// owner, a reassign would not. A draft moves: its Run is held.
func reassignRefusal(tx *sql.Tx, t *task, by, to string) (string, error) {
	owner, err := heldFor(tx, t, by, to)
	if err != nil || owner == "" {
		return "", err
	}
	if draft, err := isDraft(tx, t.ID); err != nil || draft {
		return "", err
	}
	return fmt.Sprintf("T%d is asked, and %s is %s's agent: hand it over with `hl task handoff T%d %s`, which waits for them",
		t.ID, addr.Ref(to), addr.Name(tx, addr.Who{}, owner), t.ID, addr.Name(tx, addr.Who{}, to)), nil
}

// holdForOwner holds by's handoff of task tid to agent `to` (note its note) for the person heldFor names: that person gets a turn hung on
// a comment saying why, their pass hands the task on and their comment sends it back to by. passedBy is the person whose pass of an
// earlier hold lets the handoff go now, "" for a handoff just asked: their own pass is not held again. nil when nothing is held.
func holdForOwner(tx *sql.Tx, tell Teller, tid int64, by, to, note, passedBy string, agents []string) (*laterHold, error) {
	t, err := getTask(tx, tid)
	if err != nil || t == nil {
		return nil, err
	}
	if to, agents, err = handoffSeat(tx, to, tid, agents); err != nil {
		return nil, err
	}
	if top, err := givesToTop(tx, t, by, to); err != nil || top || handoffRefusal(t, to, agents) != "" {
		return nil, err // handOff answers these as before
	}
	if in, err := db.InStack(tx, tid, to); err != nil || in {
		return nil, err
	}
	owner, err := heldFor(tx, t, by, to)
	if err != nil || owner == "" || owner == passedBy {
		return nil, err
	}
	if in, err := db.InStack(tx, tid, owner); err != nil || in {
		return nil, err // the owner is on the task already
	}
	if by != t.Acting && (!actor.IsPerson(by) || actor.IsPerson(t.Acting)) { // the owner's turn goes on top of the one acting on it
		return nil, refusal(fmt.Sprintf("T%d goes to %s, whose owner %s gives it first: only %s, acting on it now, can hand it there",
			tid, addr.Ref(to), addr.Ref(owner), addr.Ref(t.Acting)))
	}
	text := fmt.Sprintf("T%d goes to %s, an agent of yours, from another person's side: it waits for you first. Pass hands it to %s; "+
		"a comment sends it back to %s.", tid, addr.Ref(to), addr.Ref(to), addr.Ref(by))
	comment, err := db.AddComment(tx, tid, by, text)
	if err != nil {
		return nil, err
	}
	h, asked, err := pushTurnPassing(tx, tell, tid, by, owner, text, comment, db.TurnOnPassHandoff, note, to)
	if err != nil {
		return nil, err
	}
	if !asked.OK {
		return nil, refusal(asked.Msg)
	}
	said := fmt.Sprintf("T%d waits for %s first, as %s is their agent: their pass hands it to %s, their comment sends it back to you",
		tid, addr.Ref(owner), addr.Ref(to), addr.Ref(to))
	return &laterHold{h: h, comment: comment, text: text, said: said}, nil
}

// openedAsDraft is what opening task tid for owner as a draft answers: held for waitsFor to run it, or a draft anyone queues.
func openedAsDraft(tid int64, owner, waitsFor string) *Asked {
	if waitsFor != "" {
		return &Asked{OK: true, Msg: fmt.Sprintf("held: %s takes it once %s runs it", addr.Ref(owner), addr.Ref(waitsFor))}
	}
	return &Asked{OK: true, Msg: fmt.Sprintf("a draft: %s is not asked until it is queued (`hl task queue T%d`)", addr.Ref(owner), tid)}
}
