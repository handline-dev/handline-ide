package reads

import (
	"database/sql"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/requestref"
)

const (
	numbersDaysMax = 90
	numbersKeepS   = 600 // how long a past day's numbers are kept before they are read again
)

// waitSources is where each need a turn row counts by (needs) is counted from as a decision asked of the person; a need added there
// without a source here fails its test.
var waitSources = map[string]string{
	NeedApproval:   "a turn pushed to the person on a Ready, its comment the Ready's",
	NeedDecision:   "any other turn pushed to the person, and an ask to them that names no comment",
	NeedQuestion:   "an ask to the person in a comment",
	NeedPermission: "a permission prompt raised by an agent of theirs",
	NeedProposal:   "a proposal an agent raised while they own the machine",
}

// report.numbers: for each of the last days local days, oldest first, how long work waited on the person and how their visits went,
// the decisions asked of them, the median cost of a task finished, and the machines that ran agent work; and the working machines now.
func (e *Env) reportNumbers(_ *rpc.Conn, params map[string]any) (any, error) {
	days, ok := rpc.AsInt(params["days"])
	if !ok || days < 1 || days > numbersDaysMax {
		return nil, rpc.BadParam(fmt.Sprintf("days is a number from 1 to %d", numbersDaysMax), "days")
	}
	return e.numbers(time.Now(), int(days))
}

// numbersKey is one day of one person's numbers in one database.
type numbersKey struct {
	db     *sql.DB
	person string
	day    int64
}

// keptDay is a past day's numbers and when they were read.
type keptDay struct {
	at  int64
	day map[string]any
}

// numbersKept holds past days for numbersKeepS: a day that ended changes only slowly (a call a runner files late, a child task's spend,
// a task reopened), so the screen reads them at most that old and a whole month is not priced again on every open.
var numbersKept sync.Map

func (e *Env) numbers(now time.Time, days int) (map[string]any, error) {
	y, m, d := now.Date()
	bounds := make([]int64, days+1)
	for i := range bounds {
		bounds[i] = time.Date(y, m, d-days+1+i, 0, 0, 0, 0, now.Location()).Unix()
	}
	today := bounds[days-1]
	out := make([]any, days)
	first := days
	for i := range out {
		if v, ok := numbersKept.Load(numbersKey{e.DB, e.person(), bounds[i]}); ok && now.Unix()-v.(keptDay).at < numbersKeepS {
			out[i] = v.(keptDay).day
		} else if first == days {
			first = i
		}
	}
	if first < days {
		fresh, err := e.dayNumbers(bounds[first:], now.Location())
		if err != nil {
			return nil, err
		}
		for i, v := range fresh {
			out[first+i] = v
			if bounds[first+i] < today {
				numbersKept.Store(numbersKey{e.DB, e.person(), bounds[first+i]}, keptDay{now.Unix(), v})
			}
		}
	}
	working, err := queryOne(e.DB, "SELECT COUNT(*) AS n FROM nodes WHERE working = 1")
	if err != nil {
		return nil, err
	}
	return map[string]any{"days": out, "working_machines": working.i("n")}, nil
}

// dayNumbers is each day of bounds as the contract's NumbersDay.
func (e *Env) dayNumbers(bounds []int64, zone *time.Location) ([]map[string]any, error) {
	asked, err := e.waitsByDay(bounds)
	if err != nil {
		return nil, err
	}
	done, err := e.doneByDay(bounds)
	if err != nil {
		return nil, err
	}
	machines, err := machinesByDay(e.DB, bounds)
	if err != nil {
		return nil, err
	}
	end := bounds[len(bounds)-1]
	waits, turned, err := personWaits(e.DB, e.person(), end)
	if err != nil {
		return nil, err
	}
	visits, err := personVisits(e.DB, e.person(), bounds[0], end)
	if err != nil {
		return nil, err
	}
	waited := waitedByDay(waits, visits, bounds)
	unasked, err := unaskedShare(e.DB, turned, bounds)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(bounds)-1)
	for i := range out {
		by, total := map[string]any{}, 0
		for _, n := range needs {
			by[n] = asked[i][n]
			total += asked[i][n]
		}
		var cost any
		if done[i].Tasks > 0 {
			cost = done[i].Median
		}
		out[i] = waited[i].fields()
		for k, v := range map[string]any{"day": time.Unix(bounds[i], 0).In(zone).Format(time.DateOnly), "decisions": total, "by": by,
			"finished": done[i].Tasks, "median_usd": cost, "machines": machines[i], "unasked_share": unasked[i]} {
			out[i][k] = v
		}
	}
	return out, nil
}

// doneByDay is, for each day of bounds, the tasks finished in it, not discarded, that any call was charged to, and the median of what
// they cost as the task page's spent line has it (TaskSpend: children included).
func (e *Env) doneByDay(bounds []int64) ([]usage.Done, error) {
	finished, err := query(e.DB, "SELECT id, done_at FROM tasks WHERE done_at >= ? AND done_at < ? AND discarded_at IS NULL",
		bounds[0], bounds[len(bounds)-1])
	if err != nil {
		return nil, err
	}
	ids := make([]int64, len(finished))
	byDay := make([][]int64, len(bounds)-1)
	for i, t := range finished {
		ids[i] = t.i("id")
		if d := dayIndex(bounds, t.i("done_at")); d >= 0 {
			byDay[d] = append(byDay[d], ids[i])
		}
	}
	spend, err := e.usageEnv().TaskSpend(e.DB, ids)
	if err != nil {
		return nil, err
	}
	out := make([]usage.Done, len(byDay))
	for d, tids := range byDay {
		out[d] = usage.PaidMedian(spend, tids)
	}
	return out, nil
}

