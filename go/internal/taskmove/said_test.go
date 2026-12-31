package taskmove

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

type drainedPorts struct {
	testPorts
	drain func(Plan, func() error) (func(), error)
}

func (p *drainedPorts) Drain(plan Plan, pin func() error) (func(), error) { return p.drain(plan, pin) }

// The action keeps the person's words; the log keeps the error's own.
func TestAFailedMoveSaysWhyInAPersonsWordsAndLogsTheRest(t *testing.T) {
	drainer := Drainer{
		Hold: func(Plan) bool { return true }, Unhold: func(Plan) {}, Picking: func(string) bool { return false },
		TakeTerminal: freeTerminal,
		Alive:        func(string) bool { return true }, Idle: func(string) bool { return true },
		Close: func(string) error { return nil }, Gone: func(Plan) (bool, error) { return true, nil },
		LetGo: func(string) (bool, string) { return true, "" },
		Fence: func(string) (func(), error) { return func() {}, nil },
	}
	with := func(change func(*Drainer)) func(Plan, func() error) (func(), error) {
		d := drainer
		change(&d)
		return d.Drain
	}
	fails := func(err error) func(Plan, func() error) (func(), error) {
		return func(Plan, func() error) (func(), error) { return func() {}, err }
	}
	for name, c := range map[string]struct {
		drain     func(Plan, func() error) (func(), error)
		said, log string
	}{
		"a stray session": {with(func(d *Drainer) { d.Gone = func(Plan) (bool, error) { return false, nil } }), SaidNotEnded, "outside its terminal"},
		"let go failed": {with(func(d *Drainer) { d.LetGo = func(string) (bool, string) { return false, "a1: pane 7 stays" } }),
			SaidNotEnded, "a1: pane 7 stays"},
		"a close refused": {with(func(d *Drainer) {
			d.Close = func(string) error { return failure(SaidWorking, errors.New("a1 is mid-turn")) }
		}),
			SaidWorking, "a1 is mid-turn"},
		"a write under way": {with(func(d *Drainer) {
			d.Fence = func(string) (func(), error) { return nil, errors.New("a1 is still writing") }
		}), SaidWorking, "a1 is still writing"},
		"a starting agent": {with(func(d *Drainer) {
			d.TakeTerminal = func(string) (func(), bool) { return nil, false }
			d.Stopped = func() bool { return true }
		}), "it is still starting", "the agent is starting"},
		"a sentence":       {fails(rpc.Refused("The task moved already.", "state", "")), "the task moved already", "The task moved"},
		"a device's name":  {fails(rpc.Refused("Mac mini is offline", "device", "")), "Mac mini is offline", "Mac mini"},
		"any other error":  {fails(fmt.Errorf("git fetch: exit 128")), saidUnknown, "exit 128"},
		"a wrapped reason": {fails(fmt.Errorf("wrapped: %w", ErrStray)), SaidNotEnded, "wrapped: "},
	} {
		t.Run(name, func(t *testing.T) {
			q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.db"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { q.Close() })
			seedAgent(t, q)
			if _, err = q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', 'a1', 'p1', 1, 'old')"); err != nil {
				t.Fatal(err)
			}
			if err := db.SetCurrentTask(q, "a1", 1, taskCurrent); err != nil {
				t.Fatal(err)
			}
			var logged []string
			m := &Mover{DB: q, Ports: &drainedPorts{drain: c.drain}, Log: func(format string, args ...any) {
				logged = append(logged, fmt.Sprintf(format, args...))
			}}
			row, err := m.Start(Request{Task: 1, Person: "p1", From: "old", To: "new", RequestID: "one"})
			if err != nil {
				t.Fatal(err)
			}
			m.Wait()
			row, err = actions.Get(q, row.ID)
			if err != nil || row.State != actions.Failed || row.Said != c.said {
				t.Fatalf("action: %+v %v, want %q", row, err, c.said)
			}
			want := fmt.Sprintf("action %d: ", row.ID)
			if len(logged) != 1 || !strings.Contains(logged[0], want) || !strings.Contains(logged[0], c.log) {
				t.Fatalf("log: %q", logged)
			}
		})
	}
}

// A refusal whose words are a menu's label, or quote a device's build, keeps them for the caller and not for the action.
func TestATargetsRefusalIsReworded(t *testing.T) {
	policy := Policy{
		ShareOf: func(string) (nodes.Share, error) { return nodes.Share{Mode: config.ShareTeam, Person: "p1"}, nil },
		Takes:   func(string) hold.Reason { return hold.Reason{} },
		RunWhy:  func(string, string, string) (string, error) { return "Not logged in", nil },
	}
	plan := Plan{Waiting: true, Move: taskwrites.DeviceMove{Person: "p1", To: "new"}}
	check := func(refusal, want string) {
		t.Helper()
		err := policy.CheckTarget(plan)
		var refused *rpc.Error
		if !errors.As(err, &refused) || refused.Message != refusal || said(err) != want {
			t.Fatalf("%v: said %q, want %q", err, said(err), want)
		}
	}
	check("Not logged in", "not logged in")
	old := hold.Reason{Kind: hold.DeviceUnfit, Name: "Mac mini", Version: hold.VersionOlder, Cause: "it refused the build: exit 1"}
	policy.Takes = func(string) hold.Reason { return old }
	check("Mac mini refused the build: exit 1", "Mac mini needs a Handline update")
}
