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

// The groups inside a workspace: named sets of its agents (tables agent_groups and agent_group_changes, agents.agent_group). This package's Team is a whole
// workspace, so one of these is a Group. A group decides nothing: no routing, rule or permission reads it.

// Group is one group of a workspace.
type Group struct {
	ID    int64
	Name  string
	place int64
}

// GroupOp is one change to a workspace's groups: make (Name, Agents), move (Agent to Group, 0 for none), rename (Group, Name), remove (Group)
// or reorder (Groups, each of them once). Agents are agent keys.
type GroupOp struct {
	Op     string
	Name   string
	Agent  string
	Agents []string
	Group  int64
	Groups []int64
}

// GroupChange is one change kept: who made it and when, what it did in words, what its maker said, the change it took back and the one
// that took it back (0 for none). Made is the group a make made, only on the change a make answers: it is not kept.
type GroupChange struct {
	ID               int64
	By, Op           string
	At               int64
	What, Said       string
	Undoes, UndoneBy int64
	Made             int64
}

// GroupNone is the word for no group, so no group is called it.
const GroupNone = "none"

const groupNameMax = 32

// groupAt is how a group stands.
type groupAt struct {
	Name  string `json:"name"`
	Place int64  `json:"place"`
}

type teamTouch struct {
	ID     int64    `json:"id"`
	Before *groupAt `json:"before"`
	After  *groupAt `json:"after"`
}

// agentTouch is an agent (by id) moved from group Before to group After, 0 for none.
type agentTouch struct {
	ID     int64 `json:"id"`
	Before int64 `json:"before"`
	After  int64 `json:"after"`
}

type groupTouches struct {
	Groups []teamTouch  `json:"groups"`
	Agents []agentTouch `json:"agents"`
}

// grouping is a workspace's groups and its standing agents, as kept or as a change leaves them.
type grouping struct {
	groups map[int64]groupAt
	in     map[int64]int64  // agent id -> its group, 0 for none; no seats
	names  map[int64]string // agent id -> its name
}

func (g grouping) clone() grouping {
	return grouping{maps.Clone(g.groups), maps.Clone(g.in), g.names}
}

// order is the groups' ids in their order.
func (g grouping) order() []int64 {
	return slices.SortedFunc(maps.Keys(g.groups), func(a, b int64) int {
		return cmp.Or(cmp.Compare(g.groups[a].Place, g.groups[b].Place), cmp.Compare(a, b))
	})
}

// members are the names of group id's agents, oldest first.
func (g grouping) members(id int64) []string {
	var out []string
	for _, a := range slices.Sorted(maps.Keys(g.in)) {
		if g.in[a] == id {
			out = append(out, g.names[a])
		}
	}
	return out
}

// dropEmpty takes away each group with no agent left.
func (g grouping) dropEmpty() {
	for id := range g.groups {
		if len(g.members(id)) == 0 {
			delete(g.groups, id)
		}
	}
}

// named is the group called name, letter case aside, other than id; 0 for none.
func (g grouping) named(name string, id int64) int64 {
	for t, at := range g.groups {
		if t != id && strings.EqualFold(at.Name, name) {
			return t
		}
	}
	return 0
}

// GroupName is name as a group may be called it, or why not.
func GroupName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	switch n := len([]rune(name)); {
	case n == 0 || n > groupNameMax || strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) }):
		return "", refuse("a group's name is 1 to %d letters", groupNameMax)
	case strings.EqualFold(name, GroupNone):
		return "", refuse("%q is the word for no group: choose another name", name)
	}
	return name, nil
}

// newName is name as a group other than id may be called it here, or why not.
func (g grouping) newName(name string, id int64) (string, error) {
	name, err := GroupName(name)
	if err != nil {
		return "", err
	}
	if t := g.named(name, id); t != 0 {
		return "", refuse("there is a group %s already", g.groups[t].Name)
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
	if _, ok := g.groups[id]; !ok {
		return refuse("no group %d in this workspace", id)
	}
	return nil
}

// diff is what changed from g to after.
func (g grouping) diff(after grouping) groupTouches {
	t := groupTouches{Groups: []teamTouch{}, Agents: []agentTouch{}}
	ids := maps.Clone(g.groups)
	maps.Copy(ids, after.groups)
	at := func(g grouping, id int64) *groupAt {
		if a, ok := g.groups[id]; ok {
			return &a
		}
		return nil
	}
	for _, id := range slices.Sorted(maps.Keys(ids)) {
		was, is := at(g, id), at(after, id)
		if was == nil || is == nil || *was != *is {
			t.Groups = append(t.Groups, teamTouch{id, was, is})
		}
	}
	for _, a := range slices.Sorted(maps.Keys(g.in)) {
		if g.in[a] != after.in[a] {
			t.Agents = append(t.Agents, agentTouch{a, g.in[a], after.in[a]})
		}
	}
	return t
}

func (t groupTouches) none() bool { return len(t.Groups) == 0 && len(t.Agents) == 0 }

// ChangeGroups makes op on workspace ws's groups and keeps it as a change of by's. An op that changes nothing is kept as none: its ID is 0.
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
		for id := range is.groups {
			if _, ok := was.groups[id]; !ok {
				c.Made = id
			}
		}
	}
	named := int64(0) // a removed group is in the words already
	if op.Op == "remove" {
		named = op.Group
	}
	c.What += was.gone(is, named)
	return keepGroups(q, ws, was.diff(is), c)
}

