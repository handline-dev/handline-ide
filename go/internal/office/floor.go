package office

import "math"

// Rect is a footprint on the floor in metres, x0 < x1 and z0 < z1.
type Rect struct {
	X0 float64 `json:"x0"`
	Z0 float64 `json:"z0"`
	X1 float64 `json:"x1"`
	Z1 float64 `json:"z1"`
}

func (r Rect) moved(dx, dz float64) Rect { return Rect{r.X0 + dx, r.Z0 + dz, r.X1 + dx, r.Z1 + dz} }

// eps is how near two edges are to count as one: a footprint is a sum of metres.
const eps = 1e-6

// touching is how far one footprint may reach in past another's edge and still only touch: the app draws furniture pushed together a few
// centimetres into each other (a sofa against its coffee table, a counter against the wall), and a move of a whole square onto a piece
// shares far more.
const touching = 0.1

// overlaps is whether r stands on o: each reaches more than touching past the other's near edge, both across and deep. A board's posts
// are narrower than touching, so what they share says nothing: they stand on a desk from its middle all the same.
func (r Rect) overlaps(o Rect) bool {
	return r.X0 < o.X1-touching && o.X0 < r.X1-touching && r.Z0 < o.Z1-touching && o.Z0 < r.Z1-touching
}

// within is whether r lies inside o: the part of r outside o is no wider than eps.
func (r Rect) within(o Rect) bool {
	return min(r.X0-o.X0, r.Z0-o.Z0, o.X1-r.X1, o.Z1-r.Z1) >= -eps
}

// floor is an office's floor as whole squares, as the app walks it (apps/web/src/town/walk.ts squaresOf): each square free or taken, and
// the edges a wall along them shuts.
type floor struct {
	cols, rows int
	cell       float64
	free       []bool
	shut       []bool // two to a square: its right edge, then its lower one
}

// taken is how much of a square has to be covered before it is taken: a wall along its edge is not, a desk over it is.
const taken = 0.2

// squaresOf is the floor of a w by d room with solid standing on it, in squares tile wide.
func squaresOf(w, d float64, solid []Rect, tile float64) floor {
	cols, rows := int(math.Ceil(w/tile-1e-6)), int(math.Ceil(d/tile-1e-6))
	covered := make([]float64, cols*rows)
	cover := func(r Rect) {
		for row := max(0, int(math.Floor(r.Z0/tile))); row < min(rows, int(math.Ceil(r.Z1/tile))); row++ {
			for c := max(0, int(math.Floor(r.X0/tile))); c < min(cols, int(math.Ceil(r.X1/tile))); c++ {
				across := math.Min(r.X1, float64(c+1)*tile) - math.Max(r.X0, float64(c)*tile)
				deep := math.Min(r.Z1, float64(row+1)*tile) - math.Max(r.Z0, float64(row)*tile)
				if across > 0 && deep > 0 {
					covered[row*cols+c] += across * deep
				}
			}
		}
	}
	for _, r := range solid {
		cover(r)
	}
	// A square the room ends inside is partly not floor.
	cover(Rect{w, 0, float64(cols) * tile, float64(rows) * tile})
	cover(Rect{0, d, w, float64(rows) * tile})
	f := floor{cols: cols, rows: rows, cell: tile, free: make([]bool, cols*rows), shut: make([]bool, cols*rows*2)}
	for i, a := range covered {
		f.free[i] = a < taken*tile*tile
	}
	along := func(a0, a1 float64, k int) bool {
		return math.Min(a1, float64(k+1)*tile)-math.Max(a0, float64(k)*tile) >= tile/2
	}
	for _, r := range solid {
		for c := max(1, int(math.Ceil(r.X0/tile))); c < min(cols, int(math.Ceil(r.X1/tile))); c++ {
			for row := max(0, int(math.Floor(r.Z0/tile))); row < min(rows, int(math.Ceil(r.Z1/tile))); row++ {
				if along(r.Z0, r.Z1, row) {
					f.shut[(row*cols+c-1)*2] = true
				}
			}
		}
		for row := max(1, int(math.Ceil(r.Z0/tile))); row < min(rows, int(math.Ceil(r.Z1/tile))); row++ {
			for c := max(0, int(math.Floor(r.X0/tile))); c < min(cols, int(math.Ceil(r.X1/tile))); c++ {
				if along(r.X0, r.X1, c) {
					f.shut[((row-1)*cols+c)*2+1] = true
				}
			}
		}
	}
	return f
}

// opens is whether one on square (c, r) steps onto its neighbour (dc, dr): free floor with no wall on the edge between.
func (f floor) opens(c, r, dc, dr int) bool {
	c2, r2 := c+dc, r+dr
	if c2 < 0 || r2 < 0 || c2 >= f.cols || r2 >= f.rows || !f.free[r2*f.cols+c2] {
		return false
	}
	edge := (min(r, r2)*f.cols+c)*2 + 1
	if dc != 0 {
		edge = (r*f.cols + min(c, c2)) * 2
	}
	return !f.shut[edge]
}

// reached is the free squares one walks to from the square x, z is in (apps/web/src/town/squares.ts squaresFrom).
func (f floor) reached(x, z float64) map[int]bool {
	c0, r0 := int(math.Floor(x/f.cell)), int(math.Floor(z/f.cell))
	seen := map[int]bool{}
	if c0 < 0 || r0 < 0 || c0 >= f.cols || r0 >= f.rows {
		return seen
	}
	order := []int{r0*f.cols + c0}
	at := map[int]bool{order[0]: true}
	for i := 0; i < len(order); i++ {
		c, r := order[i]%f.cols, order[i]/f.cols
		for _, s := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			j := (r+s[1])*f.cols + c + s[0]
			if at[j] || !f.opens(c, r, s[0], s[1]) {
				continue
			}
			at[j] = true
			order = append(order, j)
		}
	}
	for _, i := range order {
		if f.free[i] {
			seen[i] = true
		}
	}
	return seen
}

// under is the squares r covers any of.
func (f floor) under(r Rect) []int {
	var out []int
	for row := max(0, int(math.Floor(r.Z0/f.cell))); row < min(f.rows, int(math.Ceil(r.Z1/f.cell-1e-9))); row++ {
		for c := max(0, int(math.Floor(r.X0/f.cell))); c < min(f.cols, int(math.Ceil(r.X1/f.cell-1e-9))); c++ {
			out = append(out, row*f.cols+c)
		}
	}
	return out
}
