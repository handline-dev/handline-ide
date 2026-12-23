package usage

import (
	"database/sql"
	"errors"
	"sort"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/paths"
)

// Who a call is charged to, by the time it was made, so the answer does not depend on when the call is read. Its agent: the one a status
// file or resume id names, else the session's hook events (a session from before a restart). Its task: the newest delivery that reached the
// agent since the session's last Stop and names a task (given, handed on, a comment told), unless the agent closed or handed it on since;
// else the task the agent last got as its assignee, while not closed, discarded, blocked or handed on; else none.

// deliveryWindowS bounds how far back an agent's deliveries are read: as long as calls are kept.
const deliveryWindowS = TokenRetentionDays * 86400

// Charge is the agent and task (0 for none) a call is charged to.
type Charge struct {
	Agent string
	Task  int64
}

type delivery struct {
	at, task int64
	given    bool // a task delivery, not a comment told: the agent's to hold if it was the task's assignee then
}

type taskLife struct {
	owner    string
	ends     []int64            // done, discarded, blocked
	handoffs []handoff          // oldest first
	leftBy   map[string][]int64 // handed on by an agent, when
}

type handoff struct {
	at       int64
	from, to string
}

// Charger answers Charge for calls, reading each session, agent and task once.
type Charger struct {
	q          db.Q
	now        int64
	known      map[string]string // session -> agent, from status files and resume ids
	agentOf    map[string]string
	stops      map[string][]int64
	deliveries map[string][]delivery
	tasks      map[int64]*taskLife
}

