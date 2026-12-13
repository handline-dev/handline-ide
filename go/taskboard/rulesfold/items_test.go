package rulesfold

import (
	"slices"
	"strings"
	"testing"
)

// Items come from both sources in the order they were said, a picture's marks as their words, pasted text and acks left out but read
// past; a batch stops at its budget and says more waits.
func TestABatchMergesBothSourcesInOrderUpToItsBudget(t *testing.T) {
	d := board(t)
	tid := task(t, d, "Usage page")
	c1 := comment(t, d, tid, person, "move it up ```marks [{\"n\":1,\"text\":\"this line\"}]``` ![shot.png](attachment:ab12)", 100)
	m1 := chat(t, d, person, "a2", strings.Repeat("pasted log ", 200), 110)
	m2 := chat(t, d, person, "a2", "use the same modal everywhere", 120)
	c2 := comment(t, d, tid, person, "OK", 130)
	comment(t, d, tid, "a1", "not the person's", 140)
	b, err := ReadBatch(d, person, Cursors{}, Budget)
	if err != nil {
		t.Fatal(err)
	}
	if err := withAgents(d, person, b.Items); err != nil {
		t.Fatal(err)
	}
	if len(b.Items) != 2 || !slices.Equal(b.Items[1].Agents, []string{"a2"}) || b.Items[0].Said != "move it up [mark: this line] [picture]" || !slices.Equal(b.Items[0].Agents, []string{"a1"}) ||
		b.Items[0].Task != "Usage page" || b.Items[1].Ref != "msg_"+ref(t, d, m2) || b.Full {
		t.Fatalf("%+v", b)
	}
	if b.Next != (Cursors{Comments: c2, Chat: m2}) || m1 >= m2 || c1 >= c2 {
		t.Fatalf("next %+v", b.Next)
	}
	// A person's words teach only their own agents.
	if _, err := d.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(9, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"INSERT OR IGNORE INTO workspaces(id, name, folder, created_at) VALUES(1, 'w', '', 0)",
		"INSERT OR REPLACE INTO agents(id, workspace, name, owner, created_at) VALUES(2, 1, 'b', 'p9', 0)"} {
		if _, err := d.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := withAgents(d, person, b.Items); err != nil || len(b.Items[1].Agents) != 0 || !slices.Equal(b.Items[0].Agents, []string{"a1"}) {
		t.Fatalf("another person's agent: %+v %v", b.Items, err)
	}
	small, _ := ReadBatch(d, person, Cursors{}, 10)
	if len(small.Items) != 1 || !small.Full || small.Next != (Cursors{Comments: c1, Chat: m1}) {
		t.Fatalf("a batch past its budget: %+v", small)
	}
}
