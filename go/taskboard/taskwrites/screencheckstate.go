package taskwrites

import (
	"github.com/handline/handline/go/data/db"
)

// The design check a workspace's screen_check_by rule asks of a finish with screen work before it is Ready for the founder: a
// task_screen_check event. The finish's maker writes asked (the agent it was handed to, and what its Ready would lead with); that agent
// closes it with passed (its own finish to the land_by agent, which makes the Ready) or sent_back (the task handed back to the maker).
// Step 6 counts sent_back like a redo.
const (
	screenCheckKind = "task_screen_check"
	checkAsked      = "asked"
	checkPassed     = "passed"
	checkSentBack   = "sent_back"
)

// screenCheck is a design check that is open: its finish was handed to checker and not yet passed or sent back.
type screenCheck struct {
	builder, checker string
	noScreen         string
	// summary is what changes for the founder as the finish told it, empty when it told none: the Ready of the check's pass keeps it
	// when its own finish does not say.
	summary readySummary
}

// addScreenCheck records that by moved task tid's design check to state: asked, by the finish's maker (checker the agent it went to, more
// the summary the finish carried); passed or sent_back, by the checker.
func addScreenCheck(q db.Q, tid int64, by, state, checker string, more ...db.KV) error {
	_, err := db.AddEvent(q, by, screenCheckKind, append([]db.KV{{K: "task_id", V: tid}, {K: "state", V: state}, {K: "checker", V: checker}}, more...)...)
	return err
}

// openScreenCheck is task tid's design check that waits for its agent: the newest check event is asked. nil for none.
func openScreenCheck(q db.Q, tid int64) (*screenCheck, error) {
	agent, p, ok, err := db.LastTaskEvent(q, screenCheckKind, tid)
	if err != nil || !ok || p["state"] != checkAsked {
		return nil, err
	}
	text := func(k string) string { s, _ := p[k].(string); return s }
	return &screenCheck{builder: agent, checker: text("checker"), noScreen: text("no_screen"),
		summary: readySummary{text("summary"), text("summary_before"), text("summary_why"), text("summary_now")}}, nil
}

// checkStep is how a handoff of task tid by me to `to` stands to the task's open design check.
type checkStep struct {
	open      *screenCheck
	tid       int64
	me        string
	sendsBack bool // me is the check agent and hands the task back to the finish's maker
}

func readCheckStep(q db.Q, tid int64, me, to string) (checkStep, error) {
	open, err := openScreenCheck(q, tid)
	if open != nil && open.checker != me {
		open = nil // only its agent's handoffs close it
	}
	return checkStep{open: open, tid: tid, me: me, sendsBack: open != nil && open.builder == to}, err
}

// summaryFor is the summary the handoff leads its Ready with: its own, else the one the finish it checks said.
func (c checkStep) summaryFor(given readySummary) readySummary {
	if c.open != nil && !given.given() {
		return c.open.summary
	}
	return given
}

// close records the check's end once the handoff was allowed: passed by its finish to the land_by agent, sent_back by its handoff to the maker.
func (c checkStep) close(q db.Q, g gate, asked *Asked) error {
	switch {
	case c.open == nil || asked == nil || !asked.OK:
		return nil
	case c.sendsBack:
		return addScreenCheck(q, c.tid, c.me, checkSentBack, c.me)
	case g.landBy != "":
		return addScreenCheck(q, c.tid, c.me, checkPassed, c.me)
	}
	return nil
}
