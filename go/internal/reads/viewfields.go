package reads

import (
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/data/agenthost"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/status"
)

// Wall is what holds back a wake that is due: the account that would wake the agent.
type Wall struct {
	Account string
	// Clock is when the account's window rolls over, unix seconds; 0 when it is not known or the wait is for a slot, not a window.
	Clock   int64
	Assumed bool
}

// viewFields are the fields of an agent's view that are read from the board, the team files and the lifecycle, not stored with it
// (AgentView kind, task_role, task_count, ready, waits_on, steps, wall, fire, config_error). One builder for agents.list, agent.get and the working line.
type viewFields struct {
	taskCount map[string]int
	// ready is the agents whose current task is queued and held by no open blocker.
	ready map[string]bool
	// lastToFounder is each agent's newest request to the founder, whatever became of it; founderUnread counts those the founder has
	// not yet seen (past the for_you_seen cursor, as `hl inbox` counts them).
	lastToFounder map[string]map[string]any
	founderUnread map[string]int
	// founderSeen is each agent's for_you_seen cursor.
	founderSeen map[string]int64
	waits       map[string]*waitsOn
	later       map[int64]map[string]any
	// steps is the step count of each open task given by the agent acting on it, as task.get answers its todo.
	steps map[int64]map[string]any
}

// viewFields reads the board once for every agent; the daemon's reads share what one of them built until a table under it changes
// (ViewCache). The fields are read only: a view takes a copy of what it puts on.
func (e *Env) viewFields() (*viewFields, error) {
	now := time.Now()
	key := ""
	if e.Views != nil {
		key = viewKey(e.DB, e.person())
		if f := e.Views.get(key, now); f != nil {
			return f, nil
		}
		e.Views.building.Lock()
		defer e.Views.building.Unlock()
		if f := e.Views.get(key, now); f != nil {
			return f, nil
		}
	}
	f, err := e.buildViewFields()
	if err == nil {
		e.Views.put(key, now, f)
	}
	return f, err
}

func (e *Env) buildViewFields() (*viewFields, error) {
	open, err := e.openTasks()
	if err != nil {
		return nil, err
	}
	b, err := e.loadBoard()
	if err != nil {
		return nil, err
	}
	blocked := b.blocked
	f := &viewFields{taskCount: map[string]int{}, ready: map[string]bool{}, lastToFounder: map[string]map[string]any{},
		founderUnread: map[string]int{}, founderSeen: map[string]int64{}}
	if err := e.founderFields(f); err != nil {
		return nil, err
	}
	if f.later, err = e.putOffTasks(); err != nil {
		return nil, err
	}
	if f.waits, err = e.agentWaits(open, b, f.later); err != nil {
		return nil, err
	}
	if f.steps, err = e.openSteps(open); err != nil {
		return nil, err
	}
	for _, t := range open {
		owner, id := t.str("owner"), t.i("id")
		state := b.state(t)
		// The task the owner holds always counts; another counts when it is the owner's to act on now: not a draft, not on
		// someone else's turn, not blocked.
		if id == b.current[owner] || (state != "draft" && t.str("acting") == owner && !blocked[id]) {
			f.taskCount[owner]++
		}
		if id == b.current[owner] && state == "queued" && !blocked[id] {
			f.ready[owner] = true
		}
	}
	return f, nil
}

// founderFields reads what each agent last said to the person the reads are for and how much of its mailbox they have not seen.
func (e *Env) founderFields(f *viewFields) error {
	last, err := query(e.DB, "SELECT requester, ts, body FROM requests WHERE target = ? AND id IN "+
		"(SELECT MAX(id) FROM requests WHERE target = ? GROUP BY requester)", e.person(), e.person())
	if err != nil {
		return err
	}
	for _, r := range last {
		f.lastToFounder[r.str("requester")] = map[string]any{"text": r.str("body"), "at": ts(r.i("ts"))}
	}
	rows, err := e.mailboxRows()
	if err != nil {
		return err
	}
	seen := map[string]int64{}
	for _, m := range rows {
		cur, ok := seen[m.from]
		if !ok {
			cr, err := queryOne(e.DB, "SELECT row_id FROM cursors WHERE name = ?", db.ForYouSeenOf(e.person())+m.from)
			if err != nil {
				return err
			}
			cur = cr.i("row_id")
			seen[m.from] = cur
		}
		if m.id > cur && m.comment == 0 { // an ask a comment raised has a card of its own
			f.founderUnread[m.from]++
		}
	}
	prefix := db.ForYouSeenOf(e.person())
	cursors, err := query(e.DB, "SELECT name, row_id FROM cursors WHERE name GLOB ? || '*'", prefix)
	if err != nil {
		return err
	}
	for _, c := range cursors {
		f.founderSeen[strings.TrimPrefix(c.str("name"), prefix)] = c.i("row_id")
	}
	return nil
}

