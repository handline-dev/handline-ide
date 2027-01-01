package lifecycle

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
)

func TestMoveKeepsAClosedConversationWhenItsRecordWasIncomplete(t *testing.T) {
	m, _, _ := newManager(t)
	handoff := &recordingHandoff{q: m.Q}
	m.Handoff = handoff
	if err := sessionstate.Terminal(m.Q, "a", "t1", "/wt"); err != nil {
		t.Fatal(err)
	}
	if err := sessiontest.Close(m.Q, "a", "sess-1"); err != nil {
		t.Fatal(err)
	}
	if err := m.RecordClosedConversation("a"); err != nil {
		t.Fatal(err)
	}
	if err := m.RecordClosedConversation("a"); err != nil {
		t.Fatal(err)
	}
	text, err := db.GetHandoff(m.Q, "a")
	if err != nil || text != "record of sess-1" || len(handoff.calls) != 1 {
		t.Fatalf("record=%q calls=%v err=%v", text, handoff.calls, err)
	}
}
