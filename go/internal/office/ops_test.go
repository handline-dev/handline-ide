package office

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
)

// The testdata offices are the app's own, as offerOf (apps/web/src/town/offer.ts) sends them: a roomy team of four, a compact team of
// three, a wide team of six and a roomy team of six drawn mirrored.
var offices = []string{"roomy4", "compact3", "wide6", "roomy6flip"}

func office(t *testing.T, name string) *Layout {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var l Layout
	if err := json.Unmarshal(b, &l); err != nil {
		t.Fatal(err)
	}
	return &l
}

var founder = Who{Key: "p1", Founder: true, Arrange: true, Hang: true, Now: 1}

func agent(key string) Who { return Who{Key: key, Arrange: true, Hang: true, Now: 1} }

func first(l *Layout, kind string) *Piece {
	for i := range l.Pieces {
		if l.Pieces[i].Kind == kind {
			return &l.Pieces[i]
		}
	}
	return nil
}

func move(id string, dc, dr int) Op  { return Op{Op: "move", Piece: id, By: &[2]int{dc, dr}} }
func place(kind string, c, r int) Op { return Op{Op: "place", Kind: kind, At: &[2]int{c, r}} }

func mustApply(t *testing.T, l *Layout, who Who, ops ...Op) ([]string, []Touch) {
	t.Helper()
	placed, touched, r := Apply(l, ops, who)
	if r != nil {
		t.Fatalf("refused: %s (%s)", r.Reason, r.Gate)
	}
	return placed, touched
}

func refusedWith(t *testing.T, l *Layout, who Who, gate, words string, ops ...Op) {
	t.Helper()
	_, _, r := Apply(l, ops, who)
	if r == nil || r.Gate != gate || !strings.Contains(r.Reason, words) {
		t.Fatalf("want refused %s %q, got %+v", gate, words, r)
	}
}

func TestEveryPieceOfADrawnOfficeStandsWhereItIs(t *testing.T) {
	for _, name := range offices {
		l := office(t, name)
		for _, p := range l.Pieces {
			if _, _, r := Apply(l, []Op{move(p.ID, 0, 0)}, founder); r != nil {
				t.Errorf("%s: %s (%s) refused where it was drawn: %s", name, p.ID, p.Kind, r.Reason)
			}
		}
	}
}

func TestAMoveShiftsByWholeSquaresAsShownAndOnlyWhereItFits(t *testing.T) {
	for _, name := range offices {
		l := office(t, name)
		moved := 0
		for _, p := range l.Pieces {
			for _, by := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				try := office(t, name)
				_, touched, r := Apply(try, []Op{move(p.ID, by[0], by[1])}, founder)
				if r != nil {
					continue
				}
				moved++
				want := [2]int{try.mirror(by[0]), by[1]}
				if len(touched) != 1 || touched[0].After.Shift != want {
					t.Fatalf("%s: %s moved by %v: %+v", name, p.ID, by, touched)
				}
			}
		}
		if moved == 0 {
			t.Errorf("%s: no piece moves anywhere", name)
		}
	}
}

func TestAPieceGoesNeitherOffTheFloorNorOnAnother(t *testing.T) {
	l := office(t, "roomy4")
	sofa := first(l, "sofa")
	before, _ := json.Marshal(l)
	refusedWith(t, l, founder, "state", "off the floor", move(sofa.ID, 0, -40))
	if after, _ := json.Marshal(l); string(after) != string(before) {
		t.Fatal("a refused change left the layout changed")
	}
	refusedWith(t, l, founder, "state", "off the floor", move(sofa.ID, 0, 40))
	var desks []string
	for _, p := range l.Pieces {
		if p.Kind == "desk" {
			desks = append(desks, p.ID)
		}
	}
	a, b := l.Pieces[l.find(desks[0])], l.Pieces[l.find(desks[1])]
	dc := int(math.Round((b.Bounds.X0 - a.Bounds.X0) / Square))
	dr := int(math.Round((b.Bounds.Z0 - a.Bounds.Z0) / Square))
	refusedWith(t, l, founder, "state", "on something", move(a.ID, dc, dr))
}

// corridor is a room three squares wide and five deep with its door in the middle of the front: whatever stands across the middle
// column shuts the back off.
func corridor() *Layout {
	w, d := 3*Square, 5*Square
	return &Layout{V: 1, W: w, D: d, Entry: [2]float64{1.5 * Square, 4.5 * Square}, Floor: Rect{0, 0, w, d}, Fixed: json.RawMessage("[]"),
		FixedSolid: []Rect{{0, 2 * Square, Square, 3 * Square}, {2 * Square, 2 * Square, 3 * Square, 3 * Square}}}
}

