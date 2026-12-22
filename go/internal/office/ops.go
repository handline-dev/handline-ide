package office

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/taskboard/attachments"
)

// Op is one change as a caller sends it (contract OfficeOp), squares counted as the office shows them.
type Op struct {
	Op    string  `json:"op"`
	Piece string  `json:"piece,omitempty"`
	By    *[2]int `json:"by,omitempty"`
	Kind  string  `json:"kind,omitempty"`
	At    *[2]int `json:"at,omitempty"`
	Pin   *PinIn  `json:"pin,omitempty"`
	PinID string  `json:"pin_id,omitempty"`
	On    *bool   `json:"on,omitempty"`

	hangPlace *HangPlace // the place the owner approved
}

// PinIn is a thing to hang: what it is, its reference and its title.
type PinIn struct {
	Kind  string `json:"kind"`
	Ref   string `json:"ref"`
	Title string `json:"title,omitempty"`
}

// Touch is one piece a change touched: where it stood in the drawing order, and it before and after (nil: not there).
type Touch struct {
	ID     string `json:"id"`
	Index  int    `json:"index"`
	Before *Piece `json:"before"`
	After  *Piece `json:"after"`
}

// Who is the caller of a change as the office's rules see it.
type Who struct {
	Key     string // the person's or agent's key
	Founder bool
	Arrange bool  // may move, place and remove
	Hang    bool  // may hang and unhang
	Team    int   // how many agents the workspace has, temps not counted: the fewest desks it keeps
	Now     int64 // unix seconds
}

// Refusal is why a change cannot be made, and the gate that says so (contract x-gates: state or role).
type Refusal struct {
	Reason string
	Gate   string
}

func (r *Refusal) Error() string { return r.Reason }

func refused(gate, format string, args ...any) *Refusal {
	return &Refusal{Reason: fmt.Sprintf(format, args...), Gate: gate}
}

// mostPins is how many things one board holds; an easel or a screen holds one.
const mostPins = 12

// holdsOf is what can hang on a piece of kind kind: a catalog kind's, and the team board's as a board's.
func holdsOf(kind string) []string {
	if kind == "teamBoard" {
		kind = "board"
	}
	for _, k := range Kinds {
		if k.Piece == kind && len(k.Holds) > 0 {
			return k.Holds
		}
	}
	return nil
}

// change is a change being made: the layout it works on, the floor one walked to from the door before it, and each piece it touched as it
// was first, in the order it touched them.
type change struct {
	l           *Layout
	reach       map[int]bool
	who         Who
	before      map[string]*Piece
	index       map[string]int
	order       []string
	placed      []string
	moved       map[string]bool
	desksWas    int
	standSquare [2]int
}

// Apply makes ops on l as who, all or nothing: the pieces placed and what each touched piece was and became, or why not.
func Apply(l *Layout, ops []Op, who Who) ([]string, []Touch, *Refusal) {
	c := begin(l, who)
	for i, op := range ops {
		if r := c.apply(op); r != nil {
			if len(ops) > 1 {
				r.Reason = fmt.Sprintf("op %d: %s", i+1, r.Reason)
			}
			return nil, nil, r
		}
	}
	if r := c.check(); r != nil {
		return nil, nil, r
	}
	*l = *c.l
	return c.placed, c.touches(), nil
}

// begin is a change to a copy of l, which l becomes only once the change is checked.
func begin(l *Layout, who Who) *change {
	work := *l
	work.Pieces = make([]Piece, len(l.Pieces))
	for i, p := range l.Pieces {
		work.Pieces[i] = clonePiece(p)
	}
	reach := l.floorOf().reached(l.Entry[0], l.Entry[1])
	return &change{l: &work, reach: reach, who: who, before: map[string]*Piece{}, index: map[string]int{}, moved: map[string]bool{}, desksWas: l.desks()}
}

// touch keeps piece id as it was before the change first touched it.
func (c *change) touch(id string) {
	if _, ok := c.before[id]; ok {
		return
	}
	i := c.l.find(id)
	c.index[id] = i
	c.order = append(c.order, id)
	if i < 0 {
		c.before[id] = nil
		return
	}
	p := clonePiece(c.l.Pieces[i])
	c.before[id] = &p
}