// dayIndex is the day of bounds at falls in, -1 outside them.
func dayIndex(bounds []int64, at int64) int {
	i := sort.Search(len(bounds), func(i int) bool { return bounds[i] > at }) - 1
	if i >= len(bounds)-1 {
		return -1
	}
	return i
}

// waitsByDay is, for each day of bounds, each need's count of the waits put on the person in it (waitSources). A Ready the land gate
// approved itself pushes no turn, so it is not one.
func (e *Env) waitsByDay(bounds []int64) ([]map[string]int, error) {
	out := make([]map[string]int, len(bounds)-1)
	for i := range out {
		out[i] = map[string]int{}
	}
	from, to, person := bounds[0], bounds[len(bounds)-1], e.person()
	add := func(at int64, need string) {
		if i := dayIndex(bounds, at); i >= 0 {
			out[i][need]++
		}
	}
	pushes, err := query(e.DB, "SELECT ts, "+eventTask+" AS task, json_extract(payload, '$.comment') AS comment FROM events "+
		"WHERE kind = 'task_turn_push' AND ts >= ? AND ts < ? AND json_valid(payload) AND json_extract(payload, '$.to') = ?", from, to, person)
	if err != nil {
		return nil, err
	}
	readyOf, err := e.readyComments(pushes)
	if err != nil {
		return nil, err
	}
	pushed := map[int64]bool{}
	for _, p := range pushes {
		need := NeedDecision
		if c := p.i("comment"); c != 0 {
			pushed[c] = true
			if readyOf[[2]int64{p.i("task"), c}] {
				need = NeedApproval
			}
		}
		add(p.i("ts"), need)
	}
	// An ask to the person, not a say and not their own todo; one in a comment a turn push already counted is the same wait.
	asks, err := query(e.DB, "SELECT ts, COALESCE(comment_id, 0) AS comment FROM requests WHERE target = ? AND ts >= ? AND ts < ? "+
		"AND COALESCE(kind, '') != 'say' AND requester != target", person, from, to)
	if err != nil {
		return nil, err
	}
	for _, r := range asks {
		switch c := r.i("comment"); {
		case c == 0:
			add(r.i("ts"), NeedDecision)
		case !pushed[c]:
			add(r.i("ts"), NeedQuestion)
		}
	}
	prompts, err := query(e.DB, "SELECT agent, first_seen, kind FROM prompt_blocks WHERE first_seen >= ? AND first_seen < ?", from, to)
	if err != nil {
		return nil, err
	}
	for _, p := range prompts {
		whose, err := requestref.PromptPerson(e.DB, p.str("agent"))
		if err != nil {
			return nil, err
		}
		if whose != person {
			continue
		}
		need := NeedDecision
		if p.str("kind") == "permission" {
			need = NeedPermission
		}
		add(p.i("first_seen"), need)
	}
	owner, err := e.personIsOwner()
	if err != nil || !owner {
		return out, err // proposals reach only the owner (ForYou)
	}
	// An agent's proposal waits for the owner from the call that raised it; the owner's own is applied at once and asks nothing.
	// A write's event is kept at once, so its ids run with its times: the walk back from the newest stops at the first before from.
	const writes = "kind = 'rpc_write' AND " + eventTask + " IS NULL"
	raised, err := query(e.DB, "SELECT ts FROM events WHERE "+writes+" AND id > COALESCE((SELECT id FROM events WHERE "+writes+
		" AND ts < ? ORDER BY id DESC LIMIT 1), 0) AND ts >= ? AND ts < ? AND json_valid(payload) "+
		"AND json_extract(payload, '$.method') = 'proposal.propose' AND json_extract(payload, '$.actor.kind') = 'agent'", from, from, to)
	if err != nil {
		return nil, err
	}
	for _, r := range raised {
		add(r.i("ts"), NeedProposal)
	}
	return out, nil
}

// readyComments is the (task, comment) of each Ready on the tasks pushes name.
func (e *Env) readyComments(pushes []row) (map[[2]int64]bool, error) {
	out := map[[2]int64]bool{}
	var ids []int64
	seen := map[int64]bool{}
	for _, p := range pushes {
		if t := p.i("task"); t != 0 && !seen[t] {
			seen[t] = true
			ids = append(ids, t)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := query(e.DB, "SELECT "+eventTask+" AS task, json_extract(payload, '$.comment') AS comment FROM events WHERE kind = ? AND "+
		eventTask+" IN ("+sqltext.Marks(len(ids))+")", append([]any{db.ReadyKind}, db.Args(ids)...)...)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[[2]int64{r.i("task"), r.i("comment")}] = true
	}
	return out, nil
}

// machinesByDay is, for each day of bounds, the number of machines whose agents made a call in it; nil for a day whose calls name none.
func machinesByDay(q db.Q, bounds []int64) ([]any, error) {
	out := make([]any, len(bounds)-1)
	counts := make([]map[string]bool, len(out))
	rows, err := q.Query("SELECT DISTINCT ts / 900, node FROM token_calls WHERE ts >= ? AND ts < ? AND node != ''", bounds[0], bounds[len(bounds)-1])
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var quarter int64
		var node string
		if err := rows.Scan(&quarter, &node); err != nil {
			return nil, err
		}
		i := dayIndex(bounds, quarter*900) // every zone is a whole number of quarter hours off UTC
		if i < 0 {
			continue
		}
		if counts[i] == nil {
			counts[i] = map[string]bool{}
		}
		counts[i][node] = true
	}
	for i, c := range counts {
		if c != nil {
			out[i] = int64(len(c))
		}
	}
	return out, rows.Err()
}
