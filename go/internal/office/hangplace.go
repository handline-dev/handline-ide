package office

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
)

// HangPlace identifies the named piece or the exact square and kind of a new stand.
type HangPlace struct {
	Piece      string  `json:"piece,omitempty"`
	Generation string  `json:"generation,omitempty"`
	Stand      string  `json:"stand,omitempty"`
	At         *[2]int `json:"at,omitempty"`
}

const HangPlaceChanged = "The place to hang this changed. Review the new place before allowing it."

// HangPreview checks the proposed hang against the current layout without keeping a change.
func HangPreview(q db.Q, workspace string, op Op) (*HangPlace, string, error) {
	_, id, _ := actor.Parse(workspace)
	row, err := load(q, id)
	if err != nil {
		return nil, "", err
	}
	layout := row.layout
	if layout == nil {
		layout = row.offered
	}
	if layout == nil {
		return nil, "", undrawnOffice()
	}
	c := begin(layout, Who{Hang: true})
	if refusal := c.apply(op); refusal != nil {
		return nil, "", refusal
	}
	if refusal := c.check(); refusal != nil {
		return nil, "", refusal
	}
	if op.Piece != "" {
		piece := c.l.Pieces[c.l.find(op.Piece)]
		label := Kinds[piece.Kind].Label
		if piece.Kind == "teamBoard" {
			label = "Team board"
		}
		return &HangPlace{Piece: op.Piece, Generation: row.hangGeneration()}, label, nil
	}
	kind := standFor(op.Pin.Kind)
	return &HangPlace{Stand: kind, At: &c.standSquare},
		"New " + strings.ToLower(Kinds[kind].Label) + " by " + layout.landmark(c.standSquare), nil
}

// hangGeneration identifies the source that assigned a named piece its ID. Normal edits leave it alone.
func (r row) hangGeneration() string {
	source, _ := json.Marshal(r.offered)
	return fmt.Sprintf("%d-%x", r.reset, sha256.Sum256(source))
}

func (l *Layout) landmark(at [2]int) string {
	col, row := float64(at[0])+0.5, float64(at[1])+0.5
	door := l.door()
	nearest := math.Hypot(col-float64(door[0])-0.5, row-float64(door[1])-0.5)
	label := "the door"
	for _, piece := range l.Pieces {
		if piece.Kind != "founderDesk" && piece.Kind != "desk" {
			continue
		}
		bounds := piece.boundsNow()
		x, z := (bounds.X0+bounds.X1)/2, (bounds.Z0+bounds.Z1)/2
		if l.Flip {
			x = l.W - x
		}
		distance := math.Hypot(col-x/Square, row-z/Square)
		if distance < nearest {
			nearest, label = distance, "a desk"
			if piece.Kind == "founderDesk" {
				label = "your desk"
			}
		}
	}
	return label
}

func undrawnOffice() *Refusal {
	return refused("state", "nobody has drawn this office yet: the owner opens it in the town once")
}
