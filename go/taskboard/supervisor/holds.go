package supervisor

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/kit/addr"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/actor"
)

// A task waiting for its owner always says why. Each tick this reads the facts the delivery paths already weigh as one level
// and keeps a line per waiting task in meta, for readers in other processes. A reason is a cause (behind another task, blocked, mid-turn, closed,
// usage limit, dialog, no terminal) or "the owner can take it". Past AbleWarnS in that second state the cause is unnamed: it is noted
// once, to no one. One that stands with a free agent past StandingS is sent again (sendAgain).

const (
	// HoldPrefix names the meta rows.
	HoldPrefix = "taskhold:"
	// AbleWarnS: owner able, task still waiting: this long is a missed delivery, not a tick's delay.
	AbleWarnS = 300
)

func holdKey(tid int64) string { return fmt.Sprintf("%s%d", HoldPrefix, tid) }

// holdRec is one kept line: why a task waits and the one word for its cause (Task.waiting.on), whether the owner looks able, since when, and
// the clocks of the warning.
type holdRec struct {
	Why       string
	On        string
	Able      bool
	Since     int64
	AbleSince *int64
	Warned    *int64
	FreeSince *int64 // since when the task has stood with a free agent (standing)
}

// readHold parses the record a sweep kept; nil when there is none or it is not an object.
func readHold(q db.Q, tid int64) *holdRec {
	raw, found := ok2(db.Meta(q, holdKey(tid)))
	if !found || raw == "" {
		return nil
	}
	var m map[string]json.RawMessage
	if json.Unmarshal([]byte(raw), &m) != nil {
		return nil
	}
	rec := &holdRec{}
	for k, v := range m {
		switch k {
		case "why":
			json.Unmarshal(v, &rec.Why)
		case "on":
			json.Unmarshal(v, &rec.On)
		case "able":
			json.Unmarshal(v, &rec.Able)
		case "since":
			json.Unmarshal(v, &rec.Since)
		case "able_since":
			var n int64
			if json.Unmarshal(v, &n) == nil {
				rec.AbleSince = &n
			}
		case "warned":
			var n int64
			if json.Unmarshal(v, &n) == nil {
				rec.Warned = &n
			}
		case "free_since":
			var n int64
			if json.Unmarshal(v, &n) == nil {
				rec.FreeSince = &n
			}
		}
	}
	return rec
}

// write stores the record as one fixed JSON text: spaced, keys in order, non-ASCII escaped.
func (r *holdRec) write(q db.Q, tid int64) {
	yes := map[bool]string{true: "true", false: "false"}
	parts := []string{fmt.Sprintf(`"why": %s`, jsonQuote(r.Why)), fmt.Sprintf(`"on": %s`, jsonQuote(r.On)), fmt.Sprintf(`"able": %s`, yes[r.Able]),
		fmt.Sprintf(`"since": %d`, r.Since)}
	if r.AbleSince != nil {
		parts = append(parts, fmt.Sprintf(`"able_since": %d`, *r.AbleSince))
	}
	if r.Warned != nil {
		parts = append(parts, fmt.Sprintf(`"warned": %d`, *r.Warned))
	}
	if r.FreeSince != nil {
		parts = append(parts, fmt.Sprintf(`"free_since": %d`, *r.FreeSince))
	}
	check(db.SetMeta(q, holdKey(tid), "{"+strings.Join(parts, ", ")+"}"))
}

// agentReason is why work is not reaching the agent, and whether it looks able to take it: the daemon's own gates in the order it meets them.
// ("", true) when nothing is in the way.
func (e *Env) agentReason(q db.Q, agent string, now int64) (string, bool) {
	row := stateOf(q, agent)
	if failed := e.FailedReason(agent, now); failed != "" {
		return failed, false
	}
	if why, _ := e.Stuck.DeliveryBlock(q, agent); why != "" {
		return why, false
	}
	if row != nil && row.State == states.Stalled {
		why := addr.Ref(agent) + " is stalled"
		if row.Detail.String != "" {
			why += ": " + row.Detail.String
		}
		return why, false
	}
	if row != nil && e.Waits.WaitingOnPrompt(q, row) {
		return addr.Ref(agent) + " is waiting on a permission prompt", false
	}
	if e.clearOwed(q, agent) != 0 {
		return addr.Ref(agent) + " owes a context clear first (background work is still running)", false
	}
	if why, contestable, ok := e.HeldReason(agent, now); ok {
		// The state says idle and the screen says otherwise: that misread is exactly this.
		return why, contestable && row != nil && (row.State == states.Idle || row.State == states.Queued)
	}
	return "", true
}

