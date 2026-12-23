package taskwrites

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/protocol/rpc"
)

// dayStartsAt is the hour a day given to `from` means.
const dayStartsAt = 9

const fromWants = "from is the day the person can first act on it, and one to come: 2026-12-18 is 09:00 that day, 2026-12-18T14:00 a time of it. " +
	"For an outside wait with no day (a reply, a review), give the day to check again"

// fromParam is the time the turn `to` gets is dated from, 0 when none is given: a day or a time on this machine's clock, or an RFC 3339 time.
func fromParam(p map[string]any, to string) (int64, error) {
	s, err := optText(p, "from")
	if err != nil || s == "" {
		return 0, err
	}
	if !actor.IsPerson(to) {
		return 0, rpc.BadParam("from goes with a turn to a person: "+fromWants, "from")
	}
	for _, layout := range []string{time.DateOnly, "2006-01-02T15:04", "2006-01-02 15:04", time.RFC3339} {
		t, err := time.ParseInLocation(layout, s, time.Local)
		if err != nil {
			continue
		}
		if layout == time.DateOnly {
			t = time.Date(t.Year(), t.Month(), t.Day(), dayStartsAt, 0, 0, 0, time.Local)
		}
		if !t.After(time.Now()) {
			return 0, rpc.BadParam(s+" has passed: "+fromWants, "from")
		}
		return t.Unix(), nil
	}
	return 0, rpc.BadParam(fromWants, "from")
}

const tempDatesNone = "a temp dates no ask to a person: its words go to the agent it stands in for. Ask without from and say the day in the text"

// dateTurn dates the turn just put on person, and answers what the reply says of it.
func dateTurn(tx *sql.Tx, tid int64, person string, from int64) (string, error) {
	if err := db.SetTurnFrom(tx, tid, from); err != nil {
		return "", err
	}
	return fmt.Sprintf(", and T%d is %s's turn from %s: it waits in their Later until then, and they may answer before", tid, addr.Ref(person),
		time.Unix(from, 0).Format("2006-01-02 15:04")), nil
}
