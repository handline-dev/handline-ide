package tick

import (
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/workrank"
)

type rankedLifecycle struct {
	Lifecycle
	ranks   map[string]workrank.WorkRank
	started string
	waiting []string
}

func (l *rankedLifecycle) WorkRank(_ db.Q, agent string, _ *db.AgentState) (workrank.WorkRank, error) {
	if agent == "bad" {
		return workrank.WorkRank{}, fmt.Errorf("unreadable")
	}
	return l.ranks[agent], nil
}
func (l *rankedLifecycle) StartOrWakeNeeded(db.Q, string, *db.AgentState) *Need {
	return &Need{Kind: "start"}
}
func (l *rankedLifecycle) StartForWork(_ db.Q, agent string) string {
	if l.started == "" {
		l.started = agent
	} else {
		l.waiting = append(l.waiting, agent)
		return agent + ": no free slot"
	}
	return agent
}

func TestStartWaitingGivesTheOnlySlotToTheHighestRank(t *testing.T) {
	for _, tier := range []int{0, 1} {
		t.Run(fmt.Sprint(tier), func(t *testing.T) {
			tick, world := newWorld(t)
			world.agents = []string{"lower", "higher"}
			lifecycle := &rankedLifecycle{ranks: map[string]workrank.WorkRank{"higher": {Tier: tier}, "lower": {Tier: 3}}}
			tick.Lifecycle, tick.Reconcile = lifecycle, &fakeReconciler{}
			tick.StartWaiting()
			if lifecycle.started != "higher" {
				t.Fatalf("first start = %q", lifecycle.started)
			}
			if len(lifecycle.waiting) != 1 || lifecycle.waiting[0] != "lower" {
				t.Fatalf("waiting = %v", lifecycle.waiting)
			}
		})
	}
}

func TestRankFailureLeavesAgentInThePass(t *testing.T) {
	tick, _ := newWorld(t)
	tick.Lifecycle = &rankedLifecycle{ranks: map[string]workrank.WorkRank{"good": {Tier: 1}}}
	got := tick.rankedAgents([]string{"bad", "good"})
	if len(got) != 2 || got[0] != "good" || got[1] != "bad" {
		t.Fatalf("order = %v", got)
	}
}

func TestTickGivesTheOnlySlotToTheHigherRank(t *testing.T) {
	for _, tier := range []int{0, 1} {
		t.Run(fmt.Sprint(tier), func(t *testing.T) {
			tick, world := newWorld(t)
			world.agents = []string{"lower", "higher"}
			lifecycle := &rankedLifecycle{Lifecycle: tick.Lifecycle, ranks: map[string]workrank.WorkRank{"higher": {Tier: tier}, "lower": {Tier: 3}}}
			tick.Lifecycle, tick.Reconcile, tick.Sweeps, tick.Observe = lifecycle, &fakeReconciler{}, quietSweeps(), fakeObserve{}
			if _, err := tick.Run(); err != nil {
				t.Fatal(err)
			}
			if lifecycle.started != "higher" || len(lifecycle.waiting) != 1 || lifecycle.waiting[0] != "lower" {
				t.Fatalf("started %q, waiting %v", lifecycle.started, lifecycle.waiting)
			}
		})
	}
}
