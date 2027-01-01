package taskwrites

import (
	"database/sql"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
)

// fakeTeller records what the writes leave for the telling layer.
type fakeTeller struct {
	comments  []string
	queued    []string
	discarded []string
	told      []db.Notice
	freed     []string
	released  []Retired
	cancelled []Retired
	done      []string
	stopped   bool
	deny      string
	after     func() string // the telling that follows the commit of an ask, when set
	handed    []Handover
	beside    bool     // Background runs off the caller, as the daemon's does; else before it returns, so a test sees its effect
	passed    []string // PassedPause's agents
	edited    []Edited
	notified  []db.Notice
	db        *sql.DB // the rig's task database: what is recorded is read by name (keys_test.go)
}

func (f *fakeTeller) n(s string) string { return named(f.db, s) }

func (f *fakeTeller) notices(ns []db.Notice) []db.Notice {
	out := make([]db.Notice, len(ns))
	for i, x := range ns {
		x.To, x.Text = f.n(x.To), f.n(x.Text)
		out[i] = x
	}
	return out
}

func (f *fakeTeller) retired(rs []Retired) []Retired {
	out := make([]Retired, len(rs))
	for i, x := range rs {
		x.Requester, x.Target, x.Verdict = f.n(x.Requester), f.n(x.Target), f.n(x.Verdict)
		out[i] = x
	}
	return out
}

func (f *fakeTeller) CommentRecipients(int64, string, string, bool) ([]Recipient, bool) {
	return nil, true
}
func (f *fakeTeller) CommentChanged(tid, mid int64, by, what, text string, now bool, skip []string) {
	f.comments = append(f.comments, fmt.Sprintf("T%d %s %s %q%s", tid, f.n(by), what, text, map[bool]string{true: " now"}[now]))
}
func (f *fakeTeller) SayOnTask(*sql.Tx, int64, string, string) (bool, string, func(), error) {
	return true, "said", func() {}, nil
}
func (f *fakeTeller) Background(_ string, fn func()) {
	if f.beside {
		go fn()
		return
	}
	fn()
}
func (f *fakeTeller) PassedPause(agent string) { f.passed = append(f.passed, f.n(agent)) }
func (f *fakeTeller) QueueDelivered(tid int64, by string, queued bool) string {
	f.queued = append(f.queued, fmt.Sprintf("T%d %s %v", tid, f.n(by), queued))
	return fmt.Sprintf("delivered T%d", tid)
}
func (f *fakeTeller) Discarded(owner string, told []db.Notice, freed []string) {
	f.discarded = append(f.discarded, f.n(owner))
	f.told = f.notices(told)
	f.freed = nil
	for _, x := range freed {
		f.freed = append(f.freed, f.n(x))
	}
}

func (f *fakeTeller) Cancelled(tid int64, by, owner string, stop bool, closed []Retired) {
	f.cancelled = f.retired(closed)
	f.stopped = stop
}
func (f *fakeTeller) Done(tid int64, by, owner string, told []db.Notice, finished bool) {
	f.done = append(f.done, fmt.Sprintf("T%d %s %s %d %v", tid, f.n(by), f.n(owner), len(told), finished))
}
func (f *fakeTeller) DoneReserved(tid int64, by, owner string, told []db.Notice, finished bool) {
	f.Done(tid, by, owner, told, finished)
}
func (*fakeTeller) ReserveNext(*sql.Tx, string) (string, func(), error) { return "", nil, nil }
func (f *fakeTeller) Notified(told []db.Notice)                         { f.notified = append(f.notified, f.notices(told)...) }
func (f *fakeTeller) Released(tid int64, why string, retired []Retired) []string {
	f.released = f.retired(retired)
	return []string{fmt.Sprintf("%d stopped", len(retired))}
}

func TestADiscardHandsItsSaysItsFreedOwnersToTheTeller(t *testing.T) {
	t.Parallel()
	sdb, mk := discardEnv(t)
	for _, q := range []sqltext.SQL{
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 't', 'worker', 'manager', 1), (2, 'u', 'other', 'other', 1)",
		"UPDATE tasks SET queued_by = 'other' WHERE id = 2",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 1, 1)",
		"INSERT INTO board_requests(id, ts, requester, target, body, kind, state, edge_ok) VALUES(5, 1, 'manager', 'worker', 'do t', 'task', 'queued', 1)",
		"INSERT INTO task_requests(task_id, request_id) VALUES(1, 5)",
	} {
		if _, err := exq(sdb, q); err != nil {
			t.Fatal(err)
		}
	}
	// the request still queued on it refuses a plain discard: withdraw it first
	if _, err := exq(sdb, "UPDATE board_requests SET state = 'landed', delivered_at = 1, landed_at = 1 WHERE id = 5"); err != nil {
		t.Fatal(err)
	}
	f := &fakeTeller{}
	s := mk("manager", f)
	r := call(t, s, `{"jsonrpc":"2.0","id":2,"method":"task.discard","params":{"task":1,"reason":"not needed","request_id":"d1"}}`)
	if r[0]["error"] != nil {
		t.Fatal(r[0])
	}
	if !reflect.DeepEqual(f.discarded, []string{"worker"}) || len(f.freed) != 0 {
		t.Fatalf("%v %v", f.discarded, f.freed)
	}
	var texts []string
	for _, n := range f.told {
		texts = append(texts, n.To+": "+n.Text)
	}
	got := strings.Join(texts, " | ")
	if !strings.Contains(got, "worker: T1 discarded by manager: not needed") || !strings.Contains(got, "other: T2 waits on T1") {
		t.Fatalf("%s", got)
	}
	// a discard that refuses tells nothing
	_, _ = exq(sdb, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(3, 'v', 'other', 'other', 1)")
	f2 := &fakeTeller{}
	s2 := mk("other", f2)
	if r := call(t, s2, `{"jsonrpc":"2.0","id":2,"method":"task.discard","params":{"task":3,"reason":"x","request_id":"d2"}}`); r[0]["error"] != nil {
		t.Fatal(r[0])
	}
	if len(f2.discarded) != 1 {
		t.Fatalf("%v", f2.discarded)
	}
	if r := call(t, s2, `{"jsonrpc":"2.0","id":3,"method":"task.discard","params":{"task":3,"reason":"again","request_id":"d3"}}`); r[0]["error"] == nil || len(f2.discarded) != 1 {
		t.Fatalf("a refused discard told the teller: %v", f2.discarded)
	}
}

