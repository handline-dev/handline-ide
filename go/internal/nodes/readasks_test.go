package nodes

import (
	"maps"
	"testing"
)

// A runner is told the asks to read only of the folders it reads, by folder; a runner told to read every folder (nil) is told none.
func TestARunnerIsToldTheAsksOfTheFoldersItReads(t *testing.T) {
	r := &Registry{AskedAt: func(acct string) int64 { return map[string]int64{"a": 100, "b": 200}[acct] }}
	accounts := map[string]string{"fa": "a", "fb": "b", "fc": "c"}
	if got := r.readAsks([]string{"fa", "fc"}, accounts); !maps.Equal(got, map[string]int64{"fa": 100}) {
		t.Fatalf("asks %v", got)
	}
	if got := r.readAsks(nil, accounts); got != nil {
		t.Fatalf("asks %v for a runner that reads every folder", got)
	}
}
