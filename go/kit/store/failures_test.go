package store

import (
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
)

// The three failure streaks become one that keeps the longest of them, one short of the threshold for an agent not stalled.
func TestTheFailureStreakKeepsTheLongestOfTheThree(t *testing.T) {
	db := atVersion(t, 190)
	for _, q := range []sqltext.SQL{
		"INSERT INTO agent_state(agent, state, updated, failed_attempts, throttle_count, wake_failures) VALUES " +
			"('a', 'IDLE', 1, 1, 4, 2), ('b', 'IDLE', 1, 0, 0, 0), ('c', 'IDLE', 1, 0, 2, 1), ('d', 'STALLED', 1, 3, 0, 0)",
		step(t, "one_failure_streak"),
	} {
		if _, err := db.Exec(string(q)); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	var got string
	if err := db.QueryRow("SELECT group_concat(agent || '=' || failures, ',') FROM (SELECT * FROM agent_state ORDER BY agent)").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "a=2,b=0,c=2,d=3" {
		t.Fatalf("streaks %q", got)
	}
}
