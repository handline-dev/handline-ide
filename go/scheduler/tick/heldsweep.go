package tick

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
)

// heldAskPrefix + <agent>:<task id> is the cursor holding the request of that agent's held ask on the task (SweepHeldTaskAfterClose) until
// the ask lands; heldAskedPrefix + the same is when it was asked. The ask belongs to one holder, so each holder is asked once.
const (
	heldAskPrefix   = "held_ask_rid:"
	heldAskedPrefix = "held_asked:"
)

// cutLast splits s at its last colon, as the task id never holds one.
func cutLast(s string) (before, after string, found bool) {
	i := strings.LastIndex(s, ":")
	if i < 0 {
		return s, "", false
	}
	return s[:i], s[i+1:], true
}

func heldKey(prefix, agent string, tid int64) string {
	return fmt.Sprintf("%s%s:%d", prefix, agent, tid)
}

func heldAskChase(agent string, tid int64) db.Chase {
	return db.Chase{Task: tid, Agent: agent, Cause: "held_ask"}
}

// settleHeldAsks follows each held ask until it leaves the queue; held_asked then moves to its landing, or to when it left unlanded
// (withdrawn, closed), and one whose turn ended refused at a usage limit since it was typed was not given: the next close asks again.
// Queued and not yet typed, it waits while the task is the agent's doing task and is taken back once it is not, the task then counting as
// never asked (notices folded into it stay queued).
func (b *Timebox) settleHeldAsks(t *Tick) {
	for name, rid := range must(db.CursorsWithPrefix(t.Q, heldAskPrefix)) {
		agent, tidText, found := cutLast(strings.TrimPrefix(name, heldAskPrefix))
		tid, err := strconv.ParseInt(tidText, 10, 64)
		if !found || err != nil { // a cursor of the old form, by task alone, or not a task id: left alone
			continue
		}
		asked := heldKey(heldAskedPrefix, agent, tid)
		chase := heldAskChase(agent, tid)
		req := must(db.GetRequest(t.Q, rid))
		switch {
		case req == nil:
			check(db.ClearCursor(t.Q, asked))
		case req.LandedAt.Valid:
			typed := req.LandedAt.Int64
			if req.TypedAt.Valid {
				typed = min(typed, req.TypedAt.Int64)
			}
			// A refusal seen later is activity since the landing (workedSince), which asks again too.
			if must(db.LimitStopSince(t.Q, req.Target, typed)) {
				check(db.ClearCursor(t.Q, asked)) // its turn was refused at the account's limit: it was not given
				check(db.UncountTry(t.Q, chase))
			} else {
				check(db.SetCursor(t.Q, asked, max(must(db.Cursor(t.Q, asked)), req.LandedAt.Int64)))
			}
		case req.State != "queued":
			check(db.SetCursor(t.Q, asked, max(must(db.Cursor(t.Q, asked)), req.StateAt.Int64)))
		case req.DeliveredAt.Valid:
			continue // being typed: it lands or is owed again
		default:
			if task := must(db.GetTask(t.Q, tid)); task != nil && task.Acting == req.Target && b.Ports.TaskDoing(t.Q, task) {
				continue
			}
			if !must(db.TakeBackSay(t.Q, rid)) {
				continue
			}
			check(db.ClearCursor(t.Q, asked))
			check(db.UncountTry(t.Q, chase))
			t.logf("  %s: T%d is no longer its doing task - its held ask %d taken back", req.Target, tid, rid)
		}
		check(db.ClearCursor(t.Q, name))
	}
}

