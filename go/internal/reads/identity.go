package reads

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/movestate"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

// Ident is who an agent is, as its view says it: its name within its workspace, the workspace's key, its owner's key, and for a temp
// the key of the agent it was hired from ("" for an agent of its own), the task it is at work on (0 when idle), its group in the workspace
// (0 for none; a seat's is its agent's), and its look (nil until the daemon gave it one).
type Ident struct {
	Name, Workspace, Owner, HiredFrom string
	// Template and Job are the keys of the team template and job the agent was hired from, "" for an agent made by hand.
	Template, Job   string
	HiredFor, Group int64
	Look            *team.Look
}

// Idents is every agent's Ident by its key.
func Idents(q db.Q) (map[string]Ident, error) {
	rs, err := q.Query("SELECT id, name, workspace, owner, COALESCE(hired_from, ''), COALESCE(hired_for, 0), COALESCE(agent_group, 0), look, COALESCE(template, ''), COALESCE(job, '') FROM agents")
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	out := map[string]Ident{}
	for rs.Next() {
		var id, ws int64
		var it Ident
		var look sql.NullString
		if err := rs.Scan(&id, &it.Name, &ws, &it.Owner, &it.HiredFrom, &it.HiredFor, &it.Group, &look, &it.Template, &it.Job); err != nil {
			return nil, err
		}
		if l, ok := team.ParseLook(look.String); ok {
			it.Look = &l
		}
		it.Workspace = actor.Key(actor.Workspace, ws)
		out[actor.Key(actor.Agent, id)] = it
	}
	for key, it := range out {
		if it.HiredFrom != "" {
			it.Group = out[it.HiredFrom].Group
			out[key] = it
		}
	}
	return out, rs.Err()
}

// WithIdent turns the stored view of the agent whose key is key into the wire's: key, and the agent's name, workspace, owner,
// hired_from, team and look. An agent with no row keeps its key as its name.
func WithIdent(view map[string]any, key string, ids map[string]Ident) {
	it, ok := ids[key]
	if !ok {
		it.Name = key
	}
	view["key"], view["name"], view["workspace"], view["owner"] = key, it.Name, it.Workspace, it.Owner
	if it.HiredFrom != "" {
		view["hired_from"] = it.HiredFrom
	}
	if it.HiredFor != 0 {
		view["hired_for"] = it.HiredFor
	}
	if it.Group != 0 {
		view["group"] = it.Group
	}
	if l := it.Look; l != nil {
		view["look"] = lookView(*l)
	}
}

// lookView is l as the wire's AgentLook: head, top, bottom, kind when it is not the sweater, and skin when it is not the head's own.
func lookView(l team.Look) map[string]any {
	look := map[string]any{"head": l.Head, "top": l.Top, "bottom": l.Bottom}
	if l.Kind != "" {
		look["kind"] = l.Kind
	}
	if l.Skin != "" {
		look["skin"] = l.Skin
	}
	return look
}

