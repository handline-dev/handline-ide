package proposalwrites

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/lessons"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
)

// edges is the drawing of a proposal's states, edge by edge; the table must be exactly these.
var edges = []string{
	"proposed allow approved", "proposed reject rejected", "proposed withdraw withdrawn",
	"approved hold applying", "approved begin in_progress", "approved withdraw withdrawn",
	"applying begin in_progress", "applying withdraw withdrawn",
	"in_progress done applied", "in_progress refuse proposed", "in_progress cut interrupted",
	"interrupted found applied", "interrupted reopen proposed",
}

func TestEveryStateAndEventIsAStepOrARefusal(t *testing.T) {
	t.Parallel()
	want := map[string]bool{}
	for _, e := range edges {
		want[e] = true
	}
	taken := 0
	for _, from := range allStates {
		exits := 0
		for _, ev := range allEvents {
			p := &Prop{}
			p.set("id", "aaaa0001")
			p.set("state", string(from))
			p.set("waiting_on", "bob")
			err := p.move(ev)
			edge := fmt.Sprintf("%s %s %s", from, ev, p.state())
			if want[edge] {
				taken++
				exits++
				if err != nil {
					t.Errorf("%s: %v", edge, err)
				}
				if p.has("waiting_on") && p.state() != stateWaitingTurn && p.state() != stateApproved && p.state() != stateInterrupted {
					t.Errorf("%s: what belonged to the held state stayed", edge)
				}
				continue
			}
			if err == nil || p.state() != from || !p.has("waiting_on") {
				t.Errorf("%s %s: not a step, yet it took %v (%v) and changed the proposal", from, ev, p.state(), err)
			}
		}
		terminal := from == stateApplied || from == stateRejected || from == stateWithdrawn
		if !terminal && exits == 0 {
			t.Errorf("%s has no way out", from)
		}
		if terminal && exits != 0 {
			t.Errorf("%s is the end but has a way out", from)
		}
	}
	if taken != len(edges) {
		t.Errorf("%d of %d steps of the drawing are in the table", taken, len(edges))
	}
}

// One writer: no other file of the package sets a proposal's state.
func TestOnlyStateGoSetsTheState(t *testing.T) {
	t.Parallel()
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if f == "state.go" || strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for n, line := range strings.Split(string(b), "\n") {
			if strings.Contains(line, `set("state"`) || strings.Contains(line, `Key: "state"`) && !strings.Contains(line, "stateOpen") {
				t.Errorf("%s:%d sets the state: send an event from state.go", f, n+1)
			}
		}
	}
}

// leave stores p as a stopped daemon would leave it at state at, with the owner's approval on record.
func (r *rig) leave(p *Prop, at state) *Prop {
	r.t.Helper()
	if err := r.e.recordDecisionBy(p.id(), "approved", p.subject(), actor.OwnerKey, nil, nil, ""); err != nil {
		r.t.Fatal(err)
	}
	cur, err := r.e.load(p.id())
	if err != nil || cur == nil {
		r.t.Fatalf("%v", err)
	}
	cur.set("decided_by", actor.OwnerKey)
	steps := map[state][]event{stateApproved: {eventAllow}, stateWaitingTurn: {eventAllow, eventHold}, stateApplying: {eventAllow, eventBegin}}[at]
	for _, ev := range steps {
		if err := cur.move(ev); err != nil {
			r.t.Fatal(err)
		}
	}
	if at == stateWaitingTurn {
		cur.set("waiting_on", r.who("bob"))
	}
	if err := r.e.save(cur); err != nil {
		r.t.Fatal(err)
	}
	return cur
}

func (r *rig) sweep() {
	r.sweepEnded(func(string) (bool, string) { return true, "" })
}

func (r *rig) errorOf(pid string) string {
	p, _ := r.e.load(pid)
	return p.str("error")
}

func (r *rig) keepAnswer(requestID, method string) {
	r.t.Helper()
	if _, err := r.db.Exec("INSERT INTO write_effects(caller, request_id, method, result_json, created_at) VALUES('person:1', ?, ?, '{}', 1)", requestID, method); err != nil {
		r.t.Fatal(err)
	}
}

