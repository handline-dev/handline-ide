// Package loadgate says whether a new start may go now: the pause first, then the agent's machine (Gate.Reasons). A machine at its CPU
// limit holds a start only while an agent on it is mid-turn, and a person's force start passes that hold for a while; nothing passes a
// machine that cannot run the agent at all. Running agents are never stopped.
package loadgate

import (
	"slices"
	"sync"
	"time"

	"github.com/handline/handline/go/kit/hold"
)

// PassFor is how long a force start lets an agent past its machine's CPU limit: long enough for the start it asked for.
const PassFor = 2 * time.Minute

// Gate is the hold on an agent's next start. Reasons is every reason that holds it now (the pause, no device On, its machine), read again
// at each ask: a nil Reasons holds nothing.
type Gate struct {
	Now     func() time.Time
	Reasons hold.Source

	mu     sync.Mutex
	passed map[string]time.Time
}

func (g *Gate) now() time.Time {
	if g.Now != nil {
		return g.Now()
	}
	return time.Now()
}

// Held is every reason a new start for agent must wait, none when it may go: a nil gate holds nothing. A machine at its CPU limit is left
// out while a force start's pass lasts.
func (g *Gate) Held(agent string) hold.List {
	if g == nil || g.Reasons == nil {
		return nil
	}
	list := g.Reasons(agent)
	if g.Passed(agent) {
		return slices.DeleteFunc(slices.Clone(list), func(r hold.Reason) bool { return r.IsBusy() })
	}
	return list
}

// Passed is whether a force start lets agent past its machine's CPU limit now.
func (g *Gate) Passed(agent string) bool {
	if g == nil {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	until, ok := g.passed[agent]
	return ok && g.now().Before(until)
}

// Pass lets agent's next start past its machine's CPU limit (a person's force start).
func (g *Gate) Pass(agent string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.passed == nil {
		g.passed = map[string]time.Time{}
	}
	for a, until := range g.passed {
		if !g.now().Before(until) {
			delete(g.passed, a)
		}
	}
	g.passed[agent] = g.now().Add(PassFor)
}

// Unpass takes back a Pass the start has not used yet: a force start whose caller gave up waiting for it.
func (g *Gate) Unpass(agent string) {
	if g == nil {
		return
	}
	g.mu.Lock()
	delete(g.passed, agent)
	g.mu.Unlock()
}
