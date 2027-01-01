// Package temps gives a task that comes to an agent mid-turn on another to a seat of it (supervisor.Env.hireTemps): a row of its own named
// after the agent with a number, whose settings are the agent's as they are now, but for a model set on the seat itself (team.Roster.Read), and whose role (paths.KnowsAs),
// lessons and memory folder (paths.LearnsAs) are the agent's. A hire takes the agent's lowest idle seat, or adds one when every seat is at work, and starts it
// on a fresh conversation in a desk of its own. Once the task is over and the turn has ended the seat closes its session, gives its desk
// back and sits idle; a word sent to it then reaches the agent (paths.Reaches). The hire and the leave are events in the agent's own chat.
package temps

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
)

// The events a hire and a leave add, under the key of the agent the seat is of: lines in its chat.
const (
	HiredEvent = db.HiredEventKind
	LeftEvent  = "agent.left"
)

// Env is what hiring and letting go read and do.
type Env struct {
	DB   *sql.DB
	Home string
	// Room is why one more session like agent's, beside its own, could not start now (the machine's load, then
	// lifecycle.Launcher.RoomBeside, the usage policy's pace among them), "" when it could. It is asked before any row is written.
	Room func(agent string, task int64) (why string, full bool, busy hold.Reason)
	// NewRoom asks where a task being opened would start before it has an id.
	NewRoom func(agent, device string) (why string, full bool, busy hold.Reason)
	// Session is whether agent has a session, and whether that session is at its prompt.
	Session func(agent string) (present, idle bool)
	// AtWork is whether agent is in a turn or waits for its own subagents; nil is never.
	AtWork func(agent string) bool
	// Close ends agent's session at its prompt.
	Close func(agent string) (ok bool, why string)
	// Stop ends agent's session now, mid-turn too; nil stops none.
	Stop func(agent string) (ok bool, why string)
	// HandOff hands task tid to agent as the daemon, with note (taskwrites.HandOffAsDaemon).
	HandOff func(tid int64, agent, note string) error
	// HireHandOff moves waiting work to a helper after checking it is still eligible.
	HireHandOff func(tid int64, agent, note string) error
	Log         func(string, ...any)
	Now         func() time.Time
}

func (e *Env) now() int64 {
	if e.Now != nil {
		return e.Now().Unix()
	}
	return time.Now().Unix()
}

func (e *Env) log(f string, a ...any) {
	if e.Log != nil {
		e.Log(f, a...)
	}
}

// Hire hands task tid, waiting for agent, to a seat of agent with note, and is the seat's key; "" when a session of it could not start
// now, or the handoff failed (then no seat is at work for it).
func (e *Env) Hire(agent string, tid int64, note string) string {
	origin, err := paths.AgentKeyIn(e.DB, agent)
	if err != nil || origin == "" {
		return ""
	}
	if _, person, err := paths.PersonSeat(e.DB, origin); err != nil || person != "" { // a person's seat takes its person's work one at a time
		return ""
	}
	if origin, err = paths.KnowsAs(e.DB, origin); err != nil { // a temp's task goes to a seat of its agent
		return ""
	}
	if why, _, _ := e.Room(origin, tid); why != "" {
		return ""
	}
	seat, err := e.seatFor(origin)
	if err == nil {
		err = team.SetHiredFor(e.DB, seat, tid)
	}
	if err == nil {
		err = e.HireHandOff(tid, seat, note)
		if err != nil {
			if err := team.ClearHire(e.DB, seat, tid); err != nil {
				e.log("  %s: still marked at work: %v", seat, err)
			}
		}
	}
	if err != nil {
		e.log("  %s: T%d went to no seat: %v", addr.Ref(origin), tid, err)
		return ""
	}
	if _, err := db.AddEvent(e.DB, origin, HiredEvent, db.KV{K: "seat", V: seat}, db.KV{K: "task_id", V: tid}); err != nil {
		e.log("  %s: its hire is not recorded: %v", seat, err)
	}
	e.log("  %s: T%d went to its seat %s", addr.Ref(origin), tid, seat)
	return seat
}

