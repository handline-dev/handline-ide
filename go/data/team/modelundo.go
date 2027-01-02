package team

import (
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/kit/actor"
)

func init() { sessionstate.WriteModelValue = writeModelValue }

// writeModelValue puts back one value a pending launch's model had changed.
func writeModelValue(q db.Q, id int64, column string, value *string) (err error) {
	switch column {
	case "model":
		_, err = q.Exec("UPDATE agents SET model=? WHERE id=?", value, id)
	case "vendor":
		// A seat with no tool of its own follows its agent's again, with who set its own forgotten.
		if value == nil {
			if _, err := ClearToolOwn(q, actor.Key(actor.Agent, id)); err != nil {
				return err
			}
		}
		_, err = q.Exec("UPDATE agents SET vendor=? WHERE id=?", value, id)
	case "effort":
		_, err = q.Exec("UPDATE agents SET effort=? WHERE id=?", value, id)
	case "account":
		_, err = q.Exec("UPDATE agents SET account=? WHERE id=?", value, id)
	default:
		err = fmt.Errorf("invalid model change column %q", column)
	}
	return err
}
