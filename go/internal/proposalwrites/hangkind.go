package proposalwrites

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/handline/handline/go/internal/office"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/attachments"
)

// A hang proposal: an agent the office's rules do not let hang things asked to (office.change), and the owner's Allow hangs it, by that
// agent, at the free place there is then.

// maxOpenHangs is the open hang proposals an agent may have.
const maxOpenHangs = 5

// AskToHang raises a hang proposal for c's agent (an office.Asker).
func (e *Env) AskToHang(c *rpc.Conn, a office.Ask) (int64, string, error) {
	me, pin := c.Caller.Actor(), a.Op.Pin
	refused := func(format string, args ...any) (int64, string, error) {
		_, err := refuse(format, args...)
		return 0, "", err
	}
	if textsafe.HasUnsafe(pin.Ref) || textsafe.HasUnsafe(pin.Title) {
		return refused("what hangs and its title are one line each, with no control characters: the owner reads them on a card")
	}
	sum, name := "", ""
	if pin.Kind == "file" || pin.Kind == "picture" {
		var err error
		if sum, name, err = attachments.New(e.Home).Sum(pin.Ref); err != nil {
			return 0, "", err
		}
	}
	open := 0
	for _, p := range e.listing() {
		if p.kind() != "hang" || p.str("requested_by") != me || p.str("state") != "proposed" {
			continue
		}
		if was := p.sets(); was["ref"] == pin.Ref || sum != "" && was["sum"] == sum {
			return refused("proposal %s asks the owner for this already: wait for the answer", p.id())
		}
		open++
	}
	if open >= maxOpenHangs {
		return refused("%d of your things to hang wait for the owner: wait for those or withdraw one", open)
	}
	prop, err := newProp("hang", me, me, a.Said)
	if err != nil {
		return 0, "", err
	}
	prop.set("set.workspace", a.Workspace)
	prop.set("set.kind", pin.Kind)
	prop.set("set.ref", pin.Ref)
	if sum != "" { // what the owner allows is the file they saw
		prop.set("set.sum", sum)
	}
	if name != "" {
		prop.set("set.name", name)
	}
	if pin.Title != "" {
		prop.set("set.title", pin.Title)
	}
	if a.Op.Piece != "" {
		prop.set("set.piece", a.Op.Piece)
	}
	if at := a.Op.At; at != nil {
		prop.set("set.at", fmt.Sprintf("%d,%d", at[0], at[1]))
	}
	if err := e.writeDown(c, prop); err != nil {
		return 0, "", err
	}
	return proposalNumber(prop.id()), fmt.Sprintf("the owner is asked: proposal %s. It hangs when they allow it, and you are told.", prop.id()), nil
}

// doHang hangs what was allowed.
func (e *Env) doHang(p step) (bool, string, error) {
	v := p.sets()
	op := office.Op{Op: "hang", Piece: v["piece"], Pin: &office.PinIn{Kind: v["kind"], Ref: v["ref"], Title: v["title"]}}
	if v["at"] != "" {
		var at [2]int
		if n, _ := fmt.Sscanf(v["at"], "%d,%d", &at[0], &at[1]); n != len(at) {
			return false, "at is not a square", nil
		}
		op.At = &at
	}
	if v["sum"] != "" {
		if sum, _, err := attachments.New(e.Home).Sum(v["ref"]); err != nil || sum != v["sum"] {
			return false, "the file is not the one that was asked for any more", nil
		}
	}
	ask := office.Ask{Workspace: v["workspace"], Op: op, Said: p.str("why")}
	var place *office.HangPlace
	var err error
	if answer := e.decisionOf(p.id())["hang_place"]; answer != nil {
		place, err = readHangPlace(answer)
		if err != nil {
			return false, "", err
		}
	}
	refused, err := office.HangAllowed(p.tx, e.Home, ask, p.str("requested_by"), time.Now().Unix(), place)
	if err != nil {
		return false, "", err
	}
	if refused != nil {
		return false, refused.Reason, nil
	}
	return true, "it hangs in " + addr.Ref(v["workspace"]), nil
}

// readHangPlace accepts only a named piece or the kind and square of a new stand.
func readHangPlace(value any) (*office.HangPlace, error) {
	var fields struct {
		Piece      string `json:"piece"`
		Stand      string `json:"stand"`
		At         []*int `json:"at"`
		Generation string `json:"generation"`
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, err
	}
	switch {
	case fields.Piece != "" && fields.Generation != "" && fields.Stand == "" && len(fields.At) == 0:
		return &office.HangPlace{Piece: fields.Piece, Generation: fields.Generation}, nil
	case fields.Piece == "" && fields.Generation == "" && (fields.Stand == "screen" || fields.Stand == "easel" || fields.Stand == "board") &&
		len(fields.At) == 2 && fields.At[0] != nil && fields.At[1] != nil:
		return &office.HangPlace{Stand: fields.Stand, At: &[2]int{*fields.At[0], *fields.At[1]}}, nil
	default:
		return nil, fmt.Errorf("expected a piece or a stand and square")
	}
}

func checkedHangPlace(value any, decision, kind string) (map[string]any, error) {
	if value == nil {
		return nil, nil
	}
	if given, ok := value.(map[string]any); ok && decision == "approve" && kind == "hang" {
		if place, err := readHangPlace(given); err == nil {
			if place.Piece != "" {
				return map[string]any{"piece": place.Piece, "generation": place.Generation}, nil
			}
			return map[string]any{"stand": place.Stand, "at": []any{place.At[0], place.At[1]}}, nil
		}
	}
	return nil, rpc.BadRequestError("hang_place is a piece or a stand and square shown for this hang approval", "hang_place", rpc.InvalidParams)
}
