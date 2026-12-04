package team

import (
	"database/sql"
	"strconv"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/paths"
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

func run(t *testing.T, d *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := d.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func looksOf(t *testing.T, d *sql.DB) map[string]int64 {
	t.Helper()
	if err := AssignLooks(d); err != nil {
		t.Fatal(err)
	}
	rs, err := d.Query("SELECT w.name || '/' || a.name, a.look FROM agents a JOIN workspaces w ON w.id = a.workspace")
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	out := map[string]int64{}
	for rs.Next() {
		var n string
		var l sql.NullInt64
		if err := rs.Scan(&n, &l); err != nil {
			t.Fatal(err)
		}
		if !l.Valid {
			t.Fatalf("%s has no look", n)
		}
		out[n] = l.Int64
	}
	return out
}

// The order is the app's: hash 7, then n*31 + code, kept to 32 bits; a12345 wraps to 446411577.
func TestLookOrderIsTheAppsOrder(t *testing.T) {
	const h = 446411577
	o := LookOrder("a12345", 25, 13)
	if len(o) != 25 || o[0] != h%13 || o[12] != (h+12)%13 || o[13] != 13+h%12 || o[24] != 13+(h+11)%12 {
		t.Fatalf("order %v", o)
	}
}

// The first run gives what the app's figureRows drew (computed by apps/web/src/town/sheet.ts for these keys), the seat its agent's.
func TestTheFirstRunKeepsTheFacesTheAppDrew(t *testing.T) {
	d := boardOf(t, newHome(t))
	run(t, d, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'blog', '', 0), (2, 'shop', '', 0)")
	run(t, d, "INSERT INTO agents(id, workspace, name, owner, created_at, hired_from) VALUES"+
		"(12345, 1, 'lead', 'p1', 0, NULL), (70001, 1, 'ui', 'p1', 0, NULL), (70002, 1, 'ui-2', 'p1', 0, 'a70001'), (4, 1, 'zed', 'p1', 0, NULL),"+
		"(99999, 2, 'lead', 'p1', 0, NULL), (31337, 2, 'api', 'p1', 0, NULL), (5, 2, 'web', 'p1', 0, NULL)")
	run(t, d, "UPDATE workspaces SET lead = CASE id WHEN 1 THEN 12345 ELSE 99999 END")
	want := map[string]int64{"blog/lead": 1, "blog/ui": 9, "blog/ui-2": 9, "blog/zed": 11, "shop/lead": 10, "shop/api": 5, "shop/web": 11}
	got := looksOf(t, d)
	for n, l := range want {
		if got[n] != l {
			t.Fatalf("%s: %d, the app drew %d (%v)", n, got[n], l, got)
		}
	}
}

func TestTeammatesGetDifferentLooksThatStayWhenTheTeamChanges(t *testing.T) {
	home := newHome(t)
	r := NewRoster(home)
	register(t, r, "shop", "shop/ui", "shop/api", "shop/web")
	d := boardOf(t, home)
	before := looksOf(t, d)
	seen := map[int64]bool{}
	for n, l := range before {
		if seen[l] || l < 0 || l >= rpc.Looks {
			t.Fatalf("%s got %d: %v", n, l, before)
		}
		seen[l] = true
	}
	if err := r.Remove("shop/api"); err != nil {
		t.Fatal(err)
	}
	register(t, r, "shop/db", "shop/aa")
	after := looksOf(t, d)
	for _, n := range []string{"shop/lead", "shop/ui", "shop/web"} {
		if after[n] != before[n] {
			t.Fatalf("%s moved from %d to %d", n, before[n], after[n])
		}
	}
	seen = map[int64]bool{}
	for n, l := range after {
		if seen[l] {
			t.Fatalf("%s shares %d: %v", n, l, after)
		}
		seen[l] = true
	}
}

// blog/ui's first choice is shop/ui's look, so it takes the next its teammates leave.
func TestTheSameNameInAnotherWorkspaceGetsAnotherLook(t *testing.T) {
	home := newHome(t)
	register(t, NewRoster(home), "shop", "shop/ui", "blog", "blog/ui")
	d := boardOf(t, home)
	looksOf(t, d)
	var id, lead int64
	if err := d.QueryRow("SELECT a.id, w.lead FROM agents a JOIN workspaces w ON w.id = a.workspace WHERE w.name = 'blog' AND a.name = 'ui'").Scan(&id, &lead); err != nil {
		t.Fatal(err)
	}
	order := LookOrder("a"+strconv.FormatInt(id, 10), rpc.Looks, rpc.LooksOwnClothes)
	run(t, d, "UPDATE agents SET look = NULL WHERE id = ?", id)
	run(t, d, "UPDATE agents SET look = ? WHERE id = ?", order[2], lead)
	run(t, d, "UPDATE agents SET look = ? WHERE name = 'ui' AND id != ?", order[0], id)
	if got := looksOf(t, d); got["blog/ui"] != order[1] {
		t.Fatalf("blog/ui took %d, order %v: %v", got["blog/ui"], order[:3], got)
	}
}

func TestASeatTakesItsAgentsLookAndFollowsIt(t *testing.T) {
	home := newHome(t)
	r := NewRoster(home)
	register(t, r, "shop", "shop/ui")
	d := boardOf(t, home)
	looksOf(t, d)
	register(t, r, "shop/ui-2")
	run(t, d, "UPDATE agents SET hired_from = (SELECT 'a' || id FROM agents WHERE name = 'ui') WHERE name = 'ui-2'")
	if got := looksOf(t, d); got["shop/ui-2"] != got["shop/ui"] {
		t.Fatalf("the seat looks like %d, its agent %d", got["shop/ui-2"], got["shop/ui"])
	}
	run(t, d, "UPDATE agents SET look = (look + 1) % 25 WHERE name = 'ui'")
	if got := looksOf(t, d); got["shop/ui-2"] != got["shop/ui"] {
		t.Fatalf("the seat looks like %d after its agent changed to %d", got["shop/ui-2"], got["shop/ui"])
	}
}

func TestALookIsSetInRangeOnlyAndClearedForANewOne(t *testing.T) {
	home := newHome(t)
	r := NewRoster(home)
	register(t, r, "shop")
	d := boardOf(t, home)
	given := looksOf(t, d)["shop/lead"]
	for _, bad := range []string{"25", "-1", "x", "1000"} {
		if _, why := r.ChangesFor(d, "shop/lead", map[string]string{"look": bad}, "", idleText); !strings.Contains(why, "look must be") {
			t.Fatalf("look %s: %q", bad, why)
		}
	}
	other := (given + 1) % rpc.Looks
	save(t, r, d, strconv.FormatInt(other, 10))
	if got := looksOf(t, d)["shop/lead"]; got != other {
		t.Fatalf("look %d after setting %d", got, other)
	}
	save(t, r, d, "")
	if got := looksOf(t, d)["shop/lead"]; got != given {
		t.Fatalf("a cleared look is given again: %d, first %d", got, given)
	}
}

func idleText(int64) string { return "" }

func save(t *testing.T, r *Roster, d *sql.DB, look string) {
	t.Helper()
	c, why := r.ChangesFor(d, "shop/lead", map[string]string{"look": look}, "", idleText)
	if why != "" {
		t.Fatal(why)
	}
	if ok, said := r.SaveSettings("shop/lead", c, nil); !ok {
		t.Fatal(said)
	}
}
