package codex

import (
	"slices"
	"testing"
)

func TestPatchPaths(t *testing.T) {
	input := map[string]any{"command": `*** Begin Patch
*** Add File: docs/new note.md
+*** Delete File: just content
*** Update File: /notes/old.md
*** Move to: docs/moved.md
@@
 *** Add File: just context
*** Delete File: gone.md
*** End Patch`}
	want := []string{"/work/docs/new note.md", "/notes/old.md", "/work/docs/moved.md", "/work/gone.md"}
	if got := PatchPaths(input, "/work"); !slices.Equal(got, want) {
		t.Fatalf("paths = %v, want %v", got, want)
	}
	if got := PatchPaths(map[string]any{"command": "*** Delete File: not a patch"}, "/work"); len(got) != 0 {
		t.Fatalf("paths outside patch = %v", got)
	}
}
