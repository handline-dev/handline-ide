package proposalwrites

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/handline/handline/go/protocol/rpc"
)

// callsOpen is how many call proposals wait for the owner.
func callsOpen(r *rig) int {
	n := 0
	for _, p := range r.e.listing() {
		if p.kind() == "call" && p.str("state") == "proposed" {
			n++
		}
	}
	return n
}

func (r *rig) addedFolders() string {
	var added string
	if err := r.db.QueryRow("SELECT added_folders FROM workspaces WHERE name = 'bob'").Scan(&added); err != nil {
		r.t.Fatal(err)
	}
	return added
}

// An agent's workspace.set is not refused: it is checked, kept as one card, and made as the owner when they approve; the owner's own call
// is made at once.
func TestAnAgentsWorkspaceSetBecomesACardTheOwnersApproveMakes(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bobWithKid(t, r)
	home, more, other := t.TempDir(), t.TempDir(), t.TempDir()
	if _, err := r.db.Exec("UPDATE workspaces SET folder = ? WHERE name = 'bob'", home); err != nil {
		t.Fatal(err)
	}
	call := func(rid, folder string) map[string]any {
		return r.callAs("alice", "workspace.set", fmt.Sprintf(`{"workspace":"bob","add_folder":%q,"request_id":%q}`, folder, rid))
	}
	pid := asked(t, call("c1", more))
	if r.addedFolders() != "[]" {
		t.Fatalf("made before the owner decided: %s", r.addedFolders())
	}
	v := r.e.ProposalView(pid)
	if v["state"] != "open" || v["kind"] != "call" || !strings.Contains(fmt.Sprint(v["diff"]), "add folder "+more) || v["requested_by"] != r.who("alice") {
		t.Fatalf("the card: %v", v)
	}
	if again := asked(t, call("c2", more)); again != pid || callsOpen(r) != 1 {
		t.Fatalf("the same call opened a second card: %s, then %s (%d open)", pid, again, callsOpen(r))
	}
	if retry := asked(t, call("c1", more)); retry != pid {
		t.Fatalf("a retry of the same request: %s", retry)
	}
	// a call that would be refused to the owner is refused to the agent, with the field
	for _, c := range []struct{ params, field string }{
		{`{"add_folder":"` + more + `","request_id":"b1"}`, "workspace"},
		{`{"workspace":"bob","nope":1,"request_id":"b2"}`, "nope"},
		{`{"workspace":7,"request_id":"b3"}`, "workspace"},
		{`{"workspace":"bob","request_id":"b4"}`, "name"},
		{`{"workspace":"nowhere","add_folder":"` + more + `","request_id":"b5"}`, ""},
	} {
		m := r.callAs("alice", "workspace.set", c.params)
		d := errOf(t, m)
		if c.field != "" && d["field"] != c.field {
			t.Errorf("%s: %v", c.params, d)
		}
	}
	if d := errOf(t, call("b6", "/nowhere/at/all")); d["gate"] != "state" {
		t.Errorf("a folder that is not there: %v", d)
	}
	if callsOpen(r) != 1 {
		t.Fatalf("a refused call was kept: %d open", callsOpen(r))
	}
	if out := r.decide(mustNumber(t, pid), "approve", fmt.Sprint(v["subject"]), "a1"); out["result"] == nil {
		t.Fatalf("%v", out)
	}
	if !strings.Contains(r.addedFolders(), more) {
		t.Fatalf("approve did not make the call: %s", r.addedFolders())
	}
	if v := r.e.ProposalView(pid); v["state"] != "approved" || v["error"] != nil {
		t.Fatalf("%v", v)
	}
	// a card the owner declines changes nothing
	declined := asked(t, call("c3", other))
	dv := r.e.ProposalView(declined)
	if out := r.decide(mustNumber(t, declined), "reject", fmt.Sprint(dv["subject"]), "a2"); out["result"] == nil {
		t.Fatalf("%v", out)
	}
	if strings.Contains(r.addedFolders(), other) {
		t.Fatalf("a declined call was made: %s", r.addedFolders())
	}
	// the owner's own call is made at once
	if m := r.call("workspace.set", `{"workspace":"bob","add_folder":"`+other+`","request_id":"o1"}`); m["result"] == nil || !strings.Contains(r.addedFolders(), other) {
		t.Fatalf("%v %s", m, r.addedFolders())
	}
}