// Hole: a daemon that stopped between the approval and its apply left it Approved, which the sweep did not carry on.
func TestTheSweepCarriesOnAnApprovalAStoppedDaemonLeft(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	p, _ := r.propose("aaaa0020", "kind", "rename", "agent", "bob", "to", "robert")
	r.leave(p, stateApproved)
	r.sweep()
	if r.state("aaaa0020") != "applied" || r.who("robert") != r.who("bob") {
		t.Fatalf("not carried on: %s\n%s", r.state("aaaa0020"), r.rosterText())
	}
}

// Hole: a call or settings proposal left Approved was allowed a second time and decide ran it again. It goes on by itself, once.
func TestASecondAllowOnAnApprovalThatIsBeingCarriedOnAppliesNothing(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	p, id := r.propose("aaaa0021", "kind", "settings", "agent", "alice", "scope", "agent", "name", "alice", "set.effort", "high", "was.effort", team.DefaultEffort)
	r.leave(p, stateApproved)
	m := r.decide(id, "approve", p.subject(), "again")
	if m["error"] == nil || r.state("aaaa0021") != "approved" || strings.Contains(r.settingsText("alice"), "high") {
		t.Fatalf("a second Allow was taken: %v %s", m, r.state("aaaa0021"))
	}
	bobWithKid(t, r)
	pid := asked(t, r.callAs("alice", "workspace.set", fmt.Sprintf(`{"workspace":"bob","add_folder":%q,"request_id":"c1"}`, t.TempDir())))
	call, _ := r.e.load(pid)
	r.leave(call, stateApproved)
	n, _ := hexNum(pid)
	if m := r.decide(n, "approve", call.subject(), "again2"); m["error"] == nil || r.state(pid) != "approved" {
		t.Fatalf("a second Allow on a call was taken: %v %s", m, r.state(pid))
	}
	r.sweep()
	if r.state(pid) != "applied" || r.state("aaaa0021") != "applied" {
		t.Fatalf("not carried on: %s %s", r.state(pid), r.state("aaaa0021"))
	}
}

// A proposal held for turns stays held through a stop: the sweep applies it when the turns have ended.
func TestAHeldProposalStaysHeldThroughAStopAndIsAppliedAfterwards(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	p, _ := r.propose("aaaa0022", "kind", "rename", "agent", "bob", "to", "robert")
	r.leave(p, stateWaitingTurn)
	const live = true
	r.setLive("bob", live)
	_ = r.e.SweepHeld(HeldPorts{Alive: func(a string) bool { return r.live[a] }, Idle: func(string) bool { return false },
		Close: func(string) (bool, string) { return true, "" }, Start: func(string) (bool, string) { return true, "" }})
	if r.state("aaaa0022") != "applying" {
		t.Fatalf("not held: %s", r.state("aaaa0022"))
	}
	r.sweep()
	if r.state("aaaa0022") != "applied" {
		t.Fatalf("not applied: %s", r.state("aaaa0022"))
	}
}

// A stop in the middle of an apply: each kind finds out whether its change was made. Not made, or not known, it opens again and says so;
// it is never applied again by itself.
func openedAgain(t *testing.T, r *rig, pid, say string) {
	t.Helper()
	if st := r.state(pid); st != "proposed" || !strings.Contains(r.errorOf(pid), say) {
		t.Fatalf("%s: want open again saying %q: %s %q", pid, say, st, r.errorOf(pid))
	}
	if _, ok, _ := db.Meta(r.db, appliedMark(pid)); ok {
		t.Fatalf("applied again: %s", pid)
	}
}