func TestCommentWritesTellTheHolderThroughTheTeller(t *testing.T) {
	t.Parallel()
	sdb, mk := discardEnv(t)
	_, _ = exq(sdb, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 't', 'worker', 'manager', 1)")
	f := &fakeTeller{}
	s := mk("manager", f)
	call(t, s, `{"jsonrpc":"2.0","id":1,"method":"task.comment.add","params":{"task":1,"text":"check the cache","request_id":"m1"}}`)
	call(t, s, `{"jsonrpc":"2.0","id":2,"method":"task.comment.edit","params":{"task":1,"comment":1,"text":"check the disk","request_id":"m2"}}`)
	call(t, s, `{"jsonrpc":"2.0","id":3,"method":"task.comment.delete","params":{"task":1,"comment":1,"request_id":"m3"}}`)
	call(t, s, `{"jsonrpc":"2.0","id":5,"method":"task.comment.add","params":{"task":1,"text":"stop","now":true,"request_id":"m5"}}`)
	want := []string{`T1 manager added "check the cache"`, `T1 manager edited "check the disk"`, `T1 manager deleted ""`, `T1 manager added "stop" now`}
	if !reflect.DeepEqual(f.comments, want) {
		t.Fatalf("%q", f.comments)
	}
	// a comment that is refused is not told
	f.comments = nil
	call(t, s, `{"jsonrpc":"2.0","id":4,"method":"task.comment.add","params":{"task":99,"text":"x","request_id":"m4"}}`)
	if len(f.comments) != 0 {
		t.Fatalf("%q", f.comments)
	}
	if r := call(t, s, `{"jsonrpc":"2.0","id":6,"method":"task.comment.add","params":{"task":1,"text":"x","now":"yes","request_id":"m6"}}`); r[0]["error"] == nil || len(f.comments) != 0 {
		t.Fatalf("a now that is not true or false was taken: %v %q", r[0], f.comments)
	}
}

func TestQueueRepliesWithWhatDeliveryDidForEachTask(t *testing.T) {
	t.Parallel()
	sdb, mk := discardEnv(t)
	_, _ = exq(sdb, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 't', 'worker', 'manager', 1), (2, 'u', 'worker', 'manager', 1)")
	f := &fakeTeller{}
	s := mk("human", f)
	r := call(t, s, `{"jsonrpc":"2.0","id":1,"method":"task.queue","params":{"tasks":[1,2],"request_id":"q1"}}`)
	if r[0]["error"] != nil {
		t.Fatal(r[0])
	}
	if got := r[0]["result"].(map[string]any)["said"]; got != "delivered T1\ndelivered T2" {
		t.Fatalf("%v", got)
	}
	if !reflect.DeepEqual(f.queued, []string{"T1 human true", "T2 human true"}) {
		t.Fatalf("%v", f.queued)
	}
}

// TaskAsk writes the request row the real ask would (or a denial when f.deny is set) and runs within.
func (f *fakeTeller) TaskAsk(tx *sql.Tx, in AskReq) (*Asked, error) {
	from, to, body, within := in.From, in.To, in.Body, in.Within
	if f.deny != "" {
		rid, err := db.AddRequest(tx, db.NewRequest{Requester: from, Target: to, Body: body, Kind: "task", State: "denied", Verdict: f.deny})
		return &Asked{Msg: f.deny, RID: rid}, err
	}
	rid, err := db.AddRequest(tx, db.NewRequest{Requester: from, Target: to, Body: body, Kind: in.Kind})
	if err != nil {
		return nil, err
	}
	if err := within(rid); err != nil {
		return nil, err
	}
	return &Asked{OK: true, Msg: fmt.Sprintf("queued as #%d for %s", rid, f.n(to)), RID: rid, After: f.after}, nil
}
func (f *fakeTeller) HandoffRetire(tx *sql.Tx, rid int64, verdict string) (func(), error) {
	ok, err := db.CloseIfQueued(tx, rid, "done", verdict)
	if err != nil || !ok {
		return nil, err
	}
	return func() {}, nil
}
func (f *fakeTeller) HandedOver(h Handover) string {
	h.By, h.From, h.To = f.n(h.By), f.n(h.From), f.n(h.To)
	f.handed = append(f.handed, h)
	return "pushed"
}
func (f *fakeTeller) Edited(ed Edited) {
	ed.By, ed.WasOwner = f.n(ed.By), f.n(ed.WasOwner)
	for i, k := range ed.Freed {
		ed.Freed[i] = f.n(k)
	}
	f.edited = append(f.edited, ed)
}

func (f *fakeTeller) ForTemps(db.Q, string, string, string) (bool, string) { return false, "" }

func (f *fakeTeller) SeatNote(*sql.Tx, string, string, string) (*Asked, error) {
	return &Asked{OK: true, After: func() string { return "" }}, nil
}
