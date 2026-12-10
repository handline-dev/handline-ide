package store

import "testing"

// A look kept as the number of a person becomes that person's whole look, one past the last person none; none stays none.
func TestAKeptLookNumberBecomesThatPersonsWholeLook(t *testing.T) {
	db := atVersion(t, 194)
	for _, q := range []string{
		"INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'shop', '', 0)",
		"INSERT INTO agents(id, workspace, name, owner, created_at, look) VALUES" +
			"(1, 1, 'a', 'p1', 0, 0), (2, 1, 'b', 'p1', 0, 17), (3, 1, 'c', 'p1', 0, 24), (4, 1, 'd', 'p1', 0, NULL)",
		step(t, "agent_look_parts"),
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	var got string
	if err := db.QueryRow("SELECT group_concat(COALESCE(look, 'none'), ' ') FROM (SELECT * FROM agents ORDER BY id)").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "beanie/green/charcoal glasses/slate/charcoal none none" {
		t.Fatalf("looks %q", got)
	}
}
