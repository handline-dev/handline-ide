package taskwrites

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
)

// gateKind is what the finish gate decides for a finish handed to the land_by agent.
type gateKind int

const (
	// gateGo: nothing is due, so the finish goes on as a plain handoff (also every handoff that is no finish).
	gateGo gateKind = iota
	// gateHeld: an OK already holds for the change (landok.Holds), so it goes on with no Ready and no new verdict.
	gateHeld
	// gateAuto: a fix to a screen with its fresh-eyes record, or a fix over the owner's OK that holds for it (landok.Held.Lines), which
	// goes on with an automatic OK.
	gateAuto
	// gateReady: Ready for the founder.
	gateReady
)

// gate is the finish gate's answer: landBy is the land_by agent the finish goes to ("" for a handoff that is no finish); why says why a
// screen finish waits for the founder; replace marks a newer finish of a task Ready now, which moves the Ready to it.
type gate struct {
	kind    gateKind
	landBy  string
	why     string
	replace bool
	// check is the agent the finish goes to for a design check before it is Ready for the founder (the workspace's screen_check_by), "" for none.
	check    string
	noScreen bool
}

// readies is whether the finish makes a Ready: for the founder, or with an automatic OK.
func (g gate) readies() bool { return g.kind == gateReady || g.kind == gateAuto }

// finishGate decides by's handoff of task tid to `to`, s its change as read before the write (readScreen), which it records, and record
// whether it carries a fresh-eyes record. Only a finish to the task's land_by agent is gated; an agent's handoff of a task Ready now is refused, save its
// maker replacing the Ready with a newer change (replaceReady). A finish goes to the founder after a Send back; else it goes on when an
// OK holds for its change; else it is due when its change has screen work or the task was opened as a draft (a story's sub-task), and
// a due screen finish that is a fix with its record goes on with an automatic OK.
func finishGate(tx *sql.Tx, tid int64, by, to string, s screenRead, record bool, noScreen string) (gate, error) {
	t, err := getTask(tx, tid)
	if err != nil || t == nil || actor.IsPerson(by) {
		return gate{}, err // no task: handOff refuses it
	}
	r, err := db.TaskReview(tx, tid)
	if err != nil {
		return gate{}, err
	}
	if r != nil && r.Ready {
		landBy, replace, err := replaceReady(tx, t, r, by, to, s)
		if err != nil {
			return gate{}, err
		}
		if err := s.found.keep(tx, tid); err != nil {
			return gate{}, err
		}
		g := gate{kind: gateReady, landBy: landBy, replace: replace}
		if s.screen {
			g.why = "it replaces the result they are looking at"
		}
		return g, nil
	}
	if t.Acting == by { // a finish to the land_by agent by the agent working it records the change it read
		if err := s.found.keep(tx, tid); err != nil {
			return gate{}, err
		}
	}
	if actor.IsPerson(to) || !goesToLandBy(tx, tid, to) {
		return gate{}, nil
	}
	landBy, err := landerOf(tx, tid, to, s)
	if err != nil {
		return gate{}, err
	}
	turns, err := db.Turns(tx, tid)
	if err != nil {
		return gate{}, err
	}
	for _, u := range turns {
		if actor.IsPerson(u.Agent) {
			return gate{}, refusal(fmt.Sprintf("T%d has %s's turn open: it goes to %s once they answer it", tid, addr.Ref(u.Agent), addr.Ref(to)))
		}
	}
	g, err := dueGate(tx, tid, r, s, record, noScreen, by)
	if err != nil {
		return gate{}, err
	}
	if g.kind == gateReady && s.screen {
		if g.check, err = ruleOf(tx, tid, team.RuleScreenCheckBy); err != nil {
			return gate{}, err
		}
		if g.check == by {
			g.check = ""
		}
	}
	if g.readies() && t.Acting != by {
		return gate{}, refusal(fmt.Sprintf("T%d goes to the owner before %s: %s, who works it, finishes it", tid, addr.Ref(to), addr.Ref(t.Acting)))
	}
	g.landBy = landBy
	return g, nil
}

// dueGate is finishGate's answer for a finish to the land_by agent that is not refused, r the task's review as tx reads it.
func dueGate(tx *sql.Tx, tid int64, r *db.Review, s screenRead, record bool, noScreen, by string) (gate, error) {
	check, err := openScreenCheck(tx, tid)
	if err != nil {
		return gate{}, err
	}
	passingClaim := check != nil && check.checker == by && check.builder != by && check.noScreen != ""
	switch {
	case r != nil && !r.OK && r.Redo > 0: // the newest verdict is a Send back
		return gate{kind: gateReady, why: "sent back by the owner"}, nil
	case s.held.Holds && s.read && !s.held.Same(r):
		return gate{kind: gateReady, why: "its OK changed while it was read"}, nil
	case s.held.Holds && s.held.Lines > 0 && !passingClaim && (noScreen == "" || s.unread) && s.unknown != "": // a fix over the owner's OK, in a folder new to the agent
		return gate{kind: gateReady, why: s.unknown}, nil
	case s.held.Holds && s.held.Lines > 0 && !passingClaim && (noScreen == "" || s.unread): // a fix over the owner's OK: an automatic OK over it, with no new record
		return gate{kind: gateAuto}, nil
	case s.held.Holds && s.held.Lines == 0:
		return gate{kind: gateHeld}, nil
	}
	if s.unread {
		return gate{kind: gateReady, why: s.why}, nil
	}
	if passingClaim && noScreen == "" {
		return gate{kind: gateReady}, nil
	}
	if s.screen && noScreen != "" {
		return noScreenGate(tx, tid, r, s, passingClaim)
	}
	return ordinaryDueGate(tx, tid, r, s, record)
}

func noScreenGate(tx *sql.Tx, tid int64, r *db.Review, s screenRead, passingClaim bool) (gate, error) {
	draft, err := db.OpenedAsDraft(tx, tid)
	if err != nil {
		return gate{}, err
	}
	if draft {
		return gate{kind: gateReady}, nil
	}
	if s.okTip != "" && !s.held.Same(r) {
		return gate{kind: gateReady, why: "its OK changed while it was read"}, nil
	}
	if !s.drawing || passingClaim {
		return gate{kind: gateAuto, noScreen: true}, nil
	}
	return gate{kind: gateReady}, nil
}

func ordinaryDueGate(tx *sql.Tx, tid int64, r *db.Review, s screenRead, record bool) (gate, error) {
	due := s.screen
	if !due {
		var err error
		if due, err = db.OpenedAsDraft(tx, tid); err != nil || !due {
			return gate{}, err
		}
	}
	switch {
	case !s.screen:
		return gate{kind: gateReady}, nil
	case s.okTip != "" && !s.held.Same(r): // the fix was measured over an OK that is no longer the newest verdict
		return gate{kind: gateReady, why: "its OK changed while it was read"}, nil
	case !s.fix:
		return gate{kind: gateReady, why: "not a fix: " + s.why}, nil
	case !record:
		return gate{kind: gateReady, why: "no fresh-eyes record: no run of the fresh-eyes subagent by you, after the task was delivered, over the before and after pictures in files"}, nil
	case s.unknown != "":
		return gate{kind: gateReady, why: s.unknown}, nil
	}
	return gate{kind: gateAuto}, nil
}
