package reads

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/internal/transcript"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/rpc"
)

// LiveChat makes the lines chat.line tells, each by the function chat.page makes it with, from the rows the watcher found changed. It keeps
// where the parts of every chat begin, so a line's part costs no read.
type LiveChat struct {
	e     *Env
	parts map[string]*parts // by agent, their starts alone, as of the requests last given to Begun
}

// ChatLine is one line of agent's chat.
type ChatLine struct {
	Agent string
	Item  bool // a transcript item, else a message
	ID    int64
	Line  map[string]any // as chat.page gives it, with its part; nil when the chat does not list it
	Taken bool           // not listed, though a page read before may hold it
}

// LiveChat reads where every chat's parts begin. A request touched at second since or later is taken as the other way round, beginning a part
// when it begins none now, so that Begun, given it, tells what it changed whether or not that was told before.
func (e *Env) LiveChat(since int64) (*LiveChat, error) {
	l := &LiveChat{e: e, parts: map[string]*parts{}}
	starts, err := query(e.DB, "SELECT id, ts, target FROM requests WHERE ("+actor.PersonSQL("requester")+" OR kind = 'task') AND "+
		beginsPart+" = (COALESCE(state_at, ts) < ?) ORDER BY ts, id", since)
	if err != nil {
		return nil, err
	}
	for _, r := range starts {
		ps := l.of(r.str("target"))
		ps.at = append(ps.at, partStart{r.i("ts"), r.i("id")})
	}
	return l, nil
}

func (l *LiveChat) of(agent string) *parts {
	ps := l.parts[agent]
	if ps == nil {
		ps = &parts{agent: agent, at: []partStart{{}}, whole: true}
		l.parts[agent] = ps
	}
	return ps
}

// Begun takes in the requests that changed, and is the lines whose part is another for it: those of a part one of them began, and those of
// one that went with the request taken back, now in the part before.
func (l *LiveChat) Begun(ids []int64) ([]ChatLine, error) {
	rows, err := query(l.e.DB, "SELECT id, ts, target, "+beginsPart+" AS begins FROM requests WHERE id IN ("+sqltext.Marks(len(ids))+") ORDER BY ts, id", db.Args(ids)...)
	if err != nil {
		return nil, err
	}
	type change struct {
		ps *parts
		at partStart
	}
	var changed []change
	for _, r := range rows {
		if !HasChat(r.str("target")) {
			continue
		}
		ps, s := l.of(r.str("target")), partStart{r.i("ts"), r.i("id")}
		i, was := ps.find(s)
		switch begins := r.i("begins") != 0; {
		case begins == was:
			continue
		case begins:
			ps.at = slices.Insert(ps.at, i, s)
		default:
			ps.at = slices.Delete(ps.at, i, i+1)
		}
		changed = append(changed, change{ps, s})
	}
	var out []ChatLine
	for _, c := range changed {
		i, begins := c.ps.find(c.at)
		if !begins {
			i--
		}
		lines, err := l.linesFrom(c.ps, i, c.at.ts)
		if err != nil {
			return nil, err
		}
		out = append(out, lines...)
	}
	return out, nil
}

// find is the place of the part s begins, and whether there is one.
func (p *parts) find(s partStart) (int, bool) {
	i := sort.Search(len(p.at), func(i int) bool { return !p.at[i].before(s) })
	return i, i < len(p.at) && p.at[i] == s
}

// linesFrom are the lines of part i of ps from second from on.
func (l *LiveChat) linesFrom(ps *parts, i int, from int64) ([]ChatLine, error) {
	_, to := ps.span(i, i)
	where, args := chatLists(ps.agent, "")
	listed, err := query(l.e.DB, "SELECT id, ts FROM requests WHERE ts >= ? AND ts <= ? AND "+where+" ORDER BY ts, id", append([]any{from, to}, args...)...)
	if err != nil {
		return nil, err
	}
	part := *ps
	part.messages = make([][]any, len(ps.at))
	for _, r := range listed {
		if ps.ofMessage(r.i("ts"), r.i("id")) == i {
			part.messages[i] = append(part.messages[i], r.i("id"))
		}
	}
	messages, items, _, err := (&chat{e: l.e}).lines(&part, i, i)
	if err != nil {
		return nil, err
	}
	var out []ChatLine
	for _, m := range messages {
		line := m.(map[string]any)
		out = append(out, ChatLine{Agent: ps.agent, ID: line["id"].(int64), Line: line})
	}
	for _, it := range items {
		if line := it.(map[string]any); line["id"].(int64)/1_000_000 >= from {
			out = append(out, ChatLine{Agent: ps.agent, Item: true, ID: line["id"].(int64), Line: line})
		}
	}
	return out, nil
}

