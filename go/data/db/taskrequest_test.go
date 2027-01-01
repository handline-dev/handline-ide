package db

import "testing"

func TestCheckAgentIsRecognizedByItsKey(t *testing.T) {
	q := open(t)
	if _, err := q.Exec("INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'team', '', 0)"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO agents(id, workspace, name, role, owner, created_at) VALUES(1, 1, 'reviewer', 'check', 'p1', 0), (2, 1, 'builder', 'work', 'p1', 0)"); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		owner string
		want  bool
	}{{"a1", true}, {"a2", false}, {Gate, false}} {
		got, err := ownedByCheckAgent(q, test.owner)
		if err != nil || got != test.want {
			t.Errorf("%s: got %t, %v; want %t", test.owner, got, err, test.want)
		}
	}
}
