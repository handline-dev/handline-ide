package sessionrpc

import (
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/addr"
)

func TestUnstallOfAStoppedSessionRestartsItAndReportsARefusal(t *testing.T) {
	for _, kind := range []string{"stuck", "handoff", "model"} {
		for _, ok := range []bool{true, false} {
			r, c := unstallRig(t)
			if _, err := r.e.DB.Exec("UPDATE agent_state SET stop_kind = ?, stop_since = 10 WHERE agent = ?", kind, r.ann); err != nil {
				t.Fatal(err)
			}
			r.ctl.present, r.ctl.known = true, true
			r.ctl.ok, r.ctl.said = ok, "restart result"
			message := c.call("agent.unstall", map[string]any{"agent": "ann", "request_id": rid("stopped")})
			if len(r.ctl.calls) != 1 || !strings.HasPrefix(r.ctl.calls[0], "restart-stopped ") {
				t.Fatalf("calls %v", r.ctl.calls)
			}
			row, err := db.GetAgentState(r.e.DB, r.ann)
			if err != nil || row.State != "STALLED" {
				t.Fatalf("row=%+v err=%v", row, err)
			}
			if ok {
				if result(t, message)["said"] != "restart result" {
					t.Fatalf("result %v", message)
				}
			} else if refused(message) != "state" || !strings.Contains(message["error"].(map[string]any)["message"].(string), "restart result") {
				t.Fatalf("refusal %v", message)
			}
		}
	}
}

func TestUnstallOfAStoppedSessionWithNoProcessKeepsTheRetry(t *testing.T) {
	for _, kind := range []string{"stuck", "handoff", "model"} {
		r, c := unstallRig(t)
		if _, err := r.e.DB.Exec("UPDATE agent_state SET stop_kind = ? WHERE agent = ?", kind, r.ann); err != nil {
			t.Fatal(err)
		}
		r.ctl.known = true
		r.e.StartOwed = func(string) bool { return false }
		result(t, c.call("agent.unstall", map[string]any{"agent": "ann", "request_id": rid("no-session")}))
		row, err := db.GetAgentState(r.e.DB, r.ann)
		if err != nil || row.State != "QUEUED" || len(r.ctl.calls) != 0 {
			t.Fatalf("row=%+v calls=%v err=%v", row, r.ctl.calls, err)
		}
	}
}

func TestUnstallDoesNotClearAnUnreadableSession(t *testing.T) {
	r, c := unstallRig(t)
	if _, err := r.e.DB.Exec("UPDATE agent_state SET stop_kind = 'stuck' WHERE agent = ?", r.ann); err != nil {
		t.Fatal(err)
	}
	message := c.call("agent.unstall", map[string]any{"agent": "ann", "request_id": rid("unknown-session")})
	row, err := db.GetAgentState(r.e.DB, r.ann)
	if refused(message) != "state" || err != nil || row.State != "STALLED" {
		t.Fatalf("message=%v row=%+v err=%v", message, row, err)
	}
}

// unstallRig is a stalled ann the daemon owes a session once cleared.
func unstallRig(t *testing.T) (*rig, *conn) {
	r := newRig(t)
	seedStall(t, r.e.DB, r.ann, "STALLED")
	r.e.StartOwed = func(string) bool { return true }
	return r, r.dial(false)
}

func TestUnstallAnswersOnceTheStartHasBegun(t *testing.T) {
	r, c := unstallRig(t)
	r.eventSoon("wake", "{}")
	got := result(t, c.call("agent.unstall", map[string]any{"agent": "ann", "request_id": rid("u1")}))
	if got["said"] != addr.Ref(r.ann)+": STALLED -> QUEUED; it has started" {
		t.Fatalf("answered once started: %v", got)
	}
}

// A start that fails, or one the tick holds back, is refused with why, as force_start's is; the stall stays cleared.
func TestUnstallWhoseStartFailsIsRefusedWithWhy(t *testing.T) {
	r, c := unstallRig(t)
	r.eventSoon("wake_failed", `{"why": "no account free"}`)
	m := c.call("agent.unstall", map[string]any{"agent": "ann", "request_id": rid("u2")})
	if refused(m) != "state" || m["error"].(map[string]any)["message"] != addr.Ref(r.ann)+": STALLED -> QUEUED, but it did not start - no account free" {
		t.Fatalf("failed: %v", m)
	}
	if row, _ := db.GetAgentState(r.e.DB, r.ann); row.State != "QUEUED" {
		t.Fatalf("the stall came back: %+v", row)
	}
	r, c = unstallRig(t)
	r.e.Now = func() time.Time { return time.Unix(500, 0) }
	r.e.StartFailed = func(_ string, since int64) string { // only a failure noted after the clear counts
		if since != 500 {
			return ""
		}
		return "could not be started - Waiting: new work is paused"
	}
	m = c.call("agent.unstall", map[string]any{"agent": "ann", "request_id": rid("u3")})
	if refused(m) != "state" || m["error"].(map[string]any)["message"] != addr.Ref(r.ann)+": STALLED -> QUEUED, but it did not start - could not be started - Waiting: new work is paused" {
		t.Fatalf("held: %v", m)
	}
	if row, _ := db.GetAgentState(r.e.DB, r.ann); row.State != "QUEUED" {
		t.Fatalf("the stall came back: %+v", row)
	}
}

func TestUnstallWhoseStartDoesNotComeOrIsNotOwedSaysSo(t *testing.T) {
	r, c := unstallRig(t)
	r.e.Wait = 50 * time.Millisecond
	got := result(t, c.call("agent.unstall", map[string]any{"agent": "ann", "request_id": rid("u4")}))
	if got["said"] != addr.Ref(r.ann)+": STALLED -> QUEUED; its start has not begun yet" {
		t.Fatalf("at the limit: %v", got)
	}
	r, c = unstallRig(t)
	r.e.StartOwed = func(string) bool { return false }
	got = result(t, c.call("agent.unstall", map[string]any{"agent": "ann", "request_id": rid("u5")}))
	if got["said"] != addr.Ref(r.ann)+": STALLED -> QUEUED" {
		t.Fatalf("nothing owed: %v", got)
	}
}

// A launch the tick writes before it notes "could not be started" (its session file not up yet) is a start: the event wins.
func TestUnstallWhoseLaunchCameWithAFailureNoteHasStarted(t *testing.T) {
	r, c := unstallRig(t)
	r.eventSoon("launching", "{}")
	r.e.StartFailed = func(string, int64) string {
		var n int
		r.e.DB.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'launching'").Scan(&n)
		if n == 0 {
			return ""
		}
		return "could not be started - its session is not up yet"
	}
	got := result(t, c.call("agent.unstall", map[string]any{"agent": "ann", "request_id": rid("u6")}))
	if got["said"] != addr.Ref(r.ann)+": STALLED -> QUEUED; it has started" {
		t.Fatalf("a launch with a note: %v", got)
	}
}