// made are the requests ids as messages, and how each that is settling reads, by id.
func (l *LiveChat) made(ids []int64) (rows []row, messages []any, reads map[int64]string, err error) {
	// Read first: one that settles in between is then looked at once more.
	unsettled, err := db.IDs(l.e.DB, "SELECT id FROM requests WHERE id IN ("+sqltext.Marks(len(ids))+") AND "+settling, db.Args(ids)...)
	if err != nil {
		return nil, nil, nil, err
	}
	if rows, err = query(l.e.DB, requestSelect+" WHERE id IN ("+sqltext.Marks(len(ids))+") ORDER BY id", db.Args(ids)...); err != nil {
		return nil, nil, nil, err
	}
	if messages, err = (&chat{e: l.e}).messagesOf(rows); err != nil {
		return nil, nil, nil, err
	}
	reads = map[int64]string{}
	for i, r := range rows {
		if slices.Contains(unsettled, r.i("id")) {
			line, err := json.Marshal(messages[i])
			if err != nil {
				return nil, nil, nil, err
			}
			reads[r.i("id")] = string(line)
		}
	}
	return rows, messages, reads, nil
}

// Reads is how each of the requests ids that is settling reads now: it changes with no new state, as by being typed or by what holds it
// back, so a watcher looks at it again until it has settled. Which chats list it is left out, the costly part of Messages.
func (l *LiveChat) Reads(ids []int64) (map[int64]string, error) {
	_, _, reads, err := l.made(ids)
	return reads, err
}

// Messages are the requests as lines of each chat they may be in, and how each that is settling reads (Reads).
func (l *LiveChat) Messages(ids []int64) (lines []ChatLine, reads map[int64]string, err error) {
	rows, messages, reads, err := l.made(ids)
	if err != nil {
		return nil, nil, err
	}
	in := map[string][]int{} // the rows that may be in an agent's chat
	for i, r := range rows {
		for _, agent := range slices.Compact([]string{r.str("target"), r.str("requester")}) {
			if HasChat(agent) {
				in[agent] = append(in[agent], i)
			}
		}
	}
	for _, agent := range slices.Sorted(maps.Keys(in)) {
		where, args := chatLists(agent, "")
		asked := make([]any, len(in[agent]))
		for n, i := range in[agent] {
			asked[n] = rows[i].i("id")
		}
		listed, err := db.IDs(l.e.DB, "SELECT id FROM requests WHERE id IN ("+sqltext.Marks(len(asked))+") AND "+where, append(asked, args...)...)
		if err != nil {
			return nil, nil, err
		}
		ps := l.of(agent)
		for _, i := range in[agent] {
			r := rows[i]
			line := ChatLine{Agent: agent, ID: r.i("id"), Taken: isNeverReached(r.str("state"))}
			if slices.Contains(listed, line.ID) {
				line.Line = maps.Clone(messages[i].(map[string]any))
				line.Line["part"] = ps.at[ps.ofMessage(r.i("ts"), line.ID)].id
			}
			lines = append(lines, line)
		}
	}
	return lines, reads, nil
}

// Replaced are the taken-back deliveries of a task that one of ids sends again: the chat lists a brief taken back only until then (openedTask).
func (l *LiveChat) Replaced(ids []int64) ([]int64, error) {
	// Each side of the join is looked up by id on its own: joining the view to itself reads every request of every store.
	return db.IDs(l.e.DB, "WITH again AS MATERIALIZED (SELECT id, requester FROM requests WHERE id IN ("+sqltext.Marks(len(ids))+") AND kind = 'task'), "+
		"pairs AS MATERIALIZED (SELECT n.requester, rl.request_id FROM again n JOIN task_requests nl ON nl.request_id = n.id "+
		"JOIN task_requests rl ON rl.task_id = nl.task_id WHERE rl.request_id < n.id), "+
		"earlier AS MATERIALIZED (SELECT id, requester, state FROM requests WHERE id IN (SELECT request_id FROM pairs)) "+
		"SELECT DISTINCT r.id FROM pairs p JOIN earlier r ON r.id = p.request_id AND r.requester = p.requester WHERE r.state IN "+neverReached, db.Args(ids)...)
}

// item is it as a line of agent's chat, in the part of its second.
func (l *LiveChat) item(agent string, it map[string]any) ChatLine {
	ps, id := l.of(agent), it["id"].(int64)
	it["part"] = ps.at[ps.of(id/1_000_000)].id
	return ChatLine{Agent: agent, Item: true, ID: id, Line: it}
}

// jobShows is within how many seconds of its call a background job is in the agent's footer.
const jobShows = 60

