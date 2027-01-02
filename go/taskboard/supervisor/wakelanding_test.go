package supervisor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/db"
)

func (r *rig) typedInto(session string) int64 {
	r.t.Helper()
	r.agentUp(r.k("bob"))
	r.must(db.SetAccount(r.DB, r.k("bob"), "acct", "recorded"))
	r.sessions.live = ""
	rid := r.ask(r.k("alice"), r.k("bob"), "are you there", "say")
	if marked, err := db.MarkDelivered(r.DB, rid); err != nil || !marked {
		r.t.Fatalf("delivered=%v %v", marked, err)
	}
	r.must(db.MarkTyped(r.DB, rid, session))
	return rid
}

func (r *rig) stillTyped(rid int64) bool {
	r.t.Helper()
	r.must(r.LandingSweep(r.DB, r.k("bob")))
	row, err := db.GetRequest(r.DB, rid)
	r.must(err)
	return row.TypedAt.Valid
}

// A wake marks its request typed before the agent reads as open: until it is settled the sweep leaves it.
func TestSweepLeavesARequestAWakeStillHolds(t *testing.T) {
	r := newRig(t)
	rid := r.typedInto("old")
	path := filepath.Join(r.home, "old.jsonl")
	r.sessions.transcripts = map[string]string{"old": path}
	r.must(os.WriteFile(path, nil, 0o644))
	r.sessions.live = "new"
	if kept, err := db.KeepWakeLaunch(r.DB, db.WakeLaunch{Agent: r.k("bob"), ID: "w", Request: rid, Notices: "[]"}); err != nil || !kept {
		t.Fatalf("keep wake: %v %v", kept, err)
	}
	if !r.stillTyped(rid) {
		t.Fatal("owed again while its wake was not settled")
	}
	if _, err := db.DeleteWakeLaunch(r.DB, r.k("bob"), "w"); err != nil {
		t.Fatal(err)
	}
	if r.stillTyped(rid) {
		t.Fatal("not owed again once settled")
	}
}

// A session that never named itself is not told twice while it runs; once it is gone, what it never showed is owed again.
func TestARequestOfAnUnnamedSessionIsOwedAgainOnlyOnceItIsGone(t *testing.T) {
	r := newRig(t)
	rid := r.typedInto("")
	r.sessions.transcripts = map[string]string{"other": filepath.Join(r.home, "other.jsonl")} // the account keeps transcripts
	r.clock += LandingWaitS + 1
	if !r.stillTyped(rid) {
		t.Fatal("told again while its session runs")
	}
	if _, err := r.DB.Exec("UPDATE agent_state SET closed_at = ?, terminal = NULL WHERE agent = ?", r.clock, r.k("bob")); err != nil {
		t.Fatal(err)
	}
	if !r.stillTyped(rid) {
		t.Fatal("no wait for a late start hook")
	}
	r.clock += LandingWaitS
	if r.stillTyped(rid) {
		t.Fatal("lost: nothing will ever show it")
	}
}
