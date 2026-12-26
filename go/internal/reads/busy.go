package reads

import (
	"encoding/json"
	"fmt"

	"github.com/handline/handline/go/internal/status"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// Busy is whether any agent works or is about to: a turn runs or its session starts or restarts (status running, starting, preparing), it
// is ready for a queued task, or a request or message to it has not reached it. An agent that waits on a person, is walled by a usage
// limit, is paused or is off is not busy. Updated is the newest time an agent's state was written, unix seconds, 0 for none.
func (e *Env) Busy() (busy bool, updated int64, err error) {
	x, err := e.viewCtx()
	if err != nil {
		return false, 0, err
	}
	names, err := paths.ReadAgents(e.Home)
	if err != nil {
		return false, 0, err
	}
	stored, err := e.storedViews()
	if err != nil {
		return false, 0, err
	}
	for _, n := range names {
		v, err := e.viewMap(n, stored, x)
		if err != nil {
			return false, 0, fmt.Errorf("agent %s: %w", n, err)
		}
		if err := e.addStatusLine(x, n, v); err != nil {
			return false, 0, fmt.Errorf("agent %s: %w", n, err)
		}
		busy = busy || busyView(v)
		if s := x.states[n]; s != nil {
			updated = max(updated, s.Updated)
		}
	}
	return busy, updated, nil
}

// busyView is whether one agent's view (with its status line) shows it working or about to.
func busyView(v map[string]any) bool {
	st, _ := v["status"].(map[string]any)
	switch st["state"] {
	case status.Running, status.Starting, status.Preparing:
		return true
	}
	if ready, _ := v["ready"].(bool); ready {
		return true
	}
	switch n := v["unreached"].(type) {
	case int:
		return n > 0
	case json.Number:
		return n != "0"
	}
	return false
}

// SettledView is the for_you.settled data and the answer of settled.get: whether every agent has been still for long enough, and since
// when they have been still (null while one is busy).
func SettledView(since int64, settled bool) map[string]any {
	var at any
	if since > 0 {
		at = since
	}
	return map[string]any{"settled": settled, "settled_since": at}
}

// notSettled is the answer when nothing can say.
const notSettled = false

func (e *Env) settledGet(*rpc.Conn, map[string]any) (any, error) {
	if e.Settled == nil {
		return SettledView(0, notSettled), nil
	}
	since, settled := e.Settled()
	return SettledView(since, settled), nil
}
