package office

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

// room is an empty office eight squares by eight with its door in the middle of the front.
func room() *Layout {
	w := 8 * Square
	return &Layout{V: 1, W: w, D: w, Entry: [2]float64{w / 2, w - Square/2}, Floor: Rect{0, 0, w, w}, Fixed: json.RawMessage("[]")}
}

func near(a, b Rect) bool {
	return math.Abs(a.X0-b.X0)+math.Abs(a.Z0-b.Z0)+math.Abs(a.X1-b.X1)+math.Abs(a.Z1-b.Z1) < 1e-9
}

func turnOp(id string) Op { return Op{Op: "turn", Piece: id} }

func TestATurnedPieceStandsTurnedAboutItsSquare(t *testing.T) {
	k := Kinds["sofa"] // 0.98 across, 0.39 to 0.8 deep: its centre is over square 1,1, whose centre is the pivot
	pv := 1.5 * Square
	want := []Rect{
		k.Bounds,
		{pv - (0.8 - pv), 0, pv - (0.39 - pv), 0.98},
		{2*pv - 0.98, 2*pv - 0.8, 2 * pv, 2*pv - 0.39},
		{0.39, 2*pv - 0.98, 0.8, 2 * pv},
	}
	spans := [][2]int{{3, 2}, {2, 3}, {3, 2}, {2, 3}}
	for turn := range 4 {
		p := Piece{Kind: "sofa", Shift: [2]int{2, 1}, Solid: k.Solid, Bounds: k.Bounds, Turn: turn}
		if turn > 0 {
			p.Pivot = pivotOf(k.Bounds)
		}
		at := want[turn].moved(2*Square, Square)
		if !near(p.boundsNow(), at) || !near(p.solidNow()[0], at) {
			t.Errorf("turn %d: bounds %+v solid %+v, want %+v", turn, p.boundsNow(), p.solidNow(), at)
		}
		if s := spanOf(p.boundsNow()); s != spans[turn] {
			t.Errorf("turn %d covers %v squares, want %v", turn, s, spans[turn])
		}
	}
}

func TestATurnIsAQuarterClockwiseAsShownAndFourComeBackToTheStart(t *testing.T) {
	for _, flip := range []bool{false, true} {
		l := room()
		l.Flip = flip
		ids, _ := mustApply(t, l, founder, place("sofa", 2, 2))
		was, _ := json.Marshal(l)
		step := map[bool]int{false: 1, true: 3}[flip]
		for n := 1; n <= 4; n++ {
			_, touched := mustApply(t, l, founder, turnOp(ids[0]))
			p := l.Pieces[0]
			if p.Turn != n*step%4 || len(touched) != 1 || touched[0].After.Turn != p.Turn {
				t.Fatalf("flip %v, turn %d: kept turn %d, touched %+v", flip, n, p.Turn, touched)
			}
			if _, size := l.Shown(0); size != [2]int{3 - n%2, 2 + n%2} {
				t.Fatalf("flip %v, turn %d: shown %v squares", flip, n, size)
			}
			if (p.Pivot == nil) != (p.Turn == 0) || p.Pivot != nil && *p.Pivot != *pivotOf(p.Bounds) {
				t.Fatalf("flip %v, turn %d: pivot %v", flip, n, p.Pivot)
			}
		}
		if now, _ := json.Marshal(l); string(now) != string(was) {
			t.Errorf("flip %v: four turns left\n %s\nwas\n %s", flip, now, was)
		}
	}
}

