package chatwrites

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/supervisor"
)

type auth struct{ agent string }

func (a auth) AgentOf(int) string         { return a.agent }
func (a auth) FounderKeyOK(k string) bool { return a.agent == "" && k == "founder" }

type rig struct {
	t    *testing.T
	db   *sql.DB
	home string
	env  *supervisor.Env
	runs Runner
	// answers is the prompts' side of a message that answers a question; nil, none is answered.
	answers Answerer

	spokeMu sync.Mutex
	spoke   []string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	home := t.TempDir()
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	teamtest.Seed(t, home, "alice", "bob")
	env := &supervisor.Env{DB: d, Home: home, Log: func(string, ...any) {}, Ports: supervisor.Ports{}}
	return &rig{t: t, db: d, home: home, env: env}
}

// server serves as agent, named as teamtest names it ("" for the founder), the way the daemon does: a who word becomes its key.
func (r *rig) server(agent string) *rpc.Server {
	if agent != "" {
		agent = teamtest.Key(r.t, r.home, agent)
	}
	s := rpc.NewServer(auth{agent}, "x", store.LatestVersion(), "local", func(string, ...any) {})
	s.DB, s.Names = r.db, teamtest.DB(r.t, r.home)
	Register(s, r.env, r.env, r.runs, func(_ *rpc.Conn, agent string) {
		r.spokeMu.Lock()
		r.spoke = append(r.spoke, agent)
		r.spokeMu.Unlock()
	}, r.answers)
	return s
}

// call serves one connection to srv and returns the replies to the calls given.
func (r *rig) call(srv *rpc.Server, calls ...string) []map[string]any {
	r.t.Helper()
	cl, sv := net.Pipe()
	done := make(chan struct{})
	go func() { srv.Serve(rpc.NewLineTransport(sv), 0); sv.Close(); close(done) }()
	defer func() { cl.Close(); <-done }()
	rd := bufio.NewReader(cl)
	cl.SetDeadline(time.Now().Add(10 * time.Second))
	var out []map[string]any
	for _, line := range append([]string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"t","protocol":1,"key":"founder"}}`}, calls...) {
		if _, err := cl.Write([]byte(line + "\n")); err != nil {
			r.t.Fatal(err)
		}
		b, err := rd.ReadBytes('\n')
		if err != nil {
			r.t.Fatal(err)
		}
		var m map[string]any
		json.Unmarshal(b, &m)
		out = append(out, m)
	}
	return out[1:]
}

func (r *rig) one(srv *rpc.Server, method, params string) map[string]any {
	r.t.Helper()
	return r.call(srv, fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":%q,"params":%s}`, method, params))[0]
}

func (r *rig) result(m map[string]any) map[string]any {
	r.t.Helper()
	res, ok := m["result"].(map[string]any)
	if !ok {
		r.t.Fatalf("not a result: %v", m)
	}
	return res
}

func (r *rig) refusedWith(m map[string]any, gate string) {
	r.t.Helper()
	e, _ := m["error"].(map[string]any)
	data, _ := e["data"].(map[string]any)
	if data["code"] != "refused" || (gate != "" && data["gate"] != gate) {
		r.t.Fatalf("want refused/%s: %v", gate, m)
	}
}

func (r *rig) count(q sqltext.SQL, args ...any) int {
	r.t.Helper()
	var n int
	if err := r.db.QueryRow(string(q), args...).Scan(&n); err != nil {
		r.t.Fatal(err)
	}
	return n
}

// k is the key of the agent or person named name as teamtest names it (human is the owner, p1).
func (r *rig) k(name string) string {
	r.t.Helper()
	return teamtest.Key(r.t, r.home, name)
}

// request adds an ask from requester to target, both named as teamtest names them.
func (r *rig) request(requester, target, body string) int64 {
	r.t.Helper()
	rid, err := dbpkg.AddRequest(r.db, dbpkg.NewRequest{Requester: r.k(requester), Target: r.k(target), Body: body, Kind: "ask"})
	if err != nil {
		r.t.Fatal(err)
	}
	return rid
}

