package reads

import (
	"strings"
	"testing"
)

// The mailbox reads only what its partial indexes hold: the first index's WHERE is FounderOpen word for word, so a change to either
// shows here rather than as a slow read.
func TestTheMailboxReadsItsPartialIndexes(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	for _, kept := range []bool{false, true} {
		sql, args := mailboxQuery("p1", kept, 100)
		rows, err := query(e.DB, "EXPLAIN QUERY PLAN "+sql, args...)
		if err != nil {
			t.Fatal(err)
		}
		var plan []string
		for _, r := range rows {
			plan = append(plan, r.str("detail"))
		}
		all := strings.Join(plan, "\n")
		if !strings.Contains(all, "requests_founder_open") || kept != strings.Contains(all, "requests_read_says") {
			t.Fatalf("kept %v: %s", kept, all)
		}
	}
}