// taskReason is why the task, queued or doing, has not been given to its owner, its cause (task, wall, full or owner), and whether the owner
// looks able to take it. ok false when it has been (typed, or nothing is waiting to type).
func (e *Env) taskReason(q db.Q, t *db.Task, now int64) (why, cause string, able, ok bool) {
	tid, agent := t.ID, t.Acting
	linked := must(db.TaskRequests(q, tid))
	var req *db.Request
	for _, r := range linked {
		if db.Asks(r) && r.Target == agent {
			req = r
			break
		}
	}
	if actor.IsPerson(agent) || agent == db.Gate || t.Ended() || (!(t.QueuedBy.Valid && t.QueuedBy.String != "") && req == nil) {
		return "", "", false, false
	}
	if blockers := must(db.TaskBlockers(q, tid)); len(blockers) > 0 {
		return "blocked by " + taskNames(blockers), "task", false, true
	}
	if kids := must(db.ImplicitChildWaits(q, tid)); len(kids) > 0 {
		return "waits on its child " + taskNames(kids), "task", false, true
	}
	if why, _, stopped, err := db.StoppedOn(q, tid, agent); err != nil {
		check(err)
	} else if stopped && !e.midTurn(agent) {
		return fmt.Sprintf("Handline stopped asking %s after %d tries: %s", addr.Ref(agent), verdict.MaxTries, why), "owner", false, true
	}
	if !e.registered(agent) {
		return addr.Ref(agent) + " is not registered - nothing will take it", "owner", false, true
	}
	holds := must(db.HoldsCurrent(q, t))
	if !holds {
		if why := e.noRoomForTemps(q, t, agent); why != "" {
			return addr.Ref(agent) + " is busy · " + why, "full", false, true
		}
	}
	if !holds || (req == nil && must(db.CurrentTaskStillAsking(q, agent))) {
		why := must(db.ChildWait(q, agent))
		if why == "" {
			why = must(db.BlockWait(q, agent))
		}
		if why == "" {
			why = "still open"
		}
		cur, _ := ok2(db.CurrentTask(q, agent))
		return fmt.Sprintf("behind T%d, which %s holds (%s)", cur, addr.Ref(agent), why), "owner", false, true
	}
	if req == nil {
		var kind, payload string
		err := q.QueryRow("SELECT kind, payload FROM events WHERE CASE WHEN json_valid(payload) THEN json_extract(payload, '$.task_id') END = ? AND kind NOT IN ('notice_untold', 'delivery_missed', 'task_timeout_exceeded') ORDER BY id DESC LIMIT 1", tid).Scan(&kind, &payload)
		if err == nil && kind == "task_deliver_refused" {
			var p struct {
				Why any `json:"why"`
			}
			json.Unmarshal([]byte(payload), &p)
			return fmt.Sprintf("its delivery was refused: %s", valueText(p.Why)), "owner", false, true
		}
		why, cause, able = e.ownerWait(q, agent, req, now)
		if why == states.Ready {
			if skipped := e.pickerSkips(q, agent, t); skipped != "" {
				return skipped, cause, false, true
			}
		}
		return why, cause, able, true
	}
	if (req.DeliveredAt.Valid && req.DeliveredAt.Int64 != 0) || req.LandedAt.Valid { // landed is delivered, whichever path marked it
		return "", "", false, false
	}
	if head := e.effectiveHead(q, agent); head != nil && head.ID != req.ID {
		return fmt.Sprintf("behind an earlier message, which %s has not resolved", addr.Ref(agent)), "owner", false, true
	}
	why, cause, able = e.ownerWait(q, agent, req, now)
	return why, cause, able, true
}

// pickerSkips is why the free agent's next advance passes over task t, which has no request out; "" when it does not.
func (e *Env) pickerSkips(q db.Q, agent string, t *db.Task) string {
	if _, waiting := ok2(db.Waiting(q, agent, t)); !waiting {
		return answeredSkip(agent)
	}
	if !ownTask(t, agent) && e.seatsBusyFor(q, agent, t.ID) {
		return addr.Ref(agent) + " has a helper at work; a helper takes it next"
	}
	return ""
}

// answeredSkip is why a task its agent was sent and did not finish waits.
func answeredSkip(agent string) string {
	return fmt.Sprintf("%s was sent it and answered without finishing it: it goes on when %s starts it", addr.Ref(agent), addr.Ref(agent))
}

// overPaceForTemps is whether task t waits for agent, at work on another, only because no temp of it can start (hireTemps): every account
// it may run on is over its pace.
func (e *Env) noRoomForTemps(q db.Q, t *db.Task, agent string) string {
	if e.Temps == nil || ownTask(t, agent) || (!e.AtWork(agent) && !personChoseCurrent(q, agent)) || !must(db.CurrentTaskStillAsking(q, agent)) || landsFor(q, agent) {
		return ""
	}
	p := e.Temps.PlacementFor(agent, t.ID)
	if !p.Auto {
		return ""
	}
	if usage.IsOverPace(p.NoRoom) {
		return "accounts over pace"
	}
	if p.Full {
		return p.NoRoom
	}
	return ""
}