// Transcript are the rows seqs of agent's transcript that are lines, and those of them that are calls still to end: one changes when its
// turn ends, or its background job, with no row of its own. A job shows in the agent's footer only some seconds after its call returned.
func (l *LiveChat) Transcript(agent string, seqs []int64) (lines []ChatLine, open []int64, err error) {
	texts, err := transcript.RepliesAt(l.e.DB, agent, seqs)
	if err != nil {
		return nil, nil, err
	}
	for _, t := range texts {
		runs, err := cmdruns.OfReply(l.e.DB, t.ID)
		if err != nil {
			return nil, nil, err
		}
		lines = append(lines, l.item(agent, l.e.replyItemOf(t, runs)))
	}
	tools, err := l.e.chatToolRows(agent, transcript.ToolWindow{Seqs: seqs})
	if err != nil || len(tools) == 0 {
		return lines, nil, err
	}
	turn, err := l.turnRuns(agent)
	if err != nil {
		return nil, nil, err
	}
	items, err := l.e.toolItems(agent, tools, turn)
	if err != nil {
		return nil, nil, err
	}
	background := false
	if l.e.Delivery != nil && slices.ContainsFunc(tools, func(t transcript.Tool) bool { return t.Background }) {
		if background, err = l.e.Delivery.HasBackgroundWork(l.e.DB, agent); err != nil {
			return nil, nil, err
		}
	}
	began := int64(math.MaxInt64)
	for i, t := range tools {
		if !t.Thinking && t.Output == nil && began == math.MaxInt64 {
			began = 0
			if err := l.e.DB.QueryRowContext(context.Background(), turnBeganSQL, agent).Scan(&began); err != nil && !errors.Is(err, sql.ErrNoRows) {
				return nil, nil, err
			}
		}
		job := t.Background && (background || turn || t.At >= db.Now()-jobShows)
		if items[i]["running"] == true || job || !t.Thinking && t.Steps == nil && t.Output == nil && t.At >= began {
			open = append(open, t.Seq)
		}
		if items[i]["kind"] == "plan" && slices.ContainsFunc(lines, func(line ChatLine) bool { return line.Item && line.ID == items[i]["id"] }) {
			continue // the turn's other plan call
		}
		lines = append(lines, l.item(agent, items[i]))
	}
	return lines, open, nil
}

// turnRuns is whether agent's turn runs (Working.turn_running), of its stored view when it has one.
func (l *LiveChat) turnRuns(agent string) (bool, error) {
	var view string
	err := l.e.DB.QueryRowContext(context.Background(), "SELECT view FROM agent_view WHERE agent = ?", agent).Scan(&view)
	if errors.Is(err, sql.ErrNoRows) {
		w, err := l.e.working(agent)
		return w["turn_running"] == true, err
	}
	return WorkingOf(view)["turn_running"] == true, err
}

// found is an item read by its id as a line.
func (l *LiveChat) found(it map[string]any, agent string, ok bool, err error) (ChatLine, bool, error) {
	if err != nil || !ok {
		return ChatLine{}, false, err
	}
	return l.item(agent, it), true, nil
}

// Reply is the reply item id as a line; false when there is no such reply.
func (l *LiveChat) Reply(id int64) (ChatLine, bool, error) {
	return l.found(l.e.ReplyItem(id))
}

// Events are the events ids as lines, one that is none as not listed in the chat of the agent it is by.
func (l *LiveChat) Events(ids []int64) ([]ChatLine, error) {
	evs, err := query(l.e.DB, eventLineSelect+" WHERE id IN ("+sqltext.Marks(len(ids))+") ORDER BY id", db.Args(ids)...)
	if err != nil {
		return nil, err
	}
	var out []ChatLine
	label := func(a string) string { return team.AccountName(l.e.DB, l.e.Home, a) }
	for _, ev := range evs {
		it, agent, ok := eventLineOf(ev, label)
		switch {
		case ok && HasChat(agent):
			out = append(out, l.item(agent, it))
		case !ok && HasChat(ev.str("agent")):
			out = append(out, ChatLine{Agent: ev.str("agent"), Item: true, ID: itemID(ev.i("ts"), itemTask, ev.i("id"))})
		}
	}
	return out, nil
}

