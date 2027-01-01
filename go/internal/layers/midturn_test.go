package layers

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Whether an agent is in a turn has one answer, compose's agentState, which each layer asks through its own MidTurn. The row's RUNNING is
// what the hooks last recorded: these files may still read it, for why, and how many lines of each do. The list only shrinks.
var runningReaders = map[string]struct {
	lines int
	why   string
}{
	"data/sessionstate/transitions.go":     {1, "the session transition table owns the recorded turn state"},
	"internal/compose/agentstate.go":       {1, "an input of the one answer, where the session cannot be read"},
	"internal/agentview/view.go":           {2, "the row's own word, shown before the session is asked"},
	"internal/compose/needsyou.go":         {1, "a wait the hooks recorded, read beside the row they wrote with it"},
	"internal/heal/heal.go":                {1, "a row left RUNNING with nothing heard is the trouble it looks for"},
	"internal/compose/heal.go":             {1, "the same row, restarted out of its turn"},
	"scheduler/lifecycle/reconciler.go":    {3, "corrects a row left RUNNING by a session that is gone or silent"},
	"scheduler/lifecycle/handoffmove.go":   {1, "whether the new session's first hook has come since the launch"},
	"scheduler/lifecycle/accountswitch.go": {1, "whether the new session's first hook has come since the launch"},
	"scheduler/tick/login.go":              {2, "which rows a login stall holds"},
	"accounts/usage/load.go":               {2, "counts over every agent in one statement"},
	"accounts/usage/working.go":            {1, "which accounts are being spent, over every agent"},
	"data/db/agentstate.go":                {1, "a count over every agent in one statement"},
	"data/db/opensessions.go":              {3, "which sessions are in a turn, counted over a machine in one statement"},
}

var readsRunning = regexp.MustCompile(`\b(row)?states?\.Running\b|(state\s*!?=|State ==|state ==)\s*['"]RUNNING['"]`)

func TestOnlyTheListedFilesReadTheRunningRow(t *testing.T) {
	root := filepath.Join("..", "..")
	found := map[string]int{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if rel == "data/states/states.go" { // names it
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(b), "\n") {
			if rel == "data/sessionstate/transitions.go" && !strings.Contains(line, "row.State") {
				continue // table keys and destinations name the word; they do not read a row
			}
			if readsRunning.MatchString(line) && !strings.HasPrefix(strings.TrimSpace(line), "//") {
				found[rel]++
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for file, n := range found {
		if n > runningReaders[file].lines {
			t.Errorf("%s reads the RUNNING row on %d lines, %d allowed: whether an agent is busy is asked of MidTurn", file, n, runningReaders[file].lines)
		}
	}
	for file, r := range runningReaders {
		if found[file] < r.lines {
			t.Errorf("%s reads the RUNNING row on %d lines, not %d: lower its count in runningReaders", file, found[file], r.lines)
		}
	}
}
