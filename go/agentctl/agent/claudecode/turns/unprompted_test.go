package turns

import "testing"

func TestUnpromptedView(t *testing.T) {
	for _, event := range []string{"UserPromptSubmit", "PostToolUse", "SessionEnd"} {
		t.Run(event, func(t *testing.T) {
			tracker := &Tracker{}
			tracker.Prepared("agent", "launch")
			tracker.Hook("agent", "SessionStart", map[string]any{"handline_launch": "launch"}, 100)
			view := tracker.ViewOf("agent")
			if !view.Unprompted || view.State != Unknown {
				t.Fatalf("start: %+v", view)
			}
			copy := &Tracker{}
			copy.SetViewQuiet("agent", view)
			if !copy.ViewOf("agent").Unprompted {
				t.Fatal("view lost unprompted")
			}
			at := int64(99)
			if event == "SessionEnd" {
				at = 101
			}
			tracker.Hook("agent", event, map[string]any{"handline_launch": "launch"}, at)
			if tracker.ViewOf("agent").Unprompted {
				t.Fatal("turn hook retained unprompted")
			}
			tracker.Hook("agent", "SessionStart", map[string]any{"handline_launch": "launch"}, 102)
			if event != "SessionEnd" && tracker.ViewOf("agent").Unprompted {
				t.Fatal("turn hook followed by start restored unprompted")
			}
		})
	}
	tracker := &Tracker{}
	tracker.Prepared("agent", "launch")
	tracker.Hook("agent", "SessionStart", map[string]any{"handline_launch": "launch"}, 100)
	tracker.Hook("agent", "Notification", map[string]any{"handline_launch": "launch"}, 101)
	if !tracker.ViewOf("agent").Unprompted {
		t.Fatal("notification ended unprompted")
	}
	tracker.Prepared("agent", "next")
	if tracker.ViewOf("agent").Unprompted {
		t.Fatal("new launch retained unprompted")
	}
}
