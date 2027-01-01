package compose

import (
	"database/sql"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
)

// RetryStopsAtStart runs once as the daemon opens: the starts and wakes that stalled are tried again at once, as a person's unstall does, so a
// fault the restart fixed ends. Every other stop keeps its backoff and its card; the record keeps its tries, so one more failure stops it again.
func RetryStopsAtStart(d *sql.DB, logf func(string, ...any)) error {
	return inTx(d, func(q db.Q) error {
		agents, err := retryStops(q, "tried again as the daemon started", func(row *db.AgentState) bool {
			kind := verdict.ParseStuckKind(row.StopKind.String)
			return row.State == states.Stalled && (kind == verdict.StuckStart || kind == verdict.StuckWake)
		})
		for _, agent := range agents {
			logf("%s: its start or wake stop is tried again as the daemon started", agent)
		}
		return err
	})
}

// retryStops sets every stopped agent that match accepts to retry now (sessionstate.Retry), with one stall_retried event each naming the stop's
// kind, and returns who it was. A stop match refuses keeps its backoff.
func retryStops(q db.Q, why string, match func(*db.AgentState) bool) ([]string, error) {
	rows, err := db.AllAgentStates(q)
	if err != nil {
		return nil, err
	}
	var retried []string
	for _, row := range rows {
		if !row.StopKind.Valid || !match(row) {
			continue
		}
		changed, err := sessionstate.RetryIf(q, row, why, nil)
		if err != nil {
			return retried, err
		}
		if !changed {
			continue
		}
		if _, err := db.AddEvent(q, row.Agent, "stall_retried", db.KV{K: "kind", V: row.StopKind.String}, db.KV{K: "detail", V: row.Detail.String}); err != nil {
			return retried, err
		}
		retried = append(retried, row.Agent)
	}
	return retried, nil
}
