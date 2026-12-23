package team

import (
	"database/sql"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

func boardOf(t *testing.T, home string) *sql.DB {
	t.Helper()
	d, err := store.Shared(paths.DBFile(home))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func run(t *testing.T, d *sql.DB, q sqltext.SQL, args ...any) {
	t.Helper()
	if _, err := d.Exec(string(q), args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func looksOf(t *testing.T, d *sql.DB) map[string]Look {
	t.Helper()
	if err := AssignLooks(d); err != nil {
		t.Fatal(err)
	}
	rs, err := d.Query("SELECT w.name || '/' || a.name, a.look FROM agents a JOIN workspaces w ON w.id = a.workspace")
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	out := map[string]Look{}
	for rs.Next() {
		var n string
		var text sql.NullString
		if err := rs.Scan(&n, &text); err != nil {
			t.Fatal(err)
		}
		l, ok := ParseLook(text.String)
		if !ok {
			t.Fatalf("%s has look %q", n, text.String)
		}
		out[n] = l
	}
	return out
}

// Hash 7, then n*31 + code, kept to 32 bits: a12345 wraps to 446411577.
func TestLookOrderIsEveryPersonFromTheKeysOwn(t *testing.T) {
	const h = 446411577
	n := len(rpc.LookPeople)
	o := lookOrder("a12345")
	person := func(i int) Look { p := rpc.LookPeople[i]; return Look{Head: p.Head, Top: p.Top, Bottom: p.Bottom} }
	if len(o) != n || o[0] != person(h%n) || o[n-1] != person((h+n-1)%n) {
		t.Fatalf("order %v", o)
	}
}

func TestTeammatesGetDifferentHeadsThatStayWhenTheTeamChanges(t *testing.T) {
	home := newHome(t)
	r := NewRoster(home)
	register(t, r, "shop", "shop/ui", "shop/api", "shop/web")
	d := boardOf(t, home)
	before := looksOf(t, d)
	different := func(all map[string]Look) {
		t.Helper()
		seen := map[string]bool{}
		for n, l := range all {
			if seen[l.Head] || !slices.Contains(lookOrder("a1"), l) {
				t.Fatalf("%s got %v: %v", n, l, all)
			}
			seen[l.Head] = true
		}
	}
	different(before)
	if err := r.Remove("shop/api"); err != nil {
		t.Fatal(err)
	}
	register(t, r, "shop/db", "shop/aa")
	after := looksOf(t, d)
	for _, n := range []string{"shop/lead", "shop/ui", "shop/web"} {
		if after[n] != before[n] {
			t.Fatalf("%s moved from %v to %v", n, before[n], after[n])
		}
	}
	different(after)
}

// A head a teammate wears with clothes of its own choice is taken all the same.
func TestAHeadInOtherClothesIsTaken(t *testing.T) {
	home := newHome(t)
	register(t, NewRoster(home), "shop", "shop/ui")
	d := boardOf(t, home)
	looksOf(t, d)
	var id int64
	if err := d.QueryRow("SELECT id FROM agents WHERE name = 'ui'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	order := lookOrder("a" + strconv.FormatInt(id, 10))
	run(t, d, "UPDATE agents SET look = NULL WHERE id = ?", id)
	run(t, d, "UPDATE agents SET look = ? WHERE name = 'lead'", Look{Head: order[0].Head, Top: order[1].Top, Bottom: order[1].Bottom}.Text())
	if got := looksOf(t, d)["shop/ui"]; got != order[1] {
		t.Fatalf("shop/ui took %v, order %v", got, order[:2])
	}
}

// blog/ui's first choice is shop/ui's head, so it takes the next its teammates leave.
func TestTheSameNameInAnotherWorkspaceGetsAnotherHead(t *testing.T) {
	home := newHome(t)
	register(t, NewRoster(home), "shop", "shop/ui", "blog", "blog/ui")
	d := boardOf(t, home)
	looksOf(t, d)
	var id, lead int64
	if err := d.QueryRow("SELECT a.id, w.lead FROM agents a JOIN workspaces w ON w.id = a.workspace WHERE w.name = 'blog' AND a.name = 'ui'").Scan(&id, &lead); err != nil {
		t.Fatal(err)
	}
	order := lookOrder("a" + strconv.FormatInt(id, 10))
	run(t, d, "UPDATE agents SET look = NULL WHERE id = ?", id)
	run(t, d, "UPDATE agents SET look = ? WHERE id = ?", order[2].Text(), lead)
	run(t, d, "UPDATE agents SET look = ? WHERE name = 'ui' AND id != ?", Look{Head: order[0].Head, Top: order[1].Top, Bottom: order[1].Bottom}.Text(), id)
	if got := looksOf(t, d); got["blog/ui"] != order[1] {
		t.Fatalf("blog/ui took %v, order %v: %v", got["blog/ui"], order[:3], got)
	}
}

func TestASeatTakesItsAgentsLookAndFollowsIt(t *testing.T) {
	home := newHome(t)
	r := NewRoster(home)
	register(t, r, "shop", "shop/ui")
	d := boardOf(t, home)
	ui := looksOf(t, d)["shop/ui"]
	register(t, r, "shop/ui-2")
	run(t, d, "UPDATE agents SET hired_from = (SELECT 'a' || id FROM agents WHERE name = 'ui') WHERE name = 'ui-2'")
	if got := looksOf(t, d)["shop/ui-2"]; got != ui {
		t.Fatalf("the seat looks like %v, its agent %v", got, ui)
	}
	for _, p := range rpc.LookPeople {
		if p.Top != ui.Top {
			ui.Top = p.Top // the same head in another top
			break
		}
	}
	run(t, d, "UPDATE agents SET look = ? WHERE name = 'ui'", ui.Text())
	if got := looksOf(t, d)["shop/ui-2"]; got != ui {
		t.Fatalf("the seat looks like %v after its agent changed to %v", got, ui)
	}
}

// A kept look the people no longer have is given again.
func TestALookThatIsNoneIsGivenAgain(t *testing.T) {
	home := newHome(t)
	register(t, NewRoster(home), "shop")
	d := boardOf(t, home)
	given := looksOf(t, d)["shop/lead"]
	run(t, d, "UPDATE agents SET look = 'nobody/green/navy'")
	if got := looksOf(t, d)["shop/lead"]; got != given {
		t.Fatalf("look %v, want %v", got, given)
	}
}

func TestALookIsSetOfKnownPartsOnlyAndClearedForANewOne(t *testing.T) {
	home := newHome(t)
	r := NewRoster(home)
	register(t, r, "shop")
	d := boardOf(t, home)
	given := looksOf(t, d)["shop/lead"]
	for _, bad := range []any{int64(3), true, "", "x", given.Head, "x/green/navy", given.Head + "/x/navy", given.Head + "/green/x", given.Text() + "/", given.Text() + "/x", given.Text() + "/sweater",
		given.Text() + "/" + rpc.LookKinds[0] + "/", given.Text() + "/" + rpc.LookSkins[0] + "/" + rpc.LookKinds[0]} {
		if why, _ := r.SetField("shop/lead", "look", bad); !strings.Contains(why, "look must be") {
			t.Fatalf("look %v: %q", bad, why)
		}
	}
	for _, skin := range rpc.LookSkins {
		if slices.Contains(rpc.LookKinds, skin) {
			t.Fatalf("%s is a skin and a kind of top: a look names either without saying which", skin)
		}
	}
	for _, other := range []Look{
		{Head: given.Head, Top: rpc.LookPeople[0].Top, Bottom: rpc.LookPeople[1].Bottom},
		{Head: given.Head, Top: rpc.LookPeople[0].Top, Bottom: rpc.LookPeople[1].Bottom, Kind: rpc.LookKinds[0]},
		{Head: given.Head, Top: rpc.LookTops[0], Bottom: rpc.LookPeople[1].Bottom, Skin: rpc.LookSkins[0]},
		{Head: given.Head, Top: rpc.LookTops[0], Bottom: rpc.LookPeople[1].Bottom, Kind: rpc.LookKinds[0], Skin: rpc.LookSkins[0]},
	} {
		save(t, r, other.Text())
		if got := looksOf(t, d)["shop/lead"]; got != other {
			t.Fatalf("look %v after setting %v", got, other)
		}
		if cfg, err := r.Read("shop/lead"); err != nil || lookText(cfg) != other.Text() {
			t.Fatalf("the setting reads %v (%v)", cfg["look"], err)
		}
	}
	save(t, r, nil)
	if got := looksOf(t, d)["shop/lead"]; got != given {
		t.Fatalf("a cleared look is given again: %v, first %v", got, given)
	}
}

func save(t *testing.T, r *Roster, look any) {
	t.Helper()
	if why, err := r.SetField("shop/lead", "look", look); why != "" || err != nil {
		t.Fatal(why, err)
	}
}