// touches is each piece the change touched, with where it stood when first touched or, for one taken away, when it went; one placed or
// taken away comes in the order that happened. An undo takes them back in the reverse order, so each piece goes back where it stood.
func (c *change) touches() []Touch {
	var out []Touch
	for _, id := range c.order {
		t := Touch{ID: id, Index: c.index[id], Before: c.before[id]}
		if i := c.l.find(id); i >= 0 {
			p := clonePiece(c.l.Pieces[i])
			t.After = &p
		}
		if !same(t.Before, t.After) {
			out = append(out, t)
		}
	}
	return out
}

// same is whether a and b are one piece (or office) in one state, as they are kept.
func same[T any](a, b *T) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return bytes.Equal(ja, jb)
}

func clonePiece(p Piece) Piece {
	p.Args = slices.Clone(p.Args)
	p.Solid = slices.Clone(p.Solid)
	p.Pins = slices.Clone(p.Pins)
	if p.Pivot != nil {
		pv := *p.Pivot
		p.Pivot = &pv
	}
	return p
}

// piece is the index of the piece op names, or why there is none.
func (c *change) piece(op Op) (int, *Refusal) {
	if op.Piece == "" {
		return -1, refused("state", "%s needs a piece", op.Op)
	}
	i := c.l.find(op.Piece)
	if i < 0 {
		return -1, refused("state", "there is no piece %s", op.Piece)
	}
	return i, nil
}

func (c *change) apply(op Op) *Refusal {
	switch op.Op {
	case "move", "turn", "place", "remove":
		if !c.who.Arrange {
			return refused("role", "the office's rules do not let %s arrange it", c.who.Key)
		}
	case "hang", "unhang":
		if !c.who.Hang {
			return refused("role", "the office's rules do not let %s hang things in it", c.who.Key)
		}
	case "lock", "unlock", "share":
		if !c.who.Founder {
			return refused("role", "only the owner may %s a piece", op.Op)
		}
	default:
		return refused("state", "no op %q: move, turn, place, remove, hang, unhang, lock, unlock or share", op.Op)
	}
	if op.Op == "place" {
		return c.place(op)
	}
	if op.Op == "hang" && op.Piece == "" {
		return c.hangOnStand(op)
	}
	i, r := c.piece(op)
	if r != nil {
		return r
	}
	p := &c.l.Pieces[i]
	if p.Lock && !c.who.Founder && (op.Op == "move" || op.Op == "turn" || op.Op == "remove") {
		return refused("state", "%s is locked: only the owner moves it", p.ID)
	}
	c.touch(p.ID)
	switch op.Op {
	case "move":
		if op.By == nil {
			return refused("state", "move needs by [columns, rows]")
		}
		p.Shift[0] += c.l.mirror(op.By[0])
		p.Shift[1] += op.By[1]
		c.moved[p.ID] = true
	case "turn":
		if turnStep(p.Kind) == 0 {
			return refused("state", "%s does not turn", p.ID)
		}
		if p.Pivot == nil {
			p.Pivot = pivotOf(p.Bounds)
		}
		p.Turn = (p.Turn + c.l.mirror(turnStep(p.Kind)) + 4) % 4
		if p.Turn == 0 {
			p.Pivot = nil
		}
		c.moved[p.ID] = true
	case "remove":
		return c.remove(i)
	case "hang":
		return c.hang(p, op.Pin)
	case "unhang":
		k := slices.IndexFunc(p.Pins, func(x Pin) bool { return x.ID == op.PinID })
		if k < 0 {
			return refused("state", "%s holds no %s", p.ID, op.PinID)
		}
		if !c.who.Founder && p.Pins[k].By != c.who.Key {
			return refused("role", "%s was hung by %s: only they or the owner take it down", op.PinID, p.Pins[k].By)
		}
		p.Pins = slices.Delete(p.Pins, k, k+1)
		if p.Stand && len(p.Pins) == 0 && !p.Lock {
			return c.remove(i)
		}
	case "lock", "unlock":
		p.Lock = op.Op == "lock"
	case "share":
		if holdsOf(p.Kind) == nil {
			return refused("state", "%s holds nothing to share", p.ID)
		}
		p.Shared = op.On != nil && *op.On
	}
	return nil
}

