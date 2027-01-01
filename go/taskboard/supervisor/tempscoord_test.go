package supervisor

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/taskboard/attachments"
)

// While a seat of an agent holds a task, the agent only coordinates: once its own task is done and it is idle, a new task for it still goes to
// a seat, and one it queued for itself is still its own. Once no seat holds a task, the agent takes the next itself.
func TestWhileASeatWorksTheIdleAgentOnlyCoordinates(t *testing.T) {
	r, temps, first, second := tempRig(t, false)
	alice := r.k("alice")
	r.must(r.SweepTaskQueue(r.clock))
	seat := temps.hired[0]
	third := r.newTask("alice", "carol", "the footer") // waiting when her done moves her on
	r.turnCall("alice", "task.done", fmt.Sprintf(`{"task":%d,"evidence":"shipped","request_id":"d1"}`, first))
	r.must(sessiontest.Set(r.DB, alice, states.Idle, 0, ""))
	r.clock += HireRetryS
	r.must(r.SweepTaskQueue(r.clock))
	if len(temps.hired) != 2 || r.acting(third) != temps.hired[1] {
		t.Fatalf("seats %v; T%d is %s's", temps.hired, third, r.acting(third))
	}
	if cur, ok, _ := db.CurrentTask(r.DB, alice); ok && cur != 0 {
		t.Fatalf("alice took T%d while her seat works", cur)
	}
	own := r.newTask("alice", "alice", "her own note")
	r.clock += QueueRetryS
	r.must(r.SweepTaskQueue(r.clock))
	if cur, _, _ := db.CurrentTask(r.DB, alice); cur != own {
		t.Fatalf("alice holds %d, not the task she queued for herself T%d", cur, own)
	}
	r.turnCall("alice", "task.done", fmt.Sprintf(`{"task":%d,"evidence":"noted","request_id":"d2"}`, own))
	for _, s := range []struct {
		seat string
		tid  int64
	}{{seat, second}, {temps.hired[1], third}} {
		r.turnCall(s.seat, "task.done", fmt.Sprintf(`{"task":%d,"evidence":"fixed","request_id":"d%d"}`, s.tid, s.tid))
	}
	fourth := r.newTask("alice", "carol", "the header")
	r.clock += HireRetryS
	r.must(r.SweepTaskQueue(r.clock))
	if len(temps.hired) != 2 || r.acting(fourth) != alice {
		t.Fatalf("with no seat at work, T%d went to %s (seats %v)", fourth, r.acting(fourth), temps.hired)
	}
	if cur, _, _ := db.CurrentTask(r.DB, alice); cur != fourth {
		t.Fatalf("alice holds %d, want T%d", cur, fourth)
	}
}

// With no room for one more seat (every account over its pace), an idle agent takes its next task itself, whatever its seats hold.
func TestWithNoRoomForASeatTheIdleAgentTakesItsTasksItself(t *testing.T) {
	r, temps, first, _ := tempRig(t, false)
	alice := r.k("alice")
	r.must(r.SweepTaskQueue(r.clock))
	temps.noRoom = true
	r.turnCall("alice", "task.done", fmt.Sprintf(`{"task":%d,"evidence":"shipped","request_id":"d1"}`, first))
	third := r.newTask("alice", "carol", "the footer")
	r.clock += HireRetryS
	r.must(r.SweepTaskQueue(r.clock))
	if cur, _, _ := db.CurrentTask(r.DB, alice); cur != third {
		t.Fatalf("alice holds %d, want T%d", cur, third)
	}
}

