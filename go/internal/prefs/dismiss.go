package prefs

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/protocol/rpc"
)

// RegisterDismiss adds warning.dismiss. sinces is the since of each warning the founder has now, by id, as reads.Env.WarningSinces gives
// it; about is what the record of the answer keeps of warning id, as reads.Env.WarningAbout gives it.
func RegisterDismiss(s *rpc.Server, sinces func() (map[string]string, error), about func(id string) (map[string]any, error)) {
	s.Register("warning.dismiss", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		id, _ := p["id"].(string)
		if id == "" {
			return nil, bad("id is a warning's id (a machine item's id)", "id")
		}
		now, err := sinces()
		if err != nil {
			return nil, fmt.Errorf("warning.dismiss: %w", err)
		}
		var was map[string]any
		if _, ok := now[id]; ok {
			if was, err = about(id); err != nil {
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
// as their answer to was, the warning on their turn (Not now for a step-down offer; nil when it was dismissed already).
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
	answer := db.AnswerDismissed
	if strings.HasPrefix(id, db.ReviewOfferPrefix) {
		answer = db.AnswerNotNow
	}
	return db.AddWarningAnswer(tx, by, answer, was)
}
