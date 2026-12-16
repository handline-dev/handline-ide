package watcher

import (
	"database/sql"
	"maps"
	"slices"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/internal/transcript"
)

// The sources of ChatLines, each looked at by its own cursor.

// messages tells the requests ids, and keeps those settling to look at again.
func (c *ChatLines) messages(emit Emit, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	lines, reading, err := c.live.Messages(ids)
	if err != nil {
		return err
	}
	if err := c.tell(emit, lines...); err != nil {
		return err
	}
	for _, id := range ids {
		delete(c.waiting, id)
	}
	maps.Copy(c.waiting, reading)
	return nil
}

func (c *ChatLines) requests(q *sql.DB, emit Emit) (err error) {
	defer func() {
		if err != nil {
			c.live = nil // it holds parts whose lines were not all told: the next look starts again
		}
	}()
	last, err := db.Cursor(q, reads.LinesTouched)
	if err != nil {
		return err
	}
	touched, err := requestsTouched(q, ChatTouchedSQL, sql.Named("last", last))
	if err != nil || len(touched) == 0 {
		return err
	}
	ids := make([]int64, len(touched))
	for i, t := range touched {
		ids[i], last = t.id, max(last, t.when.Int64)
	}
	moved, err := c.live.Begun(ids)
	if err != nil {
		return err
	}
	if err := c.tell(emit, moved...); err != nil {
		return err
	}
	again, err := c.live.Replaced(ids)
	if err != nil {
		return err
	}
	if err := c.messages(emit, append(ids, again...)); err != nil {
		return err
	}
	return db.SetCursor(q, reads.LinesTouched, last)
}

// held tells the settling messages that read otherwise than when last told, and lets go of those that have settled.
func (c *ChatLines) held(_ *sql.DB, emit Emit) error {
	if len(c.waiting) == 0 {
		return nil
	}
	now, err := c.live.Reads(slices.Collect(maps.Keys(c.waiting)))
	if err != nil {
		return err
	}
	var changed []int64
	for id, told := range c.waiting {
		if now[id] != told { // settled, it reads as nothing here
			changed = append(changed, id)
		}
	}
	slices.Sort(changed)
	return c.messages(emit, changed)
}

func (c *ChatLines) events(q *sql.DB, emit Emit) error {
	seen, err := db.Cursor(q, reads.LinesEvents)
	if err != nil {
		return err
	}
	ids, top, err := c.live.EventsAfter(seen)
	if err != nil || top == seen {
		return err
	}
	if len(ids) == 0 {
		return db.SetCursor(q, reads.LinesEvents, top)
	}
	lines, err := c.live.Events(ids)
	if err != nil {
		return err
	}
	events, messages, err := c.live.Changed(ids, seen)
	if err != nil {
		return err
	}
	again, err := c.live.Events(events)
	if err != nil {
		return err
	}
	for _, l := range again {
		l.Taken = true
		lines = append(lines, l)
	}
	if err := c.tell(emit, lines...); err != nil {
		return err
	}
	if err := c.messages(emit, messages); err != nil {
		return err
	}
	return db.SetCursor(q, reads.LinesEvents, top)
}

// rows tells the transcript rows stored since the last look, a result as its call, and the calls still to end.
func (c *ChatLines) rows(q *sql.DB, emit Emit) error {
	last, err := db.Cursor(q, reads.LinesRows)
	if err != nil {
		return err
	}
	stored, err := c.live.TranscriptAfter(last, newRows)
	if err != nil {
		return err
	}
	seqs := map[string]map[int64]bool{}
	for agent, open := range c.open {
		seqs[agent] = maps.Clone(open)
	}
	for _, r := range stored {
		last = r.ID
		seq := r.Seq
		if r.Use != "" {
			if seq, _, err = transcript.CallSeq(q, r.Agent, r.Seq, r.Use); err != nil {
				return err
			}
		}
		if seqs[r.Agent] == nil {
			seqs[r.Agent] = map[int64]bool{}
		}
		seqs[r.Agent][seq] = true
	}
	for _, agent := range slices.Sorted(maps.Keys(seqs)) {
		lines, open, err := c.live.Transcript(agent, slices.Sorted(maps.Keys(seqs[agent])))
		if err != nil {
			return err
		}
		if err := c.tell(emit, lines...); err != nil {
			return err
		}
		delete(c.open, agent)
		for _, seq := range open {
			c.watch(agent, seq)
		}
	}
	if len(stored) == 0 {
		return nil
	}
	return db.SetCursor(q, reads.LinesRows, last)
}

