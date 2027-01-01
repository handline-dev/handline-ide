package reads

import (
	"fmt"
	"slices"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/addr"
)

// stoppedAgentRows is one row for each of the person's agents stalled by a stop a Restart ends, while open work waits on it. Work held
// by a row already in turn (an offline device, a login) is not counted.
func (e *Env) stoppedAgentRows(turn, loginRows []map[string]any) ([]map[string]any, error) {
	person := e.person()
	agents, err := query(e.DB, `SELECT 'a' || a.id AS agent, s.stop_kind, s.stop_tries, COALESCE(s.stop_since, s.updated, 0) AS since
		FROM agents a JOIN people p ON 'p' || p.id = a.owner JOIN agent_state s ON s.agent = 'a' || a.id
		WHERE a.owner = ? AND p.removed_at IS NULL AND a.enabled = 1 AND s.state = ? ORDER BY a.id`, person, states.Stalled)
	if err != nil {
		return nil, err
	}
	var rows []map[string]any
	held := OfflineHeld(turn)
	for _, a := range agents {
		kind := verdict.ParseStuckKind(a.str("stop_kind"))
		if !restartEnds[kind] || !kind.Needed(a.i("stop_tries")) {
			continue
		}
		agent := a.str("agent")
		if loginHolds(loginRows, e.ShownAs(person, agent)) || e.AgentAway != nil && e.AgentAway(agent) != "" {
			continue
		}
		waiting, err := e.runnableTasks(agent)
		if err != nil {
			return nil, err
		}
		contactTurns, err := db.StoppedTurnTasks(e.DB, agent)
		if err != nil {
			return nil, err
		}
		for _, tid := range contactTurns {
			_, due, err := db.StoppedTurnDue(e.DB, tid, agent, db.Now())
			if err != nil {
				return nil, err
			}
			if due {
				waiting = append(waiting, tid)
			}
		}
		tasks := []int64{}
		for _, id := range waiting {
			if !held[id] {
				tasks = append(tasks, id)
			}
		}
		if len(tasks) == 0 {
			continue
		}
		since := ts(a.i("since"))
		name := addr.For(e.DB, person, agent)
		title := name + " stopped answering"
		if kind != verdict.StuckStuck {
			title = name + " didn't start"
		}
		row := pendingRow(nil, title, needKind[NeedDecision], []int64{}, unread{}, since)
		row["source"], row["need"], row["agent"] = "stopped_agent", NeedDecision, agent
		row["id"] = fmt.Sprintf("%s@%d", agent, a.i("since"))
		row["stopped_agent"] = map[string]any{"agent": agent, "kind": string(kind), "since": since, "tasks": tasks}
		rows = append(rows, row)
	}
	return e.stoppedTaskRows(rows, held, loginRows)
}

// restartEnds are the stops a Restart ends. A folder-trust or start-up dialog, a login and a model are not: they wait on a person or an account.
var restartEnds = map[verdict.StuckKind]bool{verdict.StuckStuck: true, verdict.StuckStart: true, verdict.StuckWake: true, verdict.StuckHandoff: true}

// runnableTasks is agent's open, queued tasks that no other open task blocks: the ones that go on once it runs.
func (e *Env) runnableTasks(agent string) ([]int64, error) {
	rows, err := query(e.DB, "SELECT t.id FROM tasks t WHERE "+db.ActingSQL("t")+" = ? AND t.done_evidence IS NULL AND t.discarded_by IS NULL AND t.queued_by IS NOT NULL "+
		"AND NOT EXISTS (SELECT 1 FROM task_blocks b JOIN tasks x ON x.id = b.blocks_on WHERE b.task_id = t.id AND "+db.BlockingSQL("x")+") ORDER BY t.id", agent)
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(rows))
	for i, r := range rows {
		ids[i] = r.i("id")
	}
	return ids, nil
}

// OfflineHeld is the tasks the offline-device rows in turn stand for.
func OfflineHeld(turn []map[string]any) map[int64]bool {
	held := map[int64]bool{}
	for _, r := range turn {
		device, _ := r["offline_device"].(map[string]any)
		tasks, _ := device["tasks"].([]map[string]any)
		for _, t := range tasks {
			id, _ := t["task"].(int64)
			held[id] = true
		}
	}
	return held
}

// OfflineHeldForRequests is the offline-device work in the active Requests turn, excluding decisions put off to Later.
func (e *Env) OfflineHeldForRequests() (map[int64]bool, error) {
	pending, err := e.oneAnswer().pending(nil)
	if err != nil {
		return nil, err
	}
	return OfflineHeld(pending.answer), nil
}

// loginHolds is whether a login row waits on the agent shown as name.
func loginHolds(loginRows []map[string]any, name string) bool {
	return slices.ContainsFunc(loginRows, func(r map[string]any) bool {
		agents, _ := r["agents"].([]string)
		return slices.Contains(agents, name)
	})
}
