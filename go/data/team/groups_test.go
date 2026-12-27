package team_test

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
)

// groupRig is workspace gp with agents a, b and c beside its lead, and workspace other.
type groupRig struct {
	t    *testing.T
	home string
	db   *sql.DB
	ws   int64
}

func newGroupRig(t *testing.T) groupRig {
	home := t.TempDir()
	r := groupRig{t: t, home: home, db: teamtest.Seed(t, home, "gp", "gp/a", "gp/b", "gp/c", "other/x")}
	if err := r.db.QueryRow("SELECT id FROM workspaces WHERE name = 'gp'").Scan(&r.ws); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r groupRig) key(name string) string { return teamtest.Key(r.t, r.home, "gp/"+name) }

// groups is gp as "Core[a b] App[c]", each group with its agents.
func (r groupRig) groups() string {
	r.t.Helper()
	groups, err := team.Groups(r.db, r.ws)
	if err != nil {
		r.t.Fatal(err)
	}
	var out []string
	for _, g := range groups {
		var in sql.NullString
		if err := r.db.QueryRow("SELECT group_concat(name, ' ') FROM (SELECT name FROM agents WHERE agent_group = ? ORDER BY name)", g.ID).Scan(&in); err != nil {
			r.t.Fatal(err)
		}
		out = append(out, g.Name+"["+in.String+"]")
	}
	return strings.Join(out, " ")
}

func (r groupRig) id(name string) int64 {
	r.t.Helper()
	groups, _ := team.Groups(r.db, r.ws)
	for _, g := range groups {
		if g.Name == name {
			return g.ID
		}
	}
	r.t.Fatalf("no group %s in %s", name, r.groups())
	return 0
}

func (r groupRig) change(op team.GroupOp) team.GroupChange {
	r.t.Helper()
	c, err := team.ChangeGroups(r.db, r.ws, op, "p1", "why", 1)
	if err != nil {
		r.t.Fatal(err)
	}
	return c
}

func (r groupRig) make(name string, agents ...string) team.GroupChange {
	r.t.Helper()
	op := team.GroupOp{Op: "make", Name: name}
	for _, a := range agents {
		op.Agents = append(op.Agents, r.key(a))
	}
	return r.change(op)
}

func (r groupRig) move(agent, to string) team.GroupChange {
	r.t.Helper()
	op := team.GroupOp{Op: "move", Agent: r.key(agent)}
	if to != "" {
		op.Group = r.id(to)
	}
	return r.change(op)
}

func (r groupRig) undo(id int64) team.GroupChange {
	r.t.Helper()
	c, err := team.UndoGroups(r.db, r.ws, id, "p1", "", 2)
	if err != nil {
		r.t.Fatal(err)
	}
	return c
}

func (r groupRig) want(groups string) {
	r.t.Helper()
	if got := r.groups(); got != groups {
		r.t.Fatalf("groups %q, want %q", got, groups)
	}
}

func (r groupRig) refused(err error, words string) {
	r.t.Helper()
	if !team.IsRefusal(err) || !strings.Contains(err.Error(), words) {
		r.t.Fatalf("want refused %q: %v", words, err)
	}
}

func (r groupRig) undoRefused(id int64, words string) {
	r.t.Helper()
	was := r.groups()
	_, err := team.UndoGroups(r.db, r.ws, id, "p1", "", 2)
	r.refused(err, words)
	r.want(was)
}

