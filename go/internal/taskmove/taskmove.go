// Package taskmove runs a person's device move as one recorded action.
package taskmove

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"sync"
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
}

// Plan is the validated move; its claim is checked again in the final transaction.
type Plan struct {
	Move          taskwrites.DeviceMove
	Agent         string
	SourceOffline bool
	Waiting       bool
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
	DB    *sql.DB
	Ports Ports
	Now   func() time.Time
	Go    func(func())
	mu    sync.Mutex
	steps sync.WaitGroup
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
	if row, found, err := actions.ByRequest(m.DB, actions.KindTaskMove, in.RequestID); err != nil || found {
		if found && (row.Subject != "t"+strconv.FormatInt(in.Task, 10) || row.Facts["person"] != in.Person) {
			return actions.Row{}, rpc.Refused("the request id belongs to another task move", "state", "")
		}
		return row, err
	}
	plan, err := m.Ports.Prepare(in)
	if err != nil {
		return actions.Row{}, err
	}
	if plan.Move.Task != in.Task || plan.Move.Person != in.Person || plan.Move.From != in.From {
		return actions.Row{}, errors.New("the prepared task move does not match the request")
	}
	row, created, err := actions.Begin(m.DB, actions.KindTaskMove, "t"+strconv.FormatInt(in.Task, 10), in.RequestID, "wait",
		map[string]any{"from": in.From, "to": plan.Move.To, "claim": plan.Move.Claim, "person": in.Person}, m.now())
	if errors.Is(err, actions.ErrRunning) {
		return row, rpc.Refused("the task is moving already", "state", "")
	}
	if err != nil || !created {
		return row, err
	}
	run := func() { m.run(row.ID, plan) }
	if m.Go != nil {
		m.Go(run)
	} else {
		m.steps.Add(1)
		go func() { defer m.steps.Done(); run() }()
	}
	return row, nil
}

func (m *Mover) run(id int64, plan Plan) {
	fail := func(err error) { _, _ = actions.End(m.DB, id, actions.Failed, err.Error(), m.now()) }
	if err := actions.Stage(m.DB, id, "draining", m.now()); err != nil {
		fail(err)
		return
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
	if err != nil {
		fail(err)
		return
	}
	plan.Move.Note = note
	if err = m.Ports.CheckTarget(plan); err != nil {
		fail(err)
		return
	}
	plan.Move.At = m.now()
	tx, err := m.DB.BeginTx(context.Background(), nil)
	if err != nil {
		fail(err)
		return
	}
	defer func() { _ = tx.Rollback() }()
	var out taskwrites.DeviceMoved
	if plan.Waiting {
		out, err = taskwrites.CommitWaitingDeviceMove(tx, m.Ports.Teller(), plan.Move)
	} else {
		out, err = taskwrites.CommitDeviceMove(tx, m.Ports.Teller(), nodes.DropTaskSession, plan.Move)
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
	if err != nil {
		_ = tx.Rollback()
		fail(err)
		return
	}
	m.Ports.Committed(plan)
	if release != nil {
		release()
		release = nil
	}
	m.Ports.Finished(plan, out)
}

// Wait lets the daemon wait for its in-flight actions before closing the database.
func (m *Mover) Wait() { m.steps.Wait() }
