// Package loadgate says whether a new start may go now: the pause first, then the agent's machine (Gate.Paused). A machine at its CPU
// limit holds a start only while an agent on it is mid-turn, and a person's force start passes that hold for a while; nothing passes a
// machine that cannot run the agent at all. Running agents are never stopped.
package loadgate

import (
	"strings"
	"sync"
	"time"
)

// HeldPrefix starts every reason a hold gives, so a caller can tell a hold from any other refusal (IsHeld).
const HeldPrefix = "Waiting: "

// IsHeld is whether why is a hold's reason.
func IsHeld(why string) bool { return strings.HasPrefix(why, HeldPrefix) }

// Cause is the clause of a hold's reason that names what holds it: "Mac mini is at its CPU limit".
func Cause(why string) string {
	s := strings.TrimPrefix(why, HeldPrefix)
	if i := strings.IndexAny(s, "(."); i > 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// busyEnd ends the reason a start waits while its machine is at its CPU limit (Busy).
const busyEnd = " It starts by itself when it calms down."

// Busy is the reason a start waits while its machine is at its CPU limit, why said of the machine by name: "Waiting: Mac mini is at its
// CPU limit. It starts by itself when it calms down."
func Busy(why string) string { return HeldPrefix + strings.TrimRight(why, ".") + "." + busyEnd }

// BusyCause is the machine's own words in a Busy reason ("Mac mini is at its CPU limit"), "" for any other reason.
func BusyCause(why string) string {
	if !IsBusy(why) {
		return ""
	}
	return strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(why, HeldPrefix), busyEnd), ".")
}

// IsBusy is whether why is a Busy reason: the one hold a person's force start and a person's message pass.
func IsBusy(why string) bool { return IsHeld(why) && strings.HasSuffix(why, busyEnd) }

// PassFor is how long a force start lets an agent past its machine's CPU limit: long enough for the start it asked for.
const PassFor = 2 * time.Minute

// Gate is the hold on an agent's next start. Paused is what holds it (package pause: the pause, no device On; then its machine): a nil
// Paused holds nothing.
type Gate struct {
	Now    func() time.Time
	Paused func(agent string) string

	mu     sync.Mutex
	passed map[string]time.Time
}

func (g *Gate) now() time.Time {
	if g.Now != nil {
		return g.Now()
	}
	return time.Now()
}

// Held is why a new start for agent must wait, "" when it may go: a nil gate holds nothing.
func (g *Gate) Held(agent string) string {
	if g == nil || g.Paused == nil {
		return ""
	}
	why := g.Paused(agent)
	if IsBusy(why) && g.Passed(agent) {
		return ""
	}
	return why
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
