package store

import "testing"

// The For you seen cursors kept per agent become the first owner's, and one already kept per person is left as it is.
func TestTheForYouSeenCursorsBecomeTheFirstOwners(t *testing.T) {
	for _, c := range []struct {
		people, want string
	}{
		{"", "for_you_seen:p1:a5=7,for_you_seen:p2:a6=3,other=2"},
		{"INSERT INTO people(id, display_name, role, created_at, removed_at) VALUES (1, 'Gone', 'owner', 0, 5), (3, 'Mia', 'owner', 0, NULL)",
			"for_you_seen:p2:a6=3,for_you_seen:p3:a5=7,other=2"},
	} {
		db := atVersion(t, 195)
		for _, q := range []string{
			c.people,
			"INSERT INTO cursors(name, row_id, updated) VALUES ('for_you_seen:a5', 7, 1), ('for_you_seen:p2:a6', 3, 1), ('other', 2, 1)",
			step(t, "for_you_seen_per_person"),
		} {
			if q == "" {
				continue
			}
			if _, err := db.Exec(q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
		var names string
		if err := db.QueryRow("SELECT group_concat(name || '=' || row_id, ',') FROM (SELECT * FROM cursors ORDER BY name)").Scan(&names); err != nil || names != c.want {
			t.Fatalf("cursors %q, want %q: %v", names, c.want, err)
		}
	}
}