func (c *change) place(op Op) *Refusal {
	k, ok := Kinds[op.Kind]
	if !ok {
		return refused("state", "no kind %q to place (hl office kinds lists them)", op.Kind)
	}
	if op.At == nil {
		return refused("state", "place needs at [column, row]")
	}
	args := json.RawMessage(k.Args)
	if k.Seat {
		var m map[string]any
		_ = json.Unmarshal(args, &m)
		m["seat"] = c.l.freeSeat()
		args, _ = json.Marshal(m)
	}
	p := Piece{ID: c.l.newID(), Kind: k.Piece, Args: args, Solid: slices.Clone(k.Solid), Bounds: k.Bounds}
	p.Shift = c.l.shiftTo(k.Bounds, op.At[0], op.At[1])
	c.touch(p.ID)
	c.l.Pieces = append(c.l.Pieces, p)
	c.placed = append(c.placed, p.ID)
	c.moved[p.ID] = true
	return nil
}

// shiftTo is the shift that stands a footprint b's left back corner on square (col, row) as the office shows it.
func (l *Layout) shiftTo(b Rect, col, row int) [2]int {
	sz := int(math.Ceil(float64(row) - b.Z0/Square - 1e-9))
	if l.Flip {
		return [2]int{int(math.Floor((l.W-b.X1)/Square - float64(col) + 1e-9)), sz}
	}
	return [2]int{int(math.Ceil(float64(col) - b.X0/Square - 1e-9)), sz}
}

// remove takes piece i away; a desk's seat goes and those after it move up one, so the team still fills the desks from the first.
func (c *change) remove(i int) *Refusal {
	p := c.l.Pieces[i]
	if p.Kind == "founderDesk" {
		return refused("state", "%s is the owner's desk, which stays", p.ID)
	}
	if k := slices.IndexFunc(p.Pins, func(x Pin) bool { return x.By != c.who.Key }); k >= 0 && !c.who.Founder {
		return refused("role", "%s holds %s, hung by %s: only they or the owner take it down", p.ID, p.Pins[k].ID, p.Pins[k].By)
	}
	c.l.Pieces = slices.Delete(c.l.Pieces, i, i+1)
	c.index[p.ID] = i
	c.order = append(slices.DeleteFunc(c.order, func(id string) bool { return id == p.ID }), p.ID)
	if p.Kind != "desk" {
		return nil
	}
	gone := seatOf(p)
	for j := range c.l.Pieces {
		q := &c.l.Pieces[j]
		if s := seatOf(*q); q.Kind == "desk" && s > gone {
			c.touch(q.ID)
			q.Args = withSeat(q.Args, s-1)
		}
	}
	return nil
}

func seatOf(p Piece) int {
	var a struct {
		Seat int `json:"seat"`
	}
	_ = json.Unmarshal(p.Args, &a)
	return a.Seat
}

// freeSeat is the first seat no desk has: the one after the last, but for a seat an undo of an earlier desk left free.
func (l *Layout) freeSeat() int {
	for seat := 0; ; seat++ {
		if !slices.ContainsFunc(l.Pieces, func(p Piece) bool { return p.Kind == "desk" && seatOf(p) == seat }) {
			return seat
		}
	}
}

func withSeat(args json.RawMessage, seat int) json.RawMessage {
	var m map[string]any
	_ = json.Unmarshal(args, &m)
	m["seat"] = seat
	out, _ := json.Marshal(m)
	return out
}