// peopleList is people.list: people and issued invites, by key, and with each other person who is not removed the tasks that wait
// between them and the person the reads are for (peopleWaits).
func (e *Env) peopleList(c *rpc.Conn, params map[string]any) (any, error) {
	mainOwner, mainAccount, err := e.mainAccount()
	if err != nil {
		return nil, err
	}
	rs, err := e.DB.QueryContext(context.Background(), `SELECT id, display_name, handle, role, join_state, invite_expires_at, created_at, COALESCE(look, '')
		FROM people WHERE join_state != ? ORDER BY id`, team.StateMakingLink)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	people := []map[string]any{}
	var others []string // the people the waits are counted with
	for rs.Next() {
		var id int64
		var name, role string
		var handle sql.NullString
		var joinState team.JoinState
		var invited sql.NullInt64
		var created int64
		var look string
		if err := rs.Scan(&id, &name, &handle, &role, &joinState, &invited, &created, &look); err != nil {
			return nil, err
		}
		var h, until, at any
		if handle.Valid {
			h = handle.String
		}
		removed, inviting := !joinState.OnBoard(), joinState.OnBoard() && joinState != team.StateJoined
		if inviting {
			at = time.Unix(created, 0).UTC().Format("2006-01-02T15:04:05Z")
			// A link that was not made works until no time: the row's own time, already past, keeps the apps that take a person with
			// an expiry for an invite listing it as one.
			until = at
			if invited.Valid {
				until = time.Unix(invited.Int64, 0).UTC().Format("2006-01-02T15:04:05Z")
			}
		}
		key := actor.Key(actor.Person, id)
		person := map[string]any{"key": key, "display_name": name, "handle": h, "role": role, "removed": removed, "invited_until": until, "invited_at": at}
		account, hasAccount := mainAccount, key == mainOwner
		if !removed {
			if !hasAccount && (inviting || c.Caller.Key == key || c.Caller.Allows("owner")) {
				account, hasAccount = accountsrv.PersonAccount(e.Home, key)
			}
			person["join_state"] = string(joinState)
		}
		if l, ok := team.ParsePersonLook(look); ok {
			person["look"] = lookView(l)
		}
		person["here"], person["office"] = false, nil
		if e.Presence != nil && !removed {
			if here, office := e.Presence(key); here {
				person["here"] = true
				if office != "" {
					person["office"] = office
				}
			}
		}
		if !removed && hasAccount && (c.Caller.Key == key || c.Caller.Allows("owner")) {
			identity := map[string]any{"email": account.Email}
			if account.Provider != "" {
				identity["provider"] = account.Provider
			}
			person["account"] = identity
		}
		if joinState == team.StateInvited && c.Caller.Allows("owner") {
			if link := accountsrv.InviteLink(e.Home, key); link != "" {
				person["invite_link"] = link
			}
		}
		people = append(people, person)
		if !removed {
			others = append(others, key)
		}
	}
	if err := rs.Err(); err != nil {
		return nil, err
	}
	rs.Close() // the waits read the database again
	waits, err := e.peopleWaits(others)
	if err != nil {
		return nil, err
	}
	tools, err := e.peopleTools()
	if err != nil {
		return nil, err
	}
	for _, p := range people {
		if p["removed"] != true {
			p["tools"] = append([]string{}, tools[p["key"].(string)]...)
		}
		if w, ok := waits[p["key"].(string)]; ok {
			p["waits"] = w
		}
	}
	return map[string]any{"people": people}, nil
}

// peopleTools is each person's Person.tools: the vendors of the accounts kept for them that are logged in somewhere in the cluster,
// sorted, never nil. An account no recent check has seen logged in does not count.
func (e *Env) peopleTools() (map[string][]string, error) {
	holders, err := team.AccountHolders(e.DB)
	if err != nil {
		return nil, err
	}
	login := e.observedLogins().State // recent checks only: people.list never runs a vendor tool
	seen := map[string]map[string]bool{}
	for a, h := range holders {
		if in, known := login(a); !in || !known {
			continue
		}
		if seen[h.Key] == nil {
			seen[h.Key] = map[string]bool{}
		}
		seen[h.Key][team.AccountVendor(e.Home, a)] = true
	}
	out := map[string][]string{}
	for key, vendors := range seen {
		list := make([]string, 0, len(vendors))
		for v := range vendors {
			list = append(list, v)
		}
		sort.Strings(list)
		out[key] = list
	}
	return out, nil
}

// mainAccount is the main computer's own sign-in and the person it is the account of, its first owner; "" while it is signed out.
// Anyone else's account is the one kept when they accepted their invite or joined.
func (e *Env) mainAccount() (string, accountsrv.Account, error) {
	k, ok := accountsrv.Load(e.Home)
	if !ok || !k.Own || k.Email == "" {
		return "", accountsrv.Account{}, nil
	}
	owner, err := actor.Owner(e.DB)
	if errors.Is(err, actor.ErrNoOwner) {
		return "", accountsrv.Account{}, nil
	}
	return owner, accountsrv.Account{Email: k.Email, Provider: k.Provider}, err
}

