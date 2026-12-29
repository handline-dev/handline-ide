package taskwrites

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
)

// Held is the delivery to make after a discard transaction commits.
type Held struct {
	Notices []db.Notice
	Moved   []string
	After   []func()
}

type discardedBlock struct {
	id     int64
	reason string
}

const discardHoldTurn = "held"

type holdBatch struct {
	order  []int64
	blocks map[int64][]discardedBlock
}

// HoldOnDiscard leaves each dependent blocked and asks its reporter to decide.
func HoldOnDiscard(tx *sql.Tx, tell Teller, tid int64, closer, reason string) (Held, error) {
	batch := &holdBatch{}
	if err := batch.collect(tx, tid, closer, reason); err != nil {
		return Held{}, err
	}
	return batch.finish(tx, tell, closer)
}

func (b *holdBatch) collect(tx *sql.Tx, tid int64, closer, reason string) error {
	blocker, err := db.GetTask(tx, tid)
	if err != nil {
		return err
	}
	if blocker == nil || !blocker.DiscardedAt.Valid {
		return fmt.Errorf("discarded task %d has no discard time", tid)
	}
	deps, err := db.TasksBlockedBy(tx, tid)
	if err != nil {
		return err
	}
	if b.blocks == nil {
		b.blocks = make(map[int64][]discardedBlock)
	}
	for _, dep := range deps {
		d, err := getTask(tx, dep)
		if err != nil {
			return err
		}
		if d == nil || d.ended() {
			continue
		}
		// A reopen and second discard within one second share this key.
		key := fmt.Sprintf("held_at_discard:%d:%d:%d", dep, tid, blocker.DiscardedAt.Int64)
		id, err := db.AddEventDeduped(tx, closer, "held_at_discard", key, db.KV{K: "task_id", V: dep}, db.KV{K: "blocks_on", V: tid})
		if err != nil {
			return err
		}
		if id == 0 {
			continue
		}
		st, err := state(tx, d)
		if err != nil {
			return err
		}
		if st == "draft" {
			continue
		}
		if len(b.blocks[dep]) == 0 {
			b.order = append(b.order, dep)
		}
		b.blocks[dep] = append(b.blocks[dep], discardedBlock{id: tid, reason: reason})
	}
	return nil
}

func (b *holdBatch) finish(tx *sql.Tx, tell Teller, closer string) (Held, error) {
	var out Held
	for _, dep := range b.order {
		d, err := getTask(tx, dep)
		if err != nil {
			return out, err
		}
		if d == nil || d.ended() {
			continue
		}
		blocks := b.blocks[dep]
		var descriptions, commands []string
		for _, block := range blocks {
			descriptions = append(descriptions, fmt.Sprintf("T%d (%s)", block.id, block.reason))
			commands = append(commands, fmt.Sprintf("hl task edit T%d --unblock T%d", dep, block.id))
		}
		text := fmt.Sprintf("T%d waits on %s, which %s discarded. Decide: %s to go on without them, or hl task discard T%d.", dep, strings.Join(descriptions, ", "), addr.Ref(closer), strings.Join(commands, "; "), dep)
		if err := holdForReporter(tx, tell, &out, d, closer, text, blocks); err != nil {
			return out, err
		}
	}
	return out, nil
}

func holdForReporter(tx *sql.Tx, tell Teller, out *Held, d *task, closer, text string, blocks []discardedBlock) error {
	who := d.reporter()
	turns, err := db.Turns(tx, d.ID)
	if err != nil {
		return err
	}
	inStack, err := db.InStack(tx, d.ID, who)
	if err != nil {
		return err
	}
	hasHold := false
	for _, turn := range turns {
		if turn.OnPass == discardHoldTurn {
			hasHold = true
		}
		if actor.IsPerson(who) && turn.Agent == who {
			if _, err := turn.AppendAsk(tx, d.ID, closer, text); err != nil {
				return err
			}
		}
	}
	if who != d.Acting && !inStack && !hasHold && len(turns) < db.MaxTurns {
		h := Handover{Task: d.ID, By: closer, From: d.Acting, To: who, Title: d.Title}
		if err := shiftTask(tx, tell, &h, "its blocker was discarded", typedNow, func() error {
			return db.PushTurn(tx, d.ID, db.Turn{Agent: who, By: closer, Ask: text, OnPass: discardHoldTurn, Since: time.Now().Unix()})
		}); err != nil {
			return err
		}
		out.After = append(out.After, h.Retired...)
		if h.WasCurrent {
			out.Moved = append(out.Moved, d.Acting)
		}
	}
	if !actor.IsPerson(who) && who != closer {
		const notNotice = false
		rid, err := addSay(tx, who, text, notNotice)
		if err != nil {
			return err
		}
		ids := make([]int64, 0, len(blocks))
		for _, block := range blocks {
			ids = append(ids, block.id)
		}
		if err := addEvent(tx, closer, "task_held", kv{"task_id", d.ID}, kv{"blocks_on", ids}, kv{"request_id", rid}); err != nil {
			return err
		}
		out.Notices = append(out.Notices, db.Notice{RID: rid, To: who, Text: text})
	}
	return nil
}

// returnDiscardHold gives the task back through the normal delivery path after its last discarded blocker is removed.
func returnDiscardHold(tx *sql.Tx, tell Teller, tid int64, by string, turns []db.Turn) (Popped, error) {
	t, err := getTask(tx, tid)
	if err != nil {
		return Popped{}, err
	}
	base, err := stackBase(tx, t)
	if err != nil {
		return Popped{}, err
	}
	top := turns[len(turns)-1]
	below := Below(turns, base)
	h := Handover{Task: tid, By: by, From: top.Agent, To: below, Title: t.Title}
	pop := func() error {
		_, _, _, err := db.PopTurn(tx, tid, by, db.TurnPass, "", h.RID, 0)
		return err
	}
	const queued = false
	if actor.IsPerson(below) {
		err := shiftTask(tx, tell, &h, "blocker removed", queued, pop)
		return Popped{Handover: h, Asked: &Asked{OK: true}}, err
	}
	if tell == nil {
		return Popped{}, fmt.Errorf("returning the task needs the supervisor")
	}
	body := fmt.Sprintf("T%d is your turn again: its discarded blocker was removed", tid)
	asked, err := tell.TaskAsk(tx, AskReq{From: by, To: below, Kind: "task", System: true, Body: body, Within: func(rid int64) error {
		h.RID = rid
		return shiftTask(tx, tell, &h, "blocker removed", queued, pop)
	}})
	return Popped{Handover: h, Asked: asked}, err
}
