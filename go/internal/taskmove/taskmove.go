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
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// Request names what the person saw and where they want the task to run.
type Request struct {
	Task                                    int64
	Person, From, To, CallerNode, RequestID string
	Agent                                   string                   // the agent whose device is picked (agent.device.move): Task is read from it
	Again                                   bool                     // planned again once the turn waited out is over: From is not compared
	Now                                     bool                     // stop the turn under way and ask for the handoff instead of waiting for the turn to end
	Interrupt                               func(agent string) error // presses Esc on a turn, as session.interrupt does, for a move told Now
}

// Plan is the validated move; its claim is checked again in the final transaction.
type Plan struct {
	Move          taskwrites.DeviceMove
	Agent         string
	SourceOffline bool
	Action        int64 // the recorded action that carries the move out
	Waiting       bool
	Starting      bool                // placed with a running session: the action goes on until the new session is up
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
	// Started is whether the new session of the agent a placed move waits for is up on its target; WillStart whether anything is yet to
	// start it (work waits for the agent).
	Started(Plan) bool
	WillStart(Plan) bool
}

// Mover records each action once and keeps its work alive until Wait.
type Mover struct {
	DB           *sql.DB
	Ports        Ports
	Now          func() time.Time
	Go           func(func())
	Log          func(string, ...any) // takes the words of a failure that its person is not shown
	mu           sync.Mutex
	steps        sync.WaitGroup
	stopped      atomic.Bool
	live         sync.Map // by action id: the call that presses Esc on the turn of a move told Now
	stoppedTurns sync.Map // actions that passed their wait after Move now, retained through a replan
	noNote       sync.Map // by action id: the agent's handoff note did not arrive in time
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
	unlock := sync.OnceFunc(m.mu.Unlock)
	defer unlock()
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
	plan.Starting = !plan.Waiting && !plan.Settled
	kind, subject := plan.kind()
	if err := m.otherMove(m.DB, plan.Agent, kind, subject); err != nil {
		return actions.Row{}, err
	}
	row, created, err := actions.Begin(m.DB, kind, subject, in.RequestID, "wait",
		map[string]any{"from": plan.Move.From, "to": plan.Move.To, "claim": plan.Move.Claim, "person": in.Person, "agent": plan.Agent}, m.now(), actions.Cancellable())
	plan.Action = row.ID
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
	if in.Now {
		if err := m.stop(m.DB, row.ID, in.Interrupt); err != nil {
			_, _ = actions.End(m.DB, row.ID, actions.Failed, err.Error(), m.now())
			return row, err
		}
		row, _ = actions.Get(m.DB, row.ID)
	}
	run := func() { m.run(row.ID, in, plan) }
	unlock() // the move takes the lock again to commit, and Go may run it before it returns
	if m.Go != nil {
		m.Go(run)
	} else {
		m.steps.Add(1)
		go func() { defer m.steps.Done(); run() }()
	}
	return row, nil
}

// otherMove is a refusal when agent is moved already by another action than kind and subject: one move an agent at a time, whichever kind,
// since a task's move and the agent's own device move would each hold it.
func (m *Mover) otherMove(q db.Q, agent, kind, subject string) error {
	if agent == "" {
		return nil
	}
	if other, err := m.runningMove(q, 0, agent); err == nil && (other.Kind != kind || other.Subject != subject) {
		return rpc.Refused("The agent is moving already.", "state", "")
	}
	return nil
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
	if err == nil && out != nil && out.Holder != "" && out.Holder != plan.Agent {
		// A takeover hands the task to a seat: one that is moving itself is not given another move.
		kind, subject := plan.kind()
		err = m.otherMove(tx, out.Holder, kind, subject)
	}
	if err == nil && plan.Apply != nil {
		err = plan.Apply(tx)
	}
	if err == nil {
		err = m.close(tx, id, plan)
	}
	if err == nil {
		err = tx.Commit()
	}
	return err
}

// close records what a committed move leaves of its action: running at starting when its new session is awaited, else done.
func (m *Mover) close(tx *sql.Tx, id int64, plan Plan) error {
	if plan.Starting {
		if err := actions.Starting(tx, id, plan.Move.Note, m.now()); err != nil {
			return err
		}
		return m.stillRunning(tx, id)
	}
	if err := actions.Stage(tx, id, "done", m.now()); err != nil {
		return err
	}
	ended, err := actions.End(tx, id, actions.Done, plan.Move.Note, m.now())
	if err == nil && !ended {
		err = errors.New("the task move is no longer running")
	}
	return err
}

// ErrChanged is a drain that found the agent's task changed by the turn it waited out: the move is planned again.
var ErrChanged = failure("the task changed while it finished its turn", errors.New("the task changed while the agent finished its turn"))

// replans bounds how often one move is planned again.
const replans = 3

