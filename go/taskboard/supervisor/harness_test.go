package supervisor

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/taskboard/msgtest"
)

type testWake struct {
	finish        func(string) error
	returnRequest func() error
}

func (r *rig) waitingPrompt(agent string) (string, testWake, bool, error) {
	selection, err := r.SelectWake(r.DB, agent)
	if err != nil || selection == nil {
		return "", testWake{}, false, err
	}
	op := db.WakeOp(selection.Request)
	if reserved, err := db.MarkSent(r.DB, op, "", requestIDs(selection.Notices)); err != nil || !reserved {
		return "", testWake{}, false, err
	}
	text, err := r.WakeText(r.DB, agent, selection)
	if err != nil {
		return "", testWake{}, false, err
	}
	return text, testWake{
		finish: func(session string) error {
			if session == "" {
				session = r.liveSession(r.DB, agent)
			}
			if err := db.MarkPrompted(r.DB, selection.Request.ID, session); err != nil {
				return err
			}
			return r.RecordWakeTold(r.DB, agent, selection.Request.ID, session)
		},
		returnRequest: func() error { return db.MarkUnsent(r.DB, op) },
	}, true, nil
}

// wrote records that request rid, alone in its message, is written to bob's session s1; wroteInto says to which.
func (r *rig) wrote(rid int64) { r.t.Helper(); r.wroteInto(rid, "s1") }

func (r *rig) wroteInto(rid int64, session string) {
	r.t.Helper()
	row := mustReq(r, rid)
	if ok, err := db.MarkSent(r.DB, db.NextOp(row), session, nil); err != nil || !ok {
		r.t.Fatalf("request %d is not recorded as written: %v %v", rid, ok, err)
	}
}

// fakeTerm is a terminal host: every handle shows a session, and what is typed is kept.
type fakeTerm struct {
	mu         sync.Mutex
	typed      []string
	modes      []delivery.Delivery // how each Send was asked to write: at once, or behind a running turn
	typeable   bool
	blocker    *term.Blocker
	background string
	db         db.Q                // set: last reads each message name back as #<id> (msgtest.IDs)
	name       func(string) string // set: what is typed is kept with its keys read back as names (keys_test.go)
}

// ids is text with each message name read back as #<id>.
func (r *rig) ids(text string) string { return msgtest.IDs(r.DB, r.named(text)) }

func newFakeTerm() *fakeTerm { return &fakeTerm{typeable: true} }

func (f *fakeTerm) Available() bool                      { return true }
func (f *fakeTerm) Missing() string                      { return "no terminal host" }
func (f *fakeTerm) Alive(string) bool                    { return true }
func (f *fakeTerm) TypeableNow(string) bool              { return f.typeable }
func (f *fakeTerm) ScreenBlocker(string) *term.Blocker   { return f.blocker }
func (f *fakeTerm) SessionOnScreen(string) (bool, bool)  { return true, true }
func (f *fakeTerm) BackgroundWork(string) (string, bool) { return f.background, true }
func (f *fakeTerm) record(text string) {
	if f.name != nil {
		text = f.name(text)
	}
	f.typed = append(f.typed, text)
}

func (f *fakeTerm) Send(_, text string, _ bool) (bool, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record(text)
	return true, ""
}
func (f *fakeTerm) last() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.typed) == 0 {
		return ""
	}
	if f.db != nil {
		return msgtest.IDs(f.db, f.typed[len(f.typed)-1])
	}
	return f.typed[len(f.typed)-1]
}

type fakeObserver struct{ sessions map[string]bool }

func (o fakeObserver) LiveSessions() (map[string]bool, bool) { return o.sessions, true }

type fakeWaits struct{ limit map[string]bool }

func (fakeWaits) WaitingOnPrompt(db.Q, *db.AgentState) bool { return false }
func (w fakeWaits) AtLimit(_ db.Q, agent string) bool       { return w.limit[agent] }

type fakeIdle struct{}

func (fakeIdle) FooterCount(string) int { return 1 }

type fakeSessions struct {
	live        string
	transcripts map[string]string
	cacheLeft   map[string]int64
	onFind      func()
}

func (s *fakeSessions) LiveSession(db.Q, string) string { return s.live }
func (s *fakeSessions) FindTranscript(session, _ string) string {
	if s.onFind != nil {
		s.onFind()
	}
	return s.transcripts[session]
}
func (s *fakeSessions) MovableTrigger(kind string) bool { return kind == "usage" }
func (s *fakeSessions) CacheLeft(agent string, _ int64) (int64, bool) {
	left, ok := s.cacheLeft[agent]
	return left, ok
}

type fakeLife struct {
	started, woke []string
	wait          string // AccountWait's answer
}

func (l *fakeLife) StartForWork(_ db.Q, a string) string {
	l.started = append(l.started, a)
	return "started " + a
}
func (l *fakeLife) WakeAgent(_ db.Q, a string) (bool, string) {
	l.woke = append(l.woke, a)
	return true, "woken"
}

