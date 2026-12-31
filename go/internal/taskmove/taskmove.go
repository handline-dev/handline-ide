// Package taskmove runs a person's device move as one recorded action.
package taskmove

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// Request names what the person saw and where they want the task to run.
type Request struct {
	Task                                    int64
	Person, From, To, CallerNode, RequestID string
	Agent                                   string // the agent whose device is picked (agent.device.move): Task is read from it
	Again                                   bool   // planned again once the turn waited out is over: From is not compared
}

// Plan is the validated move; its claim is checked again in the final transaction.
type Plan struct {
	Move          taskwrites.DeviceMove
	Agent         string
	SourceOffline bool
	Waiting       bool
	Settled       bool                // nothing is closed or moved: only Apply records the choice
	LongWait      bool                // the turn under way is waited out however long it takes
	Apply         func(*sql.Tx) error // what the move records besides the task's device, in its transaction
}

// kind is the action a plan is recorded as, and what it is about: its task's move, or without one its agent's.
func (p Plan) kind() (string, string) {
	if p.Move.Task == 0 {
		return actions.KindAgentDeviceMove, p.Agent
	}
	return actions.KindTaskMove, "t" + strconv.FormatInt(p.Move.Task, 10)
}

// Ports validate a move, drain and fence the old session, and read the exact remote SHA.
type Ports interface {
	Prepare(Request) (Plan, error)
	Drain(Plan, func() error) (release func(), err error)
	Pin(Plan) (note, edits string, err error)
	CheckTarget(Plan) error
	Teller() taskwrites.Teller
	Committed(Plan)
	Aborted(Plan, error)
	Finished(Plan, taskwrites.DeviceMoved)
}

// Mover records each action once and keeps its work alive until Wait.
type Mover struct {
	DB      *sql.DB
	Ports   Ports
	Now     func() time.Time
	Go      func(func())
	Log     func(string, ...any) // takes the words of a failure that its person is not shown
	mu      sync.Mutex
	steps   sync.WaitGroup
	stopped atomic.Bool
}

func (m *Mover) now() int64 {
	if m.Now != nil {
		return m.Now().Unix()
	}
	return time.Now().Unix()
}

// Start answers an existing request's action or starts one move, without repeating the drain on a resend.
func (m *Mover) Start(in Request) (actions.Row, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if in.RequestID == "" {
		return actions.Row{}, errors.New("a task move needs a request id")
	}
	if row, found, err := m.sent(in); err != nil || found {
		return row, err
	}
	plan, err := m.Ports.Prepare(in)
	if err != nil {
		var failed *taskwrites.MoveFailure
		if errors.As(err, &failed) {
			err = failed.Err // the caller is told the refusal itself
		}
		return actions.Row{}, err
	}
	if in.Agent == "" && (plan.Move.Task != in.Task || plan.Move.From != in.From) || plan.Move.Person != in.Person {
		return actions.Row{}, errors.New("the prepared task move does not match the request")
	}
	kind, subject := plan.kind()
	row, created, err := actions.Begin(m.DB, kind, subject, in.RequestID, "wait",
		map[string]any{"from": plan.Move.From, "to": plan.Move.To, "claim": plan.Move.Claim, "person": in.Person, "agent": plan.Agent}, m.now())
	if errors.Is(err, actions.ErrRunning) {
		return row, rpc.Refused("the task is moving already", "state", "")
	}
	if err != nil || !created {
		return row, err
	}
	if plan.Settled {
		m.settle(row.ID, plan)
		return actions.Get(m.DB, row.ID)
	}
	run := func() { m.run(row.ID, in, plan) }
	if m.Go != nil {
		m.Go(run)
	} else {
		m.steps.Add(1)
		go func() { defer m.steps.Done(); run() }()
	}
	return row, nil
}

// sent is the action a resend of in already began.
func (m *Mover) sent(in Request) (actions.Row, bool, error) {
	kinds := []string{actions.KindTaskMove}
	if in.Agent != "" {
		kinds = append(kinds, actions.KindAgentDeviceMove)
	}
	for _, kind := range kinds {
		row, found, err := actions.ByRequest(m.DB, kind, in.RequestID)
		if err != nil {
			return row, false, err
		}
		if !found {
			continue
		}
		same := row.Subject == "t"+strconv.FormatInt(in.Task, 10)
		if in.Agent != "" {
			same = row.Facts["agent"] == in.Agent
		}
		if !same || row.Facts["person"] != in.Person {
			return row, true, rpc.Refused("the request id belongs to another task move", "state", "")
		}
		return row, true, nil
	}
	return actions.Row{}, false, nil
}

