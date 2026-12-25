package reads

import (
	"fmt"
	"time"

	"github.com/handline/handline/go/protocol/devices"
)

// Opened is one thing a phone may be told of: when it opened and the kind of its notice, devices.ReplyKind for an agent's chat message.
type Opened struct {
	At   int64
	Kind string
}

// OpenedAfter is what the person the reads are for was asked, or told was done, after the time after (unix seconds), and that is still so
// now: each open item with a notice, each task done, each unread chat message. Items the daemon's own notice switches have off are left
// out, as they never had a notice. count is what waits on the person (the icon's number).
func (e *Env) OpenedAfter(after int64) (out []Opened, count int, err error) {
	items, count, err := e.ForYou()
	if err != nil {
		return nil, 0, err
	}
	for _, it := range items {
		at, err := time.Parse(time.RFC3339, fmt.Sprint(it["since"]))
		if err != nil || at.Unix() < after {
			continue
		}
		notice, err := e.Notice(it)
		if err != nil {
			return nil, 0, err
		}
		if notice != nil {
			out = append(out, Opened{At: at.Unix(), Kind: fmt.Sprint(notice["kind"])})
		}
	}
	done, err := query(e.DB, "SELECT id, done_at FROM tasks WHERE done_at >= ? ORDER BY done_at", after)
	if err != nil {
		return nil, 0, err
	}
	for _, t := range done {
		tid := t.i("id")
		if person, err := e.DoneFor(tid); err != nil || person != e.person() {
			if err != nil {
				return nil, 0, err
			}
			continue
		}
		if notice, err := e.DoneNotice(tid); err != nil {
			return nil, 0, err
		} else if notice != nil {
			out = append(out, Opened{At: t.i("done_at"), Kind: NoticeDone})
		}
	}
	replies, err := e.UnreadReplies()
	if err != nil {
		return nil, 0, err
	}
	newest := map[string]int64{} // one notice for each agent, by its newest message
	for _, m := range replies {
		newest[m.Agent] = max(newest[m.Agent], m.At)
	}
	for _, at := range newest {
		if at >= after {
			out = append(out, Opened{At: at, Kind: devices.ReplyKind})
		}
	}
	return out, count, nil
}
