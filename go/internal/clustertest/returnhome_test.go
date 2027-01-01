package clustertest

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/joined"
)

// The next unplaced task brings an idle runner session back to its workspace's free device.
func TestIdleAgentReturnsHomeAndResumesItsNewConversation(t *testing.T) {
	r := newRig(t)
	master, runner := joined.NodeIDOf(r.c.Master.Home), r.c.Runners[0]
	runnerID := joined.NodeIDOf(runner.Home)
	if _, err := r.q.Exec("UPDATE agents SET device_pick = ? WHERE id = 91", runnerID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.c.Master.Call("chat.send", map[string]any{"agent": "typist", "body": "begin on the runner", "request_id": "runner-first"}); err != nil {
		t.Fatal(err)
	}
	if !until(func() bool {
		var prompt, stop int64
		_ = r.q.QueryRow("SELECT COALESCE(MAX(id), 0) FROM events WHERE agent='a91' AND kind='UserPromptSubmit'").Scan(&prompt)
		_ = r.q.QueryRow("SELECT COALESCE(MAX(id), 0) FROM events WHERE agent='a91' AND kind='Stop'").Scan(&stop)
		return r.nodeOf() == runnerID && r.live() == 1 && r.state() == "IDLE" && r.takenIn("begin on the runner") == 1 && prompt != 0 && stop > prompt
	}) {
		t.Fatalf("session did not start on runner: node=%q state=%q live=%d", r.nodeOf(), r.state(), r.live())
	}
	runnerSession, _, _, _, err := db.CurrentSession(r.q, "a91")
	if err != nil || runnerSession == "" {
		t.Fatalf("runner session=%q: %v", runnerSession, err)
	}
	if _, err := r.q.Exec("UPDATE agents SET device_pick = NULL WHERE id = 91"); err != nil {
		t.Fatal(err)
	}
	r.flag("write-note")
	if _, err := r.c.Master.Call("task.new", map[string]any{"owner": "typist", "title": "next work", "body": "continue the work", "time_box": "30m", "request_id": "home-next"}); err != nil {
		t.Fatal(err)
	}
	if !until(func() bool {
		return r.nodeOf() == master && r.startedUnder(r.c.Master) > 0 && r.live() == 1 && r.state() == "IDLE"
	}) {
		var ask, prompts int64
		_ = r.q.QueryRow("SELECT COALESCE((SELECT row_id FROM cursors WHERE name='handoff_ask:a91'), 0)").Scan(&ask)
		_ = r.q.QueryRow("SELECT COUNT(*) FROM events WHERE agent='a91' AND kind='UserPromptSubmit' AND id > ?", ask).Scan(&prompts)
		t.Fatalf("next task did not move home: node=%q state=%q home starts=%d runner starts=%d note notices=%d ask=%d later prompts=%d", r.nodeOf(), r.state(), r.startedUnder(r.c.Master), r.startedUnder(runner), r.takenIn("Write your handoff"), ask, prompts)
	}
	homeSession, _, _, _, err := db.CurrentSession(r.q, "a91")
	if err != nil || homeSession == "" || homeSession == runnerSession {
		t.Fatalf("runner session=%q home session=%q: %v", runnerSession, homeSession, err)
	}
	starts := r.starts("typist")
	if len(starts) < 2 || !strings.Contains(starts[len(starts)-1], "runner handoff marker") || strings.Contains(starts[len(starts)-1], "--resume "+runnerSession) {
		t.Fatalf("home did not start fresh from the runner handoff: starts=%d", len(starts))
	}
	assertHomeWake(t, r, master, homeSession)
	t.Logf("runner session %s -> fresh home session %s; home starts=%d runner starts=%d", runnerSession, homeSession, r.startedUnder(r.c.Master), r.startedUnder(runner))
}

func TestStandbyClosesIdleSessionAndHoldsTheNextTask(t *testing.T) {
	r := newRig(t)
	if _, err := r.c.Master.Call("chat.send", map[string]any{"agent": "typist", "body": "begin here", "request_id": "standby-first"}); err != nil {
		t.Fatal(err)
	}
	if !until(func() bool { return r.live() == 1 && r.state() == "IDLE" && r.takenIn("begin here") == 1 }) {
		t.Fatal("initial session did not become idle")
	}
	if _, err := r.q.Exec("UPDATE nodes SET own_tasks = 'standby'"); err != nil {
		t.Fatal(err)
	}
	r.flag("write-note")
	if _, err := r.c.Master.Call("task.new", map[string]any{"owner": "typist", "title": "held work", "body": "must stay waiting", "time_box": "30m", "request_id": "standby-next"}); err != nil {
		t.Fatal(err)
	}
	if !until(func() bool {
		var reason string
		_ = r.q.QueryRow("SELECT COALESCE(json_extract(view, '$.status.reason'), '') FROM agent_view WHERE agent = 'a91'").Scan(&reason)
		return r.live() == 0 && reason == "devices_standby"
	}) {
		t.Fatalf("session did not close into standby: live=%d state=%s delivered=%d", r.live(), r.state(), r.takenIn("must stay waiting"))
	}
	if got := r.takenIn("must stay waiting"); got != 0 {
		t.Fatalf("held task was delivered to standby session %d times", got)
	}
}

func assertHomeWake(t *testing.T, r *rig, master, homeSession string) {
	t.Helper()
	before := r.startedUnder(r.c.Master)
	var err error
	if !until(func() bool {
		_, err = r.c.Master.Call("session.stop", map[string]any{"agent": "typist", "mode": "exit", "request_id": fmt.Sprintf("home-stop-%d", time.Now().UnixNano())})
		return err == nil
	}) || !until(func() bool { return r.live() == 0 }) {
		t.Fatalf("home session did not stop: %v", err)
	}
	var mark int64
	if err := r.q.QueryRow("SELECT COALESCE(MAX(id),0) FROM events WHERE agent='a91'").Scan(&mark); err != nil {
		t.Fatal(err)
	}
	if _, err := r.c.Master.Call("chat.send", map[string]any{"agent": "typist", "body": "wake the new conversation", "request_id": "home-wake"}); err != nil {
		t.Fatal(err)
	}
	if !until(func() bool {
		var started, stopped int64
		_ = r.q.QueryRow("SELECT COALESCE(MAX(id),0) FROM events WHERE agent='a91' AND kind='SessionStart' AND id>? AND json_extract(payload,'$.session_id')=?", mark, homeSession).Scan(&started)
		_ = r.q.QueryRow("SELECT COALESCE(MAX(id),0) FROM events WHERE agent='a91' AND kind='Stop' AND id>?", started).Scan(&stopped)
		starts := r.starts("typist")
		return started > mark && stopped > started && len(starts) > 0 && strings.Contains(starts[len(starts)-1], "--resume "+homeSession) && r.nodeOf() == master && r.startedUnder(r.c.Master) > before && r.live() == 1 && r.state() == "IDLE"
	}) {
		t.Fatalf("home did not wake: node=%q home starts=%d", r.nodeOf(), r.startedUnder(r.c.Master))
	}
	resumed, _, _, _, err := db.CurrentSession(r.q, "a91")
	if err != nil || resumed != homeSession {
		t.Fatalf("resumed=%q, want %q: %v", resumed, homeSession, err)
	}
	t.Logf("resumed home session %s", resumed)
}
