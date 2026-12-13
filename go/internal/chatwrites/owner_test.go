package chatwrites

import (
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
)

// An agent's chat is its owner's: another person's message to it is refused, and a message that opens a task for it is not.
func TestAPersonWritesOnlyToTheirOwnAgentButGivesAnyAgentATask(t *testing.T) {
	r := newRig(t)
	for _, q := range []string{"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)",
		"UPDATE agents SET owner = 'p2' WHERE 'a' || id = '" + teamtest.Key(t, r.home, "bob") + "'"} {
		if _, err := r.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	s := r.server("")
	r.refusedWith(r.one(s, "chat.send", `{"agent":"bob","body":"hello","request_id":"o1"}`), "owner")
	got := r.one(s, "chat.send", `{"agent":"bob","body":"fix the build","task":{"title":"Fix the build"},"request_id":"o2"}`)
	if e, _ := got["error"].(map[string]any); e != nil {
		t.Fatalf("a task for Kim's agent: %v", got)
	}
	r.result(r.one(s, "chat.send", `{"agent":"alice","body":"hello","request_id":"o3"}`))
}