func TestGroupsAreMadeMovedRenamedOrderedAndRemoved(t *testing.T) {
	r := newGroupRig(t)
	r.make(" Core ", "a", "b")
	core := r.id("Core")
	r.make("App", "c")
	r.want("Core[a b] App[c]")
	if c := r.move("b", "App"); c.What != "moved b from Core to App" || c.ID == 0 || c.Said != "why" {
		t.Fatalf("the move: %+v", c)
	}
	if c := r.move("b", "App"); c.ID != 0 {
		t.Fatalf("a move that changes nothing is no change: %+v", c)
	}
	r.change(team.GroupOp{Op: "rename", Group: core, Name: "core"})
	if r.id("core") != core {
		t.Fatal("a rename gave the group another id")
	}
	r.change(team.GroupOp{Op: "reorder", Groups: []int64{r.id("App"), core}})
	r.want("App[b c] core[a]")
	if c := r.change(team.GroupOp{Op: "remove", Group: r.id("App")}); c.What != "removed App (b, c)" {
		t.Fatalf("the removal: %+v", c)
	}
	r.want("core[a]")
	r.make("Next", "b")
	r.want("core[a] Next[b]")

	for _, c := range []struct {
		op    team.GroupOp
		words string
	}{
		{team.GroupOp{Op: "make", Name: "CORE", Agents: []string{r.key("c")}}, "already"},
		{team.GroupOp{Op: "make", Name: "None", Agents: []string{r.key("c")}}, "no group"},
		{team.GroupOp{Op: "make", Name: "  ", Agents: []string{r.key("c")}}, "1 to 32"},
		{team.GroupOp{Op: "make", Name: strings.Repeat("x", 33), Agents: []string{r.key("c")}}, "1 to 32"},
		{team.GroupOp{Op: "make", Name: "Empty"}, "first agent"},
		{team.GroupOp{Op: "make", Name: "Far", Agents: []string{teamtest.Key(t, r.home, "other/x")}}, "x is no agent of this workspace"},
		{team.GroupOp{Op: "rename", Group: core, Name: "next"}, "already"},
		{team.GroupOp{Op: "move", Agent: r.key("a"), Group: 999}, "no group 999"},
		{team.GroupOp{Op: "reorder", Groups: []int64{core}}, "each group"},
		{team.GroupOp{Op: "reorder", Groups: []int64{core, core}}, "each group"},
	} {
		_, err := team.ChangeGroups(r.db, r.ws, c.op, "p1", "", 1)
		r.refused(err, c.words)
	}
	r.want("core[a] Next[b]")
}

func TestAGroupGoesWithItsLastAgentWhetherMovedOrRetired(t *testing.T) {
	r := newGroupRig(t)
	r.make("Core", "a", "b")
	core := r.id("Core")
	r.make("App", "c")
	if c := r.move("c", "Core"); c.What != "moved c from App to Core; App went with its last agent" {
		t.Fatalf("the move: %q", c.What)
	}
	r.want("Core[a b c]")
	r.make("App", "c")
	if r.id("App") <= core+1 {
		t.Fatal("a new group took the id of one that is gone")
	}
	roster := team.NewRosterOn(r.db, r.home)
	if err := roster.Remove(r.key("a")); err != nil {
		t.Fatal(err)
	}
	r.want("Core[b] App[c]")
	if err := roster.Remove(r.key("c")); err != nil {
		t.Fatal(err)
	}
	r.want("Core[b]")
}

func TestAWorkspacesGroupsAndTheirHistoryGoWithIt(t *testing.T) {
	r := newGroupRig(t)
	r.make("Core", "a")
	if err := team.ClearWorkspace(r.db, r.ws); err != nil {
		t.Fatal(err)
	}
	r.want("")
	if list, err := team.GroupChanges(r.db, r.ws, 50); err != nil || len(list) != 0 {
		t.Fatalf("history %v, %v", list, err)
	}
}

func TestASeatGoesWithItsAgentAndIsNeverMovedItself(t *testing.T) {
	r := newGroupRig(t)
	r.make("Core", "a")
	seat, err := team.NewSeat(r.db, r.key("a"), 1)
	if err != nil {
		t.Fatal(err)
	}
	_, err = team.ChangeGroups(r.db, r.ws, team.GroupOp{Op: "move", Agent: seat}, "p1", "", 1)
	r.refused(err, "a-2 goes with a")
	r.want("Core[a]")
	r.move("a", "") // the seat does not keep the group up
	r.want("")
}

