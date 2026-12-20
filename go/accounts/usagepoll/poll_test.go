package usagepoll

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/storetest"
)

const now = 100000

type fakeReader struct {
	asked []string
	give  map[string]*usage.Reading
	// local is the accounts read from their CLI's own files (Reader.Local).
	local map[string]bool
}

func (f *fakeReader) Local(acct string) bool { return f.local[acct] }

func (f *fakeReader) Read(_ context.Context, acct string) (*usage.Reading, bool) {
	f.asked = append(f.asked, acct)
	return f.give[acct], false
}

func pc(n int) *int { return &n }

func reading(acct string, p5, p7 int, reset5 int64) *usage.Reading {
	return &usage.Reading{Account: acct, At: now, Windows: []usage.ReadingWindow{
		{Minutes: 300, Pct: pc(p5), Reset: reset5}, {Minutes: 10080, Pct: pc(p7), Reset: now + 50000}}}
}

type rig struct {
	home  string
	db    db.Q
	m     *fakeReader
	b     *Board
	p     *Poller
	rec   []string
	recOK bool
}

func newRig(t *testing.T, accts ...string) *rig {
	t.Helper()
	home := t.TempDir()
	for _, a := range accts {
		if err := os.MkdirAll(teamtest.AccountDir(t, home, a), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	d, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	r := &rig{home: home, db: d, m: &fakeReader{give: map[string]*usage.Reading{}}}
	env := &usage.Env{Home: home, Now: func() float64 { return now }, Metered: func(string) bool { return true }}
	r.b = &Board{DB: d, Env: env, Home: home, Login: func(string) bool { return true },
		Recoverer: func(a string) (bool, string) { r.rec = append(r.rec, a); return r.recOK, a + " recovered" }}
	r.p = &Poller{State: r.b, Meter: r.m, Now: func() int64 { return now }}
	return r
}

func (r *rig) seed(t *testing.T, acct string, at int64, reset5 int64) {
	t.Helper()
	if !usage.Record(r.home, usage.Reading{Account: acct, At: at, Windows: []usage.ReadingWindow{
		{Minutes: 300, Pct: pc(10), Reset: reset5}, {Minutes: 10080, Pct: pc(10), Reset: now + 50000}}}) {
		t.Fatal("seed not written")
	}
}

func TestAnAccountWithNoReadingIsAskedAndRecorded(t *testing.T) {
	r := newRig(t, "a")
	r.m.give["a"] = reading("a", 35, 39, now+3600)
	r.p.Tick(context.Background())
	if len(r.m.asked) != 1 {
		t.Fatalf("asked %v", r.m.asked)
	}
	st := r.b.Env.Read("a")
	if st.Short.Pct == nil || *st.Short.Pct != 35 {
		t.Errorf("recorded %+v", st.Short)
	}
	if c, _ := db.Cursor(r.db, "usage-poll:a"); c != now+states.UsagePollS {
		t.Errorf("cursor %d", c)
	}
}

func TestAFreshAccountWithNoTurnSinceIsLeftAlone(t *testing.T) {
	r := newRig(t, "a")
	r.seed(t, "a", now-10, now+3600)
	r.p.Tick(context.Background())
	if len(r.m.asked) != 0 {
		t.Errorf("asked %v", r.m.asked)
	}
}

func TestATurnSinceTheReadingMakesItDue(t *testing.T) {
	r := newRig(t, "a")
	r.seed(t, "a", now-10, now+3600)
	prev := db.Now
	db.Now = func() int64 { return now - 5 }
	t.Cleanup(func() { db.Now = prev })
	if _, err := db.AddEventFor(r.db, "x", "a", "Stop"); err != nil {
		t.Fatal(err)
	}
	r.m.give["a"] = reading("a", 12, 10, now+3600)
	r.p.Tick(context.Background())
	if len(r.m.asked) != 1 {
		t.Errorf("asked %v", r.m.asked)
	}
}

func TestOldestReadingFirstAndOneSuccessPerTick(t *testing.T) {
	r := newRig(t, "a", "b")
	r.seed(t, "a", now-1000, now+3600)
	r.seed(t, "b", now-2000, now+3600)
	r.m.give["a"], r.m.give["b"] = reading("a", 1, 1, now+3600), reading("b", 1, 1, now+3600)
	r.p.Tick(context.Background())
	if len(r.m.asked) != 1 || r.m.asked[0] != "b" {
		t.Errorf("asked %v, want only the oldest, b", r.m.asked)
	}
}

func TestAFailingAccountBacksOffAndDoesNotTakeTheTick(t *testing.T) {
	r := newRig(t, "a", "b")
	r.seed(t, "a", now-5000, now+3600) // older: asked first, fails
	r.seed(t, "b", now-1000, now+3600)
	r.m.give["b"] = reading("b", 2, 2, now+3600)
	r.p.Tick(context.Background())
	if len(r.m.asked) != 2 || r.m.asked[1] != "b" {
		t.Fatalf("asked %v", r.m.asked)
	}
	if c, _ := db.Cursor(r.db, "usage-poll:a"); c != now+states.UsagePollS {
		t.Errorf("first failure backs off %d", c-now)
	}
	// Second failure doubles; the streak caps.
	r.p.backoff("a", now, "")
	if c, _ := db.Cursor(r.db, "usage-poll:a"); c != now+2*states.UsagePollS {
		t.Errorf("second failure backs off %d", c-now)
	}
	for i := 0; i < 10; i++ {
		r.p.backoff("a", now, "")
	}
	if c, _ := db.Cursor(r.db, "usage-poll:a"); c != now+states.UsageFailBackoffCapS {
		t.Errorf("cap: %d", c-now)
	}
	r.m.asked = nil
	r.p.Tick(context.Background())
	for _, a := range r.m.asked {
		if a == "a" {
			t.Error("a was asked inside its backoff")
		}
	}
}

// An account read from its CLI's own files has none before its first turn: that is no failure, so it spends no recovery turn and is not
// backed off, and the first tick after the turn writes its figures records them.
func TestALocalAccountWithNoTurnYetIsNotBackedOffAndIsReadOnTheNextTick(t *testing.T) {
	r := newRig(t, "a")
	r.m.local = map[string]bool{"a": true}
	r.recOK = true
	r.b.SetFails("a", 2) // counted by a daemon that took the empty read for a failure
	for range 3 {
		r.p.Tick(context.Background())
	}
	if len(r.m.asked) != 3 || len(r.rec) != 0 || r.b.Fails("a") != 0 {
		t.Fatalf("asked %v, recovered %v, fails %d", r.m.asked, r.rec, r.b.Fails("a"))
	}
	if c, _ := db.Cursor(r.db, "usage-poll:a"); c > now {
		t.Fatalf("backed off to %d", c-now)
	}
	r.m.give["a"] = reading("a", 3, 0, now+3600)
	r.p.Tick(context.Background())
	if st := r.b.Env.Read("a"); st.Short.Pct == nil || *st.Short.Pct != 3 {
		t.Errorf("recorded %+v", st.Short)
	}
}

func TestADeadTokenIsRecoveredAndTakesTheTick(t *testing.T) {
	r := newRig(t, "a", "b")
	r.recOK = true
	r.p.Tick(context.Background())
	if len(r.rec) != 1 || len(r.m.asked) != 1 {
		t.Errorf("recovered %v, asked %v", r.rec, r.m.asked)
	}
}

func TestAnEndedWindowEarnsOneRealTurnPerReset(t *testing.T) {
	r := newRig(t, "a")
	r.seed(t, "a", now-100, now-10) // 5h window ended 10 s ago
	r.recOK = true
	r.m.give["a"] = reading("a", 0, 10, now+18000)
	r.p.Tick(context.Background())
	if len(r.rec) != 1 {
		t.Fatalf("recovered %v", r.rec)
	}
	if v, _, _ := db.Meta(r.db, "reset-ping:a:5h"); v != "99990" {
		t.Errorf("reset-ping = %q", v)
	}
	db.ClearCursor(r.db, "usage-poll:a")
	r.p.Tick(context.Background())
	if len(r.rec) != 1 {
		t.Errorf("a second turn for the same reset: %v", r.rec)
	}
}

func TestAWindowStillReportedExhaustedHasNotEnded(t *testing.T) {
	r := newRig(t, "a")
	r.seed(t, "a", now-100, now-10)
	st := r.b.Env.Read("a")
	if _, _, ok := EndedWindow(st, reading("a", 100, 10, now+60), now); ok {
		t.Error("exhausted and not reset must not be called ended")
	}
	if _, _, ok := EndedWindow(st, reading("a", 100, 10, 0), now); ok {
		t.Error("exhausted with no reset must not be called ended")
	}
	if l, _, ok := EndedWindow(st, reading("a", 3, 10, now+60), now); !ok || l != "5h" {
		t.Errorf("ended = %q %v", l, ok)
	}
}

func TestNotLoggedInIsLeftForTheLoginCheck(t *testing.T) {
	r := newRig(t, "a")
	r.b.Login = func(string) bool { return false }
	r.p.Tick(context.Background())
	if len(r.m.asked)+len(r.rec) != 0 {
		t.Error("asked a logged-out account")
	}
	if c, _ := db.Cursor(r.db, "usage-poll:a"); c != now+states.LoginCheckCooldownS {
		t.Errorf("cursor %d", c)
	}
}

func askedNow(t *testing.T, r *rig, acct string) bool {
	t.Helper()
	_, ok, err := db.Meta(r.db, readAskKey(acct))
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

func TestAnAskedAccountIsReadFirstPastItsCadenceAndBackoff(t *testing.T) {
	r := newRig(t, "a", "b")
	r.seed(t, "a", now-10, now+3600) // fresh, nothing due
	r.seed(t, "b", now-2000, now+3600)
	_ = db.SetCursor(r.db, "usage-poll:a", now+states.UsageFailBackoffCapS)
	r.m.give["a"], r.m.give["b"] = reading("a", 40, 1, now+3600), reading("b", 1, 1, now+3600)
	if err := AskRead(r.db, "a", now-1); err != nil {
		t.Fatal(err)
	}
	r.p.Tick(context.Background())
	if len(r.m.asked) != 1 || r.m.asked[0] != "a" {
		t.Fatalf("asked %v, want only the asked a", r.m.asked)
	}
	if st := r.b.Env.Read("a"); st.Short.Pct == nil || *st.Short.Pct != 40 {
		t.Errorf("recorded %+v", st.Short)
	}
	if askedNow(t, r, "a") {
		t.Error("the ask outlived its read")
	}
	r.m.asked = nil
	r.p.Tick(context.Background())
	if len(r.m.asked) != 1 || r.m.asked[0] != "b" {
		t.Errorf("next tick asked %v, want the polled b", r.m.asked)
	}
}

func TestAskingTwiceBeforeTheReadIsOneRead(t *testing.T) {
	r := newRig(t, "a")
	r.seed(t, "a", now-10, now+3600)
	r.m.give["a"] = reading("a", 5, 1, now+3600)
	_ = AskRead(r.db, "a", now-2)
	_ = AskRead(r.db, "a", now) // during the read: the same ask
	r.p.Tick(context.Background())
	r.p.Tick(context.Background())
	if len(r.m.asked) != 1 {
		t.Errorf("asked %v, want one read", r.m.asked)
	}
}

func TestAnAskedReadOfABackedOffAccountSpendsNoTurn(t *testing.T) {
	r := newRig(t, "a")
	r.seed(t, "a", now-10, now+3600)
	_ = db.SetCursor(r.db, "usage-poll:a", now+states.UsagePollS)
	_ = AskRead(r.db, "a", now)
	r.p.Tick(context.Background())
	if len(r.m.asked) != 1 || len(r.rec) != 0 {
		t.Fatalf("asked %v, recovered %v: a backed-off account was read once and spent no turn", r.m.asked, r.rec)
	}
	if askedNow(t, r, "a") {
		t.Error("the failed read left the ask")
	}
}

func TestAnAskedReadCutShortByAStopKeepsTheAsk(t *testing.T) {
	r := newRig(t, "a")
	r.seed(t, "a", now-10, now+3600)
	_ = AskRead(r.db, "a", now)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r.p.pollAccount(ctx, "a", now)
	if !askedNow(t, r, "a") {
		t.Error("a read cut short by a stop dropped the ask")
	}
}

func TestAFailedAskedReadIsBackedOffAndAnswered(t *testing.T) {
	r := newRig(t, "a")
	r.seed(t, "a", now-10, now+3600)
	_ = AskRead(r.db, "a", now)
	r.p.Tick(context.Background())
	if len(r.m.asked) != 1 || len(r.rec) != 1 {
		t.Fatalf("asked %v, recovered %v", r.m.asked, r.rec)
	}
	if c, _ := db.Cursor(r.db, "usage-poll:a"); c != now+states.UsagePollS {
		t.Errorf("backoff %d", c-now)
	}
	if askedNow(t, r, "a") {
		t.Error("a failed read left the ask")
	}
}

// An ask for an account not logged in here is not read here and is kept, for the runner that reads it (AskedAt).
func TestAnAskedAccountNotLoggedInHereIsNotReadAndTheAskIsKept(t *testing.T) {
	r := newRig(t, "a")
	r.b.Login = func(string) bool { return false }
	_ = AskRead(r.db, "a", now)
	r.p.Tick(context.Background())
	if len(r.m.asked) != 0 || !askedNow(t, r, "a") {
		t.Errorf("asked %v, ask kept %v", r.m.asked, askedNow(t, r, "a"))
	}
}

type heldReader struct {
	in, out chan struct{}
}

func (heldReader) Local(string) bool { return false }

func (h heldReader) Read(context.Context, string) (*usage.Reading, bool) {
	h.in <- struct{}{}
	<-h.out
	return nil, false
}

// A read runs beside the loop: Start returns while it is in flight, and no second one starts until it ends.
func TestStartReturnsAtOnceAndRunsOneReadAtATime(t *testing.T) {
	r := newRig(t, "a")
	h := heldReader{in: make(chan struct{}), out: make(chan struct{})}
	r.p.Meter = h
	r.b.Recoverer = func(string) (bool, string) { return false, "" }
	AskRead(r.db, "a", now)
	if !r.p.Start(context.Background()) {
		t.Fatal("not started")
	}
	<-h.in
	if r.p.Start(context.Background()) {
		t.Fatal("a second read started while one runs")
	}
	close(h.out)
	r.p.Wait()
	AskRead(r.db, "a", now)
	if !r.p.Start(context.Background()) {
		t.Fatal("not started again after the read ended")
	}
	<-h.in
	r.p.Wait()
}

func withFable(r *usage.Reading, pct int, reset int64) *usage.Reading {
	r.Models = []usage.ModelWindow{{Name: "Fable", ReadingWindow: usage.ReadingWindow{Minutes: 10080, Pct: pc(pct), Reset: reset}}}
	return r
}

// The status file keeps each model's window, and an agent of that model meets it as its week when it is fuller; another model does not.
func TestAModelsWindowIsTheWeekOfAnAgentOfThatModel(t *testing.T) {
	r := newRig(t, "a")
	r.m.give["a"] = withFable(reading("a", 35, 39, now+3600), 100, now+9000)
	r.p.Tick(context.Background())
	if st := r.b.Env.Read("a").ForModel("claude-fable-5-2"); st.LongTrusted() == nil || *st.LongTrusted() != 100 ||
		st.Long.Reset != now+9000 || st.Long.Label() != "Fable 7d" {
		t.Errorf("fable agent's week %+v", st.Long)
	}
	if st := r.b.Env.Read("a").ForModel("opus"); *st.LongTrusted() != 39 {
		t.Errorf("opus agent's week %+v", st.Long)
	}
	// A reading that names no model windows leaves the last ones standing.
	r.m.give["a"] = reading("a", 36, 40, now+3600)
	if err := AskRead(r.db, "a", now); err != nil {
		t.Fatal(err)
	}
	r.p.Tick(context.Background())
	if st := r.b.Env.Read("a"); *st.Short.Pct != 36 || len(st.Models) != 1 || *st.Models[0].Pct != 100 {
		t.Errorf("models after a reading with none %+v", st.Models)
	}
}

// A refusal of a model is forgotten once the account's window for its family has rolled over since, and only then.
func TestARefusalLiftsOnceTheModelsWindowRollsOver(t *testing.T) {
	r := newRig(t, "a")
	week := int64(10080 * 60)
	if err := db.RefuseModel(r.db, "a", "fable", now-100); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		pct   int
		reset int64
		kept  bool
	}{
		{"the window it was refused in", 100, now - 100 + week - 10, true},
		{"a new window still full", 100, now - 50 + week, true},
		{"a new window with room", 0, now - 50 + week, false},
	} {
		r.m.give["a"] = withFable(reading("a", 35, 39, now+3600), c.pct, c.reset)
		if err := AskRead(r.db, "a", now); err != nil {
			t.Fatal(err)
		}
		r.p.Tick(context.Background())
		if refused, _ := db.RefusedBy(r.db, "fable"); refused["a"] != c.kept {
			t.Errorf("%s: refused %v, want %v", c.name, refused["a"], c.kept)
		}
	}
}
