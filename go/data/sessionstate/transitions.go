package sessionstate

import (
	"log"
	"sync"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/rowstate"
)

type event string

const (
	promptTaken      event = "prompt taken"
	toolUsed         event = "tool used"
	turnEnded        event = "turn ended"
	moveLanded       event = "move landed"
	sessionUp        event = "session up"
	registered       event = "registered"
	handoffBegun     event = "handoff begun"
	handoffEnded     event = "handoff ended"
	handoffTimedOut  event = "handoff timed out"
	handoffCompleted event = "handoff completed"
	moveBegun        event = "move begun"
	endStarting      event = "end starting"
	stallLifted      event = "stall lifted"
	retryRequested   event = "retry requested"
	wakeWithWork     event = "wake with work"
	wakeWithoutWork  event = "wake without work"
	sessionEnded     event = "session ended"
	sessionDropped   event = "session dropped"
	startDropped     event = "start dropped"
	machineGone      event = "machine gone"
	stopRaised       event = "stop raised"
	stopEnded        event = "stop ended"
	stopFailed       event = "stop failed"
	terminalRecorded event = "terminal recorded"
	terminalMoved    event = "terminal moved"
	moveWaitEnded    event = "move wait ended"
	switchFailed     event = "switch failed"
)

type step struct {
	state   string
	refusal string
}

type position struct {
	state string
	open  bool
}

// transitionTable is keyed by the current stored word and session fact. A blank state keeps the word.
var transitionTable = makeTransitions()

var reportedRefusals sync.Map

func refuse(agent, reason string) {
	if _, loaded := reportedRefusals.LoadOrStore(agent+"\x00"+reason, struct{}{}); !loaded {
		log.Printf("session transition for %s refused: %s", agent, reason)
	}
}

func decide(e event, row *db.AgentState) step {
	return decideAt(e, row, 0)
}

func decideAt(e event, row *db.AgentState, at int64) step {
	state := rowstate.Idle
	if row != nil {
		state = row.State
	}
	if result, found := specialStep(e, row, at); found {
		return result
	}
	_, open := row.Session()
	if result, ok := transitionTable[e][position{state, open}]; ok {
		return result
	}
	return step{refusal: "unknown state or event"}
}

func specialStep(e event, row *db.AgentState, at int64) (step, bool) {
	if row == nil {
		return step{}, false
	}
	if e == registered {
		return step{refusal: "agent already registered"}, true
	}
	if at != 0 && row.ClosedAt.Int64 != 0 && at < row.ClosedAt.Int64 && (e == promptTaken || e == turnEnded || e == stopEnded) {
		return step{refusal: "from before the close"}, true
	}
	if (e == sessionUp || e == startDropped) && row.State == rowstate.Queued && row.StopKind.Valid {
		return step{}, true
	}
	if e == promptTaken && recordedRunning(row) && row.WakeAt.Int64 == 0 {
		return step{}, true
	}
	if e == toolUsed && row.Closed() {
		return step{refusal: "session is closed"}, true
	}
	if e == toolUsed && verdict.ParseParkReason(row.ParkReason.String) == verdict.ParkMoving {
		return step{refusal: "session is moving"}, true
	}
	return step{}, false
}

func recordedRunning(row *db.AgentState) bool { return row.State == rowstate.Running }

func allowed(q db.Q, agent string, e event) (bool, error) {
	row, err := db.GetAgentState(q, agent)
	if err != nil {
		return false, err
	}
	result := decide(e, row)
	if result.refusal != "" {
		refuse(agent, result.refusal)
		return false, nil
	}
	return true, nil
}

type rule struct {
	otherwise step
	states    map[string]step
	positions map[position]step
	open      *step
}

// transitionRules are the steps and named refusals. A missing override keeps the default, and an empty step keeps the state.
var transitionRules = map[event]rule{
	promptTaken:      {otherwise: step{state: rowstate.Running}, states: map[string]step{rowstate.Handoff: {refusal: "session is protected"}, rowstate.Stalled: {refusal: "session is protected"}}},
	toolUsed:         {otherwise: step{refusal: "tool use does not start this state"}, states: map[string]step{rowstate.Idle: {state: rowstate.Running}, rowstate.Queued: {state: rowstate.Running}}},
	turnEnded:        {otherwise: step{refusal: "no turn was running"}, states: map[string]step{rowstate.Running: {state: rowstate.Idle}}},
	moveLanded:       {otherwise: step{state: rowstate.Queued}, states: map[string]step{rowstate.Running: {refusal: "turn already started"}}, positions: map[position]step{{rowstate.Idle, true}: {state: rowstate.Idle}}},
	sessionUp:        {states: map[string]step{rowstate.Queued: {state: rowstate.Idle}}},
	registered:       {otherwise: step{state: rowstate.Idle}},
	handoffBegun:     {otherwise: step{state: rowstate.Handoff}},
	handoffEnded:     {otherwise: step{refusal: "handoff already ended"}, states: map[string]step{rowstate.Handoff: {state: rowstate.Idle}}},
	handoffTimedOut:  {otherwise: step{state: rowstate.Degraded}, states: map[string]step{rowstate.Running: {refusal: "turn already started"}}},
	handoffCompleted: {otherwise: step{state: rowstate.Parked}},
	moveBegun:        {otherwise: step{state: rowstate.Queued}},
	endStarting:      {otherwise: step{state: rowstate.Queued}, open: &step{refusal: "session is still open"}},
	stallLifted:      {otherwise: step{refusal: "agent is not stopped"}, states: map[string]step{rowstate.Stalled: {state: rowstate.Idle}}},
	retryRequested:   {otherwise: step{refusal: "agent is not stopped"}, states: map[string]step{rowstate.Stalled: {state: rowstate.Queued}}},
	wakeWithWork:     {otherwise: step{state: rowstate.Queued}, open: &step{state: rowstate.Idle}},
	wakeWithoutWork:  {otherwise: step{state: rowstate.Idle}},
	sessionEnded:     {states: map[string]step{rowstate.Running: {state: rowstate.Idle}}},
	sessionDropped:   {states: map[string]step{rowstate.Running: {state: rowstate.Idle}}},
	machineGone:      {otherwise: step{state: rowstate.Idle}},
	stopRaised:       {otherwise: step{state: rowstate.Stalled}},
	stopEnded:        {states: map[string]step{rowstate.Stalled: {state: rowstate.Idle}}},
	stopFailed:       {},
	startDropped:     {positions: map[position]step{{rowstate.Queued, false}: {state: rowstate.Idle}}},
	terminalRecorded: {},
	terminalMoved:    {},
	moveWaitEnded:    {states: map[string]step{rowstate.Running: {refusal: "turn already started"}, rowstate.Stalled: {refusal: "agent is stopped"}}},
	switchFailed:     {states: map[string]step{rowstate.Running: {refusal: "turn already started"}, rowstate.Stalled: {refusal: "agent is stopped"}}},
}

func makeTransitions() map[event]map[position]step {
	table := map[event]map[position]step{}
	states := []string{rowstate.Idle, rowstate.Queued, rowstate.Running, rowstate.Handoff, rowstate.Degraded, rowstate.Parked, rowstate.Stalled}
	for event, rule := range transitionRules {
		table[event] = map[position]step{}
		for _, state := range states {
			for _, open := range []bool{false, true} {
				result := rule.otherwise
				if open && rule.open != nil {
					result = *rule.open
				}
				if override, ok := rule.states[state]; ok {
					result = override
				}
				if override, ok := rule.positions[position{state, open}]; ok {
					result = override
				}
				table[event][position{state, open}] = result
			}
		}
	}
	return table
}
