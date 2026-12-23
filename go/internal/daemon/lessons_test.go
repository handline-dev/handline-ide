package daemon

import (
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/lessons"
)

// The daemon serves lessons: the founder reads an agent's and removes one.
func TestTheDaemonServesLessons(t *testing.T) {
	t.Parallel()
	d, c := startDoors(t, false)
	id, err := lessons.AddCitedLesson(d.db, "a1", "show the screen in both themes", 0, "a1", "")
	if err != nil {
		t.Fatal(err)
	}
	items := call(t, c, "lessons.list", `{"agent":"a1"}`)["result"].(map[string]any)["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("listed %v", items)
	}
	if r := call(t, c, "lesson.remove", fmt.Sprintf(`{"id":%d}`, id)); r["result"] == nil {
		t.Fatal(fmt.Sprint(r))
	}
	if live, _ := lessons.LiveLessons(d.db, "a1"); len(live) != 0 {
		t.Fatalf("still live: %v", live)
	}
}