// A person's message that goes to an agent is told on, so the screens they hold of it go back; an agent's and a refused one are not.
func TestAPersonsMessageIsToldOn(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.result(r.one(r.server(""), "chat.send", `{"agent":"alice","body":"hi","request_id":"p1"}`))
	r.one(r.server(""), "chat.send", `{"agent":"nobody","body":"hi","request_id":"p2"}`)
	r.one(r.server("bob"), "chat.send", `{"agent":"alice","body":"hi","request_id":"p3"}`)
	r.spokeMu.Lock()
	defer r.spokeMu.Unlock()
	if len(r.spoke) != 1 || r.spoke[0] != r.k("alice") {
		t.Errorf("told %v", r.spoke)
	}
}

func TestSendWritesTheMessageOnceAndRefusesWhatIsNotASend(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	s := r.server("")
	send := `{"agent":"alice","body":"hello  ","request_id":"s1"}`
	first := r.result(r.one(s, "chat.send", send))
	again := r.result(r.one(s, "chat.send", send))
	if first["accepted"] != true || again["replayed"] != true || first["request"] != again["request"] {
		t.Fatalf("a retry answers what the first did: %v %v", first, again)
	}
	var requester, target, body, state string
	r.db.QueryRow("SELECT requester, target, body, state FROM requests").Scan(&requester, &target, &body, &state)
	if r.count("SELECT COUNT(*) FROM requests") != 1 || requester != actor.OwnerKey || target != r.k("alice") || body != "hello" || state != "queued" {
		t.Fatalf("one message from the person to alice: %s %s %q %s", requester, target, body, state)
	}
	if r.count("SELECT COUNT(*) FROM write_effects WHERE method = 'chat.send'") != 1 {
		t.Fatal("the effect is recorded with the write")
	}
	for _, c := range []struct{ params, code, field string }{
		{`{"agent":"nobody","body":"hi","request_id":"s2"}`, "not_found", ""},
		{`{"agent":"alice","body":" ","request_id":"s3"}`, "bad_request", "body"},
		{`{"agent":"alice","body":"x","parent":"1","request_id":"s4"}`, "bad_request", "request"},
	} {
		e, _ := r.one(s, "chat.send", c.params)["error"].(map[string]any)
		data, _ := e["data"].(map[string]any)
		if data["code"] != c.code || (c.field != "" && data["field"] == nil) {
			t.Fatalf("%s: %v", c.params, e)
		}
	}
	if r.count("SELECT COUNT(*) FROM requests") != 1 {
		t.Fatal("a refused send writes no message")
	}
}

func TestSendWithATaskOpensItWithItsBriefOnceAndALostAnswerIsReplayed(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	s := r.server("")
	send := `{"agent":"alice","body":"  do the thing\nin full ","task":{"title":"the thing","time_box":"2h"},"request_id":"k1"}`
	first := r.result(r.one(s, "chat.send", send))
	if first["accepted"] != true || first["request"] == nil {
		t.Fatal(first)
	}
	var tid int64
	var title, owner, opener string
	var timeout int64
	if err := r.db.QueryRow("SELECT id, title, owner, opened_by, COALESCE(timeout_s, 0) FROM tasks").Scan(&tid, &title, &owner, &opener, &timeout); err != nil {
		t.Fatal(err)
	}
	if title != "the thing" || owner != r.k("alice") || opener != actor.OwnerKey || timeout != 7200 {
		t.Fatalf("the task: %q %s %s %d", title, owner, opener, timeout)
	}
	if r.count("SELECT COUNT(*) FROM task_requests WHERE task_id = ? AND request_id = ?", tid, int64(first["request"].(float64))) != 1 {
		t.Fatal("the brief is the task's first request")
	}
	again := r.result(r.one(s, "chat.send", send))
	if again["replayed"] != true || r.count("SELECT COUNT(*) FROM tasks") != 1 {
		t.Fatalf("a retry opens no second task: %v", again)
	}
	// A refusal opens nothing: no body once trimmed leaves no brief, and a time box over the longest is a bad request.
	e, _ := r.one(s, "chat.send", `{"agent":"alice","body":"x","task":{"title":"t","time_box":"9h"},"request_id":"k2"}`)["error"].(map[string]any)
	if e["data"].(map[string]any)["field"] != "time_box" || r.count("SELECT COUNT(*) FROM tasks") != 1 {
		t.Fatalf("a time box over the longest: %v", e)
	}
}

