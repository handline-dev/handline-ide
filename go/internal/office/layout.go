// Package office keeps the town's offices as the founder and the team arrange them: a layout of pieces (apps/web/src/town/pieces.ts)
// each moved by whole squares, what hangs on its boards, and the changes that made it. The daemon draws nothing; it checks a change on
// the pieces' footprints, the way the app walks the floor.
package office

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
)

// againstWall is how far what stands against a wall may reach into it: half its thickness (apps/web/src/town/room.ts WALL_T), as the
// kitchen counter does. A piece moves in whole squares, so this lets none through.
const againstWall = 0.06

// Kind is one entry of the catalog: the piece the app draws with Args, its footprints there, what hangs on it, and whether it is a desk
// numbered after the others.
type Kind struct {
	Piece  string
	Label  string
	Group  string
	Args   string
	Solid  []Rect
	Bounds Rect
	Holds  []string
	Seat   bool
	Turns  bool
}

// Pin is one thing hung on a piece: a file, a picture, a link or a page of the app.
type Pin struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Ref   string `json:"ref"`
	Title string `json:"title,omitempty"`
	By    string `json:"by"`
	At    string `json:"at"`
}

// Piece is one piece of an office: its kind, the arguments the app draws it with, how many squares it was moved, its footprints
// where it was first drawn (`solid` what one walks round, `bounds` all of it), and how many quarters it turned clockwise about pivot.
// Stand: a hang that named no piece placed it, so it goes with the last thing on it, unless it is locked.
type Piece struct {
	ID     string          `json:"id"`
	Kind   string          `json:"kind"`
	Args   json.RawMessage `json:"args"`
	Shift  [2]int          `json:"shift"`
	Solid  []Rect          `json:"solid"`
	Bounds Rect            `json:"bounds"`
	Turn   int             `json:"turn,omitempty"`
	Pivot  *[2]float64     `json:"pivot,omitempty"`
	Lock   bool            `json:"lock,omitempty"`
	Shared bool            `json:"shared,omitempty"`
	Stand  bool            `json:"stand,omitempty"`
	Pins   []Pin           `json:"pins,omitempty"`
}

func (p Piece) offset() (float64, float64) {
	return float64(p.Shift[0]) * Square, float64(p.Shift[1]) * Square
}

// solidNow and boundsNow are the piece's footprints where it stands: turned about its pivot, then shifted.
func (p Piece) solidNow() []Rect {
	dx, dz := p.offset()
	out := make([]Rect, len(p.Solid))
	for i, r := range p.Solid {
		out[i] = p.turned(r).moved(dx, dz)
	}
	return out
}

func (p Piece) boundsNow() Rect { return p.turned(p.Bounds).moved(p.offset()) }

// turned is r turned p.Turn quarters clockwise about p's pivot, seen from above with x to the right and z toward the front.
func (p Piece) turned(r Rect) Rect {
	if p.Pivot == nil {
		return r
	}
	px, pz := p.Pivot[0], p.Pivot[1]
	for range p.Turn % 4 {
		r = Rect{px - (r.Z1 - pz), pz + (r.X0 - px), px - (r.Z0 - pz), pz + (r.X1 - px)}
	}
	return r
}

// pivotOf is the centre of the floor square under the centre of b.
func pivotOf(b Rect) *[2]float64 {
	mid := func(lo, hi float64) float64 { return (math.Floor((lo+hi)/2/Square) + 0.5) * Square }
	return &[2]float64{mid(b.X0, b.X1), mid(b.Z0, b.Z1)}
}

// turnStep is how many quarters one turn of a piece the app draws as kind takes it: none for one that does not turn, two for a desk,
// the owner's too, which the app draws facing either way and not across (it has no side to sit at), one for a catalog kind drawn so.
func turnStep(kind string) int {
	if kind == "desk" || kind == "founderDesk" {
		return 2
	}
	for _, k := range Kinds {
		if k.Piece == kind && k.Turns {
			return 1
		}
	}
	return 0
}