// NewCharger is a Charger over the board q.
func (e *Env) NewCharger(q db.Q) (*Charger, error) {
	c := &Charger{q: q, now: int64(e.now()), known: map[string]string{}, agentOf: map[string]string{}, stops: map[string][]int64{},
		deliveries: map[string][]delivery{}, tasks: map[int64]*taskLife{}}
	rows, err := q.Query("SELECT agent, COALESCE(resume_session, '') FROM agent_state")
	if err != nil {
		return nil, err
	}
	resume := map[string]string{}
	for rows.Next() {
		var agent, sess string
		if err := rows.Scan(&agent, &sess); err != nil {
			rows.Close()
			return nil, err
		}
		resume[agent] = sess
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, agent := range paths.ListAgents(e.Home) {
		if s := resume[agent]; s != "" {
			c.known[s] = agent
		}
		if s := statusSession(paths.AgentStatusFile(e.Home, agent)); s != "" {
			c.known[s] = agent
		}
	}
	return c, nil
}

// At is the charge of a call its session made at ts.
func (c *Charger) At(session string, ts int64) (Charge, error) {
	agent, err := c.agent(session)
	if err != nil || agent == "" {
		return Charge{}, err
	}
	ds, err := c.delivered(agent)
	if err != nil {
		return Charge{}, err
	}
	stops, err := c.stopsOf(agent, session)
	if err != nil {
		return Charge{}, err
	}
	var turn int64 // the session's last Stop before ts
	if i := sort.Search(len(stops), func(i int) bool { return stops[i] >= ts }); i > 0 {
		turn = stops[i-1]
	}
	n := sort.Search(len(ds), func(i int) bool { return ds[i].at > ts })
	for i := n - 1; i >= 0 && ds[i].at >= turn; i-- {
		if ds[i].task == 0 {
			continue
		}
		left, err := c.left(agent, ds[i].task, ds[i].at, ts)
		if err != nil {
			return Charge{}, err
		}
		if !left {
			return Charge{agent, ds[i].task}, nil
		}
		break
	}
	for i := n - 1; i >= 0; i-- {
		if !ds[i].given {
			continue
		}
		life, err := c.life(ds[i].task)
		if err != nil {
			return Charge{}, err
		}
		if life.ownerAt(ds[i].at) != agent { // a turn on a task it does not own
			continue
		}
		left, err := c.left(agent, ds[i].task, ds[i].at, ts)
		if err != nil {
			return Charge{}, err
		}
		if left {
			return Charge{Agent: agent}, nil
		}
		return Charge{agent, ds[i].task}, nil
	}
	return Charge{Agent: agent}, nil
}

func (c *Charger) agent(session string) (string, error) {
	if a, ok := c.agentOf[session]; ok {
		return a, nil
	}
	a := c.known[session]
	if a != "" {
		c.agentOf[session] = a
		return a, nil
	}
	err := c.q.QueryRow("SELECT agent FROM events WHERE kind IN ('SessionStart', 'UserPromptSubmit', 'chat_session') AND json_valid(payload) "+
		"AND json_extract(payload, '$.session_id') = ? ORDER BY id DESC LIMIT 1", session).Scan(&a)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	if err != nil {
		return "", err
	}
	c.agentOf[session] = a
	return a, nil
}

func (c *Charger) stopsOf(agent, session string) ([]int64, error) {
	if s, ok := c.stops[session]; ok {
		return s, nil
	}
	// The session's first hook opens its first turn: a delivery from an earlier session is no turn of it.
	s, err := db.IDs(c.q, "SELECT MIN(ts) FROM events WHERE kind IN ('SessionStart', 'UserPromptSubmit', 'chat_session') AND json_valid(payload) "+
		"AND json_extract(payload, '$.session_id') = ? HAVING MIN(ts) IS NOT NULL UNION ALL "+
		"SELECT ts FROM events WHERE kind = 'Stop' AND agent = ? AND json_valid(payload) "+
		"AND json_extract(payload, '$.session_id') = ? ORDER BY 1", session, agent, session)
	if err != nil {
		return nil, err
	}
	c.stops[session] = s
	return s, nil
}

// delivered is what reached agent lately (typed into it, or landed there another way), oldest first, with the task each names: a comment told names the comment's task.
func (c *Charger) delivered(agent string) ([]delivery, error) {
	if ds, ok := c.deliveries[agent]; ok {
		return ds, nil
	}
	told := map[int64]int64{} // request -> the task of the comment it told
	rows, err := c.q.Query("SELECT t.request_id, m.task_id FROM comment_tells t JOIN task_comments m ON m.id = t.comment_id WHERE t.reader = ?", agent)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var req, task int64
		if err := rows.Scan(&req, &task); err != nil {
			rows.Close()
			return nil, err
		}
		told[req] = task
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = c.q.Query("SELECT r.id, COALESCE(r.typed_at, r.landed_at) AS at, COALESCE(r.kind, ''), "+
		"COALESCE((SELECT MIN(l.task_id) FROM task_requests l WHERE l.request_id = r.id), 0) "+
		"FROM requests r WHERE r.target = ? AND COALESCE(r.typed_at, r.landed_at) >= ? ORDER BY at, r.id",
		agent, c.now-deliveryWindowS)
	if err != nil {
		return nil, err
	}
	var ds []delivery
	for rows.Next() {
		var d delivery
		var kind string
		var id, linked int64
		if err := rows.Scan(&id, &d.at, &kind, &linked); err != nil {
			rows.Close()
			return nil, err
		}
		tt := told[id]
		d.task = linked
		if tt != 0 {
			d.task = tt
		}
		d.given = tt == 0 && linked != 0 && kind == "task"
		ds = append(ds, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	c.deliveries[agent] = ds
	return ds, nil
}

// left is whether agent stopped holding task in [from, to): the task closed, was discarded or blocked, or the agent handed it on.
func (c *Charger) left(agent string, task, from, to int64) (bool, error) {
	life, err := c.life(task)
	if err != nil {
		return false, err
	}
	for _, list := range [][]int64{life.ends, life.leftBy[agent]} {
		for _, at := range list {
			if at >= from && at < to {
				return true, nil
			}
		}
	}
	return false, nil
}

func (c *Charger) life(task int64) (*taskLife, error) {
	if l, ok := c.tasks[task]; ok {
		return l, nil
	}
	l := &taskLife{leftBy: map[string][]int64{}}
	var done, discarded sql.NullInt64
	err := c.q.QueryRow("SELECT owner, done_at, discarded_at FROM tasks WHERE id = ?", task).Scan(&l.owner, &done, &discarded)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	for _, v := range []sql.NullInt64{done, discarded} {
		if v.Valid {
			l.ends = append(l.ends, v.Int64)
		}
	}
	// An owner edit moves the task as a handoff does.
	rows, err := c.q.Query("SELECT ts, kind, COALESCE(json_extract(payload, '$.from'), json_extract(payload, '$.owner.old'), ''), "+
		"COALESCE(json_extract(payload, '$.to'), json_extract(payload, '$.owner.new'), '') "+
		"FROM events WHERE kind IN ('task_handoff', 'block_task', 'edit_task') AND CASE WHEN json_valid(payload) THEN json_extract(payload, '$.task_id') END = ? "+
		"ORDER BY ts, id", task)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var h handoff
		var kind string
		if err := rows.Scan(&h.at, &kind, &h.from, &h.to); err != nil {
			return nil, err
		}
		switch {
		case kind == "block_task":
			l.ends = append(l.ends, h.at)
			continue
		case h.to == "": // an edit of something else
			continue
		}
		l.handoffs = append(l.handoffs, h)
		l.leftBy[h.from] = append(l.leftBy[h.from], h.at)
	}
	c.tasks[task] = l
	return l, rows.Err()
}

// ownerAt is who held the task at t, by its handoffs: the last one's receiver before t, else the first one's giver, else its owner.
func (l *taskLife) ownerAt(t int64) string {
	owner := l.owner
	if len(l.handoffs) > 0 {
		owner = l.handoffs[0].from
	}
	for _, h := range l.handoffs {
		if h.at > t {
			break
		}
		owner = h.to
	}
	return owner
}
