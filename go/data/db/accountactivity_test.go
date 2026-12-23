package db

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
)

// The usage poll reads this every tick: it must go through the account's own events, not every turn event of five kinds.
func TestLastAccountActivityReadsTheAccountsIndex(t *testing.T) {
	if plan := planOf(t, accountActivitySQL, "acct"); !strings.Contains(plan, "events_account_ts") {
		t.Fatalf("not through events_account_ts: %v", plan)
	}
}

// The agent view reads this per agent every tick: it must seek the agent's subagent and session kinds, not walk all its events.
func TestRunningSubagentsSeekTheAgentsKinds(t *testing.T) {
	if plan := planOf(t, subagentEventsSQL, "a1", SubagentStart, 0); !strings.Contains(plan, "events_agent_kind_id") {
		t.Fatalf("not through events_agent_kind_id: %v", plan)
	}
}

func planOf(t *testing.T, query sqltext.SQL, args ...any) string {
	t.Helper()
	q := open(t)
	rows, err := q.Query(string("EXPLAIN QUERY PLAN "+query), args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(plan, "\n")
}