// viewCtx is what the fields of every agent's view are read from, read once for one read of the views: the roster remembers each
// agent's settings, and the agent_state rows are read as a set.
type viewCtx struct {
	*viewFields
	roster *team.Roster
	team   *team.Team // nil when the team cannot be read: every agent then does work
	ids    map[string]Ident
	states map[string]*db.AgentState
	nodes  map[string]string
	// delivery answers the lifecycle's side of every agent in this read: its shared readings (the accounts' load) are taken once for all.
	delivery Delivery
	// taskWaits is taskWaits, read at the first status line.
	taskWaits map[string][]any
	// placed is the node_sessions rows by agent and self this machine's node id, read at the first status line (addPlaces).
	placed map[string]string
	self   string
}

func (e *Env) viewCtx() (*viewCtx, error) {
	f, err := e.viewFields()
	t, _ := team.LoadTeam(e.Home)
	ids, idErr := Idents(e.DB)
	roster := team.NewRoster(e.Home).Remembering()
	roster.Models = sync.OnceValue(func() map[string][]agent.Model { return team.ToolModels(e.Home) })
	x := &viewCtx{viewFields: f, roster: roster, team: t, ids: ids, states: map[string]*db.AgentState{},
		nodes: map[string]string{}, delivery: e.Delivery}
	if sd, ok := e.Delivery.(scopedDelivery); ok {
		x.delivery = sd.Scoped()
	}
	states, stErr := db.AllAgentStates(e.DB)
	for _, s := range states {
		x.states[s.Agent] = s
	}
	// An open session's machine comes first, then its open task's placement, workspace and last session. One that never ran has none.
	nodes, nodeErr := query(e.DB, `SELECT s.agent, COALESCE(CASE WHEN COALESCE(s.terminal, '') != '' THEN NULLIF(s.node, '') END,
		NULLIF(t.device, ''), NULLIF(w.machine, ''), s.node) AS node FROM agent_state s
		LEFT JOIN agents a ON s.agent = 'a' || a.id LEFT JOIN workspaces w ON w.id = a.workspace
		LEFT JOIN tasks t ON t.id = s.current_task AND t.done_evidence IS NULL AND t.discarded_by IS NULL
		WHERE COALESCE(s.node, '') != ''`)
	for _, r := range nodes {
		x.nodes[r.str("agent")] = r.str("node")
	}
	return x, errors.Join(err, idErr, stErr, nodeErr)
}

