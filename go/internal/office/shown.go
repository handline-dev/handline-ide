package office

import "math"

// Cols and Rows are how many squares across and deep the office is.
func (l *Layout) Cols() int { return l.cols() }

func (l *Layout) Rows() int { return int(math.Ceil(l.D/Square - 1e-6)) }

// Shown is where piece i stands as the office shows it: the square of its footprint's left back corner (mirrored when the office is),
// from 0, and how many squares across and deep it covers.
func (l *Layout) Shown(i int) (at, size [2]int) {
	b := l.Pieces[i].boundsNow()
	left := b.X0
	if l.Flip {
		left = l.W - b.X1
	}
	return [2]int{int(math.Floor(left/Square + 1e-9)), int(math.Floor(b.Z0/Square + 1e-9))}, spanOf(b)
}

// Size is how many squares across and deep a kind's footprint covers, standing on a square's corner.
func (k Kind) Size() (int, int) {
	s := spanOf(Rect{0, 0, k.Bounds.X1 - k.Bounds.X0, k.Bounds.Z1 - k.Bounds.Z0})
	return s[0], s[1]
}

func spanOf(b Rect) [2]int {
	n := func(lo, hi float64) int {
		return max(1, int(math.Ceil(hi/Square-1e-9))-int(math.Floor(lo/Square+1e-9)))
	}
	return [2]int{n(b.X0, b.X1), n(b.Z0, b.Z1)}
}
