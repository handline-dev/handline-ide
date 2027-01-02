package compose

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/taskboard/supervisor"
)

// waitPorts is tick.WaitPorts: a stuck wait is a notice to an agent, or a decision card of the founder's.
type waitPorts struct {
	env  *supervisor.Env
	home string
	log  func(string, ...any)
}

func (w waitPorts) Agents() ([]string, error) { return paths.ReadAgents(w.home) }

// Tell is a say, not a digest notice: an agent in a stuck wait is likely closed, and a digest wakes no one.
func (w waitPorts) Tell(q db.Q, agent, text string) error {
	rid, err := w.env.BoardSay(q, agent, text, "wait-for graph")
	if err != nil {
		return err
	}
	w.env.After(rid, agent)
	return nil
}

func (w waitPorts) Raise(q db.Q, who, text, source string) (int64, error) {
	return w.env.RaiseDecision(q, who, text, source, "", 0, 0)
}

func (w waitPorts) Close(q db.Q, tid int64, why string) error {
	ok, refused, err := founderCloser{w.env, w.home}.MarkDoneByFounder(q, tid, why)
	if err == nil && !ok { // work opened under the card since: it stays the founder's to close
		w.log("  wait-for: T%d not closed: %s", tid, refused)
	}
	return err
}
