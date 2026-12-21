package office

import (
	"math"
	"slices"
)

// standFor is the catalog kind a thing of kind pin hangs on when its hang names no piece.
func standFor(pin string) string {
	switch pin {
	case "link", "page":
		return "screen"
	case "picture":
		return "easel"
	case "file":
		return "board"
	}
	return ""
}

// hangOnStand is a hang that names no piece: it places a stand for the thing at the free place nearest op.At, or nearest the door when it
// names none, and hangs the thing there.
func (c *change) hangOnStand(op Op) *Refusal {
	if op.Pin == nil {
		return refused("state", "hang needs a pin {kind, ref}")
	}
	kind := standFor(op.Pin.Kind)
	if kind == "" {
		return refused("state", "no kind %q to hang: link, page, file or picture", op.Pin.Kind)
	}
	if r := pinRef(op.Pin); r != nil {
		return r
	}
	near := c.l.door()
	if op.At != nil {
		near = *op.At
	}
	var candidates [][2]int
	if op.hangPlace != nil {
		candidates = [][2]int{*op.hangPlace.At}
	} else {
		candidates = c.l.squaresFrom(near)
	}
	at, ok := c.standAt(Kinds[kind], candidates)
	if !ok {
		return refused("state", "there is no free place for %s: move or take something away first", kindNamed[kind])
	}
	if r := c.place(Op{Op: "place", Kind: kind, At: &at}); r != nil {
		return r
	}
	p := &c.l.Pieces[len(c.l.Pieces)-1]
	c.standSquare = at
	p.Stand = true
	return c.hang(p, op.Pin)
}

// kindNamed is a stand's kind as a refusal says it.
var kindNamed = map[string]string{"screen": "a screen", "easel": "an easel", "board": "a board"}

// door is the square one comes in on, as the office shows it.
func (l *Layout) door() [2]int {
	x := l.Entry[0]
	if l.Flip {
		x = l.W - x
	}
	return [2]int{int(math.Floor(x / Square)), int(math.Floor(l.Entry[1] / Square))}
}

// standAt prefers the first free square with clear faces. If none has clear faces, it uses the first free square.
func (c *change) standAt(k Kind, candidates [][2]int) ([2]int, bool) {
	l := c.l
	f := l.floorOf()
	reached := f.reached(l.Entry[0], l.Entry[1])
	things := l.boundsOfThings()
	sat := l.satAt()
	sight := l.standSight()
	var fallback [2]int
	haveFallback := false
	for _, at := range candidates {
		if at[0] < 0 || at[0] >= l.Cols() || at[1] < 0 || at[1] >= l.Rows() {
			continue
		}
		p := Piece{Kind: k.Piece, Solid: k.Solid, Bounds: k.Bounds, Shift: l.shiftTo(k.Bounds, at[0], at[1])}
		bounds := p.boundsNow()
		if l.blocked(p, -1) != "" || !l.opensOn(bounds, f, reached) ||
			slices.ContainsFunc(things, standSquares(bounds).overlaps) {
			continue
		}
		try := *l
		try.Pieces = append(slices.Clip(l.Pieces), p)
		if try.check(len(try.Pieces)-1, c.reach) != "" || try.shutsDesk(sat) {
			continue
		}
		// A confirmed hang has one candidate: the square the person allowed.
		if len(candidates) == 1 || !sight.coversFace(p) {
			return at, true
		}
		if !haveFallback {
			fallback, haveFallback = at, true
		}
	}
	return fallback, haveFallback
}

// boundsOfThings reserves the floor squares under each solid thing's full footprint.
func (l *Layout) boundsOfThings() []Rect {
	out := make([]Rect, 0, len(l.FixedSolid)+len(l.Pieces))
	for _, bounds := range l.FixedSolid {
		out = append(out, standSquares(bounds))
	}
	for _, p := range l.Pieces {
		if len(p.Solid) > 0 { // a rug is stood on
			out = append(out, standSquares(p.boundsNow()))
		}
	}
	return out
}

// standSquares rounds a footprint out to whole squares so even a thin board reserves the squares it crosses.
func standSquares(bounds Rect) Rect {
	start := func(edge float64) float64 { return math.Floor((edge+eps)/Square) * Square }
	end := func(edge float64) float64 { return math.Ceil((edge-eps)/Square) * Square }
	return Rect{start(bounds.X0), start(bounds.Z0), end(bounds.X1), end(bounds.Z1)}
}

// opensOn is whether b lies on floor one walks to (reached, on f), off the door's square and those round it, with a square before it that
// one stops on.
func (l *Layout) opensOn(b Rect, f floor, reached map[int]bool) bool {
	under := f.under(b)
	doorCol, doorRow := int(math.Floor(l.Entry[0]/Square)), int(math.Floor(l.Entry[1]/Square))
	front := false
	for _, sq := range under {
		col, row := sq%f.cols, sq/f.cols
		if !f.free[sq] || !reached[sq] || max(col-doorCol, doorCol-col, row-doorRow, doorRow-row) <= 1 {
			return false
		}
		below := sq + f.cols
		front = front || !slices.Contains(under, below) && f.opens(col, row, 0, 1) && reached[below]
	}
	return front
}
