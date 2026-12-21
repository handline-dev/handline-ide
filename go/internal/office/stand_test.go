package office

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/protocol/rpc"
)

func hangUp(kind, ref string, at *[2]int) Op {
	return Op{Op: "hang", At: at, Pin: &PinIn{Kind: kind, Ref: ref}}
}

func link(at *[2]int) Op { return hangUp("link", "https://example.com", at) }

func TestAHangThatNamesNoPiecePlacesItsStandAndOneUndoTakesBothBack(t *testing.T) {
	file := "0123456789abcdef"
	for _, name := range offices {
		for _, c := range [][3]string{{"link", "https://example.com", "screen"}, {"page", "/tasks", "screen"}, {"picture", file, "easel"}, {"file", file, "board"}} {
			l := office(t, name)
			was, _ := json.Marshal(l.Pieces)
			placed, touched := mustApply(t, l, Who{Key: "a2", Hang: true, Now: 1}, hangUp(c[0], c[1], nil))
			p := l.Pieces[len(l.Pieces)-1]
			if len(placed) != 1 || p.ID != placed[0] || p.Kind != c[2] || !p.Stand || len(p.Pins) != 1 || p.Pins[0].By != "a2" {
				t.Fatalf("%s: a %s hangs on %+v", name, c[0], p)
			}
			if _, r := Undo(l, touched, Who{Key: "a2", Hang: true, Now: 1}); r != nil {
				t.Fatalf("%s: undo: %s", name, r.Reason)
			}
			if now, _ := json.Marshal(l.Pieces); string(now) != string(was) {
				t.Fatalf("%s: an undo left something of a %s", name, c[0])
			}
		}
	}
}

func TestAStandGoesNearestTheSquareNamedOnOpenFloor(t *testing.T) {
	for _, name := range []string{"roomy4", "roomy6flip"} {
		l := office(t, name)
		mustApply(t, l, founder, link(nil))
		near, _ := l.Shown(len(l.Pieces) - 1)
		mustApply(t, l, founder, link(&near), link(&near)) // the square named is taken: each goes beside the last
		seen := map[[2]int]bool{}
		for i := len(l.Pieces) - 3; i < len(l.Pieces); i++ {
			at, _ := l.Shown(i)
			if seen[at] || math.Hypot(float64(at[0]-near[0]), float64(at[1]-near[1])) > 6 {
				t.Fatalf("%s: stands near %v at %v", name, near, at)
			}
			seen[at] = true
		}
		sofa, _ := l.Shown(l.find(first(l, "sofa").ID))
		mustApply(t, l, founder, hangUp("picture", "0123456789abcdef", &sofa))
		easel := l.Pieces[len(l.Pieces)-1]
		for _, p := range l.Pieces[:len(l.Pieces)-1] {
			if len(p.Solid) > 0 && easel.boundsNow().overlaps(p.boundsNow()) {
				t.Fatalf("%s: an easel stands in %s", name, p.Kind)
			}
		}
		door := l.door()
		mustApply(t, l, founder, link(&door))
		if at, _ := l.Shown(len(l.Pieces) - 1); max(at[0]-door[0], door[0]-at[0], at[1]-door[1], door[1]-at[1]) <= 1 {
			t.Fatalf("%s: a screen stands in the door %v at %v", name, door, at)
		}
	}
}

func TestAHangWithNoRoomForItsStandIsRefusedAndChangesNothing(t *testing.T) {
	l := room()
	n := 0
	for ; n < 100; n++ {
		if _, _, r := Apply(l, []Op{link(nil)}, founder); r != nil {
			break
		}
	}
	if n == 0 || n == 100 || len(l.Pieces) != n {
		t.Fatalf("%d screens stand in a small room, of %d hung", len(l.Pieces), n)
	}
	refusedWith(t, l, founder, "state", "no free place for a screen", link(nil))
	refusedWith(t, l, founder, "state", "http or https", hangUp("link", "example.com", nil))
	refusedWith(t, l, Who{Key: "a3", Now: 1}, "role", "hang things", link(nil))
}

