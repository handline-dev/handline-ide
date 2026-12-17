package team

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
)

// The teams inside a workspace: named groups of its agents (tables teams and team_changes, agents.team). This package's Team is a whole
// workspace, so one of these is a Group. A group decides nothing: no routing, rule or permission reads it.

// Group is one team of a workspace.
type Group struct {
	ID    int64
	Name  string
	place int64
}

// GroupOp is one change to a workspace's teams: make (Name, Agents), move (Agent to Team, 0 for none), rename (Team, Name), remove (Team)
// or reorder (Teams, each of them once). Agents are agent keys.
type GroupOp struct {
	Op     string
	Name   string
	Agent  string
	Agents []string
	Team   int64
	Teams  []int64
}

// GroupChange is one change kept: who made it and when, what it did in words, what its maker said, the change it took back and the one
// that took it back (0 for none). Made is the team a make made, only on the change a make answers: it is not kept.
type GroupChange struct {
	ID               int64
	By, Op           string
	At               int64
	What, Said       string
	Undoes, UndoneBy int64
	Made             int64
}

// GroupNone is the word for no team, so no team is called it.
const GroupNone = "none"

const groupNameMax = 32

// groupAt is how a team stands.
type groupAt struct {
	Name  string `json:"name"`
	Place int64  `json:"place"`
}

type teamTouch struct {
	ID     int64    `json:"id"`
	Before *groupAt `json:"before"`
	After  *groupAt `json:"after"`
}

// agentTouch is an agent (by id) moved from team Before to team After, 0 for none.
type agentTouch struct {
	ID     int64 `json:"id"`
	Before int64 `json:"before"`
	After  int64 `json:"after"`
}

type groupTouches struct {
	Teams  []teamTouch  `json:"teams"`
	Agents []agentTouch `json:"agents"`
}

// grouping is a workspace's teams and its standing agents, as kept or as a change leaves them.
type grouping struct {
	teams map[int64]groupAt
	in    map[int64]int64  // agent id -> its team, 0 for none; no seats
	names map[int64]string // agent id -> its name
}

func (g grouping) clone() grouping {
	return grouping{maps.Clone(g.teams), maps.Clone(g.in), g.names}
}

// order is the teams' ids in their order.
func (g grouping) order() []int64 {
	return slices.SortedFunc(maps.Keys(g.teams), func(a, b int64) int {
		return cmp.Or(cmp.Compare(g.teams[a].Place, g.teams[b].Place), cmp.Compare(a, b))
	})
}

// members are the names of team id's agents, oldest first.
func (g grouping) members(id int64) []string {
	var out []string
	for _, a := range slices.Sorted(maps.Keys(g.in)) {
		if g.in[a] == id {
			out = append(out, g.names[a])
		}
	}
	return out
}

// dropEmpty takes away each team with no agent left.
func (g grouping) dropEmpty() {
	for id := range g.teams {
		if len(g.members(id)) == 0 {
			delete(g.teams, id)
		}
	}
}

// named is the team called name, letter case aside, other than id; 0 for none.
func (g grouping) named(name string, id int64) int64 {
	for t, at := range g.teams {
		if t != id && strings.EqualFold(at.Name, name) {
			return t
		}
	}
	return 0
}

// GroupName is name as a team may be called it, or why not.
func GroupName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	switch n := len([]rune(name)); {
	case n == 0 || n > groupNameMax || strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }):
		return "", refuse("a team's name is 1 to %d letters", groupNameMax)
	case strings.EqualFold(name, GroupNone):
		return "", refuse("%q is the word for no team: choose another name", name)
	}
	return name, nil
}

// newName is name as a team other than id may be called it here, or why not.
func (g grouping) newName(name string, id int64) (string, error) {
	name, err := GroupName(name)
	if err != nil {
		return "", err
	}
	if t := g.named(name, id); t != 0 {
		return "", refuse("there is a team %s already", g.teams[t].Name)
	}
	return name, nil
}

// agent is the id of the agent a change names: one of this workspace, and no seat.
func (g grouping) agent(q db.Q, key string) (int64, error) {
	_, id, _ := actor.Parse(key)
	if _, ok := g.in[id]; ok {
		return id, nil
	}
	var name string
	var of sql.NullString
	err := q.QueryRow("SELECT a.name, o.name FROM agents a LEFT JOIN agents o ON 'a' || o.id = a.hired_from WHERE a.id = ?", id).Scan(&name, &of)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return 0, refuse("%s is no agent of this workspace", key)
	case err != nil:
		return 0, err
	case of.Valid:
		return 0, refuse("%s goes with %s, which it was lent from: move that one", name, of.String)
	}
	return 0, refuse("%s is no agent of this workspace", name)
}

func (g grouping) has(id int64) error {
	if _, ok := g.teams[id]; !ok {
		return refuse("no team %d in this workspace", id)
	}
	return nil
}

