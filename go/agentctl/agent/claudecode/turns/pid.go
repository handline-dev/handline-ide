package turns

import "time"

func (tr *turn) stopPid() {
	if tr.unwatchPid != nil {
		tr.unwatchPid()
		tr.unwatchPid = nil
	}
	tr.pid = 0
}

// watchPid finds the process outside the lock and installs it only for the same launch.
func (t *Tracker) watchPid(agent string, epoch uint64) {
	t.mu.Lock()
	find := t.pid
	t.mu.Unlock()
	pid := find(agent)
	if pid <= 0 || zombie(pid) {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	tr := t.get(agent)
	if tr.pid != 0 || tr.epoch != epoch {
		return
	}
	stop, err := watchExit(pid, func() { t.exited(agent, pid, epoch) })
	if err != nil {
		if t.Log != nil {
			t.Log("  turns: %s: cannot watch session pid %d, a hard kill is seen at the next tick: %v", agent, pid, err)
		}
		return
	}
	tr.pid, tr.unwatchPid = pid, stop
}

const reapWait = 2 * time.Second

// exited ends only the session whose process was watched.
func (t *Tracker) exited(agent string, pid int, epoch uint64) {
	wait := reapWait
	if t.reapWait != 0 {
		wait = t.reapWait
	}
	for deadline := time.Now().Add(wait); time.Now().Before(deadline) && !reaped(pid); {
		time.Sleep(20 * time.Millisecond)
	}
	t.mu.Lock()
	tr := t.get(agent)
	if tr.pid != pid || tr.epoch != epoch {
		t.mu.Unlock()
		return
	}
	tr.unwatchPid, tr.pid = nil, 0
	tr.stopWatch()
	tr.ended = true
	was := tr.state
	tr.background, tr.bgKnown = nil, false
	tr.set(Unknown)
	changed, ended := t.changed, t.ended
	t.mu.Unlock()
	if was != Unknown && changed != nil {
		changed(agent)
	}
	if ended != nil {
		ended(agent)
	}
}