// Layout is an office as kept, before any mirroring: its size, where the founder comes in, the floor pieces may stand on, the blocks no
// piece drew (kept as the app sent them, their solid footprints apart), and its pieces in drawing order. Next numbers the next piece, NextPin the next thing hung.
type Layout struct {
	V          int             `json:"v"`
	W          float64         `json:"w"`
	D          float64         `json:"d"`
	WallH      float64         `json:"wallH"`
	Entry      [2]float64      `json:"entry"`
	Flip       bool            `json:"flip"`
	Floor      Rect            `json:"floor"`
	Fixed      json.RawMessage `json:"fixed"`
	FixedSolid []Rect          `json:"fixed_solid"`
	Pieces     []Piece         `json:"pieces"`
	Next       int             `json:"next"`
	NextPin    int             `json:"next_pin,omitempty"`
}

// find is the index of piece id, or -1.
func (l *Layout) find(id string) int {
	return slices.IndexFunc(l.Pieces, func(p Piece) bool { return p.ID == id })
}

func (l *Layout) newID() string {
	l.Next++
	return "p" + strconv.Itoa(l.Next)
}

// solids is every solid footprint where it stands, but piece skip's (-1 for none).
func (l *Layout) solids(skip int) []Rect {
	out := slices.Clone(l.FixedSolid)
	for i, p := range l.Pieces {
		if i != skip {
			out = append(out, p.solidNow()...)
		}
	}
	return out
}

func (l *Layout) floorOf() floor { return squaresOf(l.W, l.D, l.solids(-1), Square) }

// desks is how many desks the office has, the one the founder hires at counted.
func (l *Layout) desks() int {
	n := 0
	for _, p := range l.Pieces {
		if p.Kind == "desk" {
			n++
		}
	}
	return n
}

// check is why piece i cannot stand where it is in l, given the floor one walked to before the change (nil: no piece came or went
// there); "" when it can.
func (l *Layout) check(i int, before map[int]bool) string {
	p := l.Pieces[i]
	if why := l.blocked(p, i); why != "" {
		return why
	}
	f := l.floorOf()
	now := f.reached(l.Entry[0], l.Entry[1])
	for sq := range before {
		if f.free[sq] && !now[sq] {
			return p.ID + " would shut off floor one walks to from the door"
		}
	}
	for _, sq := range f.under(p.boundsNow()) {
		if f.free[sq] && !now[sq] {
			return p.ID + " would stand where nobody gets to it from the door"
		}
	}
	return ""
}

// blocked is why p, piece i of l (-1: not in it yet), stands off the floor or on something; "" when it does not.
func (l *Layout) blocked(p Piece, i int) string {
	floor := Rect{l.Floor.X0 - againstWall, l.Floor.Z0 - againstWall, l.Floor.X1 + againstWall, l.Floor.Z1 + againstWall}
	room := Rect{-againstWall, -againstWall, l.W + againstWall, l.D}
	if !p.boundsNow().within(room) || slices.ContainsFunc(p.solidNow(), func(r Rect) bool { return !r.within(floor) }) {
		return p.ID + " would stand off the floor"
	}
	others := l.solids(i)
	for _, r := range p.solidNow() {
		for _, o := range others {
			if r.overlaps(o) {
				return p.ID + " would stand on something"
			}
		}
	}
	return ""
}

// mirror is a column of squares as the office shows it: mirrored when the layout is.
func (l *Layout) mirror(dc int) int {
	if l.Flip {
		return -dc
	}
	return dc
}

// cols is how many squares across the office is.
func (l *Layout) cols() int { return int(math.Ceil(l.W/Square - 1e-6)) }

// square names a square for a refusal, counted from 1 as hl shows them.
func square(c, r int) string { return fmt.Sprintf("%d,%d", c+1, r+1) }
