package db

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/kit/sqltext"
)

// EffectiveTaskDevice is where the task's work is now: the device its holder's open session runs on, else the device the task keeps (where a start
// would go).
func EffectiveTaskDevice(q Q, task int64, self string) (string, error) {
	devices, err := EffectiveTaskDevices(q, []int64{task}, self)
	return devices[task], err
}

// EffectiveTaskDeviceSQL is the same rule for a task row t; its parameter is the main computer's node.
func EffectiveTaskDeviceSQL() sqltext.SQL {
	return "COALESCE(CASE WHEN t.done_evidence IS NULL AND t.discarded_by IS NULL THEN " +
		"(SELECT COALESCE(NULLIF(s.node, ''), ?) FROM agent_state s WHERE s.agent = " + ActingSQL("t") +
		" AND s.current_task = t.id AND COALESCE(s.terminal, '') <> '' AND COALESCE(s.closed_at, 0) = 0) END, NULLIF(t.device, ''), '')"
}

// EffectiveTaskDevices reads the current devices of several tasks in one query.
func EffectiveTaskDevices(q Q, tasks []int64, self string) (map[int64]string, error) {
	devices := make(map[int64]string, len(tasks))
	if len(tasks) == 0 {
		return devices, nil
	}
	args := append([]any{self}, Args(tasks)...)
	rows, err := q.Query(string("SELECT t.id, "+EffectiveTaskDeviceSQL()+" FROM tasks t WHERE t.id IN ("+sqltext.Marks(len(tasks))+")"), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var task int64
		var device string
		if err := rows.Scan(&task, &device); err != nil {
			return nil, err
		}
		devices[task] = device
	}
	return devices, rows.Err()
}

// PersonMovedUnstarted reports an explicit device move still awaiting its first start.
func PersonMovedUnstarted(q Q, agent string) (bool, error) {
	var yes bool
	err := q.QueryRow(`SELECT EXISTS(SELECT 1 FROM agent_state a JOIN tasks t ON t.id = a.current_task
		LEFT JOIN task_refs r ON r.task = t.id AND r.claim = t.claim
		WHERE a.agent = ? AND t.device_by IS NOT NULL AND r.started_at IS NULL AND t.done_evidence IS NULL AND t.discarded_by IS NULL
		AND EXISTS (SELECT 1 FROM events e WHERE e.kind = 'task_device_moved' AND json_valid(e.payload)
		AND json_extract(e.payload, '$.task_id') = t.id AND json_extract(e.payload, '$.claim') = t.claim))`, agent).Scan(&yes)
	return yes, err
}

// SetTaskDevice keeps node as the machine task's session starts on, once: a task that has one keeps it.
func SetTaskDevice(q Q, task int64, node string) error {
	return SetTaskDeviceBy(q, task, node, "")
}

// SetTaskDeviceBy records a person's choice, or no chooser for automatic placement.
func SetTaskDeviceBy(q Q, task int64, node, person string) error {
	_, err := q.Exec("UPDATE tasks SET device = ?, device_by = NULLIF(?, '') WHERE id = ? AND device IS NULL", node, person, task)
	return err
}

// KeepTaskOnWork keeps task on node, where its holder's session reports work from, whatever it was kept on before. A device a
// person chose stays. The caller has checked that the task's current claim began and was given in that session.
func KeepTaskOnWork(q Q, task int64, node string) error {
	result, err := q.Exec("UPDATE tasks SET device = ? WHERE id = ? AND COALESCE(device, '') <> ? AND device_by IS NULL", node, task, node)
	if err != nil {
		return err
	}
	_, err = deviceChanged(q, task, result)
	return err
}

// GivenInSession is whether agent was given task, or started it, in the session it has open on a runner now. One it holds from an
// earlier session is not work of this one: placement may yet end this session and open it elsewhere.
func GivenInSession(q Q, agent string, task int64) (bool, error) {
	var given bool
	err := q.QueryRow(string("SELECT EXISTS(SELECT 1 FROM node_sessions s WHERE s.agent = ?1 AND ("+
		"EXISTS(SELECT 1 FROM task_requests l JOIN requests r ON r.id = l.request_id WHERE l.task_id = ?2 AND r.target = ?1 AND r.kind = 'task' AND r.delivered_at >= s.opened_at) "+
		"OR EXISTS(SELECT 1 FROM events WHERE agent = ?1 AND kind IN ('task_start', 'task_begin') AND ts >= s.opened_at AND "+eventTask+" = ?2)))"), agent, task).Scan(&given)
	return given, err
}

// MoveTask changes the device only if the caller's view of its current claim is still current.
// Call it in the transaction that transfers the task and removes the old session.
func MoveTask(q Q, task int64, from, to string, claim int64, runAs, person string) (bool, error) {
	result, err := q.Exec("UPDATE tasks SET device = ?, device_by = NULLIF(?, ''), device_auto = 0, claim = claim + 1, run_as = NULLIF(?, '') WHERE id = ? AND COALESCE(device, '') = ? AND claim = ? AND done_evidence IS NULL AND discarded_by IS NULL", to, person, runAs, task, from, claim)
	if err != nil {
		return false, err
	}
	return deviceChanged(q, task, result)
}

// MoveTaskFromSession checks the former session's machine when the task kept no device, or kept another one than its session runs on.
func MoveTaskFromSession(q Q, task int64, agent, from, to, self string, claim int64, runAs, person string) (bool, error) {
	result, err := q.Exec("UPDATE tasks SET device = ?, device_by = NULLIF(?, ''), device_auto = 0, claim = claim + 1, run_as = NULLIF(?, '') WHERE id = ? AND COALESCE(device, '') <> ? AND claim = ? AND done_evidence IS NULL AND discarded_by IS NULL AND EXISTS (SELECT 1 FROM agent_state WHERE agent = ? AND current_task = ? AND COALESCE(NULLIF(node, ''), ?) = ?)", to, person, runAs, task, from, claim, agent, task, self, from)
	if err != nil {
		return false, err
	}
	return deviceChanged(q, task, result)
}

// ForgetNode removes a gone machine from the agents that last ran on it. Tasks stay assigned until a person moves them.
func ForgetNode(q Q, node string) error {
	_, err := q.Exec("UPDATE agent_state SET node = NULL WHERE node = ?", node)
	return err
}

// ClearTaskDevice lets go of the machine task kept, from, so its next session is placed again; the claim moves on, so the old machine's
// session can write nothing for it.
func ClearTaskDevice(q Q, task int64, from string) error {
	result, err := q.Exec("UPDATE tasks SET device = NULL, device_by = NULL, claim = claim + 1 WHERE id = ? AND device = ?", task, from)
	if err != nil {
		return err
	}
	_, err = deviceChanged(q, task, result)
	return err
}

// LetGoUnchosenTaskDevice lets task's kept device go when no person chose it: its next holder's session, else its pick, else the placement,
// says where it runs. A chosen device stays.
func LetGoUnchosenTaskDevice(q Q, task int64) error {
	result, err := q.Exec("UPDATE tasks SET device = NULL WHERE id = ? AND device IS NOT NULL AND device_by IS NULL", task)
	if err != nil {
		return err
	}
	_, err = deviceChanged(q, task, result)
	return err
}

// deviceChanged reports whether result moved task off its device, and then drops the kept reason it waits: that was about the old one,
// and the next sweep writes the new one.
func deviceChanged(q Q, task int64, result sql.Result) (bool, error) {
	count, err := result.RowsAffected()
	if err != nil || count != 1 {
		return false, err
	}
	return true, ClearMeta(q, fmt.Sprintf("taskhold:%d", task))
}
