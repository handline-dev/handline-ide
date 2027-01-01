package proposalwrites

import (
	"database/sql"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/lessons"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/rulesfold"
)

// What a stop in the middle of an apply left is found out here. Every apply runs under heldMu, so an Applying proposal seen by the sweep
// (which takes heldMu too) is one whose apply ended without an answer: the daemon stopped, or it failed after its first effect.

// appliedMark is the database row a change that writes the database commits in the same transaction as its effects: found after a stop, it
// says the change was made, and absent it says the transaction never committed.
func appliedMark(pid string) string { return "proposal_applied:" + pid }

// markApplied writes the mark of a stored proposal's change into the change's own transaction.
func markApplied(tx *sql.Tx, prop *Prop) error {
	if !prop.has("state") { // a draft nothing stored (an owner's retire with no session to wait for) has no one to find it out
		return nil
	}
	return db.SetMeta(tx, appliedMark(prop.id()), "1")
}

// dropSettledMarks deletes the marks nothing reads any more: a mark is read only while its proposal is Applying or Interrupted. It takes
// heldMu, so no apply writes a mark between the read of its proposal and the delete.
func (e *Env) dropSettledMarks() error {
	heldMu.Lock()
	defer heldMu.Unlock()
	names, err := db.MetaNames(e.DB, appliedMark(""))
	if err != nil {
		return err
	}
	for _, name := range names {
		pid := strings.TrimPrefix(name, appliedMark(""))
		prop, err := e.load(pid)
		if err != nil {
			e.logf("  proposal: %s: %v", name, err)
			continue
		}
		if prop == nil {
			if _, err := os.Stat(e.path(pid)); !os.IsNotExist(err) {
				continue // a file that cannot be read as a proposal may still be one
			}
		} else if prop.state() == stateApplying || prop.state() == stateInterrupted {
			continue
		}
		if err := db.ClearMeta(e.DB, name); err != nil {
			return err
		}
	}
	return nil
}

// cut ends an apply that failed after it began: the proposal is Interrupted and found out as after a stop. It answers as record does when
// the change is found made; otherwise the error is cause (nil for a stop found after a restart).
func (e *Env) cut(prop *Prop, cause error, tell bool) (bool, string, error) {
	if err := prop.move(eventCut); err != nil {
		return false, "", err
	}
	if err := e.save(prop); err != nil {
		e.logf("  proposal: %s: could not be stored as interrupted: %v", prop.id(), err)
		return false, "", cause
	}
	ok, said, err := e.settleInterrupted(prop, cause, tell)
	if err != nil {
		e.logf("  proposal: %s: %v", prop.id(), err)
	}
	if ok {
		return true, said, nil
	}
	return false, "", cause
}

// goOn carries a proposal a stopped daemon left on: an approval that began nothing is applied now, as decide would have, and one that was
// in the middle is found out.
func (e *Env) goOn(listed *Prop) error {
	heldMu.Lock()
	defer heldMu.Unlock()
	prop, err := e.load(listed.id())
	if err != nil || prop == nil {
		return err
	}
	switch prop.state() {
	case stateApproved:
		return e.goOnApproved(prop)
	case stateApplying:
		const tellProposer = true
		_, _, err := e.cut(prop, nil, tellProposer)
		return err
	case stateInterrupted:
		const tellProposer = true
		_, _, err := e.settleInterrupted(prop, nil, tellProposer)
		return err
	}
	return nil // settled since it was listed
}

func (e *Env) goOnApproved(prop *Prop) error {
	by, _ := e.decisionOf(prop.id())["by"].(string) // the proof's own word, not the file's
	kind, id, ok := actor.Parse(by)
	if !ok || kind != actor.Person || !owners.Is(e.Home, by) {
		// Nobody on record can be the owner this applies as: it waits for an Allow that says who.
		if err := e.begin(prop); err != nil {
			return err
		}
		const applied, tellProposer = false, true
		_, _, err := e.record(prop, applied, "who approved it is not recorded, so it was not applied", prop.str("note"), tellProposer)
		return err
	}
	name, _, _ := team.Named(e.DB, id)
	founder := rpc.Caller{Kind: "person", Key: by, Role: "owner", Info: map[string]any{"kind": "person", "key": by, "name": name}}
	const tellProposer = true
	_, _, err := e.applyDecision(prop.id(), prop, founder, prop.str("note"), tellProposer)
	return err
}

// settleInterrupted finds out what an Interrupted proposal did and ends it: applied when it is found done, open again otherwise, saying
// so as it is. It is never applied again without the owner's new Allow. cause is the failure that interrupted it; nil for a stop, whose
// run turn on the task it ends here as an apply's caller would.
func (e *Env) settleInterrupted(prop *Prop, cause error, tell bool) (bool, string, error) {
	result, said := e.findOut(prop)
	turn := cause == nil && e.runTurnOn(prop)
	const applied = true
	if result == foundDone {
		ok, said, err := e.record(prop, applied, said, "", tell && !turn)
		if turn && err == nil {
			by := prop.str("decided_by")
			e.endRunTurn(prop, by, db.TurnPass, "", runAnswered(prop, runTask(prop), by, "approved", "", said))
		}
		return ok, said, err
	}
	switch {
	case cause != nil && result == foundUnknown:
		said = cause.Error() + ": " + said
	case cause != nil:
		said = cause.Error()
	case result == foundNot:
		said = "the daemon stopped before it was applied: " + said + ". Allow it again to apply it."
	}
	return e.record(prop, !applied, said, "", tell && !turn)
}

