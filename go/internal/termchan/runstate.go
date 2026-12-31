package termchan

import (
	"database/sql"
	"time"

	"github.com/handline/handline/go/internal/cmdruns"
)

// runOf is the run handle's window was opened for (TerminalRun), as terminal.attach in bytes and the run notice give it; nil for a
// window that runs no command, or whose handle a later window took (its tag differs: tmux starts pane ids over with its server).
func (e *Env) runOf(handle string) (map[string]any, error) {
	last, err := lastRun(e.DB, handle)
	if err != nil || last == nil {
		return nil, err
	}
	panes, answered := e.RunsAnswered()
	if panes != nil && (answered == nil || answered(handle)) && panes[handle].Tag != last.Tag() {
		return nil, nil
	}
	return runView(*last), nil
}

// lastRun is the run started last in handle's window; nil when none was.
func lastRun(q *sql.DB, handle string) (*cmdruns.Run, error) {
	runs, err := cmdruns.All(q)
	if err != nil {
		return nil, err
	}
	var last *cmdruns.Run
	for i, r := range runs {
		if r.Terminal == handle && (last == nil || r.Started >= last.Started) {
			last = &runs[i]
		}
	}
	return last, nil
}

// liveProposalRun is whether handle's window runs a run proposal's command that has not ended: closing its tab leaves it running. A host
// that cannot say keeps it (the kept row says running); a window whose handle a later one took, or whose command ended, is not kept.
func (e *Env) liveProposalRun(handle string) (bool, error) {
	last, err := lastRun(e.DB, handle)
	if err != nil || last == nil || last.State != "running" {
		return false, err
	}
	if b, ok := cmdruns.ParseBlock(last.Block); !ok || b.Owner != cmdruns.ByProposal {
		return false, nil
	}
	panes, answered := e.RunsAnswered()
	if panes == nil || (answered != nil && !answered(handle)) {
		return true, nil
	}
	p := panes[handle]
	return p.Tag == last.Tag() && !p.Dead, nil
}

// runView is r as a TerminalRun: exit only for a run that ended with a status, ended_at for any that ended.
func runView(r cmdruns.Run) map[string]any {
	m := map[string]any{"block": r.Block, "state": r.State, "started_at": stamp(r.Started), "proposal": nil}
	if r.Exit != nil {
		m["exit"] = *r.Exit
	}
	if r.State != "running" && r.Ended > 0 {
		m["ended_at"] = stamp(r.Ended)
	}
	if r.RemovedDevice != nil {
		m["removed_device"] = *r.RemovedDevice
	}
	if b, ok := cmdruns.ParseBlock(r.Block); ok && b.Owner == cmdruns.ByProposal {
		m["proposal"] = b.Message
	}
	return m
}

// stamp is the spec's Timestamp: whole seconds, UTC.
func stamp(unix int64) string { return time.Unix(unix, 0).UTC().Format("2006-01-02T15:04:05Z") }

// RunChanged sends the bytes attaches of handle, if any, a run notice with the last run kept for its window: a run started or ended
// there. The host is not asked: a run stopped because its window went is told too, and the tab still attached to that window hears it.
func (e *Env) RunChanged(handle string) {
	if e.Bytes.openFor(handle) == nil {
		return
	}
	last, err := lastRun(e.DB, handle)
	if err != nil || last == nil {
		return
	}
	e.Bytes.Notify(handle, "run", map[string]any{"run": runView(*last)})
}
