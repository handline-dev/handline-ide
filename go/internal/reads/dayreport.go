package reads

import (
	"database/sql"
	"errors"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

// reportDay is report.day: a day's tasks finished, its spend, and its costliest task by that day's own calls.
func (e *Env) reportDay(_ *rpc.Conn, params map[string]any) (any, error) {
	start, err := dayStart(params["day"], time.Now())
	if err != nil {
		return nil, err
	}
	end := start.AddDate(0, 0, 1)
	var finished int64
	if err := e.DB.QueryRow("SELECT COUNT(*) FROM tasks WHERE done_at >= ? AND done_at < ? AND discarded_at IS NULL",
		start.Unix(), end.Unix()).Scan(&finished); err != nil {
		return nil, err
	}
	day, err := e.usageEnv().Between(e.DB, start.Unix(), end.Unix())
	if err != nil {
		return nil, err
	}
	var costliest any
	var top int64
	for tid, usd := range day.ByTask {
		if top == 0 || usd > day.ByTask[top] || usd == day.ByTask[top] && tid < top {
			top = tid
		}
	}
	if top != 0 {
		var title string
		if err := e.DB.QueryRow("SELECT title FROM tasks WHERE id = ?", top).Scan(&title); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		costliest = map[string]any{"task": top, "title": title, "usd": day.ByTask[top]}
	}
	return map[string]any{"day": start.Format(time.DateOnly), "finished": finished, "usd": day.USD, "costliest": costliest}, nil
}

// dayStart is the start of the day v names (YYYY-MM-DD in now's zone), today's when v is nil.
func dayStart(v any, now time.Time) (time.Time, error) {
	if v == nil {
		y, m, d := now.Date()
		return time.Date(y, m, d, 0, 0, 0, 0, now.Location()), nil
	}
	s, ok := v.(string)
	t, err := time.ParseInLocation(time.DateOnly, s, now.Location())
	if !ok || err != nil {
		return time.Time{}, rpc.BadParam("day is YYYY-MM-DD", "day")
	}
	return t, nil
}
