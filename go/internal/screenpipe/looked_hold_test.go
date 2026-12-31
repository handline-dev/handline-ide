package screenpipe

import (
	"sync"
	"sync/atomic"
	"testing"
)

// stopping is the fake as a source that runs atStop once, when it is first stopped: the end of a watch stops its source after it has
// looked at the holds, and before it gives any back.
type stopping struct {
	*fake
	once   *sync.Once
	atStop *func()
}

func (s stopping) Stop() {
	s.fake.Stop()
	if f := *s.atStop; f != nil {
		s.once.Do(f)
	}
}

type stoppingTab struct{ stopping }

func (stoppingTab) WebTab() {}

// The end of a watch gives back only the hold it looked at, of the tab it showed: a hold taken while it ends, or of the tab the agent
// was given meanwhile, stays.
func TestAWatchsEndLeavesAHoldItDidNotLookAt(t *testing.T) {
	for name, c := range map[string]struct {
		tab, takeAgain, retab bool // the watch shows a web tab; another takes the page while it ends; the agent has another tab by then
		takeNew, holdOld      bool // the page of that tab is taken before the end; the hold is one of an earlier tab, not ended yet
		given                 bool // the agent is given its first tab while its own browser is watched, and the page is taken
		held                  bool // the page is held once the watch has ended, and nothing of it was emptied for it
	}{
		"the tab is still the agent's":               {tab: true},
		"a take of the new tab before the end":       {tab: true, retab: true, takeNew: true, held: true},
		"the agent has another tab by the end":       {tab: true, retab: true, held: true},
		"a hold of an earlier tab is still there":    {tab: true, holdOld: true, held: true},
		"another's take while the tab's watch ends":  {tab: true, takeAgain: true, held: true},
		"another's take while the own watch ends":    {takeAgain: true, held: true},
		"a take of a tab given in the own watch":     {given: true, held: true},
		"the own browser's hold ends with its watch": {},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			var use atomic.Uint64
			use.Store(1)
			var tabbed atomic.Bool
			tabbed.Store(c.tab)
			var atStop func()
			src := stopping{w.src, &sync.Once{}, &atStop}
			w.hub.Open = func(string, string) (Source, error) {
				if c.tab {
					return stoppingTab{src}, nil
				}
				return src, nil
			}
			w.hub.WebTab = func(string) string {
				if tabbed.Load() {
					return "t1"
				}
				return ""
			}
			w.hub.TabUse = func(string) uint64 {
				if tabbed.Load() {
					return use.Load()
				}
				return 0
			}
			p, other := dial(t, w.founder, "founder"), dial(t, w.founder, "founder")
			result(t, p.call("screen.attach", page))
			if c.given {
				tabbed.Store(true)
			}
			result(t, p.call("screen.take", page+req()))
			if c.retab { // the agent was given another tab before the old tab's watch heard of it
				use.Store(2)
			}
			if c.takeNew {
				result(t, p.call("screen.take", page+req()))
			}
			if c.holdOld {
				w.hub.mu.Lock()
				w.hub.holds[webTab("a1")].tabUse = 0
				w.hub.mu.Unlock()
			}
			if c.takeAgain {
				atStop = func() {
					w.hub.mu.Lock()
					for _, hd := range w.hub.holds {
						hd.name = "someone else" // both connections are one person's: the take below is to be a new hold
					}
					w.hub.mu.Unlock()
					result(t, other.call("screen.attach", page))
					result(t, other.call("screen.take", page+`,"force":true`+req()))
				}
			}
			w.src.mu.Lock()
			ended := w.src.ended
			w.src.mu.Unlock()
			ended()
			p.notice("screen_ended", 0)
			if who := w.hub.HeldTab("a1"); (who != "") != c.held {
				t.Fatalf("held by %q after the watch ended, want held %v", who, c.held)
			}
			if _, _, released := w.src.counts(); c.held && !c.takeAgain && released != 0 {
				t.Fatalf("a page was emptied %d times for a hold that stays", released)
			} else if !c.held && released == 0 {
				t.Fatal("the hold ended with its page not emptied")
			}
		})
	}
}

// A holder who stops watching gives back the hold looked at then: one another person takes meanwhile stays.
func TestALeaveKeepsAHoldTakenMeanwhile(t *testing.T) {
	w := newWorld(t)
	w.hub.WebTab = func(string) string { return "t1" }
	w.openTab()
	p := dial(t, w.founder, "founder")
	result(t, p.call("screen.attach", page))
	result(t, p.call("screen.take", page+req()))
	w.hub.looked = func() { w.hub.HoldTab("a1", "Sam", 0) } // local-ref-ok: a made-up holder
	result(t, p.call("screen.detach", page))
	if who := w.hub.HeldTab("a1"); who != "Sam" { // local-ref-ok: a made-up holder
		t.Fatalf("held by %q after the other person left", who)
	}
}
