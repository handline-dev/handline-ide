package joined

import (
	"path/filepath"

	"github.com/handline/handline/go/kit/protected"
)

// boardName is where a home that joined a master keeps which board was its own: OwnBoard from the join until the board is set aside,
// then the set-aside file's name, which is put back when the home leaves. A home made a runner by a master above it writes none, so
// the cluster's board it sets aside is never put back.
const boardName = "board"

// OwnBoard is the record a join writes: the home's board, wherever it is, is its own.
const OwnBoard = "own"

// BoardOf is the record of home's own board; false when it keeps none, or the store cannot be read.
func BoardOf(home string) (string, bool) { return protected.New(home).Get(ns, boardName) }

// KeepBoard records v as home's own board: OwnBoard, or the name of the file it was set aside to.
func KeepBoard(home, v string) error { return protected.New(home).Put(ns, boardName, v) }

// AsideName is whether v names a board set aside at a join (db.set-aside-<unix>.sqlite): a file next to the board, never the board itself.
func AsideName(v string) bool {
	ok, _ := filepath.Match("db.set-aside-*.sqlite", v)
	return ok && filepath.Base(v) == v
}

// ForgetBoard drops the record of home's own board.
func ForgetBoard(home string) error { return protected.New(home).Delete(ns, boardName) }

// Holds is whether home keeps a master's credential at all, read or not: one it cannot parse still counts.
func Holds(home string) bool {
	_, ok := protected.New(home).Get(ns, name)
	return ok
}
