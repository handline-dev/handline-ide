package reads

import (
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/addr"
)

type stoppedTaskDelivery interface {
	StoppedTask(q db.Q, agent string, now int64) (task, since int64, err error)
}

type stoppedTaskDue struct {
	task, since int64
}

// stoppedTaskRows adds an owner decision after the contact's turn has waited,
// or after the stop itself when there is no contact that can take a turn.
func (e *Env) stoppedTaskRows(rows []map[string]any, held map[int64]bool, loginRows []map[string]any) ([]map[string]any, error) {
	agents, err := query(e.DB, "SELECT 'a' || id AS agent FROM agents WHERE owner = ? AND enabled = 1 ORDER BY id", e.person())
	if err != nil {
		return nil, err
	}
	roster, err := team.ReadTeam(e.DB)
	if err != nil {
		return nil, err
	}
	for _, entry := range agents {
		agent := entry.str("agent")
		if loginHolds(loginRows, e.ShownAs(e.person(), agent)) || hasStoppedRow(rows, agent) || e.AgentAway != nil && e.AgentAway(agent) != "" {
			continue
		}
		tasks, err := e.stoppedTasksDue(agent, roster, db.Now())
		if err != nil {
			return nil, err
		}
		var visible []int64
		var since int64
		for _, task := range tasks {
			if !held[task.task] {
				visible = append(visible, task.task)
				if since == 0 || task.since < since {
					since = task.since
				}
			}
		}
		if len(visible) == 0 {
			continue
		}
		stamp := ts(since)
		row := pendingRow(nil, addr.For(e.DB, e.person(), agent)+" stopped answering", needKind[NeedDecision], []int64{}, unread{}, stamp)
		row["source"], row["need"], row["agent"] = "stopped_agent", NeedDecision, agent
		row["id"] = fmt.Sprintf("%s@%d", agent, since)
		row["stopped_agent"] = map[string]any{"agent": agent, "kind": "stuck", "since": stamp, "tasks": visible}
		rows = append(rows, row)
	}
	return rows, nil
}

func hasStoppedRow(rows []map[string]any, agent string) bool {
	for _, row := range rows {
		if row["agent"] == agent {
			return true
		}
	}
	return false
}

func (e *Env) stoppedTasksDue(agent string, roster *team.Team, now int64) ([]stoppedTaskDue, error) {
	turns, err := db.StoppedTurnTasks(e.DB, agent)
	if err != nil {
		return nil, err
	}
	var due []stoppedTaskDue
	for _, tid := range turns {
		since, ready, err := db.StoppedTurnDue(e.DB, tid, agent, now)
		if err != nil {
			return nil, err
		}
		if !ready {
			continue
		}
		due = append(due, stoppedTaskDue{task: tid, since: since})
	}
	delivery, ok := e.Delivery.(stoppedTaskDelivery)
	if !ok {
		return due, nil
	}
	tid, since, err := delivery.StoppedTask(e.DB, agent, now)
	if err != nil || tid == 0 || now-since < 1800 {
		return due, err
	}
	contact := roster.ContactOf(roster.TeamOf(agent))
	stack, err := db.Turns(e.DB, tid)
	if err != nil {
		return nil, err
	}
	in, err := db.InStack(e.DB, tid, contact)
	if err != nil {
		return nil, err
	}
	if contact == "" || contact == agent || in || len(stack) >= db.MaxTurns {
		due = append(due, stoppedTaskDue{task: tid, since: since})
	}
	return due, nil
}