func TestHangKeepsTheScreenAndPictureVisibleNearTheDoor(t *testing.T) {
	for _, name := range []string{"roomy4", "roomy6flip"} {
		l := office(t, name)
		start := len(l.Pieces)
		mustApply(t, l, founder, link(nil))
		screen, _ := l.Shown(start)
		behind := [2]int{screen[0], screen[1] - 1}
		mustApply(t, l, founder, hangUp("picture", "0123456789abcdef", &behind))
		picture, _ := l.Shown(start + 1)
		a, b := l.Pieces[start].boundsNow(), l.Pieces[start+1].boundsNow()
		if a.X0 < b.X1 && b.X0 < a.X1 && math.Abs(a.Z1-b.Z1) < 2*Square {
			t.Errorf("%s: screen at %v and picture at %v overlap from the front", name, screen, picture)
		}
	}
}

func TestHangUsesACoveredPlaceWhenOnlyCoveredPlacesFit(t *testing.T) {
	l := room()
	l.Floor = Rect{0, 4 * Square, 2 * Square, 6 * Square}
	front := [2]int{0, 5}
	behind := [2]int{0, 4}
	mustApply(t, l, founder, link(&front))
	mustApply(t, l, founder, hangUp("picture", "0123456789abcdef", &behind))
	if at, _ := l.Shown(1); at != behind {
		t.Fatalf("easel at %v, want the nearest covered square %v", at, behind)
	}
}

func TestHangSkipsFurnitureInFrontAndProtectsABoardBehind(t *testing.T) {
	for _, example := range []struct {
		kind string
		row  int
	}{
		{kind: "fridge", row: 4},
		{kind: "board", row: 2},
	} {
		t.Run(example.kind, func(t *testing.T) {
			l := room()
			mustApply(t, l, founder, place(example.kind, 1, example.row))
			near := [2]int{1, 3}
			picture := hangUp("picture", "0123456789abcdef", &near)
			allowed := *l
			picture.hangPlace = &HangPlace{Stand: "easel", At: &near}
			mustApply(t, &allowed, founder, picture)
			if at, _ := allowed.Shown(1); at != near {
				t.Fatalf("the allowed square was %v, got %v", near, at)
			}

			picture.hangPlace = nil
			mustApply(t, l, founder, picture)
			if at, _ := l.Shown(1); at == near {
				t.Fatalf("new easel at %v overlaps the %s from the front", at, example.kind)
			}
		})
	}
}

func TestHangingFilesAndALinkKeepsTheirStandSquaresSeparate(t *testing.T) {
	for _, name := range offices {
		t.Run(name, func(t *testing.T) {
			l := office(t, name)
			start := len(l.Pieces)
			mustApply(t, l, founder, hangUp("file", "0123456789abcdef", nil), hangUp("file", "123456789abcdef0", nil), link(nil))
			mustApply(t, l, founder, hangUp("file", "23456789abcdef01", nil))
			floor := l.floorOf()
			occupied := make(map[int]string)
			for _, piece := range l.Pieces[start:] {
				for _, square := range floor.under(piece.boundsNow()) {
					if other := occupied[square]; other != "" {
						t.Errorf("%s and %s share floor square %d", other, piece.ID, square)
					}
					occupied[square] = piece.ID
				}
			}
		})
	}
}

func TestTakingTheLastThingOffAStandTakesItAwayUnlessAHandPlacedOrLockedIt(t *testing.T) {
	me := Who{Key: "a2", Hang: true, Now: 1}
	file := func() Op { return hangUp("file", "0123456789abcdef", nil) }
	l := room()
	ids, _ := mustApply(t, l, me, file())
	on := file()
	on.Piece = ids[0]
	mustApply(t, l, me, on)
	down := func(pin string) Op { return Op{Op: "unhang", Piece: ids[0], PinID: pin} }
	mustApply(t, l, me, down("h1"))
	if len(l.Pieces) != 1 {
		t.Fatal("a stand went with something still on it")
	}
	was, _ := json.Marshal(l.Pieces)
	_, touched := mustApply(t, l, me, down("h2"))
	if len(l.Pieces) != 0 {
		t.Fatalf("an empty stand stays: %+v", l.Pieces)
	}
	if _, r := Undo(l, touched, me); r != nil {
		t.Fatal(r.Reason)
	}
	if now, _ := json.Marshal(l.Pieces); string(now) != string(was) {
		t.Fatalf("an undo brings back %s, want %s", now, was)
	}
	mustApply(t, l, founder, Op{Op: "lock", Piece: ids[0]})
	mustApply(t, l, me, down("h2"))
	if len(l.Pieces) != 1 {
		t.Fatal("a locked stand went")
	}

	l = room()
	ids, _ = mustApply(t, l, founder, place("board", 2, 2))
	on.Piece = ids[0]
	mustApply(t, l, me, on)
	mustApply(t, l, me, down("h1"))
	if len(l.Pieces) != 1 {
		t.Fatal("a board placed by hand went with what hung on it")
	}
}