func TestAnUndoPutsBackWhatAChangeDid(t *testing.T) {
	r := newGroupRig(t)
	made := r.make("Core", "a", "b")
	r.make("App", "c")
	core, app := r.id("Core"), r.id("App")
	for _, op := range []team.GroupOp{
		{Op: "move", Agent: r.key("a"), Group: app},
		{Op: "move", Agent: r.key("c"), Group: core}, // App goes with it
		{Op: "rename", Group: core, Name: "Server"},
		{Op: "remove", Group: core},
		{Op: "reorder", Groups: []int64{app, core}},
		{Op: "make", Name: "Two", Agents: []string{r.key("a"), r.key("c")}},
	} {
		c := r.change(op)
		if r.groups() == "Core[a b] App[c]" {
			t.Fatalf("%s changed nothing", op.Op)
		}
		u := r.undo(c.ID)
		r.want("Core[a b] App[c]")
		if u.Undoes != c.ID || u.What != "undid: "+c.What || r.id("Core") != core || r.id("App") != app {
			t.Fatalf("the undo of %s: %+v", op.Op, u)
		}
		r.undoRefused(c.ID, fmt.Sprintf("undone by change %d", u.ID))
	}
	list, err := team.GroupChanges(r.db, r.ws, 2)
	if err != nil || len(list) != 2 || list[0].Undoes != list[1].ID || list[1].UndoneBy != list[0].ID {
		t.Fatalf("history %+v, %v", list, err)
	}
	r.undo(made.ID)
	r.want("App[c]")
	if _, err := team.UndoGroups(r.db, r.ws+1, made.ID, "p1", "", 2); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("another workspace's change: %v", err)
	}
}

func TestAnUndoIsRefusedWhenALaterChangeBuiltOnIt(t *testing.T) {
	r := newGroupRig(t)
	made := r.make("Core", "a")
	moved := r.move("b", "Core")
	r.undoRefused(made.ID, "another agent joined Core")
	r.move("b", "")
	r.undoRefused(moved.ID, "b was moved")
	renamed := r.change(team.GroupOp{Op: "rename", Group: r.id("Core"), Name: "Server"})
	r.undoRefused(made.ID, "renamed")
	r.make("Core", "c")
	r.undoRefused(renamed.ID, "another group Core")

	ordered := r.change(team.GroupOp{Op: "reorder", Groups: []int64{r.id("Core"), r.id("Server")}})
	r.change(team.GroupOp{Op: "rename", Group: r.id("Core"), Name: "App"})
	r.undo(ordered.ID) // a rename since does not build on the order
	r.want("Server[a] App[c]")

	removed := r.change(team.GroupOp{Op: "remove", Group: r.id("Server")})
	r.make("server", "b")
	r.undoRefused(removed.ID, "another group server")
	out := r.move("c", "server") // App goes
	back := r.move("c", "")
	r.undoRefused(out.ID, "c was moved")
	r.undo(back.ID)
	r.undo(out.ID)
	r.want("App[c] server[b]")
}

func TestAnUndoThatEmptiesAGroupSaysSo(t *testing.T) {
	r := newGroupRig(t)
	r.make("Core", "a", "b")
	r.make("App", "c")
	moved := r.move("b", "App")
	r.move("c", "")
	if u := r.undo(moved.ID); u.What != "undid: moved b from Core to App; App went with its last agent" {
		t.Fatalf("the undo: %q", u.What)
	}
	r.want("Core[a b]")
}

func TestAnUndoLeavesOutAnAgentRetiredSince(t *testing.T) {
	r := newGroupRig(t)
	r.make("Core", "a", "b")
	removed := r.change(team.GroupOp{Op: "remove", Group: r.id("Core")})
	moved := r.make("App", "c")
	roster := team.NewRosterOn(r.db, r.home)
	if err := roster.Remove(r.key("a")); err != nil {
		t.Fatal(err)
	}
	r.undo(removed.ID)
	r.want("Core[b] App[c]")
	again := r.change(team.GroupOp{Op: "remove", Group: r.id("Core")})
	for _, a := range []string{"b", "c"} {
		if err := roster.Remove(r.key(a)); err != nil {
			t.Fatal(err)
		}
	}
	r.undoRefused(again.ID, "no agent of Core is left")
	r.undoRefused(moved.ID, "App is gone")
}
