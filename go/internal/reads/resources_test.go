package reads

import (
	"testing"
)

func TestDaemonStatusServesTheLatestResourcesOrNull(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	if e.resources() != nil {
		t.Fatal("no sampler serves null")
	}
	e.Resources = func() map[string]any { return nil }
	if e.resources() != nil {
		t.Fatal("before the first sample it is null")
	}
	e.Resources = func() map[string]any { return map[string]any{"at": "x"} }
	if e.resources()["at"] != "x" {
		t.Fatal(e.resources())
	}
}

func TestResourcesNameWhetherStartsAreHeldAndAMachineWithNoAgentMidTurnNeverHolds(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	e.Resources = func() map[string]any { return map[string]any{"at": "x"} }
	if got := e.resources(); got["start_hold"] != nil {
		t.Fatalf("no machine measure: %v", got)
	}
	got := e.resources()
	if _, has := got["start_hold"]; !has || got["start_hold"] != nil {
		t.Fatalf("over every limit but nothing mid-turn holds nothing: %v", got)
	}
}
