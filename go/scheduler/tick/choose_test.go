package tick

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/states"
)

func TestChooseTriggerWeighsTheReasonsInOrder(t *testing.T) {
	fired := Trigger{true, "context", "full"}
	wall := &Limit{Text: "Weekly limit reached", Source: "stream"}
	for _, c := range []struct {
		name     string
		in       triggerInput
		fired    bool
		kind     string
		contains string
	}{
		{"nothing", triggerInput{}, false, "", ""},
		{"the reading's own trigger stands", triggerInput{Eval: fired}, true, "context", "full"},
		{"limit with no trigger is the wall", triggerInput{AtWall: &Limit{Text: "5-hour limit"}}, true, "usage", "read from ?"},
		{"a week limit is the weekly kind", triggerInput{AtWall: wall}, true, "usage_7d", "read from stream"},
		{"a movable trigger beats the wall", triggerInput{Eval: fired, EvalMovable: true, AtWall: wall}, true, "context", "full"},
		{"an unmovable trigger yields to the wall", triggerInput{Eval: fired, AtWall: wall}, true, "usage_7d", "Weekly limit"},
		{"fresh after a done task", triggerInput{FreshDue: true}, true, FreshKind, "fresh session"},
		{"the trigger beats fresh", triggerInput{Eval: fired, FreshDue: true}, true, "context", "full"},
		{"the note is written", triggerInput{NoteKept: true, NoteKind: "cache"}, true, "cache", "note is written"},
		{"the note is still held", triggerInput{NoteKept: true, NoteHeld: true}, false, "", ""},
		{"a compact ask", triggerInput{CompactBy: "boss"}, true, states.CompactAskedKind, "compact asked by boss"},
		{"a full context beats a compact ask", triggerInput{Eval: Trigger{true, "context", "full"}, CompactBy: "boss"}, true, "context", "full"},
		{"the trigger beats a compact ask", triggerInput{Eval: Trigger{true, "usage", "wall"}, CompactBy: "boss"}, true, "usage", "wall"},
		{"a compact ask beats fresh", triggerInput{CompactBy: "boss", FreshDue: true}, true, states.CompactAskedKind, "compact asked"},
		{"fresh beats the note", triggerInput{FreshDue: true, NoteKept: true, NoteKind: "cache"}, true, FreshKind, "fresh session"},
	} {
		got := chooseTrigger(c.in)
		if got.Fired != c.fired || got.Kind != c.kind || (c.contains != "" && !strings.Contains(got.Reason, c.contains)) {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
}