// ownerWait is the owner's own part of a task's wait, for the task's request req (nil when the task is queued with none): the daemon's
// gates (agentReason), then its subagents running past its turn (SubagentWait) or a running owner, each a queue unless req is send-now,
// the one kind typed mid-turn.
func (e *Env) ownerWait(q db.Q, agent string, req *db.Request, now int64) (why, cause string, able bool) {
	if why, able := e.agentReason(q, agent, now); why != "" {
		return why, e.ownerCause(q, agent), able
	}
	sendNow := req != nil && req.SendNow.Valid
	if why := e.SubagentWait(agent, now); why != "" && !sendNow {
		return why + "; it is told when they end", "owner", false
	}
	if !sendNow && e.midTurn(agent) {
		return addr.Ref(agent) + " is mid-turn; it is told when the turn ends", "owner", false
	}
	return states.Ready, "owner", true
}

// ownerCause is the cause of a wait on the owner itself: wall when its account is at a usage limit, full when nothing may start there,
// else owner.
func (e *Env) ownerCause(q db.Q, agent string) string {
	if e.wallReason(q, agent, nil) != "" {
		return "wall"
	}
	if c := must(e.Lifecycle.AccountWait(q, agent)); c != "" {
		return c
	}
	return "owner"
}

func taskNames(ts []*db.Task) string {
	parts := make([]string, len(ts))
	for i, t := range ts {
		parts[i] = fmt.Sprintf("T%d (%s)", t.ID, addr.Ref(t.Acting))
	}
	return strings.Join(parts, ", ")
}

func valueText(v any) string {
	if v == nil {
		return "None"
	}
	return fmt.Sprint(v)
}

// noteMissed keeps, once per wait, that task t's owner looked able for waited seconds and was not given it: an event on the owner to be
// counted, and the log line. Nobody is told: it is the daemon's own fault, which sendAgain mends.
func (e *Env) noteMissed(q db.Q, t *db.Task, why string, now, waited int64) {
	state := ""
	if row := stateOf(q, t.Acting); row != nil {
		state = row.State
	}
	held, _, _ := e.HeldReason(t.Acting, now)
	must(db.AddEvent(q, t.Acting, "delivery_missed", db.KV{K: "task_id", V: t.ID}, db.KV{K: "waited_s", V: waited}, db.KV{K: "why", V: why},
		db.KV{K: "state", V: state}, db.KV{K: "held", V: held}))
	e.log("  T%d: waited %d min for an owner that looks able (%s)", t.ID, waited/60, why)
}

// SweepHolds records why each waiting task waits, and drops what no longer waits; a task whose owner could take it and does not past
// AbleWarnS is noted once (noteMissed), and one left standing is sent again (sendAgain).
func (e *Env) SweepHolds(now int64) (err error) {
	defer Catch(&err)
	q := db.Q(e.DB)
	seen := map[int64]bool{}
	for _, t := range must(db.OpenTasks(q)) {
		why, cause, able, found := e.taskReason(q, t, now)
		if !found {
			continue
		}
		tid := t.ID
		seen[tid] = true
		rec := readHold(q, tid)
		if rec == nil {
			rec = &holdRec{}
		}
		changed := rec.Why != why || rec.On != cause || rec.Able != able || readHold(q, tid) == nil
		if changed {
			wasAble := rec.Able
			rec.Why, rec.On, rec.Able, rec.Since = why, cause, able, now
			if able && !wasAble {
				rec.AbleSince = &now
			}
			if !able {
				rec.AbleSince, rec.Warned = nil, nil
			}
		}
		ableSince := now
		if rec.AbleSince != nil {
			ableSince = *rec.AbleSince
		}
		if able && rec.Warned == nil && now-ableSince >= AbleWarnS {
			e.noteMissed(q, t, why, now, now-ableSince)
			rec.Warned = &now
			changed = true
		}
		free := e.standing(q, t, why, able)
		if free && rec.FreeSince == nil {
			rec.FreeSince, changed = &now, true
		}
		sent := free && now-*rec.FreeSince >= StandingS && e.sendAgain(q, t, why, now)
		if rec.FreeSince != nil && (sent || !free) {
			rec.FreeSince, changed = nil, true
		}
		if changed {
			rec.write(q, tid)
		}
	}
	for _, name := range must(db.MetaNames(q, HoldPrefix)) {
		var tid int64
		fmt.Sscan(name[len(HoldPrefix):], &tid)
		if !seen[tid] {
			check(db.ClearMeta(q, name))
		}
	}
	return nil
}
