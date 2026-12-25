package db

import (
	"time"

	"github.com/handline/handline/go/kit/policy"
)

// Watch is what a gate task watches: Target of Vendor (an outside tool, package watch), waiting for Until, said as Label ("PR #418 CI").
// Result is what it opened with, "" while it watches: passed, failed or timed_out. Error is why its last read failed, "" when it did not;
// one that starts with PassHeld is no failed read (the watch passed, and the close that follows it waits). Closes is the task the gate
// closes when it passes (task.wait then done), 0 for a gate that only gives the tasks it blocks back to their holders.
type Watch struct {
	Vendor, Target, Until, Label string
	Result, Error                string
	Since                        int64 // when the gate started watching: its creation
	Closes                       int64
}

// PassHeld starts the Error of a gate whose watch has passed but which stays open: the task it closes cannot be closed yet, and the next
// look at the gate tries again.
const PassHeld = "passed, "

// GateDeadlineS is a gate's time box when none is given (policy.GateDeadline).
const GateDeadlineS = int64(policy.GateDeadline / time.Second)

// OpenGate makes task tid, owned by Gate, watch w: it is queued by `by` and doing from now, and its deadline is its time box from now.
// A zero w watches nothing and has no deadline: the part of the daemon that opened it closes it (a lease's gate).
func OpenGate(q Q, tid int64, by string, w Watch) error {
	now := Now()
	if w.Vendor == "" {
		_, err := q.Exec("UPDATE tasks SET queued_by = COALESCE(queued_by, ?), queued_at = COALESCE(queued_at, ?), sent_at = ? WHERE id = ?",
			by, now, now, tid)
		return err
	}
	_, err := q.Exec("UPDATE tasks SET watch_vendor = ?, watch_target = ?, watch_until = ?, watch_label = ?, watch_closes = NULLIF(?, 0), "+
		"queued_by = COALESCE(queued_by, ?), queued_at = COALESCE(queued_at, ?), sent_at = ?, timeout_at = ? + COALESCE(timeout_s, ?) WHERE id = ?",
		w.Vendor, w.Target, w.Until, w.Label, w.Closes, by, now, now, now, GateDeadlineS, tid)
	return err
}

// OpenLeaseGates are the open gates that watch nothing (a lease's) created before at.
func OpenLeaseGates(q Q, before int64) ([]int64, error) {
	rows, err := q.Query("SELECT id FROM tasks WHERE owner = ? AND watch_vendor IS NULL AND done_evidence IS NULL AND discarded_by IS NULL "+
		"AND created_at < ? ORDER BY id", Gate, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

const watchCols = "watch_vendor, watch_target, watch_until, watch_label, COALESCE(watch_result, ''), COALESCE(watch_error, ''), created_at, " +
	"COALESCE(watch_closes, 0)"

func (w *Watch) dest() []any {
	return []any{&w.Vendor, &w.Target, &w.Until, &w.Label, &w.Result, &w.Error, &w.Since, &w.Closes}
}

// OpenGates are the gates still watching, oldest first, with their deadline (timeout_at, 0 for none).
func OpenGates(q Q) (ids []int64, watches []Watch, deadlines []int64, err error) {
	rows, err := q.Query("SELECT id, "+watchCols+", COALESCE(timeout_at, 0) FROM tasks WHERE owner = ? AND watch_vendor IS NOT NULL "+
		"AND done_evidence IS NULL AND discarded_by IS NULL ORDER BY id", Gate)
	if err != nil {
		return nil, nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, deadline int64
		var w Watch
		if err := rows.Scan(append(append([]any{&id}, w.dest()...), &deadline)...); err != nil {
			return nil, nil, nil, err
		}
		ids, watches, deadlines = append(ids, id), append(watches, w), append(deadlines, deadline)
	}
	return ids, watches, deadlines, rows.Err()
}

// SetWatchResult keeps what the gate opened with.
func SetWatchResult(q Q, tid int64, result string) error {
	_, err := q.Exec("UPDATE tasks SET watch_result = ?, watch_error = NULL WHERE id = ?", result, tid)
	return err
}

// SetWatchError keeps why the gate's last read failed; "" clears it.
func SetWatchError(q Q, tid int64, why string) error {
	_, err := q.Exec("UPDATE tasks SET watch_error = NULLIF(?, '') WHERE id = ?", why, tid)
	return err
}

// FailedCIGates is how many gates that closed task tid on pull request target ended failed on its CI: the tries an agent has had at it.
func FailedCIGates(q Q, tid int64, target string) (int, error) {
	var n int
	err := q.QueryRow("SELECT COUNT(*) FROM tasks WHERE owner = ? AND watch_closes = ? AND watch_target = ? AND watch_result = 'failed' "+
		"AND done_evidence GLOB 'ci failed*'", Gate, tid, target).Scan(&n)
	return n, err
}