// addFields puts the fields on a decoded view.
func (e *Env) addFields(name string, view map[string]any, x *viewCtx) error {
	cfg, cfgErr := x.roster.Read(name)
	view["config_error"] = nil
	view["chat_only"] = false
	if cfgErr != nil {
		view["config_error"] = oneline(cfgErr.Error())
	} else {
		view["kind"] = team.Kind(cfg)
		view["chat_only"] = e.chatOnly(cfg)
		if effort, ok := view["effort"].(string); ok { // as its settings show it: the one its model takes
			vendor, _, _ := team.Parts(cfg)
			view["effort"] = x.roster.LaunchEffort(vendor, team.Config{"model": cfg["model"], "effort": effort})
		}
	}
	view["template"] = nil
	if t := agentTemplateView(x.ids[name], cfg); t != nil {
		view["template"] = t
	}
	view["task_role"] = x.team.TaskRole(name)
	view["task_count"] = x.taskCount[name]
	view["last_to_founder"], view["founder_unread"], view["founder_seen"] = nil, x.founderUnread[name], x.founderSeen[name]
	if m := x.lastToFounder[name]; m != nil {
		view["last_to_founder"] = maps.Clone(m)
	}
	view["ready"] = x.ready[name] && screenIdle(view["state"])
	view["waits_on"] = nil
	if !working(view) {
		view["waits_on"] = x.waits[name].wire()
	}
	hideLaterStatus(view, x.later)
	view["steps"] = nil
	if t, ok := view["task"].(map[string]any); ok {
		if n, ok := t["id"].(json.Number); ok {
			if id, err := n.Int64(); err == nil && x.steps[id] != nil {
				view["steps"] = maps.Clone(x.steps[id])
			}
		}
	}
	row := x.states[name]
	if e.Headless != nil {
		view["session_mode_now"] = nil
		if mode := team.SessionModeNow(row, func(h string) bool { return e.Headless(name, h) }); mode != "" {
			view["session_mode_now"] = mode
		}
	}
	if x.delivery == nil {
		// No lifecycle here to say: the wall and fire the stored view holds stand.
		for _, k := range []string{"wall", "fire"} {
			if _, has := view[k]; !has {
				view[k] = nil
			}
		}
		return nil
	}
	view["wall"], view["fire"] = nil, nil
	if row != nil {
		if err := e.addWall(x.delivery, name, view, row); err != nil {
			return err
		}
		if account, _ := view["account"].(string); account != "" && cfgErr == nil && len(cfg) > 0 {
			if t, err := x.delivery.Trigger(e.DB, name, row, account); err != nil {
				return err
			} else if t.Fired {
				view["fire"] = t.Kind
			}
		}
	}
	return nil
}

// hideLaterStatus also filters the stored task status, which clients use when waits_on is absent.
func hideLaterStatus(view map[string]any, later map[int64]map[string]any) {
	st, ok := view["status"].(map[string]any)
	if !ok || st["reason"] != status.Task {
		return
	}
	tasks, ok := st["tasks"].([]any)
	if !ok {
		return
	}
	kept := make([]any, 0, len(tasks))
	for _, task := range tasks {
		number, ok := task.(json.Number)
		id, err := number.Int64()
		if !ok || err != nil || later[id] == nil {
			kept = append(kept, task)
		}
	}
	if len(kept) == len(tasks) {
		return
	}
	st["tasks"] = kept
	if len(kept) == 0 {
		st["state"], st["reason"], st["text"] = status.Idle, status.None, "idle"
	} else {
		st["text"] = "waiting on tasks"
	}
}

// addWall puts what holds back a wake that is due on a view.
func (e *Env) addWall(d Delivery, name string, view map[string]any, row *db.AgentState) error {
	w, err := d.Wall(e.DB, name, row)
	if err != nil || w == nil {
		return err
	}
	var clock any
	if w.Clock != 0 {
		clock = w.Clock
	}
	view["wall"] = map[string]any{"account": w.Account, "clock": clock, "assumed": w.Assumed}
	return nil
}

// screenIdle is whether a stored wire word is drawn IDLE: idle, no_terminal and any word not named here.
func screenIdle(word any) bool {
	switch word {
	case "running", "queued", "parked", "waiting", "stalled":
		return false
	}
	return true
}

// openSteps is the step count of each open task whose count was given by the agent acting on it now.
func (e *Env) openSteps(open []row) (map[int64]map[string]any, error) {
	todos, err := e.openTodos(open)
	if err != nil {
		return nil, err
	}
	out := map[int64]map[string]any{}
	for id, todo := range todos {
		out[id] = map[string]any{"done": todo.Done, "total": todo.Total}
	}
	return out, nil
}

// chatOnly is whether cfg's runtime has no terminal launch line: the driver's own mark, the one a launch reads.
func (e *Env) chatOnly(cfg team.Config) bool {
	vendor, _, _ := team.Parts(cfg)
	driver, ok := agent.New(vendor, agenthost.Host(e.Home))
	return ok && agent.ChatOnly(driver)
}