func (c *change) hang(p *Piece, in *PinIn) *Refusal {
	holds := holdsOf(p.Kind)
	switch {
	case holds == nil:
		return refused("state", "nothing hangs on %s: a board, an easel or a screen holds things", p.ID)
	case in == nil:
		return refused("state", "hang needs a pin {kind, ref}")
	case !slices.Contains(holds, in.Kind):
		return refused("state", "%s holds %s, not a %s", p.ID, strings.Join(holds, ", "), in.Kind)
	case len(p.Pins) >= mostPins || len(p.Pins) >= 1 && p.Kind != "board" && p.Kind != "teamBoard":
		return refused("state", "%s is full: take something down first", p.ID)
	}
	if r := pinRef(in); r != nil {
		return r
	}
	c.l.NextPin++
	p.Pins = append(p.Pins, Pin{ID: fmt.Sprintf("h%d", c.l.NextPin), Kind: in.Kind, Ref: strings.TrimSpace(in.Ref), Title: in.Title, By: c.who.Key, At: time.Unix(c.who.Now, 0).UTC().Format(time.RFC3339)})
	return nil
}

// pinRef is why a thing to hang names nothing it can be: a link is an http(s) URL, a page a path of the app, a file or picture an
// attachment's id.
func pinRef(in *PinIn) *Refusal {
	ref := strings.TrimSpace(in.Ref)
	switch {
	case ref == "" || len(ref) > 2048:
		return refused("state", "a %s needs a ref", in.Kind)
	case in.Kind == "link" && !strings.HasPrefix(ref, "https://") && !strings.HasPrefix(ref, "http://"):
		return refused("state", "a link is an http or https URL")
	case in.Kind == "page" && !strings.HasPrefix(ref, "/"):
		return refused("state", "a page is a path of the app, starting with /")
	case (in.Kind == "file" || in.Kind == "picture") && !attachments.ValidID(ref):
		return refused("state", "a %s is an attachment's id", in.Kind)
	}
	return nil
}

// check is why the layout the change left cannot stand: a piece moved or placed off the floor, on another, out of reach, floor one
// walked to shut off, or fewer desks than the team.
func (c *change) check() *Refusal {
	if d := c.l.desks(); d < c.who.Team && d < c.desksWas {
		return refused("state", "the team has %d agents: the office keeps %d desks at least", c.who.Team, c.who.Team)
	}
	for i, p := range c.l.Pieces {
		if !c.moved[p.ID] {
			continue
		}
		if why := c.l.check(i, c.reach); why != "" {
			return refused("state", "%s", why)
		}
	}
	f := c.l.floorOf()
	now := f.reached(c.l.Entry[0], c.l.Entry[1])
	for sq := range c.reach {
		if f.free[sq] && !now[sq] {
			return refused("state", "the change would shut off floor one walks to from the door (square %s)", square(sq%f.cols, sq/f.cols))
		}
	}
	return nil
}

// Undo takes back a change that touched touched, as who: refused when a piece no longer stands as the change left it.
func Undo(kept *Layout, touched []Touch, who Who) ([]Touch, *Refusal) {
	c := begin(kept, who)
	l := c.l
	for k := len(touched) - 1; k >= 0; k-- {
		t := touched[k]
		i := l.find(t.ID)
		var now *Piece
		if i >= 0 {
			now = &l.Pieces[i]
		}
		if !same(now, t.After) {
			return nil, refused("state", "%s changed since: undo the later change first", t.ID)
		}
		c.touch(t.ID)
		switch {
		case t.Before == nil:
			l.Pieces = slices.Delete(l.Pieces, i, i+1)
		case i < 0:
			l.Pieces = slices.Insert(l.Pieces, min(t.Index, len(l.Pieces)), clonePiece(*t.Before))
		default:
			l.Pieces[i] = clonePiece(*t.Before)
		}
		if t.Before != nil && (t.After == nil || t.Before.Shift != t.After.Shift || t.Before.Turn != t.After.Turn) {
			c.moved[t.ID] = true
		}
	}
	for _, t := range touched {
		if t.Before == nil || t.Before.Kind != "desk" {
			continue
		}
		for _, p := range l.Pieces {
			if p.Kind == "desk" && p.ID != t.ID && seatOf(p) == seatOf(*t.Before) {
				return nil, refused("state", "%s would share a seat with %s: undo the later change that added a desk first", t.ID, p.ID)
			}
		}
	}
	if r := c.check(); r != nil {
		return nil, r
	}
	*kept = *l
	return c.touches(), nil
}
