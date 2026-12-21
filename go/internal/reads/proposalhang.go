package reads

import (
	"errors"
	"fmt"

	"github.com/handline/handline/go/internal/office"

	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/taskboard/attachments"
)

// titleOf is the card's head; a hang's names its workspace as it is called now.
func (e *Env) titleOf(p proposal) string {
	if p.text("kind") == "hang" {
		_, sets := p.sets()
		return "Hang in " + addr.Name(e.DB, addr.Who{}, sets["workspace"])
	}
	return p.title()
}

// hangView is a hang proposal's ask: the thing, the piece or square it named, and its file while that is kept.
func (e *Env) hangView(p proposal) map[string]any {
	_, sets := p.sets()
	v := map[string]any{"workspace": sets["workspace"], "kind": sets["kind"], "ref": sets["ref"]}
	for _, k := range []string{"title", "piece"} {
		if sets[k] != "" {
			v[k] = sets[k]
		}
	}
	op := office.Op{Op: "hang", Piece: sets["piece"], Pin: &office.PinIn{Kind: sets["kind"], Ref: sets["ref"], Title: sets["title"]}}
	var at [2]int
	if n, _ := fmt.Sscanf(sets["at"], "%d,%d", &at[0], &at[1]); n == len(at) {
		v["at"] = at
		op.At = &at
	}
	if sets["kind"] == "file" || sets["kind"] == "picture" {
		if info, err := attachments.New(e.Home).Lookup(sets["ref"]); err == nil {
			v["file"] = info.Map()
		}
	}
	if p.state == "open" {
		place, where, err := office.HangPreview(e.DB, sets["workspace"], op)
		if err != nil {
			v["place_error"] = "The office is unavailable."
			var refusal *office.Refusal
			if errors.As(err, &refusal) {
				v["place_error"] = refusal.Reason
			}
		} else {
			v["place"] = place
			v["where"] = where
		}
	}
	return v
}