func TestAPieceThatShutsFloorOffFromTheDoorIsRefused(t *testing.T) {
	l := corridor()
	refusedWith(t, l, founder, "state", "shut off", place("bin", 1, 2))
	if _, _, r := Apply(corridor(), []Op{place("bin", 0, 0)}, founder); r != nil {
		t.Fatalf("a bin in a back corner shuts nothing off: %s", r.Reason)
	}
}

func TestPlaceStandsTheFootprintOnTheSquareAsShown(t *testing.T) {
	for _, name := range []string{"roomy4", "roomy6flip"} {
		l := office(t, name)
		placed := 0
		for c := 0; c < l.cols() && placed == 0; c++ {
			for r := 0; r < 12 && placed == 0; r++ {
				try := office(t, name)
				ids, _, refusal := Apply(try, []Op{place("board", c, r)}, founder)
				if refusal != nil {
					continue
				}
				placed++
				at, size := try.Shown(try.find(ids[0]))
				if w, d := Kinds["board"].Size(); at != [2]int{c, r} || size != [2]int{w, d} {
					t.Errorf("%s: placed at %d,%d stands on %v, %v squares", name, c, r, at, size)
				}
			}
		}
		if placed == 0 {
			t.Errorf("%s: a board fits nowhere", name)
		}
	}
}

func desksOf(l *Layout) map[string]int {
	out := map[string]int{}
	for _, p := range l.Pieces {
		if p.Kind == "desk" {
			out[p.ID] = seatOf(p)
		}
	}
	return out
}

func TestDesksNeverFewerThanTheTeamAndSeatsCloseUp(t *testing.T) {
	l := office(t, "roomy4") // four agents and the desk the founder hires at
	who := founder
	who.Team = 4
	seats := desksOf(l)
	var second string
	for id, s := range seats {
		if s == 1 {
			second = id
		}
	}
	mustApply(t, l, who, Op{Op: "remove", Piece: second})
	after := desksOf(l)
	for id, s := range seats {
		if id != second && s > 1 && after[id] != s-1 {
			t.Errorf("%s kept seat %d after seat 1 went", id, after[id])
		}
	}
	for id := range after {
		refusedWith(t, l, who, "state", "keeps 4 desks", Op{Op: "remove", Piece: id})
		break
	}
	refusedWith(t, l, who, "state", "owner's desk", Op{Op: "remove", Piece: first(l, "founderDesk").ID})
}

func TestTheRulesSayWhoArrangesHangsAndLocks(t *testing.T) {
	l := office(t, "roomy4")
	sofa := first(l, "sofa").ID
	looker := Who{Key: "a2", Now: 1}
	refusedWith(t, l, looker, "role", "arrange", move(sofa, 1, 0))
	refusedWith(t, l, looker, "role", "hang", Op{Op: "hang", Piece: first(l, "teamBoard").ID, Pin: &PinIn{Kind: "link", Ref: "https://example.com"}})
	refusedWith(t, l, agent("a2"), "role", "only the owner", Op{Op: "lock", Piece: sofa})
	mustApply(t, l, founder, Op{Op: "lock", Piece: sofa})
	refusedWith(t, l, agent("a2"), "state", "locked", move(sofa, 0, 0))
	mustApply(t, l, founder, move(sofa, 0, 0))
}

func TestThingsHangOnBoardsEaselsAndScreensOnly(t *testing.T) {
	l := office(t, "roomy4")
	board := first(l, "teamBoard").ID
	link := func(ref string) Op { return Op{Op: "hang", Piece: board, Pin: &PinIn{Kind: "link", Ref: ref}} }
	refusedWith(t, l, agent("a2"), "state", "http or https", link("file:///etc/passwd"))
	refusedWith(t, l, agent("a2"), "state", "attachment's id", Op{Op: "hang", Piece: board, Pin: &PinIn{Kind: "file", Ref: "x)"}})
	refusedWith(t, l, agent("a2"), "state", "nothing hangs", Op{Op: "hang", Piece: first(l, "sofa").ID, Pin: &PinIn{Kind: "page", Ref: "/tasks"}})
	for i := 0; i < mostPins; i++ {
		mustApply(t, l, agent("a2"), link("https://example.com"))
	}
	refusedWith(t, l, agent("a2"), "state", "full", link("https://example.com"))
	pin := l.Pieces[l.find(board)].Pins[0].ID
	refusedWith(t, l, agent("a3"), "role", "hung by a2", Op{Op: "unhang", Piece: board, PinID: pin})
	mustApply(t, l, agent("a2"), Op{Op: "unhang", Piece: board, PinID: pin})

	ids, _ := mustApply(t, l, founder, place("easel", 0, 0))
	if ids == nil {
		return
	}
	pic := Op{Op: "hang", Piece: ids[0], Pin: &PinIn{Kind: "picture", Ref: "0123456789abcdef"}}
	refusedWith(t, l, founder, "state", "holds picture, not a link", Op{Op: "hang", Piece: ids[0], Pin: &PinIn{Kind: "link", Ref: "https://a"}})
	mustApply(t, l, founder, pic)
	refusedWith(t, l, founder, "state", "full", pic)
}