// SweepHeldTaskAfterClose: an agent whose session closed while it held a doing task that waits on nothing has no new delivery to wake it, so
// nothing would ever tell it to act. It is woken once per task with a say that asks it to do the task, hand it on, mark what blocks it or put
// the founder on it, and carries the notices waiting for it. If the session given the ask closes with nothing done on the task (no comment, no
// turn or command of its own beyond the ask's), the task goes to whom it answers to, so the tasks queued behind it move; until the ask is
// given (settleHeldAsks) the task stays, and an ask whose turn ended at a usage limit was not given. An agent that did work is asked anew at a later close.
func (b *Timebox) SweepHeldTaskAfterClose(t *Tick, now int64) {
	b.settleHeldAsks(t)
	for _, agent := range t.Host.Agents() {
		row := must(db.GetAgentState(t.Q, agent))
		stopped, closed := b.stoppedAt(t, row, now)
		if stopped == 0 {
			continue
		}
		tid, has := must2(db.CurrentTask(t.Q, agent))
		task := must(db.GetTask(t.Q, tid))
		if !has || task == nil || task.Acting != agent || !b.Ports.TaskDoing(t.Q, task) || must(db.TaskWaits(t.Q, tid)) {
			continue
		}
		key := heldKey(heldAskedPrefix, agent, tid)
		ridKey := heldKey(heldAskPrefix, agent, tid)
		since := holdingSince(t.Q, task, agent)
		asked := must(db.Cursor(t.Q, key))
		pending := must(db.Cursor(t.Q, ridKey))
		if asked < since { // an ask of an earlier holding of this agent's is not this holding's
			asked = 0
		}
		if asked != 0 && pending != 0 {
			continue // the ask is not given yet
		}
		// closed again since the ask: if the session the ask woke did something on the task, the ask is answered, and a later close asks anew
		if asked != 0 && closed && stopped > asked && b.workedSince(t, agent, tid, asked) {
			check(db.ClearCursor(t.Q, key))
			asked = 0
		}
		if asked == 0 {
			text := fmt.Sprintf("You hold T%d (%s) and your session was closed.%s Do it, hand it on (`hl task handoff T%d <agent> \"<note>\"`), "+
				"mark what blocks it (`hl task edit T%d --blocked-by T<n>`), or put the owner on it if only they can decide (`hl task comment T%d add \"<the decision, and what you recommend>\" --turn human`).",
				tid, shortTitle(task.Title), behindLine(t, agent, tid), tid, tid, tid)
			permit, ok := b.try(t, heldAskChase(agent, tid), "its session closes and the task stays open", now)
			if !ok {
				continue
			}
			if pending != 0 {
				must(db.TakeBackSay(t.Q, pending)) // an earlier holding's ask still queued: this one replaces it
			}
			rid := must(b.Ports.SayNow(t.Q, agent, text, permit))
			check(db.SetCursor(t.Q, key, now))
			check(db.SetCursor(t.Q, ridKey, rid))
			t.logf("  %s: closed holding doing T%d - asked to act on it", agent, tid)
			continue
		}
		if stopped <= asked {
			continue
		}
		to := task.AnswersTo()
		if to == "" || to == agent || actor.IsPerson(to) {
			continue // a task is not handed to the founder
		}
		note := "held after being asked"
		var behind []string
		for _, o := range must(db.OpenTasksOf(t.Q, agent)) {
			if o.ID != tid {
				behind = append(behind, fmt.Sprintf("T%d", o.ID))
			}
		}
		if len(behind) > 0 {
			note += "; queue behind it: " + strings.Join(behind, ", ")
		}
		chase := db.Chase{Task: tid, Agent: agent, Cause: "held_handoff"}
		if !must(db.TriesOf(t.Q, chase)).Due(HandOffRetryS, now) {
			continue
		}
		if _, ok := b.try(t, chase, fmt.Sprintf("handing it to %s was refused", addr.Ref(to)), now); !ok {
			continue
		}
		if err := b.Ports.HandOffHeld(t.Q, tid, to, note); err != nil {
			t.logf("  %s: T%d held after being asked, handing it to %s failed: %v", agent, tid, to, err)
			continue
		}
		t.logf("  %s: still holding T%d after being asked - handed to %s", agent, tid, to)
	}
}

// stoppedAt is when the agent stopped working with nothing more coming to it, 0 while it works or is waited for: when its session closed,
// or, level-triggered, when it went idle with its session open (a resumed session answers a prompt left pending and stops, and has no
// close to show for it) and has stayed idle for IdleHeldS with nothing typed pending for it. closed tells which: an idle stop never asks
// anew after work, or an agent waiting on a peer would be asked every few minutes; it is asked once, and handed on if it does nothing.
func (b *Timebox) stoppedAt(t *Tick, row *db.AgentState, now int64) (at int64, closed bool) {
	if row == nil {
		return 0, false
	}
	if row.ClosedAt.Valid && row.ClosedAt.Int64 != 0 {
		return row.ClosedAt.Int64, true
	}
	if row.State != states.Idle || row.Updated == 0 || now-row.Updated < IdleHeldS || len(must(db.UndeliveredFor(t.Q, row.Agent))) > 0 {
		return 0, false
	}
	if t.Delivery.HasBackgroundWork(t.Q, row.Agent) && !b.Ports.BgStale(t.Q, row.Agent, now) {
		return 0, false
	}
	return row.Updated, false
}

// workedSince: the agent did something on the task since the stamp - a comment, or beyond the ask's own turn (one prompt, one stop) any turn
// or command of its own.
func (b *Timebox) workedSince(t *Tick, agent string, tid, since int64) bool {
	if must(db.CommentCountBy(t.Q, tid, agent, float64(since))) > 0 {
		return true
	}
	return must(db.ActedSince(t.Q, agent, since))
}

// holdingSince is when task tid became agent's to act on, in seconds: the newest of its handoff to agent, the start of agent's turn when
// that is the top one, and the task's creation. A later ask-cursor stamp belongs to this holding; an earlier one to a past holding of agent's.
func holdingSince(q db.Q, task *db.Task, agent string) int64 {
	since := task.CreatedAt
	_, handed, err := db.LastHandoff(q, task.ID, agent)
	check(err)
	since = max(since, handed)
	if turns := must(db.Turns(q, task.ID)); len(turns) > 0 && turns[len(turns)-1].Agent == agent {
		since = max(since, turns[len(turns)-1].Since)
	}
	return since
}