// A call the owner approves but the daemon refuses then (the folder went away) is the card's error, and it waits for the owner again.
func TestAnApprovedCallTheDaemonRefusesStaysOpenWithItsReason(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bobWithKid(t, r)
	more := t.TempDir()
	pid := asked(t, r.callAs("alice", "workspace.set", fmt.Sprintf(`{"workspace":"bob","add_folder":%q,"request_id":"c1"}`, more)))
	if err := os.RemoveAll(more); err != nil {
		t.Fatal(err)
	}
	v := r.e.ProposalView(pid)
	r.decide(mustNumber(t, pid), "approve", fmt.Sprint(v["subject"]), "a1")
	if v := r.e.ProposalView(pid); v["state"] != "open" || v["error"] == nil {
		t.Fatalf("a refused apply: %v", v)
	}
}

func mustNumber(t *testing.T, pid string) int64 {
	t.Helper()
	var n int64
	if _, err := fmt.Sscanf(pid, "%x", &n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A card whose kept call is not the one its label says (a file edited by hand) is not made.
func TestACallWhoseLabelDoesNotSayTheCallIsNotMade(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bobWithKid(t, r)
	more := t.TempDir()
	pid := asked(t, r.callAs("alice", "workspace.set", fmt.Sprintf(`{"workspace":"bob","add_folder":%q,"request_id":"c1"}`, more)))
	p, err := r.e.load(pid)
	if err != nil {
		t.Fatal(err)
	}
	p.set("set.label", "Change workspace bob")
	if err := r.e.save(p); err != nil {
		t.Fatal(err)
	}
	ok, said, _ := r.e.applyCall(p, rpc.Caller{Kind: "person", Key: "p1", Role: "owner", Info: map[string]any{"kind": "person"}})
	if ok || !strings.Contains(said, "not the one its card says") || r.addedFolders() != "[]" {
		t.Fatalf("%v %q %s", ok, said, r.addedFolders())
	}
}

// The reason an agent gives with an ask is kept on the card, cut to one line, and is no param the method must know.
func TestAnAsksWhyIsTheCardsReasonOnOneLine(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bobWithKid(t, r)
	more := t.TempDir()
	pid := asked(t, r.callAs("alice", "workspace.set", fmt.Sprintf(`{"workspace":"bob","add_folder":%q,"why":"  the build\n needs it  ","request_id":"w1"}`, more)))
	if v := r.e.ProposalView(pid); v["reason"] != "the build needs it" {
		t.Fatalf("the reason: %v", v["reason"])
	}
	other := asked(t, r.callAs("alice", "workspace.set", fmt.Sprintf(`{"workspace":"bob","add_folder":%q,"request_id":"w2"}`, t.TempDir())))
	if v := r.e.ProposalView(other); v["reason"] != nil {
		t.Fatalf("a card with no reason: %v", v["reason"])
	}
}

// A workspace move's card keeps what it moves as it was when the card was made.
func TestAMoveCardKeepsItsFactsFromWhenItWasMade(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bobWithKid(t, r)
	home := t.TempDir()
	if _, err := r.db.Exec("UPDATE workspaces SET folder = ?, machine = 'node_a' WHERE name = 'bob'", home); err != nil {
		t.Fatal(err)
	}
	facts := r.e.moveFacts("workspace.move", map[string]any{"workspace": "bob", "machine": "node_b"})
	if facts["move.workspace"] != "bob" || facts["move.folders"] != "1" || facts["move.worktrees"] != "0" || facts["move.to"] != "node_b" {
		t.Fatalf("%v", facts)
	}
	if agents := fmt.Sprint(facts["move.agents"]); !strings.Contains(agents, "kid") {
		t.Fatalf("the agents that pause: %q", agents)
	}
	if r.e.moveFacts("workspace.set", map[string]any{"workspace": "bob"}) != nil || r.e.moveFacts("workspace.move", map[string]any{"workspace": "nowhere"}) != nil {
		t.Fatal("facts for a call that is no move, or a workspace that is not there")
	}
}

// The card carries the move's facts as the app reads them.
func TestAMoveCardsFactsAreOnItsView(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bobWithKid(t, r)
	pid := asked(t, r.callAs("alice", "workspace.set", fmt.Sprintf(`{"workspace":"bob","add_folder":%q,"request_id":"m1"}`, t.TempDir())))
	p, err := r.e.load(pid)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]any{"move.workspace": "bob", "move.from": "Studio", "move.to": "Air", "move.agents": "kid,lead", "move.folders": "2", "move.worktrees": "3"} {
		p.set(k, v)
	}
	if err := r.e.save(p); err != nil {
		t.Fatal(err)
	}
	got, _ := r.e.ProposalView(pid)["move"].(map[string]any)
	if got["workspace"] != "bob" || got["from"] != "Studio" || got["to"] != "Air" || got["folders"] != 2 || got["worktrees"] != 3 || fmt.Sprint(got["agents"]) != "[kid lead]" {
		t.Fatalf("%v", got)
	}
}