type found int

const (
	foundNot     found = iota // it was not applied
	foundDone                 // it was applied
	foundUnknown              // it cannot be known
)

// findOut is whether the change of an Interrupted proposal was made, by its kind, and what to tell the owner of it.
func (e *Env) findOut(prop *Prop) (found, string) {
	notApplied := "it was not applied"
	switch prop.kind() {
	case "run": // a command runs once: its record is the guard
		ran, err := e.started(prop)
		switch {
		case err != nil:
			return foundUnknown, unknownAsk("could not read whether its command was started: look at the command's window")
		case ran:
			return foundDone, "its command was started; you are told how it ends"
		}
		return foundNot, "its command was not started"
	case "secret": // the values were kept by the answer: the apply only checks them
		ok, said, err := e.secretsSaved(prop)
		switch {
		case err != nil:
			return foundUnknown, unknownAsk("could not read which secrets are kept: look at the kept secrets of " + prop.str("agent"))
		case ok:
			return foundDone, said
		}
		return foundNot, said
	case "call":
		if slices.Contains(e.keptAnswers(prop.id()), rpcRequestID(prop.id())) {
			return foundDone, "done: " + prop.str("set.label")
		}
		// A call may act outside the database before it records its answer, so no answer does not say nothing was done.
		return foundUnknown, unknownAsk("the call " + prop.str("set.label") + " left no answer, so what it did is not known: look at what it changes")
	case "settings":
		if isSandboxAsk(prop) {
			return e.markFound(prop, notApplied)
		}
		return e.settingsFound(prop, notApplied)
	case rulesfold.ReviewKind:
		reviews, err := lessons.RuleReviews(e.DB)
		if err != nil {
			return foundUnknown, unknownAsk("could not read the review: look at the preferences of " + prop.str("agent"))
		}
		for _, r := range reviews {
			if r.ID == prop.id() && r.Applied {
				return foundDone, "Preferences updated."
			}
		}
		return foundNot, notApplied
	}
	// A roster change, a schedule, a rule, a hang, a context, a workspace or a bundle of them is one transaction with its mark in it.
	return e.markFound(prop, notApplied)
}

func (e *Env) markFound(prop *Prop, notApplied string) (found, string) {
	_, ok, err := db.Meta(e.DB, appliedMark(prop.id()))
	switch {
	case err != nil:
		return foundUnknown, unknownAsk("could not read whether it was applied: look at what it changes")
	case ok:
		return foundDone, "it was applied before the daemon stopped"
	}
	return foundNot, notApplied
}

// settingsFound reads each key's own answer: setting.set keeps one under the request id of the pair. All kept is done, none is not done,
// and some means the ones before the stop were set and the rest were not.
func (e *Env) settingsFound(prop *Prop, notApplied string) (found, string) {
	keys := map[string]bool{}
	for k := range prop.sets() {
		keys[k] = true
	}
	for k := range prop.resets() {
		keys[k] = true
	}
	kept := map[string]bool{}
	for _, id := range e.keptAnswers(prop.id()) {
		if key, ok := strings.CutPrefix(id, rpcRequestID(prop.id())+"-"); ok {
			kept[key] = true
		}
	}
	var set, left []string
	for k := range keys {
		if kept[k] {
			set = append(set, k)
		} else {
			left = append(left, k)
		}
	}
	sort.Strings(set)
	sort.Strings(left)
	switch {
	case len(set) == 0:
		return foundNot, notApplied
	case len(left) == 0:
		return foundDone, "set: " + strings.Join(set, ", ")
	}
	return foundNot, fmt.Sprintf("it was applied in part before the daemon stopped: %s %s set, %s %s not. Look at them, and allow it again to set the rest.",
		strings.Join(set, ", "), pluralWas(len(set)), strings.Join(left, ", "), pluralWas(len(left)))
}

func pluralWas(n int) string {
	if n == 1 {
		return "was"
	}
	return "were"
}

// unknownAsk is what an Interrupted proposal says when it cannot be known: it may have been applied already, and where to look.
func unknownAsk(look string) string {
	return "it may have been applied already: " + look + ". It is not applied again unless you allow it again."
}

func rpcRequestID(pid string) string { return "proposal-" + pid }

// keptAnswers are the request ids whose answers are kept for proposal pid: the call's own, and each setting key's.
func (e *Env) keptAnswers(pid string) []string {
	ids, err := db.KeptAnswerIDs(e.DB, rpcRequestID(pid))
	if err != nil {
		e.logf("  proposal: could not read the kept answers of %s: %v", pid, err)
	}
	return ids
}
