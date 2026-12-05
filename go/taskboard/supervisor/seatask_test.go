package supervisor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/actor"
)

// tempsStart is tempRig's manual off: a hired temp's session starts.
const tempsStart = false

// The founder's question on a task Ready for them that a temp holds is the agent's to answer: its tell says so and closes with how; it
// stays open until the agent comments there; no turn moves, so the task stays Ready.
func TestTheFoundersQuestionOnATempsReadyTaskIsTheAgentsToAnswer(t *testing.T) {
	r, temps, _, second := tempRig(t, tempsStart)
	r.must(r.SweepTaskQueue(r.clock))
	seat, alice := temps.hired[0], r.k("alice")
	built, err := db.AddComment(r.DB, second, seat, "built it")
	r.must(err)
	r.must(db.AddReady(r.DB, second, seat, r.k("carol"), built))
	r.must(db.PushTurn(r.DB, second, db.Turn{Agent: actor.OwnerKey, By: seat, Since: r.clock, Comment: built}))

	r.turnCall("human", "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"what did you do?","request_id":"c1"}`, second))
	var rid int64
	r.must(r.DB.QueryRow("SELECT MAX(id) FROM requests WHERE target = ? AND kind = 'say'", alice).Scan(&rid))
	head := mustReq(r, rid)
	if !strings.Contains(head.Body, "what did you do?") || !strings.Contains(head.Body, fmt.Sprintf("answer the founder in one comment on T%d", second)) {
		t.Fatalf("alice was told %q", head.Body)
	}
	if v, err := states.AnswerVerb(r.DB, head); err != nil || !strings.Contains(v, fmt.Sprintf("hl task comment T%d add", second)) {
		t.Fatalf("the verb %q %v", v, err)
	}
	if open, err := db.SeatAskOpen(r.DB, alice, second); err != nil || !open {
		t.Fatalf("open %v %v", open, err)
	}
	if rv, err := db.TaskReview(r.DB, second); err != nil || rv == nil || !rv.Ready || r.acting(second) != actor.OwnerKey {
		t.Fatalf("no longer Ready: %+v %v, acting %s", rv, err, r.acting(second))
	}
	answer := fmt.Sprintf("Answer the founder on T%d in one comment", second)
	if note := r.seatNote(seat, second, "n1", "I fixed the typo."); !strings.HasSuffix(note, answer+": `hl task comment T"+fmt.Sprint(second)+" add \"...\"`.") {
		t.Fatalf("the temp's note while the founder waits: %q", note)
	}

	r.turnCall("alice", "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"I fixed the typo.","request_id":"c2"}`, second))
	if open, err := db.SeatAskOpen(r.DB, alice, second); err != nil || open {
		t.Fatalf("answered, still open %v %v", open, err)
	}
	if rv, err := db.TaskReview(r.DB, second); err != nil || rv == nil || !rv.Ready {
		t.Fatalf("the agent's answer took the Ready away: %+v %v", rv, err)
	}
	if note := r.seatNote(seat, second, "n2", "done"); strings.Contains(note, answer) || !strings.Contains(note, "only what the founder must hear") {
		t.Fatalf("the temp's note once answered: %q", note)
	}
}

// seatNote is the note seat's comment text on task tid is to its agent.
func (r *rig) seatNote(seat string, tid int64, req, text string) string {
	r.t.Helper()
	r.turnCall(seat, "task.comment.add", fmt.Sprintf(`{"task":%d,"text":%q,"request_id":%q}`, tid, text, req))
	var body string
	r.must(r.DB.QueryRow("SELECT body FROM requests WHERE requester = ? AND kind = 'say' ORDER BY id DESC LIMIT 1", seat).Scan(&body))
	return body
}

// An agent's comment on a temp's task asks the agent nothing.
func TestOnlyTheFoundersCommentOnATempsTaskAsksTheAgent(t *testing.T) {
	r, _, _, second := tempRig(t, tempsStart)
	r.must(r.SweepTaskQueue(r.clock))
	r.turnCall("carol", "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"<@%s> fyi","request_id":"c1"}`, second, r.k("alice")))
	var rid int64
	r.must(r.DB.QueryRow("SELECT MAX(id) FROM requests WHERE target = ? AND kind = 'say'", r.k("alice")).Scan(&rid))
	if v, err := states.AnswerVerb(r.DB, mustReq(r, rid)); err != nil || v == "" || strings.Contains(v, "hl task comment") {
		t.Fatalf("carol's comment: %q %v", v, err)
	}
}