// A seat's question to the founder goes to its agent alone, with how to answer it: no comment is written on the task. The agent's own
// question to the founder leaves the founder's turn right above the seat; the seat asking again then is a note to its agent, the founder's
// question unchanged, and the founder's answer goes back to the seat and is told to the agent too.
func TestASeatAsksItsAgentAndTheFoundersAnswerGoesBackToTheSeat(t *testing.T) {
	r, temps, _, second := tempRig(t, false)
	alice := r.k("alice")
	r.must(r.SweepTaskQueue(r.clock))
	seat := temps.hired[0]
	r.turnCall(seat, "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"Blue or red?","turn":"human","request_id":"c1"}`, second))
	if got := r.acting(second); got != alice {
		t.Fatalf("the seat's question went to %s, not alice", got)
	}
	var body string
	r.must(r.DB.QueryRow(`SELECT q.body FROM requests q JOIN task_requests l ON l.request_id = q.id WHERE q.target = ? AND l.task_id = ? ORDER BY q.id DESC LIMIT 1`,
		alice, second).Scan(&body))
	if !strings.Contains(body, fmt.Sprintf("Your temp on T%d asks <@p1>; it reaches you only", second)) || !strings.Contains(body, "\n\nBlue or red?\n\n") ||
		!strings.Contains(body, "--turn human") || !strings.Contains(body, fmt.Sprintf("`hl task pass T%d", second)) {
		t.Fatalf("alice was asked %q", body)
	}
	if n := r.comments(second, seat); n != 0 {
		t.Fatalf("the seat's question left %d comments on the task", n)
	}
	r.turnCall("alice", "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"Blue or red for the badge? I recommend blue","turn":"human","request_id":"c2"}`, second))
	turns, err := db.Turns(r.DB, second)
	r.must(err)
	if len(turns) != 1 || turns[0].Agent != actor.OwnerKey {
		t.Fatalf("turns %+v: want the founder's alone, right above the seat", turns)
	}
	r.turnCall(seat, "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"Blue or red, for the badge only?","turn":"human","request_id":"c2b"}`, second))
	if turns, _ = db.Turns(r.DB, second); len(turns) != 1 || turns[0].Agent != actor.OwnerKey || strings.Contains(turns[0].Ask, "badge only") {
		t.Fatalf("turns %+v: the seat asking again rewrote the founder's question", turns)
	}
	if said := r.says(alice); len(said) == 0 || !strings.Contains(said[len(said)-1], "for <@p1>; it reaches you only") ||
		!strings.Contains(said[len(said)-1], "Blue or red, for the badge only?") {
		t.Fatalf("alice was told %q", said)
	}
	r.turnCall("human", "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"blue","request_id":"c3"}`, second))
	if got := r.acting(second); got != seat {
		t.Fatalf("the founder's answer went to %s, not the seat", got)
	}
	if n := r.comments(second, seat); n != 0 {
		t.Fatalf("the task shows %d comments of the seat", n)
	}
}

// comments is how many comments by on task tid shows.
func (r *rig) comments(tid int64, by string) int {
	r.t.Helper()
	var n int
	r.must(r.DB.QueryRow("SELECT COUNT(*) FROM task_comments WHERE task_id = ? AND author = ?", tid, by).Scan(&n))
	return n
}

// A seat's comment with no turn, or one naming another agent, is a note to its agent alone, with its files: the images on the message, every
// file by path in its text. The seat keeps the task, and is told where its words went.
func TestASeatsCommentIsANoteToItsAgentWithItsFiles(t *testing.T) {
	r, temps, _, second := tempRig(t, false)
	alice := r.k("alice")
	r.must(r.SweepTaskQueue(r.clock))
	seat := temps.hired[0]
	dir := paths.AgentDir(r.home, seat)
	r.must(os.MkdirAll(dir, 0o755))
	png, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==")
	shot, plan := filepath.Join(dir, "shot.png"), filepath.Join(dir, "plan.md")
	r.must(os.WriteFile(shot, png, 0o644))
	r.must(os.WriteFile(plan, []byte("# plan"), 0o644))
	files, _ := json.Marshal([]string{shot, plan})
	out := r.turnCall(seat, "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"@human the header is done","files":%s,"request_id":"c1"}`, second, files))
	said, _ := out["result"].(map[string]any)["said"].(string)
	if !strings.Contains(said, fmt.Sprintf("kept off T%d", second)) || strings.Contains(said, "turn") {
		t.Fatalf("the seat was told %q", said)
	}
	if n := r.comments(second, seat); n != 0 || r.acting(second) != seat {
		t.Fatalf("%d comments of the seat; T%d is %s's", n, second, r.acting(second))
	}
	var rid int64
	var body string
	r.must(r.DB.QueryRow("SELECT id, body FROM requests WHERE target = ? AND requester = ? AND kind = 'say' ORDER BY id DESC LIMIT 1", alice, seat).Scan(&rid, &body))
	if !strings.Contains(body, fmt.Sprintf("Your temp on T%d writes on it; it reaches you only", second)) || !strings.Contains(body, "the header is done") ||
		!strings.Contains(body, "[file 1: ") || !strings.Contains(body, "[file 2: ") {
		t.Fatalf("alice was told %q", body)
	}
	long := strings.Repeat("n", 500) + "END"
	r.turnCall(seat, "task.comment.add", fmt.Sprintf(`{"task":%d,"text":%q,"request_id":"c1b"}`, second, long))
	r.must(r.DB.QueryRow("SELECT id FROM requests WHERE target = ? AND requester = ? AND kind = 'say' ORDER BY id DESC LIMIT 1", alice, seat).Scan(&rid))
	if got := tellText(r.DB, mustReq(r, rid), 1, nil, notParked, nil, "", ""); !strings.Contains(got, "nEND") {
		t.Fatalf("a long note was cut:\n%s", got)
	}
	r.must(r.DB.QueryRow("SELECT id FROM requests WHERE target = ? AND requester = ? AND kind = 'say' ORDER BY id LIMIT 1", alice, seat).Scan(&rid))
	if images, err := attachments.Of(r.DB, rid); err != nil || len(images) != 1 || images[0].Mime != "image/png" {
		t.Fatalf("the note carries %+v %v, want the one image", images, err)
	}
	r.turnCall(seat, "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"Is the old link kept?","turn":"carol","request_id":"c2"}`, second))
	if got := r.acting(second); got != alice {
		t.Fatalf("the seat's turn to carol went to %s, not alice", got)
	}
	if r.comments(second, seat) != 0 {
		t.Fatal("the seat's turn left a comment on the task")
	}
}

// The agent answers its seat itself with a pass: the task goes back to the seat with the answer.
func TestTheAgentAnswersItsSeatWithAPass(t *testing.T) {
	r, temps, _, second := tempRig(t, false)
	r.must(r.SweepTaskQueue(r.clock))
	seat := temps.hired[0]
	r.turnCall(seat, "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"Blue or red?","turn":"human","request_id":"c1"}`, second))
	r.turnCall("alice", "task.turn.pop", fmt.Sprintf(`{"task":%d,"outcome":"pass","note":"blue, as the brief says","request_id":"p1"}`, second))
	if got := r.acting(second); got != seat {
		t.Fatalf("the answer went to %s, not the seat", got)
	}
}

// A temp says nothing to anyone but its agent: to the founder or another agent it is refused with one line, and nothing is written.
func TestATempSaysOnlyToItsAgent(t *testing.T) {
	r, temps, _, _ := tempRig(t, false)
	r.must(r.SweepTaskQueue(r.clock))
	seat := temps.hired[0]
	for _, to := range []string{actor.OwnerKey, r.k("carol")} {
		out := r.say(SayVerbIn{Requester: seat, Target: to, Body: "Blue or red?"})
		if out.OK || !strings.HasSuffix(out.Msg, " reports to lead only") {
			t.Fatalf("a say to %s: %+v", to, out)
		}
	}
	r.must(team.SetHiredFor(r.DB, seat, 0)) // idle, it is still a temp
	if out := r.say(SayVerbIn{Requester: seat, Target: actor.OwnerKey, Body: "Blue or red?"}); out.OK {
		t.Fatalf("an idle temp's say to the founder: %+v", out)
	}
	var n int
	r.must(r.DB.QueryRow("SELECT COUNT(*) FROM requests WHERE body LIKE '%Blue or red?%'").Scan(&n))
	if n != 0 {
		t.Fatalf("%d refused says were written", n)
	}
	if out := r.say(SayVerbIn{Requester: seat, Target: r.k("alice"), Body: "Blue or red?"}); !out.OK {
		t.Fatalf("a say to its agent: %+v", out)
	}
}

// A temp's done is refused on a task whose result goes to the founder (its owner, or whom it answers to); it hands it to its agent. On a
// task an agent opened, its done closes it.
func TestATempsDoneOnTheFoundersTaskIsRefused(t *testing.T) {
	r, temps, _, second := tempRig(t, false)
	r.must(r.SweepTaskQueue(r.clock))
	seat := temps.hired[0]
	var owner string
	r.must(r.DB.QueryRow("SELECT owner FROM tasks WHERE id = ?", second).Scan(&owner))
	done := func(id string) string {
		return fmt.Sprintf(`{"task":%d,"evidence":"fixed","request_id":%q}`, second, id)
	}
	for i, set := range []sqltext.SQL{"UPDATE tasks SET reporter = ? WHERE id = ?", "UPDATE tasks SET reporter = NULL, owner = ? WHERE id = ?"} {
		_, err := r.DB.Exec(string(set), actor.OwnerKey, second)
		r.must(err)
		r.refusedCall(seat, "task.done", done(fmt.Sprint(i)), fmt.Sprintf("reports to lead only: hand T%d to it", second))
	}
	_, err := r.DB.Exec("UPDATE tasks SET owner = ? WHERE id = ?", owner, second)
	r.must(err)
	r.turnCall(seat, "task.done", done("ok"))
	var at sql.NullInt64
	r.must(r.DB.QueryRow("SELECT done_at FROM tasks WHERE id = ?", second).Scan(&at))
	if !at.Valid {
		t.Fatalf("T%d stays open after the temp's done on an agent's task", second)
	}
}

// The founder's comment on a task a seat holds reaches the seat, which answers it, and the agent it stands in for, to know it, even when it
// names that agent: the agent once.
func TestTheFoundersCommentOnASeatsTaskReachesTheSeatAndItsAgent(t *testing.T) {
	r, temps, _, second := tempRig(t, false)
	alice := r.k("alice")
	r.must(r.SweepTaskQueue(r.clock))
	seat := temps.hired[0]
	r.turnCall("alice", "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"handed to my temp","request_id":"c1"}`, second))
	for _, text := range []string{"keep the old link", fmt.Sprintf("<@%s> keep the old link", alice)} {
		got, found := r.CommentRecipients(second, actor.OwnerKey, text, false)
		if !found || len(got) != 2 || got[0].Agent != seat || got[1].Agent != alice {
			t.Fatalf("%q reaches %+v, want the seat %s, then %s", text, got, seat, alice)
		}
	}
	if got, _ := r.CommentRecipients(second, actor.OwnerKey, fmt.Sprintf("<@%s> keep the old link", r.k("carol")), false); len(got) != 1 || got[0].Agent != r.k("carol") {
		t.Fatalf("the founder's comment to carol reaches %+v, want carol alone", got)
	}
	got, _ := r.CommentRecipients(second, alice, "keep the old link", false)
	if len(got) != 1 || got[0].Agent != seat {
		t.Fatalf("alice's comment reaches %+v, want the seat alone", got)
	}
}

// A review the seat asked its agent for is not a question passed on: the agent asking the founder about it keeps its own turn under theirs.
func TestAnAgentsReviewTurnStaysUnderTheFoundersQuestion(t *testing.T) {
	r, temps, _, second := tempRig(t, false)
	alice := r.k("alice")
	r.must(r.SweepTaskQueue(r.clock))
	seat := temps.hired[0]
	r.turnCall(seat, "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"review it","turn":%q,"done":"fixed","request_id":"c1"}`, second, alice))
	r.turnCall("alice", "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"Is red allowed?","turn":"human","request_id":"c2"}`, second))
	turns, err := db.Turns(r.DB, second)
	r.must(err)
	if len(turns) != 2 || turns[0].Agent != alice || turns[1].Agent != actor.OwnerKey {
		t.Fatalf("turns %+v: want alice's review under the founder's question", turns)
	}
}

// A seat's reply to the founder's own message goes to the founder.
func TestASeatsReplyToTheFounderGoesToTheFounder(t *testing.T) {
	r, temps, _, _ := tempRig(t, false)
	r.must(r.SweepTaskQueue(r.clock))
	seat := temps.hired[0]
	asked := r.founderSays(seat, "how is it going?")
	out := r.say(SayVerbIn{Requester: seat, Target: actor.OwnerKey, Body: "half done", Parent: asked})
	if !out.OK {
		t.Fatalf("%+v", out)
	}
	var target string
	r.must(r.DB.QueryRow("SELECT target FROM requests WHERE body = 'half done'").Scan(&target))
	if target != actor.OwnerKey {
		t.Fatalf("the reply went to %s", target)
	}
}

// A seat's long question reaches its agent whole, after how to answer it, and the footer names pass and back, not a handoff; the seat is
// told its question goes to its agent first.
func TestASeatsLongQuestionReachesItsAgentWholeWithPassAndBack(t *testing.T) {
	r, temps, _, second := tempRig(t, false)
	alice := r.k("alice")
	r.must(r.SweepTaskQueue(r.clock))
	seat := temps.hired[0]
	_, err := r.DB.Exec("UPDATE tasks SET title = ? WHERE id = ?", strings.Repeat("t", 190), second)
	r.must(err)
	question := strings.Repeat("q", 300) + "\n" + strings.Repeat("r", 299) + "END"
	out := r.turnCall(seat, "task.comment.add", fmt.Sprintf(`{"task":%d,"text":%q,"turn":"human","request_id":"c1"}`, second, question))
	said, _ := out["result"].(map[string]any)["said"].(string)
	if !strings.Contains(said, "kept off T") || !strings.Contains(said, "the agent you stand in for") || !strings.Contains(said, "turn") {
		t.Fatalf("the seat was told %q", said)
	}
	var rid int64
	r.must(r.DB.QueryRow(`SELECT q.id FROM requests q JOIN task_requests l ON l.request_id = q.id WHERE q.target = ? AND l.task_id = ? ORDER BY q.id DESC LIMIT 1`,
		alice, second).Scan(&rid))
	got := tellText(r.DB, mustReq(r, rid), 1, nil, notParked, nil, "", "")
	for _, want := range []string{"rEND", fmt.Sprintf("`hl task pass T%d", second), "--turn human", fmt.Sprintf("`hl task back T%d", second)} {
		if !strings.Contains(got, want) {
			t.Fatalf("alice's delivery lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "hl task handoff") || strings.Count(got, "rrrrEND") != 1 {
		t.Fatalf("alice's delivery names a handoff or repeats the question:\n%s", got)
	}
}