func (l *fakeLife) AccountWait(db.Q, string) (string, error) { return l.wait, nil }

type fakeStuck struct{ why string }

func (s fakeStuck) DeliveryBlock(db.Q, string) (string, bool) { return s.why, false }

// rig is an Env on a fresh home and database with every port faked.
type rig struct {
	*Env
	t        *testing.T
	home     string
	term     *fakeTerm
	sessions *fakeSessions
	life     *fakeLife
	clock    int64
	logs     []string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	for _, k := range []string{"HANDLINE_AGENT"} {
		t.Setenv(k, "")
	}
	home, err := os.MkdirTemp("", "sup")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	teamtest.Seed(t, home, "alice", "bob")
	r := &rig{t: t, home: home, term: newFakeTerm(), sessions: &fakeSessions{live: "s1"}, life: &fakeLife{}, clock: 100000}
	db.Now = func() int64 { return r.clock }
	t.Cleanup(func() { db.Now = func() int64 { return time.Now().Unix() } })
	r.term.db, r.term.name = d, namer(home)
	r.Env = &Env{DB: d, Home: home, Now: func() time.Time { return time.Unix(r.clock, 0) }, Sleep: func(d time.Duration) { r.clock += int64(d / time.Second) }}
	r.MidTurn = func(a string) bool {
		row, _ := db.GetAgentState(d, a)
		return row != nil && row.State == states.Running
	}
	r.Env.Log = func(f string, a ...any) { r.logs = append(r.logs, r.named(fmt.Sprintf(f, a...))) }
	r.Ports = Ports{Agents: &sessionAgents{r: r, live: map[string]bool{}}, Terminal: r.term, Observer: fakeObserver{map[string]bool{keyOf(t, home, "alice"): true, keyOf(t, home, "bob"): true}}, Waits: fakeWaits{limit: map[string]bool{}},
		Idle: fakeIdle{}, Sessions: r.sessions, Lifecycle: r.life, Stuck: fakeStuck{}}
	return r
}

// sessionAgents is the one way a session is told anything: what is sent is kept in the rig's term, as what the agent was told.
type sessionAgents struct {
	r    *rig
	live map[string]bool
}

func (a *sessionAgents) Structured(string) bool { return true }
func (a *sessionAgents) Live(agent string) bool { return a.live[agent] }
func (a *sessionAgents) Send(_, _, text string, d delivery.Delivery) (delivery.Receipt, error) {
	a.r.term.mu.Lock()
	defer a.r.term.mu.Unlock()
	a.r.term.record(text)
	a.r.term.modes = append(a.r.term.modes, d)
	return delivery.Receipt{State: delivery.Sent}, nil
}
func (a *sessionAgents) Promote(string, string) (delivery.Receipt, error) {
	return delivery.Receipt{}, nil
}

// agentUp gives an agent a terminal and an open session that takes what it is told.
func (r *rig) agentUp(name string) {
	r.t.Helper()
	r.Agents.(*sessionAgents).live[r.k(name)] = true
	if err := sessionstate.Terminal(r.DB, r.k(name), "%"+name, "/w/"+name); err != nil {
		r.t.Fatal(err)
	}
}

// turnEnded records a turn of name's ending at now, after the rig's notices landed.
func (r *rig) turnEnded(name string, now int64) {
	r.t.Helper()
	r.must(ok1(db.AddEventAt(r.DB, now, r.k(name), "Stop")))
}

func ok1(_ int64, err error) error { return err }

func (r *rig) must(err error) {
	r.t.Helper()
	if err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) logged(sub string) bool {
	for _, l := range r.logs {
		if strings.Contains(l, sub) {
			return true
		}
	}
	return false
}

var _ = sql.ErrNoRows

// taskOfCard is the decision task whose card is request rid; 0 for none.
func (r *rig) taskOfCard(rid int64) int64 {
	r.t.Helper()
	tasks, err := db.TasksForRequest(r.DB, rid)
	r.must(err)
	for _, t := range tasks {
		if t.Expects.String == "decision" {
			return t.ID
		}
	}
	return 0
}

func (r *rig) discard(tid int64, by string) error {
	_, err := r.DB.Exec("UPDATE tasks SET discarded_by = ?, discarded_at = ?, discard_reason = 'not needed' WHERE id = ?", by, r.clock, tid)
	return err
}

// done finishes the task with evidence.
func (r *rig) done(tid int64, evidence string) {
	r.t.Helper()
	_, err := db.MarkTaskDone(r.DB, tid, evidence)
	r.must(err)
}

// atOnce and later are whether a comment is told now or with the agent's next notices.
const atOnce, later = true, false

// tellComment types a comment's change to each reader commentRecipients picks, keeping no link to a comment.
func (r *rig) tellComment(q db.Q, tid int64, by, what, text, to string, now bool) error {
	return r.TellCommentSkipping(q, tid, 0, by, what, text, to, now, nil)
}