// diff is what changed from g to after.
func (g grouping) diff(after grouping) groupTouches {
	t := groupTouches{Teams: []teamTouch{}, Agents: []agentTouch{}}
	ids := maps.Clone(g.teams)
	maps.Copy(ids, after.teams)
	at := func(g grouping, id int64) *groupAt {
		if a, ok := g.teams[id]; ok {
			return &a
		}
		return nil
	}
	for _, id := range slices.Sorted(maps.Keys(ids)) {
		was, is := at(g, id), at(after, id)
		if was == nil || is == nil || *was != *is {
			t.Teams = append(t.Teams, teamTouch{id, was, is})
		}
	}
	for _, a := range slices.Sorted(maps.Keys(g.in)) {
		if g.in[a] != after.in[a] {
			t.Agents = append(t.Agents, agentTouch{a, g.in[a], after.in[a]})
		}
	}
	return t
}

func (t groupTouches) none() bool { return len(t.Teams) == 0 && len(t.Agents) == 0 }

// ChangeGroups makes op on workspace ws's teams and keeps it as a change of by's. An op that changes nothing is kept as none: its ID is 0.
// Call it in a transaction.
func ChangeGroups(q db.Q, ws int64, op GroupOp, by, said string, now int64) (GroupChange, error) {
	c := GroupChange{By: by, Op: op.Op, At: now, Said: said}
	was, err := loadGrouping(q, ws)
	if err != nil {
		return c, err
	}
	is := was.clone()
	if c.What, err = is.apply(q, op); err != nil {
		return c, err
	}
	is.dropEmpty()
	if op.Op == "make" {
		for id := range is.teams {
			if _, ok := was.teams[id]; !ok {
				c.Made = id
			}
		}
	}
	named := int64(0) // a removed team is in the words already
	if op.Op == "remove" {
		named = op.Team
	}
	c.What += was.gone(is, named)
	return keepGroups(q, ws, was.diff(is), c)
}

// JoinGroup puts agent (its key) in the team called name of its workspace ws, made when there is none, as a change of by's. Call it in a
// transaction.
func JoinGroup(q db.Q, ws int64, agent, name, by string, now int64) (GroupChange, error) {
	name, err := GroupName(name)
	if err != nil {
		return GroupChange{}, err
	}
	g, err := loadGrouping(q, ws)
	if err != nil {
		return GroupChange{}, err
	}
	op := GroupOp{Op: "make", Name: name, Agents: []string{agent}}
	if id := g.named(name, 0); id != 0 {
		op = GroupOp{Op: "move", Agent: agent, Team: id}
	}
	return ChangeGroups(q, ws, op, by, "", now)
}

// gone says which teams of g after has no more, each gone with its last agent, but for the team named.
func (g grouping) gone(after grouping, named int64) string {
	said := ""
	for _, id := range g.order() {
		if _, ok := after.teams[id]; !ok && id != named {
			said += "; " + g.teams[id].Name + " went with its last agent"
		}
	}
	return said
}

// apply makes op on g and says it in words.
func (g grouping) apply(q db.Q, op GroupOp) (string, error) {
	switch op.Op {
	case "make":
		name, err := g.newName(op.Name, 0)
		if err != nil {
			return "", err
		}
		if len(op.Agents) == 0 {
			return "", refuse("a team is made with its first agent")
		}
		id, err := nextGroupID(q)
		if err != nil {
			return "", err
		}
		var last int64
		for _, t := range g.teams {
			last = max(last, t.Place)
		}
		g.teams[id] = groupAt{name, last + 1}
		for _, key := range op.Agents {
			a, err := g.agent(q, key)
			if err != nil {
				return "", err
			}
			g.in[a] = id
		}
		return "made " + name + " with " + strings.Join(g.members(id), ", "), nil
	case "move":
		a, err := g.agent(q, op.Agent)
		if err != nil {
			return "", err
		}
		if op.Team != 0 {
			if err := g.has(op.Team); err != nil {
				return "", err
			}
		}
		from := g.in[a]
		g.in[a] = op.Team
		switch {
		case op.Team == 0 && from == 0:
			return g.names[a] + " is in no team", nil
		case op.Team == 0:
			return "moved " + g.names[a] + " out of " + g.teams[from].Name, nil
		case from == op.Team:
			return g.names[a] + " is in " + g.teams[from].Name, nil
		case from == 0:
			return "moved " + g.names[a] + " to " + g.teams[op.Team].Name, nil
		}
		return "moved " + g.names[a] + " from " + g.teams[from].Name + " to " + g.teams[op.Team].Name, nil
	case "rename":
		if err := g.has(op.Team); err != nil {
			return "", err
		}
		name, err := g.newName(op.Name, op.Team)
		if err != nil {
			return "", err
		}
		at := g.teams[op.Team]
		if at.Name == name {
			return "the team is called " + name, nil
		}
		g.teams[op.Team] = groupAt{name, at.Place}
		return "renamed " + at.Name + " to " + name, nil
	case "remove":
		if err := g.has(op.Team); err != nil {
			return "", err
		}
		what := "removed " + g.teams[op.Team].Name + " (" + strings.Join(g.members(op.Team), ", ") + ")"
		delete(g.teams, op.Team)
		for a, in := range g.in {
			if in == op.Team {
				g.in[a] = 0
			}
		}
		return what, nil
	case "reorder":
		if !slices.Equal(slices.Sorted(slices.Values(op.Teams)), slices.Sorted(maps.Keys(g.teams))) {
			return "", refuse("a new order names each team of the workspace once: they changed since, read them again")
		}
		if slices.Equal(op.Teams, g.order()) {
			return "the teams are in that order", nil
		}
		var names []string
		for i, id := range op.Teams {
			at := g.teams[id]
			g.teams[id] = groupAt{at.Name, int64(i) + 1}
			names = append(names, at.Name)
		}
		return "ordered the teams " + strings.Join(names, ", "), nil
	}
	return "", refuse("%s is no change to teams", quote(op.Op))
}

