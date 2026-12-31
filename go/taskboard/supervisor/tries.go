package supervisor

import (
	"fmt"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/textsafe"
)

// Try counts one try of a chase the daemon keeps up by itself (db.CountTry) and answers the permit to send it with. At the limit it sends
// nothing to the agent and says once, to whoever the task answers to (else the workspace's contact), that it has stopped and why.
func (e *Env) Try(q db.Q, c db.Chase, why string, now int64) (permit db.Permit, ok bool, err error) {
	defer Catch(&err)
	said, permit, err := db.CountTry(q, c, why, now)
	check(err)
	if said == db.TryStop {
		if err := e.sayStopped(q, c, why, now); err != nil {
			check(db.UnstopChase(q, c))
			check(err)
		}
	}
	return permit, said == db.TryNow, nil
}

func (e *Env) sayStopped(q db.Q, c db.Chase, why string, now int64) (err error) {
	defer Catch(&err)
	to, about := "", addr.Ref(c.Agent)
	if c.Task != 0 {
		if task := must(db.GetTask(q, c.Task)); task != nil {
			to = task.AnswersTo()
			about = fmt.Sprintf("%s about T%d (%s)", about, c.Task, textsafe.Oneline(task.Title))
		}
	}
	text := fmt.Sprintf("Handline has stopped asking %s after %d tries: %s.", about, verdict.MaxTries, why)
	if c.Task != 0 {
		text += " It asks again once someone does something on the task."
	}
	check(e.TellAbout(q, to, c.Agent, c.Task, text, db.News("stopped_asking"), now))
	e.log("  %s: T%d %s - given up after %d tries", c.Agent, c.Task, c.Cause, verdict.MaxTries)
	return nil
}

// Listens is whether agent has an open session something can be typed at. Without one a notice waits, and no try is counted.
func (e *Env) Listens(q db.Q, agent string) bool {
	row := stateOf(q, agent)
	return (row == nil || !row.ClosedAt.Valid || row.ClosedAt.Int64 == 0) && e.openSession(agent, row)
}