func TestAnAgentsHangIsMadeByTheRulesOrAskedOfTheOwner(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/worker", "other/x")
	worker, stranger := teamtest.Key(t, home, "gp/worker"), teamtest.Key(t, home, "other/x")
	var ws int64
	if err := d.QueryRow("SELECT id FROM workspaces WHERE name = 'gp'").Scan(&ws); err != nil {
		t.Fatal(err)
	}
	var asked []Ask
	call := callerAsking(t, d, home, func(_ *rpc.Conn, a Ask) (int64, string, error) {
		asked = append(asked, a)
		return 7, "asked", nil
	})
	layout, err := os.ReadFile("testdata/roomy4.json")
	if err != nil {
		t.Fatal(err)
	}
	w := fmt.Sprintf(`"workspace":"w%d"`, ws)
	result(t, call("", "office.offer", w+`,"layout":`+string(layout)))
	hang := func(as string, base int, pin, more string) map[string]any {
		return call(as, "office.change", fmt.Sprintf(`%s,"base":%d,"ops":[{"op":"hang","pin":%s}]%s`, w, base, pin, more))
	}
	site := `{"kind":"link","ref":"https://example.com"}`

	if got := result(t, hang(worker, 0, site, `,"dry_run":true`)); got["proposal"] != nil || len(asked) != 0 {
		t.Fatalf("a dry run asked: %v", got)
	}
	got := result(t, hang(worker, 0, site, `,"said":"our site"`))
	if got["proposal"] != float64(7) || got["change"] != nil || len(asked) != 1 || asked[0].Said != "our site" {
		t.Fatalf("an agent that may not hang: %v, asked %+v", got, asked)
	}
	refusedRPC(t, hang(worker, 0, `{"kind":"link","ref":"example.com"}`, ""), "http or https")
	refusedRPC(t, hang(stranger, 0, site, ""), "not_self")
	refusedRPC(t, call(worker, "office.change", fmt.Sprintf(`%s,"base":0,"ops":[{"op":"hang","pin":%s},{"op":"hang","pin":%s}]`, w, site, site)), "role")
	if len(asked) != 1 {
		t.Fatalf("a refused hang asked: %+v", asked)
	}

	const mayHang = true
	if err := team.SetRule(d, ws, team.RuleOfficeHang, mayHang, "p1", 1); err != nil {
		t.Fatal(err)
	}
	shot := filepath.Join(home, "agents", worker, "shot.png")
	if err := os.MkdirAll(filepath.Dir(shot), 0o700); err != nil {
		t.Fatal(err)
	}
	for file, text := range map[string]string{shot: "\x89PNG\r\n\x1a\n", filepath.Join(home, "secret.png"): "\x89PNG\r\n\x1a\n"} {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	refusedRPC(t, hang(worker, 0, fmt.Sprintf(`{"kind":"picture","ref":%q}`, filepath.Join(home, "secret.png")), ""), "outside the places")
	picture := fmt.Sprintf(`{"kind":"picture","ref":%q}`, shot)
	refusedRPC(t, hang(worker, 7, picture, ""), "changed since")
	result(t, hang(worker, 0, picture, `,"dry_run":true`))
	if kept, _ := filepath.Glob(filepath.Join(home, "attachments", "*.png")); len(kept) > 0 {
		t.Fatalf("a refused change and a dry run kept %v", kept)
	}
	made := result(t, hang(worker, 0, picture, ""))
	if kept, _ := filepath.Glob(filepath.Join(home, "attachments", "*.png")); len(kept) != 1 {
		t.Fatalf("hung, but kept %v", kept)
	}
	if made["change"] == nil || len(asked) != 1 {
		t.Fatalf("office_hang lets an agent hang and brings its stand: %v", made)
	}
	last := fmt.Sprint(result(t, call("", "office.changes", w))["changes"].([]any)[0])
	if strings.Contains(last, home) || !strings.Contains(last, "title:shot.png") {
		t.Fatalf("a change keeps the picture's id and name, not its path: %s", last)
	}
	result(t, call(worker, "office.undo", fmt.Sprintf(`%s,"change":%v`, w, made["change"])))
}
