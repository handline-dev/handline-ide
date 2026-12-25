package store

import "testing"

// A stalled row carries into the stop record with its kind (a stall with none was a handoff), time, tries and facts; a streak short of a
// stall was only a count and carries nothing.
func TestAStalledRowBecomesAStopRecordAndAStreakBelowAStallIsDropped(t *testing.T) {
	db := atVersion(t, 242)
	if _, err := db.Exec(`INSERT INTO agent_state(agent, state, updated, failures, stall_kind, stall_args) VALUES
		('a', 'STALLED', 7, 1, 'start', '{"why":"no"}'), ('b', 'STALLED', 8, 4, NULL, NULL), ('c', 'IDLE', 9, 2, NULL, NULL)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(step(t, "one_stop_record"))); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := db.QueryRow(`SELECT group_concat(agent || '=' || COALESCE(stop_kind, '-') || ',' || COALESCE(stop_since, 0) || ',' || stop_tries || ',' ||
		COALESCE(stop_facts, ''), ';') FROM (SELECT * FROM agent_state ORDER BY agent)`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want := `a=start,7,3,{"why":"no"};b=handoff,8,4,;c=-,0,0,`; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