func TestAStopInTheMiddleOfAnApplyIsFoundOutForARosterChange(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	p, _ := r.propose("aaaa0030", "kind", "rename", "agent", "bob", "to", "robert")
	r.leave(p, stateApplying)
	r.sweep()
	openedAgain(t, r, "aaaa0030", "the daemon stopped before it was applied")
	if r.who("robert") == r.who("bob") {
		t.Fatalf("renamed:\n%s", r.rosterText())
	}
	q, _ := r.propose("aaaa0031", "kind", "rename", "agent", "bob", "to", "robert")
	r.leave(q, stateApplying)
	if err := db.SetMeta(r.db, appliedMark("aaaa0031"), "1"); err != nil { // its transaction had committed
		t.Fatal(err)
	}
	r.sweep()
	if r.state("aaaa0031") != "applied" || r.who("robert") == r.who("bob") {
		t.Fatalf("found done, not done again: %s\n%s", r.state("aaaa0031"), r.rosterText())
	}
}

// A mark is kept only while its proposal can still be found out by it.
func TestAMarkIsDroppedWhenItsProposalNoLongerReadsIt(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	p, _ := r.propose("aaaa0040", "kind", "rename", "agent", "bob", "to", "robert")
	r.leave(p, stateApplying)
	q, _ := r.propose("aaaa0042", "kind", "rename", "agent", "bob", "to", "bobby")
	q = r.leave(q, stateApplying)
	if err := q.move(eventCut); err != nil {
		t.Fatal(err)
	}
	if err := r.e.save(q); err != nil {
		t.Fatal(err)
	}
	for _, pid := range []string{"aaaa0040", "aaaa0041", "aaaa0042"} { // aaaa0041 has no proposal file
		if err := db.SetMeta(r.db, appliedMark(pid), "1"); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.e.dropSettledMarks(); err != nil {
		t.Fatal(err)
	}
	want := []string{appliedMark("aaaa0040"), appliedMark("aaaa0042")} // Applying and Interrupted still read theirs
	if left, err := db.MetaNames(r.db, appliedMark("")); err != nil || !slices.Equal(left, want) {
		t.Fatalf("marks kept: %v %v", left, err)
	}
	r.sweep() // both found applied, which ends them
	if r.state("aaaa0040") != "applied" {
		t.Fatalf("not applied: %s", r.state("aaaa0040"))
	}
	if left, err := db.MetaNames(r.db, appliedMark("")); err != nil || len(left) != 0 {
		t.Fatalf("marks left: %v %v", left, err)
	}
}

func TestAStopInTheMiddleOfAnApplyIsFoundOutForASchedule(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	p, _ := r.propose("aaaa0032", "kind", "schedule", "agent", "bob", "set.action", "add", "set.cron", "0 9 * * *", "set.message", "m")
	r.leave(p, stateApplying)
	r.sweep()
	openedAgain(t, r, "aaaa0032", "the daemon stopped before it was applied")
}

func TestAStopInTheMiddleOfAnApplyIsFoundOutForASandboxEntry(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	p, _ := r.propose("aaaa0033", "kind", "settings", "agent", "alice", "scope", "agent", "name", "alice", addSandbox, "host pypi.org")
	r.leave(p, stateApplying)
	r.sweep()
	openedAgain(t, r, "aaaa0033", "the daemon stopped before it was applied")
	q, _ := r.propose("aaaa0034", "kind", "settings", "agent", "alice", "scope", "agent", "name", "alice", addSandbox, "host pypi.org")
	r.leave(q, stateApplying)
	if err := db.SetMeta(r.db, appliedMark("aaaa0034"), "1"); err != nil {
		t.Fatal(err)
	}
	r.sweep()
	if r.state("aaaa0034") != "applied" {
		t.Fatalf("found done: %s", r.state("aaaa0034"))
	}
}

func TestAStopInTheMiddleOfAnApplyIsFoundOutForSettings(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	p, _ := r.propose("aaaa0035", "kind", "settings", "agent", "alice", "scope", "agent", "name", "alice", "set.effort", "high", "set.model", "opus")
	r.leave(p, stateApplying)
	r.sweep()
	openedAgain(t, r, "aaaa0035", "the daemon stopped before it was applied")
	q, _ := r.propose("aaaa0036", "kind", "settings", "agent", "alice", "scope", "agent", "name", "alice", "set.effort", "high", "set.model", "opus")
	r.leave(q, stateApplying)
	r.keepAnswer("proposal-aaaa0036-effort", "setting.set")
	r.sweep()
	openedAgain(t, r, "aaaa0036", "effort was set, model was not")
	u, _ := r.propose("aaaa0037", "kind", "settings", "agent", "alice", "scope", "agent", "name", "alice", "set.effort", "high")
	r.leave(u, stateApplying)
	r.keepAnswer("proposal-aaaa0037-effort", "setting.set")
	r.sweep()
	if r.state("aaaa0037") != "applied" {
		t.Fatalf("found done: %s", r.state("aaaa0037"))
	}
}

func TestAStopInTheMiddleOfAnApplyIsFoundOutForACall(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bobWithKid(t, r)
	pid := asked(t, r.callAs("alice", "workspace.set", fmt.Sprintf(`{"workspace":"bob","add_folder":%q,"request_id":"c1"}`, t.TempDir())))
	call, _ := r.e.load(pid)
	r.leave(call, stateApplying)
	r.sweep()
	openedAgain(t, r, pid, "it may have been applied already")
	pid2 := asked(t, r.callAs("alice", "workspace.set", fmt.Sprintf(`{"workspace":"bob","add_folder":%q,"request_id":"c2"}`, t.TempDir())))
	call2, _ := r.e.load(pid2)
	r.leave(call2, stateApplying)
	r.keepAnswer("proposal-"+pid2, "workspace.set")
	r.sweep()
	if r.state(pid2) != "applied" || r.addedFolders() != "[]" {
		t.Fatalf("found done, not made again: %s %s", r.state(pid2), r.addedFolders())
	}
}

func TestAStopInTheMiddleOfAnApplyIsFoundOutForASecret(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	r := newRig(t)
	_, id := r.askSecrets("p1", `{"name":"alice","secrets":["NEW"]}`)
	pid := fmt.Sprintf("%08x", id)
	p, _ := r.e.load(pid)
	r.leave(p, stateApplying)
	r.sweep()
	openedAgain(t, r, pid, "NEW is not kept")
	_, id2 := r.askSecrets("p2", `{"name":"alice","secrets":["OTHER"]}`)
	pid2 := fmt.Sprintf("%08x", id2)
	accepted(t, r.call("secret.set", `{"name":"OTHER","agent":"alice","value":"v","request_id":"k1"}`))
	p2, _ := r.e.load(pid2)
	r.leave(p2, stateApplying)
	r.sweep()
	if r.state(pid2) != "applied" {
		t.Fatalf("found done: %s", r.state(pid2))
	}
}

func TestAStopInTheMiddleOfAnApplyIsFoundOutForARuleReview(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	person := actor.OwnerKey
	lid, err := lessons.AddCitedLesson(r.db, person, "Use short labels.", 0, person, "")
	if err != nil {
		t.Fatal(err)
	}
	plan, _ := json.Marshal([]map[string]any{{"before": []map[string]any{{"id": lid, "text": "Use short labels."}},
		"after": map[string]any{"text": "Keep labels short.", "for": []string{"all"}}}})
	if err := lessons.StageRuleReview(r.db, person, string(plan)); err != nil {
		t.Fatal(err)
	}
	if err := r.e.PublishRuleReviews(); err != nil {
		t.Fatal(err)
	}
	review, _ := lessons.CurrentRuleReview(r.db, person)
	p, _ := r.e.load(review.ID)
	r.leave(p, stateApplying)
	r.sweep()
	openedAgain(t, r, review.ID, "the daemon stopped before it was applied")
	p, _ = r.e.load(review.ID)
	r.leave(p, stateApplying)
	if err := lessons.MarkReviewApplied(r.db, review); err != nil {
		t.Fatal(err)
	}
	r.sweep()
	if r.state(review.ID) != "applied" {
		t.Fatalf("found done: %s", r.state(review.ID))
	}
}
