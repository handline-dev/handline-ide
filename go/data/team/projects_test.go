package team

import (
	"testing"

	"github.com/handline/handline/go/kit/paths"
)

func TestProjectsOfFallsBackToTheHandlineFolder(t *testing.T) {
	if got := ProjectsOf(map[string]any{ProjectsKey: "/Volumes/Work/code/"}); got != "/Volumes/Work/code" {
		t.Errorf("set: %q", got)
	}
	for _, v := range []any{nil, "", "relative", "/a\nb", 7} {
		if got := ProjectsOf(map[string]any{ProjectsKey: v}); got != paths.Projects() {
			t.Errorf("%q falls back: %q", v, got)
		}
	}
}