func (c *ChatLines) blocks(q *sql.DB, emit Emit) error {
	seen, err := db.Cursor(q, reads.LinesPrompts)
	if err != nil {
		return err
	}
	ids, err := c.live.PromptsAfter(seen)
	if err != nil {
		return err
	}
	for _, id := range ids {
		c.prompts[id], seen = true, max(seen, id)
	}
	for _, id := range slices.Sorted(maps.Keys(c.prompts)) {
		line, ok, err := c.live.Prompt(id)
		if err != nil {
			return err
		}
		if ok {
			if err := c.tell(emit, line); err != nil {
				return err
			}
		}
		if !ok || line.Line["open"] != true {
			delete(c.prompts, id)
		}
	}
	return db.SetCursor(q, reads.LinesPrompts, seen)
}

// starts tells each session start once its session id is known.
func (c *ChatLines) starts(q *sql.DB, emit Emit) error {
	seen, err := db.Cursor(q, reads.LinesStarts)
	if err != nil {
		return err
	}
	ids, err := c.live.StartsAfter(seen, db.Now()-db.BindWindowS)
	if err != nil {
		return err
	}
	look := setOf(ids)
	maps.Copy(look, c.unbound)
	unbound := map[int64]bool{}
	for _, id := range slices.Sorted(maps.Keys(look)) {
		line, ok, err := c.live.Start(id)
		if err != nil {
			return err
		}
		if !ok {
			unbound[id] = slices.Contains(ids, id)
			continue
		}
		if err := c.tell(emit, line); err != nil {
			return err
		}
	}
	maps.DeleteFunc(unbound, func(_ int64, still bool) bool { return !still })
	c.unbound = unbound
	if len(ids) == 0 {
		return nil
	}
	return db.SetCursor(q, reads.LinesStarts, max(seen, ids[len(ids)-1]))
}

// bashWatch is how long after a ! line was sent its bash item is watched for; a read finds a later output.
const bashWatch = 15 * 60

// bash tells what each ! line sent in the last bashWatch seconds ran, when it appears and when its output comes.
func (c *ChatLines) bash(q *sql.DB, emit Emit) error {
	since := db.Now() - bashWatch
	sent, err := reads.BashLines(q, since)
	if err != nil {
		return err
	}
	c.printed = true
	read := map[string]bool{}
	for _, l := range sent {
		if !l.Landed || c.settled[l.ID] {
			continue
		}
		if !read[l.Agent] {
			read[l.Agent] = true
			lines, waits, err := c.live.Bash(l.Agent, since)
			if err != nil {
				return err
			}
			if err := c.tell(emit, lines...); err != nil {
				return err
			}
			for _, other := range sent {
				if other.Agent == l.Agent && other.Landed {
					c.settled[other.ID] = !slices.Contains(waits, other.ID)
				}
			}
		}
		c.printed = c.printed && c.settled[l.ID]
	}
	return nil
}

// ran tells the message or the reply of each command run that started, changed or was dropped.
func (c *ChatLines) ran(q *sql.DB, emit Emit) error {
	all, err := cmdruns.All(q)
	if err != nil {
		return err
	}
	now, old := map[string]string{}, map[string]bool{}
	for _, r := range all {
		now[r.Block] = encoded(r)
		block, _ := cmdruns.ParseBlock(r.Block)
		// The first look takes those that run, ended lately or were last told as running.
		old[r.Block] = c.runs == nil && r.State != "running" && r.Started < db.Now()-openFor && !c.ending[block.Message]
	}
	blocks := maps.Clone(now)
	maps.Copy(blocks, c.runs)
	var messages []int64
	for _, b := range slices.Sorted(maps.Keys(blocks)) {
		block, _ := cmdruns.ParseBlock(b)
		if c.runs[b] == now[b] || old[b] || block.Owner == cmdruns.ByProposal {
			continue
		}
		if block.Owner != cmdruns.ByReply {
			messages = append(messages, block.Message)
			continue
		}
		line, ok, err := c.live.Reply(block.Message)
		if err != nil {
			return err
		}
		if ok {
			if err := c.tell(emit, line); err != nil {
				return err
			}
		}
	}
	if err := c.messages(emit, messages); err != nil {
		return err
	}
	c.runs, c.ending = now, nil
	return nil
}
