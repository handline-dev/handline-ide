package db

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/store"
)

// The table's query and a row's own answer say the same of every mix of a pane and a closed mark.
func TestOpenSessionsAgreesWithTheRowsAnswer(t *testing.T) {
	q, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = q.Close() })
	rows := map[string][2]any{"none": {nil, nil}, "open": {"%1", nil}, "zero": {"%2", 0}, "ended": {"%3", 5}, "gone": {nil, 5}, "empty": {"", nil}}
	for agent, row := range rows {
		if _, err := q.Exec("INSERT INTO agent_state(agent, state, updated, terminal, closed_at) VALUES(?, 'IDLE', 1, ?, ?)", agent, row[0], row[1]); err != nil {
			t.Fatal(err)
		}
	}
	listed, err := OpenSessions(q)
	if err != nil {
		t.Fatal(err)
	}
	open := map[string]bool{}
	for _, s := range listed {
		open[s.Agent] = true
	}
	for agent := range rows {
		row, err := GetAgentState(q, agent)
		if err != nil {
			t.Fatal(err)
		}
		if _, says := row.Session(); says != open[agent] {
			t.Errorf("%s: the row says open %v, the table's query %v", agent, says, open[agent])
		}
	}
}