// Changed are the lines another event of ids changes: the earlier events, up to seen, whose comment it edited or put a turn with, or whose
// task it renamed, as a merge does the kept one; and the messages that name a task it renamed or merged, carry its brief it edited or answer
// that one, offer a person the actions of one whose state or assignee it changed, or are the message a task was opened from.
func (l *LiveChat) Changed(ids []int64, seen int64) (events, messages []int64, err error) {
	evs, err := query(l.e.DB, "SELECT id, kind, payload FROM events WHERE id IN ("+sqltext.Marks(len(ids))+") ORDER BY id", db.Args(ids)...)
	if err != nil {
		return nil, nil, err
	}
	kinds := append(lineKinds(), "task_turn_pop", "task_unblocked")
	add := func(to *[]int64, q sqltext.SQL, args ...any) {
		if err != nil {
			return
		}
		var more []int64
		more, err = db.IDs(l.e.DB, q, args...)
		*to = append(*to, more...)
	}
	for _, ev := range evs {
		p := decodeObject(ev.str("payload"))
		tid, ok := rpc.AsInt(p["task_id"])
		if !ok {
			continue
		}
		tasks := []int64{tid}
		_, all := p["title"].(map[string]any) // every line that names the tasks changes
		if into, ok := rpc.AsInt(p["into"]); ok && ev.str("kind") == "merge_task" {
			tasks, all = append(tasks, into), true
		}
		_, brief := p["body"].(map[string]any)
		edited := strings.HasPrefix(ev.str("kind"), "comment_") && ev.str("kind") != "comment_add" // a message that forwards it is listed once it is gone
		earlier := "SELECT id FROM events WHERE kind IN (" + sqltext.Marks(len(kinds)) + ") AND " + eventTask + " = ? AND id <= ?"
		if comment, ok := rpc.AsInt(p["comment"]); ok && ev.str("kind") != "comment_add" {
			add(&events, earlier+" AND json_extract(payload, '$.comment') = ?", append(anySlice(kinds), tid, seen, comment)...)
		}
		for _, tid := range tasks {
			if all {
				add(&events, earlier, append(anySlice(kinds), tid, seen)...)
			}
			var linked sqltext.SQL = "SELECT r.id FROM task_requests l JOIN requests r ON r.id = l.request_id WHERE l.task_id = ?"
			if brief {
				add(&messages, "SELECT id FROM requests WHERE parent_id IN ("+linked+")", tid)
			}
			if !all && !brief && !edited { // a message to anyone else names the task alone
				linked += " AND " + actor.PersonSQL("r.target")
			}
			add(&messages, linked, tid)
			add(&messages, "SELECT from_request FROM tasks WHERE id = ? AND from_request IS NOT NULL", tid)
		}
		if asked, ok := p["request"].(map[string]any); ok {
			add(&messages, "SELECT from_request FROM tasks WHERE id IN (?, ?) AND from_request IS NOT NULL", asked["old"], asked["new"])
		}
	}
	return events, messages, err
}

// Prompt is the prompt block id as a line; false when there is no such block.
func (l *LiveChat) Prompt(id int64) (ChatLine, bool, error) {
	return l.found(l.e.PromptItem(id))
}

// Start is the session start id as a line; false for one the chat does not mark, and until its session id is known.
func (l *LiveChat) Start(id int64) (ChatLine, bool, error) {
	return l.found(l.e.SessionItem(id))
}

// Bash are the commands agent's sessions ran from second from on, of the sessions a person's ! line went to since, as lines, and the ! lines
// whose output is still to come.
func (l *LiveChat) Bash(agent string, from int64) (lines []ChatLine, waiting []int64, err error) {
	ran, err := l.e.bashByLine(agent, from, math.MaxInt64)
	if err != nil {
		return nil, nil, err
	}
	ps := l.of(agent)
	for _, b := range ran {
		if b.ran.At < from {
			continue
		}
		line := l.item(agent, bashItemOf(b.ran, b.line.i("id")))
		if b.line != nil { // what a line printed is in the line's part
			line.Line["part"] = ps.at[ps.ofMessage(b.line.i("ts"), b.line.i("id"))].id
			if !b.ran.Done {
				waiting = append(waiting, b.line.i("id"))
			}
		}
		lines = append(lines, line)
	}
	return lines, waiting, nil
}

// Tasks are, for each of lines, the rows of the tasks it names, as tasks.list gives them to the owner: the board is read once for all.
func (l *LiveChat) Tasks(lines []ChatLine) ([][]any, error) {
	named := make([][]int64, len(lines))
	var all []int64
	for i, line := range lines {
		switch {
		case line.Line == nil: // taken back
		case line.Item:
			named[i] = namedTasks(nil, []any{line.Line})
		default:
			named[i] = namedTasks([]any{line.Line}, nil)
		}
		all = append(all, named[i]...)
	}
	slices.Sort(all)
	rows, err := l.e.Tasks(slices.Compact(all))
	if err != nil {
		return nil, err
	}
	out := make([][]any, len(lines))
	for i, ids := range named {
		for _, id := range ids {
			if t := rows[id]; t != nil {
				out[i] = append(out[i], t)
			}
		}
	}
	return out, nil
}