func (m *Mover) run(id int64, in Request, plan Plan) {
	defer m.live.Delete(id)
	defer m.stoppedTurns.Delete(id)
	for range replans {
		if !m.attempt(id, plan) {
			return
		}
		in.Again = true
		next, err := m.Ports.Prepare(in)
		next.Action, next.Starting = plan.Action, !next.Waiting && !next.Settled
		if err != nil {
			m.fail(id, err)
			return
		}
		if nextKind, nextSubject := next.kind(); next.Agent != plan.Agent || nextKind != planKind(plan) || nextSubject != planSubject(plan) {
			if err := m.rehold(id, next); err != nil { // the turn waited out gave the task to an agent that is moving, or took a task that is
				_, _ = actions.End(m.DB, id, actions.Failed, err.Error(), m.now())
				return
			}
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

func planKind(plan Plan) string    { kind, _ := plan.kind(); return kind }
func planSubject(plan Plan) string { _, subject := plan.kind(); return subject }

// rehold makes the new holder of a replanned move the agent its action is about, unless it is moving already. It holds the lock of Start,
// so no move of that agent begins between the check and the facts that reserve it.
func (m *Mover) rehold(id int64, next Plan) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	kind, subject := next.kind()
	if err := m.otherMove(m.DB, next.Agent, kind, subject); err != nil {
		return err
	}
	if next.Move.Task != 0 {
		// Another action already moves the task the turn took: it places the task, this one must not.
		if other, found, err := actions.RunningFor(m.DB, actions.KindTaskMove, subject); err != nil {
			return err
		} else if found && other.ID != id {
			return rpc.Refused("The task is moving already.", "state", "")
		}
	}
	row, err := actions.Get(m.DB, id)
	if err != nil {
		return err
	}
	facts := row.Facts
	facts["holder"] = next.Agent // "agent" stays the one the request named, which a resend is checked against
	return actions.SetFacts(m.DB, id, facts)
}

// attempt carries plan out, and is true when it must be planned again.
func (m *Mover) attempt(id int64, plan Plan) (again bool) {
	var note string
	release, err := m.Ports.Drain(plan, func() error {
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
	if errors.Is(err, ErrCancelled) {
		return false // Cancel ended the action
	}
	if err != nil {
		m.fail(id, err)
		return false
	}
	if m.missedNote(id) {
		note += " The agent's handoff note did not arrive in time: carry on from its last commit and the task."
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
	m.mu.Lock() // a move of the seat a takeover hands the task to begins before or after this, not between its check and its commit
	err = m.commit(id, plan, &out)
	m.mu.Unlock()
	if err != nil {
		m.fail(id, err)
		return false
	}
	m.Ports.Committed(plan)
	if release != nil {
		release()
		release = nil
	}
	m.Ports.Finished(plan, out)
	if plan.Starting {
		m.awaitStart(id, plan)
	}
	return false
}

// startWait is how long a placed move waits for the new session before it ends: the task stays on its target and starts there when the
// agent is next woken.
const startWait = 10 * time.Minute

// awaitStart keeps a placed move at starting until its agent's new session is up on the target, or startWait has passed.
func (m *Mover) awaitStart(id int64, plan Plan) {
	placed := time.Now()
	deadline := placed.Add(startWait)
	for !m.Ports.Started(plan) {
		if m.Stopped() {
			_, _ = actions.End(m.DB, id, actions.Done, plan.Move.Note, m.now()) // placed already: the daemon stopping does not unplace it
			return
		}
		if time.Since(placed) >= startGrace && !m.Ports.WillStart(plan) {
			_, _ = actions.End(m.DB, id, actions.Done, plan.Move.Note, m.now()) // nothing is left that would start a session
			return
		}
		if !time.Now().Before(deadline) {
			_, _ = actions.End(m.DB, id, actions.Done, plan.Move.Note+" Its new session has not started yet; it starts there when the agent is woken.", m.now())
			return
		}
		time.Sleep(startPoll)
	}
	_, _ = actions.End(m.DB, id, actions.Done, plan.Move.Note, m.now())
}

// startGrace is how long a placed move waits for its wake to be recorded before it takes an agent with nothing to start for done.
const startGrace = 10 * time.Second

// startPoll is how often awaitStart asks.
var startPoll = time.Second

// stillRunning is an error when action id is no longer running: a Cancel or a restart ended it while the move was carried out.
func (m *Mover) stillRunning(q db.Q, id int64) error {
	row, err := actions.Get(q, id)
	if err != nil {
		return err
	}
	if row.State != actions.Running {
		return errors.New("the task move is no longer running")
	}
	return nil
}

// Wait ends the waits for turns under way and lets the daemon wait for its in-flight actions before closing the database.
func (m *Mover) Wait() {
	m.stopped.Store(true)
	m.steps.Wait()
}

// Stopped is whether Wait was called.
func (m *Mover) Stopped() bool { return m != nil && m.stopped.Load() }
