package rulesfold

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/store"
)

// The lookup of what a message answered runs once per message: it must seek the pair of people and take the newest, with no sort.
func TestTheAnsweredMessageIsSoughtByItsPair(t *testing.T) {
	tables, err := store.RequestTables(board(t))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := board(t).Query(string("EXPLAIN QUERY PLAN "+chatSQL(tables)), person, 0, rowsPerQuery)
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
	all := strings.Join(plan, "\n")
	if !strings.Contains(all, "requests_requester_target (requester=? AND target=? AND rowid<?)") &&
		!strings.Contains(all, "requests_requester_target (requester=? AND target=? AND id<?)") {
		t.Fatalf("not by the pair:\n%s", all)
	}
}