// settle records a choice that moves nothing and ends its action at once.
func (m *Mover) settle(id int64, plan Plan) {
	if err := m.commit(id, plan, nil); err != nil {
		m.fail(id, err)
		return
	}
	m.Ports.Finished(plan, taskwrites.DeviceMoved{Holder: plan.Agent})
}

// commit writes plan and ends its action in one transaction.
func (m *Mover) commit(id int64, plan Plan, out *taskwrites.DeviceMoved) error {
	tx, err := m.DB.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	switch {
	case plan.Settled || plan.Move.Task == 0:
	case plan.Waiting:
		*out, err = taskwrites.CommitWaitingDeviceMove(tx, m.Ports.Teller(), plan.Move)
	default:
		*out, err = taskwrites.CommitDeviceMove(tx, m.Ports.Teller(), nodes.DropTaskSession, plan.Move)
	}
	if err == nil && plan.Apply != nil {
		err = plan.Apply(tx)
	}
	if err == nil {
		err = actions.Stage(tx, id, "done", m.now())
	}
	if err == nil {
		var ended bool
		ended, err = actions.End(tx, id, actions.Done, plan.Move.Note, m.now())
		if err == nil && !ended {
			err = errors.New("the task move is no longer running")
		}
	}
	if err == nil {
		err = tx.Commit()
	}
	return err
}

// ErrChanged is a drain that found the agent's task changed by the turn it waited out: the move is planned again.
var ErrChanged = failure("the task changed while it finished its turn", errors.New("the task changed while the agent finished its turn"))

// replans bounds how often one move is planned again.
const replans = 3

func (m *Mover) run(id int64, in Request, plan Plan) {
	for range replans {
		if !m.attempt(id, plan) {
			return
		}
		in.Again = true
		next, err := m.Ports.Prepare(in)
		if err != nil {
			m.fail(id, err)
			return
		}
		if next.Settled {
			m.settle(id, next)
			return
		}
		plan = next
	}
	m.fail(id, ErrChanged)
}

// fail ends action id with why in the person's words, and logs err as it was said.
func (m *Mover) fail(id int64, err error) {
	if m.Log != nil {
		m.Log("device move, action %d: %v", id, err)
	}
	_, _ = actions.End(m.DB, id, actions.Failed, said(err), m.now())
}

// attempt carries plan out, and is true when it must be planned again.
func (m *Mover) attempt(id int64, plan Plan) (again bool) {
	if err := actions.Stage(m.DB, id, "draining", m.now()); err != nil {
		m.fail(id, err)
		return false
	}
	var note string
	release, err := m.Ports.Drain(plan, func() error {
		if err := actions.Stage(m.DB, id, "reading", m.now()); err != nil {
			return err
		}
		var err error
		note, plan.Move.Edits, err = m.Ports.Pin(plan)
		return err
	})
	if release != nil {
		defer func() {
			if release != nil {
				release()
				m.Ports.Aborted(plan, err)
			}
		}()
	}
	if errors.Is(err, ErrChanged) && plan.LongWait {
		return true
	}
	if err != nil {
		m.fail(id, err)
		return false
	}
	plan.Move.Note = note
	if err = m.Ports.CheckTarget(plan); err != nil {
		m.fail(id, err)
		return false
	}
	plan.Move.At = m.now()
	var out taskwrites.DeviceMoved
	if plan.Move.Task == 0 {
		out.Holder = plan.Agent
	}
	if err = m.commit(id, plan, &out); err != nil {
		m.fail(id, err)
		return false
	}
	m.Ports.Committed(plan)
	if release != nil {
		release()
		release = nil
	}
	m.Ports.Finished(plan, out)
	return false
}

// Wait ends the waits for turns under way and lets the daemon wait for its in-flight actions before closing the database.
func (m *Mover) Wait() {
	m.stopped.Store(true)
	m.steps.Wait()
}

// Stopped is whether Wait was called.
func (m *Mover) Stopped() bool { return m != nil && m.stopped.Load() }