// JoinGroup puts agent (its key) in the group called name of its workspace ws, made when there is none, as a change of by's. Call it in a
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
		op = GroupOp{Op: "move", Agent: agent, Group: id}
	}
	return ChangeGroups(q, ws, op, by, "", now)
}

// gone says which groups of g after has no more, each gone with its last agent, but for the group named.
func (g grouping) gone(after grouping, named int64) string {
	said := ""
	for _, id := range g.order() {
		if _, ok := after.groups[id]; !ok && id != named {
			said += "; " + g.groups[id].Name + " went with its last agent"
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
			return "", refuse("a group is made with its first agent")
		}
		id, err := nextGroupID(q)
		if err != nil {
			return "", err
		}
		var last int64
		for _, t := range g.groups {
			last = max(last, t.Place)
		}
		g.groups[id] = groupAt{name, last + 1}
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
		if op.Group != 0 {
			if err := g.has(op.Group); err != nil {
				return "", err
			}
		}
		from := g.in[a]
		g.in[a] = op.Group
		switch {
		case op.Group == 0 && from == 0:
			return g.names[a] + " is in no group", nil
		case op.Group == 0:
			return "moved " + g.names[a] + " out of " + g.groups[from].Name, nil
		case from == op.Group:
			return g.names[a] + " is in " + g.groups[from].Name, nil
		case from == 0:
			return "moved " + g.names[a] + " to " + g.groups[op.Group].Name, nil
		}
		return "moved " + g.names[a] + " from " + g.groups[from].Name + " to " + g.groups[op.Group].Name, nil
	case "rename":
		if err := g.has(op.Group); err != nil {
			return "", err
		}
		name, err := g.newName(op.Name, op.Group)
		if err != nil {
			return "", err
		}
		at := g.groups[op.Group]
		if at.Name == name {
			return "the group is called " + name, nil
		}
		g.groups[op.Group] = groupAt{name, at.Place}
		return "renamed " + at.Name + " to " + name, nil
	case "remove":
		if err := g.has(op.Group); err != nil {
			return "", err
		}
		what := "removed " + g.groups[op.Group].Name + " (" + strings.Join(g.members(op.Group), ", ") + ")"
		delete(g.groups, op.Group)
		for a, in := range g.in {
			if in == op.Group {
				g.in[a] = 0
			}
		}
		return what, nil
	case "reorder":
		if !slices.Equal(slices.Sorted(slices.Values(op.Groups)), slices.Sorted(maps.Keys(g.groups))) {
			return "", refuse("a new order names each group of the workspace once: they changed since, read them again")
		}
		if slices.Equal(op.Groups, g.order()) {
			return "the groups are in that order", nil
		}
		var names []string
		for i, id := range op.Groups {
			at := g.groups[id]
			g.groups[id] = groupAt{at.Name, int64(i) + 1}
			names = append(names, at.Name)
		}
		return "ordered the groups " + strings.Join(names, ", "), nil
	}
	return "", refuse("%s is no change to groups", quote(op.Op))
}

// UndoGroups takes back change id of workspace ws, as a change of by's. Refused when the change was undone, or when a later one built on
// it: what it changed no longer stands as it left it. An agent retired since is left out. sql.ErrNoRows for no such change. Call it in a
// transaction.
func UndoGroups(q db.Q, ws, id int64, by, said string, now int64) (GroupChange, error) {
	c := GroupChange{By: by, Op: "undo", At: now, Said: said, Undoes: id}
	var what, raw string
	var undone sql.NullInt64
	if err := q.QueryRow("SELECT what, touched, undone_by FROM agent_group_changes WHERE id = ? AND workspace = ?", id, ws).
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
	named := int64(0) // the group a make made is in its words already
	for _, x := range t.Groups {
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
	for _, x := range t.Groups {
		now, here := g.groups[x.ID]
		switch {
		case x.After == nil:
			if n := g.named(x.Before.Name, x.ID); n != 0 {
				return "there is another group " + g.groups[n].Name + " now"
			}
			g.groups[x.ID] = *x.Before
		case !here:
			return x.After.Name + " is gone since"
		case x.Before == nil:
			if now.Name != x.After.Name {
				return x.After.Name + " was renamed since"
			}
			delete(g.groups, x.ID)
		default:
			if x.Before.Name != x.After.Name {
				if now.Name != x.After.Name {
					return x.After.Name + " was renamed since"
				}
				if n := g.named(x.Before.Name, x.ID); n != 0 {
					return "there is another group " + g.groups[n].Name + " now"
				}
				now.Name = x.Before.Name
			}
			if x.Before.Place != x.After.Place {
				if now.Place != x.After.Place {
					return "the groups were ordered again since"
				}
				now.Place = x.Before.Place
			}
			g.groups[x.ID] = now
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
		if _, ok := g.groups[x.Before]; x.Before != 0 && !ok {
			return "the group " + g.names[x.ID] + " was in is gone since"
		}
		g.in[x.ID] = x.Before
	}
	for _, x := range t.Groups {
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