func TestSendUnderAQuestionIsOnlyASayUnderIt(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	s := r.server("")
	asked := r.request("alice", "human", "may I?")
	res := r.result(r.one(s, "chat.send", fmt.Sprintf(`{"agent":"alice","body":"a reference","parent":%d,"request_id":"u1"}`, asked)))
	if req, _ := res["request"].(float64); req <= float64(asked) {
		t.Fatalf("it is a new message, not the one it replies to: %v", res)
	}
	var state string
	r.db.QueryRow("SELECT state FROM requests WHERE id = ?", asked).Scan(&state)
	if state != "queued" {
		t.Fatalf("the question is not answered: %s", state)
	}
	if r.count("SELECT COUNT(*) FROM requests WHERE parent_id = ? AND body = 'a reference'", asked) != 1 {
		t.Fatal("the say carries the parent link")
	}
	// A row between the person and another agent can be quoted in this agent's chat: the message goes to the agent named, the quote is a link.
	res = r.result(r.one(s, "chat.send", fmt.Sprintf(`{"agent":"bob","body":"yes","parent":%d,"request_id":"u2"}`, asked)))
	req, _ := res["request"].(float64)
	if r.count("SELECT COUNT(*) FROM requests WHERE id = ? AND target = ? AND parent_id = ?", int64(req), r.k("bob"), asked) != 1 {
		t.Fatalf("it goes to bob with the parent link: %v", res)
	}
}

