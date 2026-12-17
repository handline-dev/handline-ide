package office

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
)

// arranged is a workspace of four agents whose office, compact3's four desks, was arranged: its id, its w param and a caller on it.
func arranged(t *testing.T) (*sql.DB, int64, string, func(as, method, params string) map[string]any) {
	t.Helper()
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/worker", "gp/two", "gp/three")
	var ws int64
	if err := d.QueryRow("SELECT id FROM workspaces WHERE name = 'gp'").Scan(&ws); err != nil {
		t.Fatal(err)
	}
	w := fmt.Sprintf(`"workspace":"w%d"`, ws)
	layout, err := os.ReadFile("testdata/compact3.json")
	if err != nil {
		t.Fatal(err)
	}
	call := caller(t, d, home)
	result(t, call("", "office.offer", w+`,"layout":`+string(layout)))
	result(t, call("", "office.change", w+`,"base":0,"ops":[{"op":"move","piece":"p1","by":[0,0]}]`))
	return d, ws, w, call
}

// join adds an agent to ws, a temp of hiredFrom when it names an agent.
func join(t *testing.T, d *sql.DB, ws int64, name string, hiredFrom any) {
	t.Helper()
	if _, err := d.Exec("INSERT INTO agents(workspace, name, owner, created_at, hired_from) VALUES(?, ?, 'p1', 1, ?)", ws, name, hiredFrom); err != nil {
		t.Fatal(err)
	}
}

func desksIn(t *testing.T, d *sql.DB, ws int64) (desks int, version int64) {
	t.Helper()
	r, err := load(d, ws)
	if err != nil {
		t.Fatal(err)
	}
	if r.layout == nil {
		return 0, r.version
	}
	return r.layout.desks(), r.version
}

// seatsFrom fails unless ws's n desks have the seats 0 to n-1.
func seatsFrom(t *testing.T, d *sql.DB, ws int64, n int) {
	t.Helper()
	r, err := load(d, ws)
	if err != nil {
		t.Fatal(err)
	}
	seats := map[int]bool{}
	for _, p := range r.layout.Pieces {
		if p.Kind == "desk" {
			seats[seatOf(p)] = true
		}
	}
	if len(seats) != n || !seats[n-1] || r.layout.desks() != n {
		t.Fatalf("want the seats of %d desks: %v", n, seats)
	}
}

func pass(t *testing.T, d *sql.DB) {
	t.Helper()
	if err := FillDesks(d, 2); err != nil {
		t.Fatal(err)
	}
}

func TestAnArrangedOfficeGetsADeskForEachAgentThatJoins(t *testing.T) {
	d, ws, w, call := arranged(t)
	pass(t, d)
	join(t, d, ws, "temp", "a1")
	pass(t, d)
	if n, v := desksIn(t, d, ws); n != 4 || v != 1 {
		t.Fatalf("a desk for each already, a temp not counted: %d desks at version %d", n, v)
	}
	join(t, d, ws, "legal", nil)
	pass(t, d)
	pass(t, d)
	if n, v := desksIn(t, d, ws); n != 5 || v != 2 {
		t.Fatalf("one short: %d desks at version %d", n, v)
	}
	join(t, d, ws, "five", nil)
	join(t, d, ws, "six", nil)
	pass(t, d)
	if n, _ := desksIn(t, d, ws); n != 7 {
		t.Fatalf("two short: %d desks", n)
	}
	seatsFrom(t, d, ws, 7)
	list := result(t, call("", "office.changes", w))["changes"].([]any)
	if first := list[2].(map[string]any); first["said"] != "A desk for legal" || first["by"] != "p1" {
		t.Fatalf("the first desk's change: %v", first)
	}
}

func TestADeskTakenBackStaysAwayTillSomeoneElseJoins(t *testing.T) {
	d, ws, w, call := arranged(t)
	join(t, d, ws, "five", nil)
	join(t, d, ws, "six", nil)
	pass(t, d)
	for _, id := range []int{3, 2} {
		result(t, call("", "office.undo", fmt.Sprintf(`%s,"change":%d`, w, id)))
		pass(t, d)
	}
	if n, _ := desksIn(t, d, ws); n != 4 {
		t.Fatalf("after both undos: %d desks", n)
	}
	result(t, call("", "office.undo", w+`,"change":5`)) // the undo undone: its desk is back, and may go again
	result(t, call("", "office.undo", w+`,"change":6`))
	pass(t, d)
	if n, _ := desksIn(t, d, ws); n != 4 {
		t.Fatalf("taken back again: %d desks", n)
	}
	join(t, d, ws, "seven", nil)
	pass(t, d)
	if n, _ := desksIn(t, d, ws); n != 7 {
		t.Fatalf("someone joined since: %d desks", n)
	}
}

