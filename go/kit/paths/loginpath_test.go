package paths

import (
	"os"
	"strings"
	"testing"
)

func TestMergeLoginPath(t *testing.T) {
	t.Setenv("PATH", "/old:/shared")
	changed, err := MergeLoginPath("relative:/shared:/new::/new")
	if err != nil || !changed || os.Getenv("PATH") != "/shared:/new:/old" {
		t.Fatalf("merge: changed=%v error=%v path=%q", changed, err, os.Getenv("PATH"))
	}
	changed, err = MergeLoginPath("/shared:/new")
	if err != nil || changed {
		t.Fatalf("repeat: changed=%v error=%v", changed, err)
	}
	for _, value := range []string{"relative::", strings.Repeat("a", 32769)} {
		if _, err := MergeLoginPath(value); err == nil {
			t.Fatal("accepted invalid path")
		}
	}
}