// decideOn is the founder's task.done on a task with an open card (DecideCard past its guards): committed, with its telling.
func decideOn(t *testing.T, r *rig, tid int64, words string) string {
	t.Helper()
	tx, err := r.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	res, err := decide(r.env, r.env, tx, tid, "p1", words, nil)
	if err != nil || !res.OK {
		t.Fatalf("%v %+v", err, res)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return res.Tell()
}

// The founder's decision on an agent's card is their done on its task: answered, still the founder's, until alice accepts or takes it back.
func TestDecisionOnACardAnswersItsTask(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	card := r.request("alice", "human", "which one?")
	tid, err := dbpkg.NewTask(r.db, "which one?", actor.OwnerKey, r.k("alice"), 0, dbpkg.DefaultPriority, "decision", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	dbpkg.LinkRequest(r.db, tid, card)
	if said := decideOn(t, r, tid, "the first"); said != fmt.Sprintf("T%d decided", tid) {
		t.Fatal(said)
	}
	if r.count("SELECT COUNT(*) FROM tasks WHERE id = ? AND done_evidence = 'the first'", tid) != 1 {
		t.Fatal("the task closes with the answer")
	}
	if r.count("SELECT COUNT(*) FROM requests WHERE id = ? AND state != 'queued'", card) != 1 {
		t.Fatal("the card is answered")
	}
	if r.count("SELECT COUNT(*) FROM requests WHERE target = ? AND body LIKE ?", r.k("alice"), fmt.Sprintf("T%d done by <@p1>: the first%%", tid)) != 1 {
		t.Fatal("alice is told the answer")
	}
}

// The founder's decision on their own card closes the task: nobody else asked it.
func TestDecisionOnTheFoundersOwnCardClosesItsTask(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	card := r.request("human", "human", "remember the milk")
	tid, err := dbpkg.NewTask(r.db, "remember the milk", actor.OwnerKey, actor.OwnerKey, 0, dbpkg.DefaultPriority, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	dbpkg.LinkRequest(r.db, tid, card)
	decideOn(t, r, tid, "bought")
	if r.count("SELECT COUNT(*) FROM tasks WHERE id = ? AND done_evidence = 'bought'", tid) != 1 {
		t.Fatal("the founder's own task closes with the answer")
	}
}

// task.done decides through the card only on a task the founder owns: an agent's task delivered to the founder is ended by task.done itself.
func TestDecideCardLeavesATaskTheFounderDoesNotOwnToTaskDone(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	card := r.request("alice", "human", "please look")
	tid, err := dbpkg.NewTask(r.db, "please look", r.k("alice"), r.k("alice"), 0, dbpkg.DefaultPriority, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	dbpkg.LinkRequest(r.db, tid, card)
	tx, err := r.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if handled, _, _, err := DecideCard(r.env, r.env)(tx, tid, "p1", "looked"); handled || err != nil {
		t.Fatal(handled, err)
	}
}

func TestDecideAnswersATaskWhenItsCardWasClosedSomeOtherWay(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	gone := r.request("alice", "human", "which one?")
	_, _ = dbpkg.MarkSent(r.db, dbpkg.RequestOp(gone), "", nil)
	_, _ = r.db.Exec("UPDATE board_requests SET state = 'landed' WHERE id = ?", gone)
	tid, err := dbpkg.NewTask(r.db, "which one?", actor.OwnerKey, r.k("alice"), 0, dbpkg.DefaultPriority, "decision", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	dbpkg.LinkRequest(r.db, tid, gone)
	tx, err := r.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	var note string
	res, err := decide(r.env, r.env, tx, tid, "p1", "the second", func(_ dbpkg.Q, n string) error { note = n; return nil })
	if err != nil || !res.OK {
		t.Fatalf("%v %+v", err, res)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if res.Tell() != fmt.Sprintf("T%d decided", tid) || note != fmt.Sprintf("task T%d done (the second)", tid) {
		t.Fatalf("%q %q", res.Tell(), note)
	}
	if r.count("SELECT COUNT(*) FROM tasks WHERE id = ? AND done_evidence = 'the second'", tid) != 1 {
		t.Fatal("the decision closes the task, though no open card settled it")
	}
}

func TestDecideRefusesWhileTheTaskHasAnOpenChild(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	card := r.request("alice", "human", "which one?")
	tid, _ := dbpkg.NewTask(r.db, "which one?", actor.OwnerKey, r.k("alice"), 0, dbpkg.DefaultPriority, "decision", 0, "")
	dbpkg.LinkRequest(r.db, tid, card)
	dbpkg.NewTask(r.db, "first this", r.k("alice"), r.k("alice"), tid, dbpkg.DefaultPriority, "report", 0, "")
	tx, err := r.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	res, err := decide(r.env, r.env, tx, tid, "p1", "x", func(dbpkg.Q, string) error { return nil })
	tx.Rollback()
	if err != nil || res.OK {
		t.Fatalf("%v %+v", err, res)
	}
	if r.count("SELECT COUNT(*) FROM tasks WHERE id = ? AND done_evidence IS NOT NULL", tid) != 0 || r.count("SELECT COUNT(*) FROM requests WHERE id = ? AND state = 'queued'", card) != 1 {
		t.Fatal("a refused decision writes nothing")
	}
}

func TestCancelNeedsAConfirmOnceDeliveredAndClosesAsRejected(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	s := r.server("")
	rid := r.request("human", "alice", "do the thing")
	_, _ = dbpkg.MarkSent(r.db, dbpkg.RequestOp(rid), "", nil)
	e := r.one(s, "chat.cancel", fmt.Sprintf(`{"request":%d,"request_id":"c1"}`, rid))["error"].(map[string]any)
	data := e["data"].(map[string]any)
	if data["gate"] != "confirm" || data["plan"] == nil {
		t.Fatalf("a delivered message is confirmed first: %v", e)
	}
	if r.count("SELECT COUNT(*) FROM requests WHERE id = ? AND state = 'queued'", rid) != 1 {
		t.Fatal("nothing was closed")
	}
	res := r.result(r.one(s, "chat.cancel", fmt.Sprintf(`{"request":%d,"confirm":true,"request_id":"c2"}`, rid)))
	if res["accepted"] != true {
		t.Fatal(res)
	}
	var state string
	r.db.QueryRow("SELECT state FROM requests WHERE id = ?", rid).Scan(&state)
	if state != "landed" || r.count("SELECT COUNT(*) FROM events WHERE kind = 'request_reason' AND json_extract(payload, '$.request_id') = ? AND json_extract(payload, '$.reason') = ?", rid, supervisor.CancelVerdict) != 1 {
		t.Fatalf("closed with the cancel verdict as its reason: %s", state)
	}
	// an undelivered message is simply withdrawn
	plain := r.request("human", "bob", "never mind")
	r.result(r.one(s, "chat.cancel", fmt.Sprintf(`{"request":%d,"request_id":"c3"}`, plain)))
	r.db.QueryRow("SELECT state FROM requests WHERE id = ?", plain).Scan(&state)
	if state != "withdrawn" {
		t.Fatalf("withdrawn: %s", state)
	}
	r.refusedWith(r.one(s, "chat.cancel", fmt.Sprintf(`{"request":%d,"request_id":"c4"}`, r.request("alice", "bob", "x"))), "state")
	// a second cancel of what was withdrawn is the end it asked for; one of a message the agent resolved is not
	r.settledAs(r.one(s, "chat.cancel", fmt.Sprintf(`{"request":%d,"request_id":"c5"}`, plain)), "withdrawn", settledSame)
	sent := r.request("human", "bob", "went out")
	if _, err := r.db.Exec("UPDATE board_requests SET state = 'done' WHERE id = ?", sent); err != nil {
		t.Fatal(err)
	}
	r.settledAs(r.one(s, "chat.cancel", fmt.Sprintf(`{"request":%d,"request_id":"c6"}`, sent)), "sent", settledOther)
}

// settledAs checks a call was refused with the settled gate, ending at outcome, the end it asked for or not.
const (
	settledSame  = true // the end the call asked for
	settledOther = false
)

func (r *rig) settledAs(m map[string]any, outcome string, same bool) {
	r.t.Helper()
	r.refusedWith(m, "settled")
	end := m["error"].(map[string]any)["data"].(map[string]any)["settled"].(map[string]any)
	if end["outcome"] != outcome || end["same"] != same {
		r.t.Fatalf("want settled %s same=%v: %v", outcome, same, end)
	}
}

func TestSeenMovesTheMarkAndReadsWhatIsBehindIt(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	s := r.server("")
	a, b := r.request("alice", "human", "one"), r.request("alice", "human", "two")
	res := r.result(r.one(s, "chat.seen", fmt.Sprintf(`{"agent":"alice","up_to":%d,"request_id":"n1"}`, a)))
	if res["accepted"] != true {
		t.Fatal(res)
	}
	if r.count("SELECT COUNT(*) FROM requests WHERE id = ? AND read_at IS NOT NULL", a) != 1 || r.count("SELECT COUNT(*) FROM requests WHERE id = ? AND read_at IS NOT NULL", b) != 0 {
		t.Fatal("read up to the mark and no further")
	}
	r.result(r.one(s, "chat.seen", `{"agent":"alice","up_to":1,"request_id":"n2"}`))
	if c, _ := dbpkg.Cursor(r.db, "for_you_seen:p1:"+r.k("alice")); c != a {
		t.Fatalf("the mark never moves back: %d", c)
	}
}

// One person's seen mark is theirs: another person's mark and unread messages stay as they were.
func TestOnePersonsSeenLeavesAnothersUnread(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	toOwner := r.request("alice", "human", "for the owner")
	toMia := r.request("alice", "human", "for mia")
	if _, err := r.db.Exec("UPDATE board_requests SET target = 'p2' WHERE id = ?", toMia); err != nil {
		t.Fatal(err)
	}
	if err := ForYouSeen(r.db, "p2", r.k("alice"), toMia); err != nil {
		t.Fatal(err)
	}
	if c, _ := dbpkg.Cursor(r.db, "for_you_seen:p1:"+r.k("alice")); c != 0 {
		t.Fatalf("the owner's mark moved: %d", c)
	}
	if r.count("SELECT COUNT(*) FROM requests WHERE id = ? AND read_at IS NULL", toOwner) != 1 ||
		r.count("SELECT COUNT(*) FROM requests WHERE id = ? AND read_at IS NOT NULL", toMia) != 1 {
		t.Fatal("only the person's own message is read")
	}
}

func TestSeenAllMarksEveryAgentUpToNowAndNotWhatArrivesAfter(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	s := r.server("")
	gone, err := dbpkg.AddRequest(r.db, dbpkg.NewRequest{Requester: "removed-agent", Target: r.k("human"), Body: "old", Kind: "ask"})
	if err != nil {
		t.Fatal(err)
	}
	between := r.request("alice", "bob", "not to the person")
	a, b := r.request("alice", "human", "one"), r.request("bob", "human", "two")
	if res := r.result(r.one(s, "chat.seen_all", `{"request_id":"sa1"}`)); res["accepted"] != true {
		t.Fatal(res)
	}
	later := r.request("alice", "human", "three")
	if r.count("SELECT COUNT(*) FROM requests WHERE id IN (?, ?, ?) AND read_at IS NOT NULL", a, b, gone) != 3 {
		t.Fatal("every writer's messages are read, a removed agent's too")
	}
	if r.count("SELECT COUNT(*) FROM requests WHERE id = ? AND read_at IS NOT NULL", between) != 0 {
		t.Fatal("a message between agents is left alone")
	}
	if r.count("SELECT COUNT(*) FROM requests WHERE id = ? AND read_at IS NOT NULL", later) != 0 {
		t.Fatal("a message after the call stays unseen")
	}
	for _, who := range []string{"alice", "bob"} {
		if c, _ := dbpkg.Cursor(r.db, "for_you_seen:p1:"+r.k(who)); c != b {
			t.Fatalf("%s's mark is the newest message at the call: %d", who, c)
		}
	}
}

func TestSendNowMarksTheMessageAndRefusesOneThatIsNoLongerWaiting(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	s := r.server("")
	rid := r.request("human", "alice", "now please")
	call := fmt.Sprintf(`{"request":%d,"request_id":"j1"}`, rid)
	if res := r.result(r.one(s, "chat.send_now", call)); res["said"] != fmt.Sprintf("message %d is told to %s now", rid, addr.Ref(r.k("alice"))) {
		t.Fatal(res)
	}
	if r.count("SELECT COUNT(*) FROM requests WHERE id = ? AND send_now IS NOT NULL", rid) != 1 {
		t.Fatal("marked send-now")
	}
	_, _ = dbpkg.MarkSent(r.db, dbpkg.RequestOp(rid), "", nil)
	r.refusedWith(r.one(s, "chat.send_now", fmt.Sprintf(`{"request":%d,"request_id":"j2"}`, rid)), "")
	e := r.one(s, "chat.send_now", fmt.Sprintf(`{"request":%d,"request_id":"j3"}`, r.request("alice", "bob", "x")))["error"].(map[string]any)
	if e["data"].(map[string]any)["code"] != "not_found" {
		t.Fatal(e)
	}
}

func (a auth) SessionsReadable() error { return nil }

// A quote is words of the parent, whitespace aside, kept with the message; one the parent did not say, or with no parent, is refused.
func TestSendKeepsAQuoteOfItsParent(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	s := r.server("")
	asked := r.request("alice", "human", "rebase onto\n  main or release?")
	res := r.result(r.one(s, "chat.send", fmt.Sprintf(`{"agent":"alice","body":"main","parent":%d,"quote":" onto main ","request_id":"q1"}`, asked)))
	if r.count("SELECT COUNT(*) FROM requests WHERE id = ? AND quote = 'onto main'", int64(res["request"].(float64))) != 1 {
		t.Fatalf("the quote is kept, whitespace collapsed: %v", res)
	}
	for _, params := range []string{
		fmt.Sprintf(`{"agent":"alice","body":"x","parent":%d,"quote":"onto develop","request_id":"q2"}`, asked),
		`{"agent":"alice","body":"x","quote":"onto main","request_id":"q3"}`,
		`{"agent":"alice","body":"x","parent_item":1790000000100000,"quote":"onto main","request_id":"q4"}`,
		fmt.Sprintf(`{"agent":"alice","body":"x","parent":%d,"quote":"  ","request_id":"q5"}`, asked),
		fmt.Sprintf(`{"agent":"alice","body":"x","parent":%d,"quote":"onto%smain","request_id":"q6"}`, asked, strings.Repeat(" ", 993)), // 1001 as sent
	} {
		e, _ := r.one(s, "chat.send", params)["error"].(map[string]any)
		if data, _ := e["data"].(map[string]any); data["code"] != "bad_request" || data["field"] != "quote" {
			t.Fatalf("%s: %v", params, e)
		}
	}
	if r.count("SELECT COUNT(*) FROM requests") != 2 {
		t.Fatal("a refused quote sends nothing")
	}
}

// TestMain sets the process environment once (storetest.Main), so the tests can run in parallel.
func TestMain(m *testing.M) {
	storetest.Main(m, []string{"HANDLINE_AGENT"}, func() { supervisor.RunInline = true })
}