func TestUndoTakesAChangeBackUnlessALaterOneBuiltOnIt(t *testing.T) {
	l := office(t, "roomy4")
	sofa := first(l, "sofa").ID
	was := *first(l, "sofa")
	var touched []Touch
	for _, by := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		if _, t2, r := Apply(l, []Op{move(sofa, by[0], by[1])}, founder); r == nil {
			touched = t2
			break
		}
	}
	if touched == nil {
		t.Skip("the sofa moves nowhere")
	}
	moved := *first(l, "sofa")
	mustApply(t, l, founder, move(sofa, 0, 0)) // no change: still as the move left it
	back, r := Undo(l, touched, founder)
	if r != nil || !same(first(l, "sofa"), &was) || len(back) != 1 || !same(back[0].Before, &moved) {
		t.Fatalf("undo: %+v %+v", r, back)
	}
	if _, r := Undo(l, touched, founder); r == nil || !strings.Contains(r.Reason, "changed since") {
		t.Fatalf("a second undo of the same change: %+v", r)
	}

	board := first(l, "teamBoard").ID
	_, hung := mustApply(t, l, founder, Op{Op: "hang", Piece: board, Pin: &PinIn{Kind: "page", Ref: "/tasks"}})
	_, removed := mustApply(t, l, founder, Op{Op: "remove", Piece: board})
	if _, r := Undo(l, hung, founder); r == nil {
		t.Fatal("undid a hang on a board since removed")
	}
	if _, r := Undo(l, removed, founder); r != nil || len(l.Pieces[l.find(board)].Pins) != 1 {
		t.Fatalf("undo of the removal brings the board back with what hung on it: %+v", r)
	}
}

func TestAnUndoPutsEachPieceBackWhereItStoodInTheDrawingOrder(t *testing.T) {
	l := office(t, "roomy4")
	order := func(l *Layout) string {
		var ids []string
		for _, p := range l.Pieces {
			ids = append(ids, p.ID)
		}
		return strings.Join(ids, " ")
	}
	was := order(l)
	var gone []string
	for _, p := range l.Pieces {
		if p.Kind != "desk" && p.Kind != "founderDesk" && len(gone) < 3 {
			gone = append(gone, p.ID)
		}
	}
	// taken away last first, then first last: the indexes each was at are not in the order they were taken
	_, touched := mustApply(t, l, founder, Op{Op: "remove", Piece: gone[2]}, Op{Op: "remove", Piece: gone[0]}, Op{Op: "remove", Piece: gone[1]})
	if _, r := Undo(l, touched, founder); r != nil || order(l) != was {
		t.Fatalf("undo: %v\n got  %s\n want %s", r, order(l), was)
	}
}

func TestAThingHungAfterAnotherCameDownGetsANewID(t *testing.T) {
	l := office(t, "roomy4")
	board := first(l, "teamBoard").ID
	hang := Op{Op: "hang", Piece: board, Pin: &PinIn{Kind: "page", Ref: "/tasks"}}
	mustApply(t, l, founder, hang)
	mustApply(t, l, founder, Op{Op: "unhang", Piece: board, PinID: "h1"})
	mustApply(t, l, founder, hang)
	if pins := first(l, "teamBoard").Pins; len(pins) != 1 || pins[0].ID != "h2" {
		t.Fatalf("pins: %+v", pins)
	}
}