// workspacesList is workspaces.list: every workspace, by key, with its lead's key, the key of the agent that would lead it once the lead
// goes (team.NextLead), its folders, the default first, its groups in their order, and the machine it runs on (a node id).
func (e *Env) workspacesList(c *rpc.Conn, params map[string]any) (any, error) {
	kept, err := team.AllGroups(e.DB)
	if err != nil {
		return nil, err
	}
	rs, err := e.DB.QueryContext(context.Background(), `SELECT w.id, w.name, w.folder, w.added_folders, w.lead, w.session_mode, w.icon, w.tint,
		COALESCE(w.machine, ''), (SELECT MIN(a.id) FROM agents a WHERE a.workspace = w.id AND a.hired_from IS NULL AND (w.lead IS NULL OR a.id != w.lead))
		FROM workspaces w ORDER BY w.id`)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	bringing, err := e.bringingIn()
	if err != nil {
		return nil, err
	}
	moving, err := e.movesRunning()
	if err != nil {
		return nil, err
	}
	out := []any{}
	for rs.Next() {
		var id int64
		var name, folder, added, mode, icon, machine string
		var lead, next, tint sql.NullInt64
		if err := rs.Scan(&id, &name, &folder, &added, &lead, &mode, &icon, &tint, &machine, &next); err != nil {
			return nil, err
		}
		folders := []string{}
		if err := json.Unmarshal([]byte(added), &folders); err != nil {
			return nil, fmt.Errorf("workspace %s: added_folders: %w", name, err)
		}
		var l, n any
		if lead.Valid {
			l = actor.Key(actor.Agent, lead.Int64)
		}
		if next.Valid {
			n = actor.Key(actor.Agent, next.Int64)
		}
		each := []any{}
		for i, f := range append([]string{folder}, folders...) {
			if f != "" {
				each = append(each, map[string]any{"path": f, "name": filepath.Base(f), "git": team.IsGit(f), "default": i == 0})
			}
		}
		ws := map[string]any{"key": actor.Key(actor.Workspace, id), "name": name, "folder": folder, "added_folders": folders,
			"folders": each, "lead": l, "next_lead": n, "session_mode": mode, "machine": machine}
		if icon != "" {
			ws["icon"] = icon
		}
		if bringing[id] {
			ws["bringing_in"] = true
		}
		if run, ok := moving[actor.Key(actor.Workspace, id)]; ok {
			v, _ := movestate.Default.Get(id)
			ws["moving"] = movingOf(run, v)
		}
		if err := e.withLastAction(ws, actor.Key(actor.Workspace, id), actions.KindMove); err != nil {
			return nil, err
		}
		if tint.Valid {
			ws["tint"] = tint.Int64
		}
		if groups := kept[id]; len(groups) > 0 {
			list := make([]any, len(groups))
			for i, g := range groups {
				list[i] = map[string]any{"id": g.ID, "name": g.Name}
			}
			ws["groups"] = list
		}
		out = append(out, ws)
	}
	return map[string]any{"workspaces": out}, rs.Err()
}

// movesRunning are the moves under way, by their workspace's key: a move is under way as long as its action runs.
func (e *Env) movesRunning() (map[string]actions.Row, error) {
	rows, err := actions.Of(e.DB, "move", actions.Running)
	if err != nil {
		return nil, err
	}
	out := make(map[string]actions.Row, len(rows))
	for _, r := range rows {
		out[r.Subject] = r
	}
	return out, nil
}

// movingOf is a move under way as workspaces.list gives it: its stage and when the stage began (unix seconds), as its action says them,
// and its counts, which only the process running it knows (zero when this process does not, or has not reached the stage); waiting is who
// is still in a turn.
func movingOf(run actions.Row, v movestate.View) map[string]any {
	to, _ := run.Facts["to"].(string)
	counts := v
	if v.Stage != run.Stage {
		counts = movestate.View{}
	}
	waiting := counts.Waiting
	if waiting == nil {
		waiting = []string{}
	}
	return map[string]any{"stage": run.Stage, "to": to, "since": run.StageAt, "done": counts.Done, "total": counts.Total, "waiting": waiting}
}

// bringingIn is the workspaces whose lead is still on its first turn after a carry: workspace.create's carry names chats, and the lead's
// first turn has not ended.
// bringingInMax is how long a carry reads as loading: a lead that never starts its first turn does not hold the New team card forever.
const bringingInMax = time.Hour

func (e *Env) bringingIn() (map[int64]bool, error) {
	rs, err := e.DB.QueryContext(context.Background(), "SELECT workspace FROM workspace_carries WHERE done_at IS NULL AND created_at > ?", time.Now().Add(-bringingInMax).Unix())
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	out := map[int64]bool{}
	for rs.Next() {
		var id int64
		if err := rs.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rs.Err()
}
