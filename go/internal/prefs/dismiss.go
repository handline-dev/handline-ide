package prefs

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

// Warnings is one person's warnings, as reads.Env gives them: the since of each they have now, by id, and what the record of an answer
// keeps of warning id.
type Warnings interface {
	WarningSinces() (map[string]string, error)
	WarningAbout(id string) (map[string]any, error)
}

// RegisterDismiss adds warning.dismiss, which dismisses only a warning of the calling person's, as of gives them.
func RegisterDismiss(s *rpc.Server, of func(person string) Warnings) {
	s.Register("warning.dismiss", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		id, _ := p["id"].(string)
		if id == "" {
			return nil, rpc.BadParam("id is a warning's id (a machine item's id)", "id")
		}
		mine := of(devices.PersonOf(c))
		now, err := mine.WarningSinces()
		if err != nil {
			return nil, fmt.Errorf("warning.dismiss: %w", err)
		}
		var was map[string]any
		if _, ok := now[id]; ok {
			if was, err = mine.WarningAbout(id); err != nil {
				return nil, fmt.Errorf("warning.dismiss: %w", err)
			}
		}
		by := c.Caller.Actor()
		return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
			if err := Dismiss(tx, by, id, now, was); err != nil {
				return nil, err
			}
			return map[string]any{"accepted": true, "said": "warning dismissed"}, nil
		})
	}})
}

// Dismiss keeps by's dismissal of warning id with its since, given now, the since of each warning they have, by id, and records it
// as their answer to was, the warning on their turn (nil when it was dismissed already).
func Dismiss(tx *sql.Tx, by, id string, now map[string]string, was map[string]any) error {
	since, ok := now[id]
	if !ok {
		nf := rpc.NotFoundError("no warning " + id)
		nf.Data = map[string]any{"what": "warning", "name": id}
		return nf
	}
	if err := db.SetMeta(tx, db.DismissedPrefix+id, since); err != nil {
		return err
	}
	return db.AddWarningAnswer(tx, by, db.AnswerDismissed, was)
}
