package taskwrites

import (
	"fmt"
	"testing"
)

// settledOf is the data.settled of a refusal, nil when the call was not refused as settled.
func settledOf(r map[string]any) map[string]any {
	e, _ := r["error"].(map[string]any)
	if e == nil {
		return nil
	}
	data, _ := e["data"].(map[string]any)
	if data == nil || data["gate"] != "settled" {
		return nil
	}
	end, _ := data["settled"].(map[string]any)
	return end
}

// An answer to a task that already has one is settled, not "not Ready": the end it holds at, whether it is the end this call asked
// for, and who answered it.
func TestAnAnswerOfATaskAlreadyAnsweredIsSettled(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.write("apps/web/src/new.tsx", 3)
	e.commit(1)
	if got := e.finish(1, withRecord); got == "" {
		t.Fatal("not Ready")
	}
	ready := e.review(1).Comment
	if got := errText(e.as("", "task.ok", fmt.Sprintf(`"task":1,"ready":%d,`, ready))); got != "" {
		t.Fatal(got)
	}

	if end := settledOf(e.as(e.worker, "task.ok", `"task":1,`)); end != nil {
		t.Fatalf("an agent is told how the founder answered: %v", end)
	}
	same := settledOf(e.as("", "task.ok", `"task":1,`))
	if same == nil || same["outcome"] != "approved" || same["same"] != true || same["at"] == nil {
		t.Fatalf("an OK of an approved task: %v", same)
	}
	other := settledOf(e.as("", "task.redo", `"task":1,"note":"again",`))
	if other == nil || other["outcome"] != "approved" || other["same"] != false {
		t.Fatalf("a send back of an approved task: %v", other)
	}
}

// A task sent back and not Ready again answers an OK as settled sent back, and a second send back as the same end.
func TestAnAnswerOfATaskSentBackIsSettled(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.write("apps/web/src/new.tsx", 3)
	e.commit(1)
	if got := e.finish(1, withRecord); got == "" {
		t.Fatal("not Ready")
	}
	if got := errText(e.as("", "task.redo", fmt.Sprintf(`"task":1,"note":"again","ready":%d,`, e.review(1).Comment))); got != "" {
		t.Fatal(got)
	}
	if end := settledOf(e.as("", "task.redo", `"task":1,"note":"again",`)); end == nil || end["outcome"] != "sent back" || end["same"] != true {
		t.Fatalf("a second send back: %v", end)
	}
	if end := settledOf(e.as("", "task.ok", `"task":1,`)); end == nil || end["outcome"] != "sent back" || end["same"] != false {
		t.Fatalf("an OK of a task sent back: %v", end)
	}
}
