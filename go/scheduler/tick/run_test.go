package tick

import (
	"errors"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/storetest"
)

func openDB(t *testing.T) db.Q {
	t.Helper()
	d, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func TestCyclesAndRing(t *testing.T) {
	edges := map[int64][]int64{1: {2}, 2: {3}, 3: {1}, 4: {1}, 5: {5}, 6: {}}
	got := cycles(edges)
	want := [][]int64{{1, 2, 3}, {5}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cycles %v, want %v", got, want)
	}
	if r := ring(edges, []int64{1, 2, 3}); !reflect.DeepEqual(r, []int64{1, 2, 3}) {
		t.Errorf("ring %v", r)
	}
	if got := cycles(map[int64][]int64{1: {2}, 2: {}}); len(got) != 0 {
		t.Errorf("a chain is no cycle: %v", got)
	}
}

func TestGuardCatchesEveryPanic(t *testing.T) {
	boom := errors.New("boom")
	for name, f := range map[string]func(){
		"check": func() { check(boom) },
		"error": func() { panic(boom) },
		"other": func() { panic("odd") },
		//lint:ignore SA5000 the panic is the case under test
		"nilmap": func() { var m map[string]int; m["a"] = 1 },
	} {
		if err := guard(f); err == nil {
			t.Errorf("%s: panic escaped as success", name)
		}
	}
	if err := guard(func() {}); err != nil {
		t.Error(err)
	}
}

type fakeHost struct {
	Host
	agents []string
}

func (h fakeHost) Agents() []string   { return h.agents }
func (h fakeHost) Accounts() []string { return nil }

type fakeReconciler struct {
	stalled []string
	kinds   []string
}

func (fakeReconciler) Sweep(db.Q, *[]string)        {}
func (fakeReconciler) ExpireHandoffs(db.Q) []string { return nil }
func (r *fakeReconciler) StallAgent(_ db.Q, agent string, _ *[]string, err error, kind string) {
	r.stalled = append(r.stalled, agent+": "+err.Error())
	r.kinds = append(r.kinds, kind)
}

type fakeDelivery struct{ Delivery }

type fakeHandoff struct{ Handoff }

// SettleOwedClear panics for "bad": a port that fails by panicking, which the per-agent guard must turn into that agent's stall.
func (fakeHandoff) RunPendingMove(db.Q, string) bool { return false }

func (fakeHandoff) SettleEnding(db.Q, string) {}

func (fakeHandoff) SettleOwedClear(_ db.Q, agent string) bool {
	if agent == "bad" {
		panic(errors.New("config unreadable"))
	}
	return true // settled: the turn ends here for everyone else
}

type fakeObserve struct{ Observe }

func (fakeObserve) PruneUsageSamples(db.Q) error { return nil }
func (fakeObserve) PruneTokens(db.Q) error       { return nil }
func (fakeObserve) RefreshDollarPace(db.Q) error { return nil }
func (fakeObserve) RefreshFactors(db.Q) error    { return nil }

func newTick(t *testing.T, agents ...string) (*Tick, *fakeReconciler, *[]string) {
	q := openDB(t)
	rec := &fakeReconciler{}
	var logs []string
	tk := &Tick{Q: q, Log: func(s string) { logs = append(logs, s) }, Now: func() int64 { return 1000 },
		Host: fakeHost{agents: agents}, Reconcile: rec, Delivery: fakeDelivery{}, Handoff: fakeHandoff{}, Observe: fakeObserve{},
		Sweeps: quietSweeps()}
	return tk, rec, &logs
}

// quietSweeps is a tick's sweeps that do nothing.
func quietSweeps() Sweeps {
	return Sweeps{CollectSnapshot: func(db.Q) error { return nil }, PollUsage: func(db.Q) error { return nil },
		BlockedSweep: func(db.Q, int64) {}}
}

func TestRunStallsOnlyTheAgentWhosePortFailed(t *testing.T) {
	tk, rec, _ := newTick(t, "bad", "good")
	for _, a := range []string{"bad", "good"} {
		if err := sessiontest.Set(tk.Q, a, states.Idle, 0, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tk.Run(); err != nil {
		t.Fatal(err)
	}
	if len(rec.stalled) != 1 || !strings.HasPrefix(rec.stalled[0], "bad: config unreadable") || rec.kinds[0] != "error" {
		t.Fatalf("stalled %v kinds %v", rec.stalled, rec.kinds)
	}
}

func TestSuperviseLeavesStalledAndUnevaluatedAlone(t *testing.T) {
	tk, rec, _ := newTick(t, "s", "x")
	for a, st := range map[string]string{"s": states.Stalled} {
		if err := sessiontest.Set(tk.Q, a, st, 0, ""); err != nil {
			t.Fatal(err)
		}
	}
	var actions []string
	// Every other port is nil: touching one would panic. Stalled is only a human's to clear, so nothing is asked.
	tk.Supervise("s", 1000, &actions)
	if len(actions) != 0 || len(rec.stalled) != 0 {
		t.Fatalf("%v %v", actions, rec.stalled)
	}
}

func TestQueuedOrIdle(t *testing.T) {
	q := openDB(t)
	if got, err := QueuedOrIdle(q, "a", "woke", nil); err != nil || got != states.Idle {
		t.Fatalf("%q %v", got, err)
	}
	row, _ := db.GetAgentState(q, "a")
	if row.State != states.Idle || !strings.Contains(row.Detail.String, "no requests waiting") {
		t.Errorf("%+v", row)
	}
}

// An open session is never waiting to start: a wake_at reached while it runs leaves it idle, whatever is queued for it.
func TestQueuedOrIdleWithASessionOpen(t *testing.T) {
	q := openDB(t)
	if err := sessionstate.Terminal(q, "a", "%1", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddRequest(q, db.NewRequest{Requester: "b", Target: "a", Body: "look"}); err != nil {
		t.Fatal(err)
	}
	row, err := db.GetAgentState(q, "a")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := QueuedOrIdle(q, "a", "wake_at reached", row); err != nil || got != states.Idle {
		t.Fatalf("%q %v", got, err)
	}
}

func TestStuckWaitsEmpty(t *testing.T) {
	q := openDB(t)
	got, err := StuckWaits(q)
	if err != nil || len(got) != 0 {
		t.Fatalf("%v %v", got, err)
	}
}

type fakeSettings struct{ parts []Part }

func (f fakeSettings) FingerprintParts(string) ([]Part, error)                { return f.parts, nil }
func (fakeSettings) CurrentAccount(db.Q, string) string                       { return "" }
func (fakeSettings) RulesNote(string, *db.AgentState) (string, string, error) { return "", "", nil }
func (fakeSettings) TellRules(string, string, string, string) error           { return nil }
func (fakeSettings) SwitchTarget(db.Q, string, []string) (map[string]string, error) {
	return nil, nil
}

func TestChangedSettings(t *testing.T) {
	a := &ApplySettings{Ports: fakeSettings{[]Part{{"model", "opus"}, {"effort", float64(3)}, {"new", "x"}}}}
	row := &db.AgentState{}
	if got, _ := a.Changed("a", row); got != nil {
		t.Errorf("a launch that recorded no parts is not restarted: %v", got)
	}
	row.LaunchParts.String = `{"model": "sonnet", "effort": 3}`
	row.LaunchParts.Valid = true
	got, err := a.Changed("a", row)
	if err != nil || !reflect.DeepEqual(got, []string{"model"}) {
		t.Errorf("%v %v: only a setting the launch recorded and that differs counts", got, err)
	}
}

func TestDevModeCheckFailsOnRejection(t *testing.T) {
	exe, err := exec.LookPath("false")
	if err != nil {
		t.Skip("no false on PATH")
	}
	d := &DevMode{Exe: exe}
	// The default check runs `Exe --version`; false exits 1 at once, which is a failed start.
	if err := d.check(); err == nil {
		t.Error("a binary that rejects --version passed the start check")
	}
}
