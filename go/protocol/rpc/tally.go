package rpc

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

// Tally counts the calls a server answers, by method and the client its hello named, with the time they took: what a daemon that runs
// hot is answering. One Tally may count for several servers.
type Tally struct {
	mu    sync.Mutex
	calls map[tallyKey]*TallyLine
}

type tallyKey struct{ method, client string }

// TallyLine is one method's calls from one client since the last Take.
type TallyLine struct {
	Method, Client string
	N              int
	Took           time.Duration
}

func (t *Tally) add(method, client string, took time.Duration) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.calls == nil {
		t.calls = map[tallyKey]*TallyLine{}
	}
	k := tallyKey{method, cmp.Or(client, "?")}
	l := t.calls[k]
	if l == nil {
		l = &TallyLine{Method: k.method, Client: k.client}
		t.calls[k] = l
	}
	l.N++
	l.Took += took
}

// Take is the lines counted since the last Take, the longest total first, and starts counting again.
func (t *Tally) Take() []TallyLine {
	t.mu.Lock()
	calls := t.calls
	t.calls = nil
	t.mu.Unlock()
	out := make([]TallyLine, 0, len(calls))
	for _, l := range calls {
		out = append(out, *l)
	}
	slices.SortFunc(out, func(a, b TallyLine) int {
		return cmp.Or(cmp.Compare(b.Took, a.Took), cmp.Compare(a.Method, b.Method), cmp.Compare(a.Client, b.Client))
	})
	return out
}

// Line is the first n lines as one log line ("agents.list app 38 5.1s, ..."), with the total of all of them first.
func Line(lines []TallyLine, n int) string {
	var total time.Duration
	calls := 0
	for _, l := range lines {
		total += l.Took
		calls += l.N
	}
	parts := make([]string, 0, min(n, len(lines)))
	for _, l := range lines[:min(n, len(lines))] {
		parts = append(parts, fmt.Sprintf("%s %s %d %.1fs", l.Method, l.Client, l.N, l.Took.Seconds()))
	}
	return fmt.Sprintf("%d calls %.1fs: %s", calls, total.Seconds(), strings.Join(parts, ", "))
}