// UndoGroups takes back change id of workspace ws, as a change of by's. Refused when the change was undone, or when a later one built on
// it: what it changed no longer stands as it left it. An agent retired since is left out. sql.ErrNoRows for no such change. Call it in a
// transaction.
func UndoGroups(q db.Q, ws, id int64, by, said string, now int64) (GroupChange, error) {
	c := GroupChange{By: by, Op: "undo", At: now, Said: said, Undoes: id}
	var what, raw string
	var undone sql.NullInt64
	if err := q.QueryRow("SELECT what, touched, undone_by FROM team_changes WHERE id = ? AND workspace = ?", id, ws).
		Scan(&what, &raw, &undone); err != nil {
		return c, err
	}
	if undone.Valid {
		return c, refuse("change %d was undone by change %d", id, undone.Int64)
	}
	var t groupTouches
	if err := json.Unmarshal([]byte(raw), &t); err != nil {
		return c, err
	}
	was, err := loadGrouping(q, ws)
	if err != nil {
		return c, err
	}
	is := was.clone()
	if why := is.takeBack(t); why != "" {
		return c, refuse("change %d cannot be undone: %s", id, why)
	}
	named := int64(0) // the team a make made is in its words already
	for _, x := range t.Teams {
		if x.Before == nil {
			named = x.ID
		}
	}
	c.What = "undid: " + what + was.gone(is, named)
	back := was.diff(is)
	if back.none() {
		return c, refuse("change %d cannot be undone: nothing of it stands", id)
	}
	return keepGroups(q, ws, back, c)
}

// takeBack puts each thing t touched back as it was, or says why it cannot be: only what t itself changed has to stand as t left it.
func (g grouping) takeBack(t groupTouches) string {
	for _, x := range t.Teams {
		now, here := g.teams[x.ID]
		switch {
		case x.After == nil:
			if n := g.named(x.Before.Name, x.ID); n != 0 {
				return "there is another team " + g.teams[n].Name + " now"
			}
			g.teams[x.ID] = *x.Before
		case !here:
			return x.After.Name + " is gone since"
		case x.Before == nil:
			if now.Name != x.After.Name {
				return x.After.Name + " was renamed since"
			}
			delete(g.teams, x.ID)
		default:
			if x.Before.Name != x.After.Name {
				if now.Name != x.After.Name {
					return x.After.Name + " was renamed since"
				}
				if n := g.named(x.Before.Name, x.ID); n != 0 {
					return "there is another team " + g.teams[n].Name + " now"
				}
				now.Name = x.Before.Name
			}
			if x.Before.Place != x.After.Place {
				if now.Place != x.After.Place {
					return "the teams were ordered again since"
				}
				now.Place = x.Before.Place
			}
			g.teams[x.ID] = now
		}
	}
	for _, x := range t.Agents {
		in, here := g.in[x.ID]
		if !here {
			continue
		}
		if in != x.After {
			return g.names[x.ID] + " was moved since"
		}
		if _, ok := g.teams[x.Before]; x.Before != 0 && !ok {
			return "the team " + g.names[x.ID] + " was in is gone since"
		}
		g.in[x.ID] = x.Before
	}
	for _, x := range t.Teams {
		if x.Before == nil && len(g.members(x.ID)) > 0 {
			return "another agent joined " + x.After.Name + " since"
		}
		if x.After == nil && len(g.members(x.ID)) == 0 {
			return "no agent of " + x.Before.Name + " is left"
		}
	}
	g.dropEmpty()
	return ""
}