func TestAnEarlierDeskTakenBackStaysAwayToo(t *testing.T) {
	d, ws, w, call := arranged(t)
	for _, name := range []string{"five", "six"} {
		join(t, d, ws, name, nil)
		pass(t, d)
	}
	result(t, call("", "office.undo", w+`,"change":2`))
	pass(t, d)
	if n, _ := desksIn(t, d, ws); n != 5 {
		t.Fatalf("the desk of the one who joined first came back: %d desks", n)
	}
	result(t, call("", "office.reset", w)) // a new arrangement is another office
	result(t, call("", "office.change", w+`,"base":5,"ops":[{"op":"move","piece":"p1","by":[0,0]}]`))
	pass(t, d)
	if n, _ := desksIn(t, d, ws); n != 6 {
		t.Fatalf("an office arranged anew: %d desks", n)
	}
}

func TestTheSeatOfAnEarlierDeskTakenBackIsGivenAgain(t *testing.T) {
	d, ws, w, call := arranged(t)
	join(t, d, ws, "five", nil)
	join(t, d, ws, "six", nil)
	pass(t, d)
	result(t, call("", "office.undo", w+`,"change":2`))
	join(t, d, ws, "seven", nil)
	pass(t, d)
	seatsFrom(t, d, ws, 7)
}

func TestAnArrangementBroughtBackGetsTheDesksItIsShort(t *testing.T) {
	d, ws, w, call := arranged(t)
	result(t, call("", "office.reset", w))
	join(t, d, ws, "five", nil)
	pass(t, d)
	if n, v := desksIn(t, d, ws); n != 0 || v != 2 {
		t.Fatalf("an office nobody arranged is left alone: %d desks at version %d", n, v)
	}
	result(t, call("", "office.restore", w))
	pass(t, d)
	if n, _ := desksIn(t, d, ws); n != 5 {
		t.Fatalf("after the restore: %d desks", n)
	}
}

func TestAFullOfficeIsLeftAsItIs(t *testing.T) {
	d, ws, _, _ := arranged(t)
	join(t, d, ws, "five", nil)
	last := 0
	for i := 0; ; i++ {
		pass(t, d)
		n, v := desksIn(t, d, ws)
		if n == last {
			if pass(t, d); n < 8 {
				t.Fatalf("no place for a desk after %d", n)
			}
			if _, now := desksIn(t, d, ws); now != v {
				t.Fatalf("a full office changed: version %d, then %d", v, now)
			}
			return
		}
		if i > 60 {
			t.Fatal("the office never fills")
		}
		last = n
		join(t, d, ws, fmt.Sprint("more", i), nil)
	}
}

func TestADeskGoesBesideAnotherInLineWithIt(t *testing.T) {
	for name, want := range map[string][2]int{"compact3": {6, 7}, "roomy4": {5, 6}, "wide6": {9, 3}, "roomy6flip": {18, 6}} {
		l := office(t, name)
		op, _, ok := addDesk(l, founder)
		if !ok || *op.At != want {
			t.Errorf("%s: a desk at %v, want %v", name, op.At, want)
		}
	}
}

func TestADeskIsInLineOnlyWithOnesThatFaceItsWay(t *testing.T) {
	w := 20 * Square
	l := &Layout{V: 1, W: w, D: w, Entry: [2]float64{0.5 * Square, 19.5 * Square}, Floor: Rect{0, 0, w, w}, Fixed: json.RawMessage("[]")}
	mustApply(t, l, founder, place("desk", 2, 3), place("desk", 12, 10))
	l.Pieces[1].Args = json.RawMessage(`{"seat":1,"down":true}`)
	if op, _, ok := addDesk(l, founder); !ok || *op.At != [2]int{4, 3} {
		t.Fatalf("a desk at %v, want beside the one facing its way", op.At)
	}
}

func TestAnOfficeFilledWithDesksLeavesAWayToEveryChair(t *testing.T) {
	for _, name := range offices {
		l := office(t, name)
		for n := 0; ; n++ {
			for id, way := range l.satAt() {
				if !way {
					t.Fatalf("%s: no way to the chair of %s after %d desks", name, id, n)
				}
			}
			if _, _, ok := addDesk(l, founder); !ok {
				break
			}
		}
	}
}

func TestTempsDoNotKeepADeskFromGoing(t *testing.T) {
	d, ws, w, call := arranged(t)
	result(t, call("", "office.change", w+`,"base":1,"ops":[{"op":"place","kind":"desk","at":[6,7]}]`))
	join(t, d, ws, "temp", "a1")
	join(t, d, ws, "temp2", "a1")
	result(t, call("", "office.change", w+`,"base":2,"ops":[{"op":"remove","piece":"p4"}]`))
	refusedRPC(t, call("", "office.change", w+`,"base":3,"ops":[{"op":"remove","piece":"p3"}]`), "keeps 4 desks")
}