// seatFor is origin's lowest idle seat with no session, made fresh (no conversation to resume, no handoff), or a new one.
func (e *Env) seatFor(origin string) (string, error) {
	seats, err := team.TempsOf(e.DB, origin)
	if err != nil {
		return "", err
	}
	for _, s := range seats {
		if at, err := team.HiredFor(e.DB, s); err != nil {
			return "", err
		} else if at != 0 {
			continue
		}
		if present, _ := e.Session(s); present {
			continue
		}
		return s, e.fresh(s)
	}
	return team.NewSeat(e.DB, origin, e.now())
}

// fresh has seat's next session start a new conversation with nothing carried from its last task, on its agent's tool and model.
func (e *Env) fresh(seat string) error {
	if err := sessionstate.ForgetConversation(e.DB, seat); err != nil {
		return err
	}
	if err := db.ClearHandoff(e.DB, seat); err != nil {
		return err
	}
	if err := e.followAgent(seat); err != nil {
		return err
	}
	if err := os.Remove(paths.HandoffNoteFile(e.Home, seat)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// followAgent has seat run its agent's tool and model again. One that held its own forgets its last account, which may be of a tool it no
// longer runs: its next start is then no move between tools.
func (e *Env) followAgent(seat string) error {
	tx, err := e.DB.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	had, err := team.ClearToolOwn(tx, seat)
	if err != nil || !had {
		return err
	}
	if err := db.SetAccount(tx, seat, "", "assumed"); err != nil {
		return err
	}
	return tx.Commit()
}

// Waiting is whether agent has a seat at work with no session whose work has not reached it yet: one hired that has not started, or could
// not. Another is not hired for it meanwhile, since a start not under way counts against no limit yet. A seat whose session took its task
// and ended (it waits on someone, its turn over) is not starting, so it holds no hire back.
func (e *Env) Waiting(agent string) bool {
	origin, err := paths.AgentKeyIn(e.DB, agent)
	if err != nil {
		return true
	}
	seats, err := team.TempsOf(e.DB, origin)
	if err != nil {
		return true
	}
	for _, s := range seats {
		at, err := team.HiredFor(e.DB, s)
		if err != nil {
			return true
		}
		if present, _ := e.Session(s); at == 0 || present {
			continue
		}
		if starting, err := e.starting(s); err != nil || starting {
			return true
		}
	}
	return false
}

// starting is whether work queued to seat (its hand-off, or anything sent to it since) is not yet taken by a session of it, so its
// session is about to start. A landed hand-off whose task it still holds is not.
func (e *Env) starting(seat string) (bool, error) {
	state, err := db.GetAgentState(e.DB, seat)
	if err != nil {
		return false, err
	}
	if state != nil && state.State == states.Stalled {
		return false, nil
	}
	var yes bool
	err = e.DB.QueryRowContext(context.Background(), "SELECT EXISTS(SELECT 1 FROM requests WHERE target = ? AND state = 'queued' AND kind = 'task' AND landed_at IS NULL)", seat).Scan(&yes)
	return yes, err
}

// Placement is where a new task for agent can go now: Auto, agent is no seat itself; Seated, a seat of agent at work holds an open task
// (then the agent only coordinates); Room, one more seat could start (Env.Room), else NoRoom says why not.
func (e *Env) Placement(agent string) team.Placement {
	return e.PlacementFor(agent, 0)
}

// PlacementFor reads room for the task a helper would take.
func (e *Env) PlacementFor(agent string, task int64) team.Placement {
	return e.placement(agent, func(origin string) (string, bool, hold.Reason) { return e.Room(origin, task) })
}

// PlacementForNew reads room for a task being opened.
func (e *Env) PlacementForNew(agent, device string) team.Placement {
	return e.placement(agent, func(origin string) (string, bool, hold.Reason) {
		if e.NewRoom == nil {
			return e.Room(origin, 0)
		}
		return e.NewRoom(origin, device)
	})
}

func (e *Env) placement(agent string, room func(string) (string, bool, hold.Reason)) team.Placement {
	var p team.Placement
	origin, err := paths.AgentKeyIn(e.DB, agent)
	if err != nil || origin == "" {
		return p
	}
	if from, err := paths.SeatOf(e.DB, origin); err != nil || from != "" {
		return p
	}
	p.NoRoom, p.Full, p.Busy = room(origin)
	p.Auto, p.Room = true, p.NoRoom == ""
	seats, err := team.TempsOf(e.DB, origin)
	if err != nil {
		return p
	}
	for _, s := range seats {
		if at, err := team.HiredFor(e.DB, s); err != nil || at == 0 {
			continue
		}
		if held, err := team.Holds(e.DB, s); err == nil && held {
			p.Seated = true
			break
		}
	}
	return p
}

// Sweep lets each seat at work go whose task is over: one that holds no open task and is not mid-turn. A session at its prompt is closed
// first; the seat leaves on a later sweep, once the session is gone.
func (e *Env) Sweep() error {
	if err := e.stopRemoved(); err != nil {
		return err
	}
	seats, err := team.Temps(e.DB)
	if err != nil {
		return err
	}
	for seat, origin := range seats {
		at, err := team.HiredFor(e.DB, seat)
		if err != nil {
			return err
		}
		if at != 0 {
			if present, _ := e.Session(seat); !present {
				if err := e.retireClosedSays(seat, at); err != nil {
					return err
				}
			}
		}
		held, err := team.Holds(e.DB, seat)
		if err != nil {
			return err
		}
		if held && at == 0 { // a task that came back to an idle seat (reopened) goes to its agent
			e.giveIdle(seat, origin)
		}
		if held && at != 0 {
			if present, _ := e.Session(seat); !present {
				e.handBack(seat, origin)
			}
			continue
		}
		if present, idle := e.Session(seat); present {
			if idle && !held {
				if ok, why := e.Close(seat); !ok {
					e.log("  %s: its task is over but its session did not close: %s", seat, why)
				}
			}
			continue
		}
		if at != 0 {
			if err := e.leave(seat, origin, at); err != nil {
				e.log("  %s: did not leave: %v", seat, err)
			}
		}
	}
	return nil
}

// retireClosedSays releases a seat whose finished work has only messages left.
func (e *Env) retireClosedSays(seat string, tid int64) error {
	tx, err := e.DB.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	task, err := db.GetTask(tx, tid)
	if err != nil || task == nil || (!task.Ended() && (task.Owner == seat || task.Acting == seat)) {
		return err
	}
	tasks, err := db.OpenTasks(tx)
	if err != nil {
		return err
	}
	for _, open := range tasks {
		if open.Owner == seat {
			return nil
		}
	}
	open, err := db.OpenTasksOf(tx, seat)
	if err != nil || len(open) > 0 {
		return err
	}
	requests, err := db.QueuedFor(tx, seat)
	if err != nil {
		return err
	}
	for _, request := range requests {
		if request.Kind.String == "say" && request.State == "queued" {
			if _, err := db.CloseIfQueued(tx, request.ID, "withdrawn", "helper's task is over"); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// handBack gives the tasks of seat, which has no session, that it never began back to origin once origin is free: a seat that could
// not start leaves no task stranded on it. One it began stays; its session comes back for it as any agent's does.
func (e *Env) handBack(seat, origin string) {
	if e.HandOff == nil {
		return
	}
	if e.AtWork != nil && e.AtWork(origin) {
		return
	}
	if asking, err := db.CurrentTaskStillAsking(e.DB, origin); err != nil || asking {
		return
	}
	open, err := db.OpenTasksOf(e.DB, seat)
	if err != nil {
		return
	}
	for _, t := range open {
		if begun, err := db.Begun(e.DB, t.ID); err != nil || begun {
			continue
		}
		if err := e.HandOff(t.ID, origin, fmt.Sprintf("%s, hired for it, never started; %s is free now.", seat, addr.Ref(origin))); err != nil {
			e.log("  %s: T%d was not given back to %s: %v", seat, t.ID, origin, err)
		}
	}
}

// giveIdle hands the open tasks idle seat acts on to origin.
func (e *Env) giveIdle(seat, origin string) {
	if e.HandOff == nil {
		return
	}
	open, err := db.OpenTasksOf(e.DB, seat)
	if err != nil {
		e.log("  %s: its tasks were not read: %v", seat, err)
		return
	}
	for _, t := range open {
		if err := e.HandOff(t.ID, origin, fmt.Sprintf("T%d came back to %s, which is idle; it is %s's.", t.ID, seat, addr.Ref(origin))); err != nil {
			e.log("  %s: T%d was not given to %s: %v", seat, t.ID, origin, err)
		}
	}
}

// leave marks seat idle, its hire for task tid over.
func (e *Env) leave(seat, origin string, tid int64) error {
	ended, line, err := endedAs(e.DB, seat, tid)
	if err != nil {
		return err
	}
	if err := team.SetHiredFor(e.DB, seat, 0); err != nil {
		return err
	}
	// what the seat did reaches its agent with the agent's next delivery, waking nothing: the asker had the done itself
	if _, err := db.AddRequest(e.DB, db.NewRequest{Requester: db.NoticeRequester, Target: origin, Body: line, Kind: "say", Notice: true}); err != nil {
		e.log("  %s: its result is not told to %s: %v", seat, origin, err)
	}
	if _, err := db.AddEvent(e.DB, origin, LeftEvent, db.KV{K: "seat", V: seat}, db.KV{K: "task_id", V: tid}, db.KV{K: "ended", V: ended}); err != nil {
		e.log("  %s: its leave is not recorded: %v", seat, err)
	}
	e.log("  %s: T%d is over (%s) - it is idle", seat, tid, ended)
	return nil
}

// endedAs is how a seat's task tid ended for it: done, discarded, or handed_off when it went on to another (or back to the agent); and the
// line its agent is told of it, with the done's evidence or the handoff's note.
func endedAs(q db.Q, seat string, tid int64) (string, string, error) {
	t, err := db.GetTask(q, tid)
	if err != nil || t == nil {
		return "discarded", fmt.Sprintf("Your temp %s's T%d is gone.", addr.Ref(seat), tid), err
	}
	head := fmt.Sprintf("Your temp %s on T%d (%s)", addr.Ref(seat), tid, textsafe.Oneline(t.Title))
	switch {
	case t.DiscardedBy.String != "":
		return "discarded", fmt.Sprintf("%s: discarded by %s: %s", head, addr.Ref(t.DiscardedBy.String), textsafe.Oneline(t.DiscardReason.String)), nil
	case t.DoneEvidence.String != "":
		return "done", fmt.Sprintf("%s finished it: %s", head, textsafe.Oneline(t.DoneEvidence.String)), nil
	}
	var to, note string
	err = q.QueryRow("SELECT COALESCE(json_extract(payload, '$.to'), ''), COALESCE(json_extract(payload, '$.note'), '') FROM events "+
		"WHERE kind = 'task_handoff' AND agent = ? AND CAST(json_extract(payload, '$.task_id') AS INTEGER) = ? ORDER BY id DESC LIMIT 1", seat, tid).Scan(&to, &note)
	if errors.Is(err, sql.ErrNoRows) {
		return "handed_off", head + " left it.", nil
	}
	return "handed_off", fmt.Sprintf("%s handed it to %s: %s", head, addr.Ref(to), textsafe.Oneline(note)), err
}

// stopRemoved stops at once, wherever it runs, the session of each person's seat whose person was removed: it runs on their accounts,
// which none of their work may spend now, so it never starts again either (team.OthersAccounts). Their tasks keep their name, and a turn
// on one goes to an owner to decide (addr.Decider).
func (e *Env) stopRemoved() error {
	if e.Stop == nil {
		return nil
	}
	seats, err := team.RemovedPeoplesSeats(e.DB)
	if err != nil {
		return err
	}
	for _, seat := range seats {
		if present, _ := e.Session(seat); !present {
			continue
		}
		if ok, why := e.Stop(seat); !ok {
			e.log("  %s: its person was removed but its session did not stop: %s", seat, why)
			continue
		}
		e.log("  %s: its person was removed - its session stopped", seat)
	}
	return nil
}
