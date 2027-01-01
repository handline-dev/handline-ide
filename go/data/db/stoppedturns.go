package db

// StoppedTurnDue is the contact turn for agent on tid after 30 minutes with no work on the task.
func StoppedTurnDue(q Q, tid int64, agent string, now int64) (since int64, due bool, err error) {
	task, err := GetTask(q, tid)
	if err != nil || task == nil || task.Ended() {
		return 0, false, err
	}
	turns, err := Turns(q, tid)
	if err != nil || len(turns) == 0 {
		return 0, false, err
	}
	top := turns[len(turns)-1]
	if top.By != "daemon" || top.Evidence != StoppedTurnPrefix+agent {
		return 0, false, nil
	}
	waits, err := TaskWaits(q, tid)
	if err != nil || waits {
		return 0, false, err
	}
	delivery, err := LiveDelivery(q, tid, top.Agent)
	if err != nil {
		return 0, false, err
	}
	if delivery != nil {
		blocked, err := HeadTaskBlocked(q, top.Agent, delivery)
		if err != nil || blocked {
			return 0, false, err
		}
	}
	last, err := LastTaskAction(q, tid, top.Agent)
	if err != nil {
		return 0, false, err
	}
	var progress int64
	err = q.QueryRow(`SELECT COALESCE(MAX(m.updated), 0) FROM meta m WHERE m.value <> '' AND (m.name = 'progress-task:' || ?1 OR m.name IN
		(SELECT 'progress:' || r.id FROM task_requests tr JOIN requests r ON r.id = tr.request_id WHERE tr.task_id = ?1 AND r.target = ?2))`, tid, top.Agent).Scan(&progress)
	if err != nil {
		return 0, false, err
	}
	since = max(top.Since, last, progress)
	return since, now-since >= 1800, nil
}