func TestADeskTurnsHalfRoundAndFacesTheOtherWay(t *testing.T) {
	for _, flip := range []bool{false, true} {
		l := room()
		l.Flip = flip
		ids, _ := mustApply(t, l, founder, place("desk", 2, 2))
		was := l.Pieces[0].boundsNow()
		if down(l.Pieces[0]) {
			t.Fatalf("flip %v: a desk faces the camera before a turn", flip)
		}
		_, touched := mustApply(t, l, founder, turnOp(ids[0]))
		p := l.Pieces[0]
		if p.Turn != 2 || p.Pivot == nil || len(touched) != 1 || !down(p) {
			t.Fatalf("flip %v: one turn kept %+v", flip, p)
		}
		mustApply(t, l, founder, turnOp(ids[0]))
		if p := l.Pieces[0]; p.Turn != 0 || p.Pivot != nil || down(p) || !near(p.boundsNow(), was) {
			t.Fatalf("flip %v: two turns kept %+v", flip, p)
		}
	}
	l := room()
	mustApply(t, l, founder, place("desk", 2, 2))
	l.Pieces[0].Args = json.RawMessage(`{"down":true}`)
	mustApply(t, l, founder, turnOp("p1"))
	if down(l.Pieces[0]) {
		t.Errorf("a desk that faced the camera, turned, still does")
	}
}

func TestATurnIsRefusedWhereThePieceWouldNotStand(t *testing.T) {
	l := room()
	ids, _ := mustApply(t, l, founder, place("cooler", 1, 1))
	refusedWith(t, l, founder, "state", ids[0]+" does not turn", turnOp(ids[0]))

	l = room()
	ids, _ = mustApply(t, l, founder, place("sofa", 1, 1), place("bin", 2, 0))
	refusedWith(t, l, founder, "state", "on something", turnOp(ids[0]))

	l = corridor()
	ids, _ = mustApply(t, l, founder, place("lowShelf", 1, 0))
	refusedWith(t, l, founder, "state", "shut off", turnOp(ids[0]))

	l = room()
	ids, _ = mustApply(t, l, founder, place("sofa", 2, 2), Op{Op: "lock", Piece: "p1"})
	refusedWith(t, l, agent("a2"), "state", "locked", turnOp(ids[0]))
	refusedWith(t, l, Who{Key: "a3", Now: 1}, "role", "arrange", turnOp(ids[0]))
}

func TestAnUndoOfATurnPutsItBackUnlessThePieceMovedSince(t *testing.T) {
	l := room()
	ids, _ := mustApply(t, l, founder, place("sofa", 2, 2))
	was := l.Pieces[0]
	_, turned := mustApply(t, l, founder, turnOp(ids[0]))
	if _, r := Undo(l, turned, founder); r != nil || !same(&l.Pieces[0], &was) {
		t.Fatalf("undo of a turn: %v, %+v", r, l.Pieces[0])
	}
	mustApply(t, l, founder, turnOp(ids[0]), turnOp(ids[0]), turnOp(ids[0]))
	three := clonePiece(l.Pieces[0])
	_, wrapped := mustApply(t, l, founder, turnOp(ids[0]))
	if _, r := Undo(l, wrapped, founder); r != nil || !same(&l.Pieces[0], &three) || l.Pieces[0].Pivot == nil {
		t.Fatalf("undo of the turn back to the start: %v, %+v", r, l.Pieces[0])
	}
	_, turned = mustApply(t, l, founder, turnOp(ids[0]))
	mustApply(t, l, founder, move(ids[0], 1, 0))
	if _, r := Undo(l, turned, founder); r == nil || !strings.Contains(r.Reason, "changed since") {
		t.Fatalf("undo of a turn after a later move: %+v", r)
	}
}

func TestAnOfferedLayoutKeepsTurnsOnTheirSquares(t *testing.T) {
	l := room()
	mustApply(t, l, founder, place("sofa", 2, 2))
	mustApply(t, l, founder, turnOp("p1"))
	if why := valid(l); why != "" {
		t.Fatalf("a turned sofa: %s", why)
	}
	p := &l.Pieces[0]
	for _, bad := range []func(){func() { p.Turn = 4 }, func() { p.Pivot = nil }, func() { p.Pivot[0] += Square }, func() { p.Turn = 0 }} {
		was := clonePiece(*p)
		bad()
		if why := valid(l); !strings.Contains(why, "turn is 0 to 3") {
			t.Errorf("%+v passed: %q", *p, why)
		}
		*p = was
	}
}