func TestAnAgentUndoesItsOwnChangeOnlyWhileTheRulesStillLetItMakeIt(t *testing.T) {
	l := office(t, "roomy4")
	sofa, board := first(l, "sofa").ID, first(l, "teamBoard").ID
	var moved []Touch
	for _, by := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		if _, t2, r := Apply(l, []Op{move(sofa, by[0], by[1])}, agent("a2")); r == nil {
			moved = t2
			break
		}
	}
	_, hung := mustApply(t, l, agent("a2"), Op{Op: "hang", Piece: board, Pin: &PinIn{Kind: "page", Ref: "/tasks"}})
	hangsOnly := Who{Key: "a2", Hang: true, Now: 1}
	if r := mayUndo(hangsOnly, made{by: "a2", touched: moved}, l); r == nil || !strings.Contains(r.Reason, "no longer let a2 arrange") {
		t.Fatalf("undo of a move by an agent that now only hangs: %+v", r)
	}
	if r := mayUndo(hangsOnly, made{by: "a2", touched: hung}, l); r != nil {
		t.Fatalf("undo of its own hang: %+v", r)
	}
	if r := mayUndo(Who{Key: "a2", Arrange: true, Now: 1}, made{by: "a2", touched: hung}, l); r == nil || !strings.Contains(r.Reason, "hang") {
		t.Fatalf("undo of a hang by an agent that may no longer hang: %+v", r)
	}
	if r := mayUndo(agent("a3"), made{by: "a2", touched: hung}, l); r == nil || !strings.Contains(r.Reason, "did not make") {
		t.Fatalf("undo of another's change: %+v", r)
	}
	mustApply(t, l, founder, Op{Op: "lock", Piece: board})
	if r := mayUndo(hangsOnly, made{by: "a2", touched: hung}, l); r != nil {
		t.Fatalf("undo of its own hang on a board since locked: %+v", r)
	}
}

func TestAPieceMovedThenTakenAwayGoesBackWhereItStoodWhenItWent(t *testing.T) {
	l := office(t, "roomy4")
	ids := func() string {
		var out []string
		for _, p := range l.Pieces {
			out = append(out, p.ID)
		}
		return strings.Join(out, " ")
	}
	was := ids()
	var m, y string
	for _, p := range l.Pieces {
		if p.Kind == "desk" || p.Kind == "founderDesk" || p.Kind == "teamBoard" {
			continue
		}
		if m == "" {
			m = p.ID
		} else if y == "" && l.find(p.ID) > l.find(m)+1 {
			y = p.ID
		}
	}
	_, touched := mustApply(t, l, founder, move(m, 0, 0), Op{Op: "lock", Piece: m}, Op{Op: "remove", Piece: y}, Op{Op: "remove", Piece: m})
	if _, r := Undo(l, touched, founder); r != nil || ids() != was {
		t.Fatalf("undo: %v\n got  %s\n want %s", r, ids(), was)
	}
}

func TestAnUndoNeverSeatsTwoAtOneDesk(t *testing.T) {
	l := office(t, "roomy4")
	last, seat := "", -1
	for id, s := range desksOf(l) {
		if s > seat {
			last, seat = id, s
		}
	}
	_, removed := mustApply(t, l, founder, Op{Op: "remove", Piece: last})
	placedOne := false
	for c := 0; c < l.cols() && !placedOne; c++ {
		for r := 0; r < l.Rows() && !placedOne; r++ {
			_, _, refusal := Apply(l, []Op{place("desk", c, r)}, founder)
			placedOne = refusal == nil
		}
	}
	if !placedOne {
		t.Skip("no desk fits anywhere")
	}
	if _, r := Undo(l, removed, founder); r == nil || !strings.Contains(r.Reason, "share a seat") {
		t.Fatalf("undo of a desk's removal once another took its seat: %+v", r)
	}
}

func TestAnAgentTakesAwayNoBoardHoldingWhatAnotherHung(t *testing.T) {
	l := office(t, "roomy4")
	board := first(l, "teamBoard").ID
	mustApply(t, l, founder, Op{Op: "hang", Piece: board, Pin: &PinIn{Kind: "page", Ref: "/tasks"}})
	refusedWith(t, l, agent("a2"), "role", "hung by p1", Op{Op: "remove", Piece: board})
}

// A board's posts are a few centimetres wide, under what two footprints may share and still only touch.
func TestABoardGoesNeitherOnADeskNorOnASofa(t *testing.T) {
	for _, kind := range []string{"desk", "sofa"} {
		l := office(t, "roomy4")
		under := first(l, kind).boundsNow()
		w, _ := Kinds["board"].Size()
		c := int((under.X0+under.X1)/2/Square) - w/2
		r := int((under.Z0 + under.Z1) / 2 / Square)
		refusedWith(t, l, founder, "state", "on something", place("board", c, r))
	}
}
