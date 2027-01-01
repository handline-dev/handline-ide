package verdict

import "testing"

func TestIdleWithUnknownBackgroundIsTypeableButNotMovable(t *testing.T) {
	state := AgentState(Input{Turn: TurnIdle, BackgroundUnknown: true})
	if state != IdleBackgroundUnknown || !state.Typeable() || state.SafeToMove() || !state.Engaged() || state.PastTurn() || state.Busy() {
		t.Fatalf("unexpected answers for %v", state)
	}
}

func TestAgentStateFromStatusWaitingForAndTurn(t *testing.T) {
	for _, c := range []struct {
		name string
		in   Input
		want State
	}{
		{"no session", Input{}, Closed},
		{"busy", Input{Status: "busy"}, Working},
		{"idle", Input{Status: "idle"}, Idle},
		{"idle with background work", Input{Status: "idle", Screen: ScreenBackground}, IdleWithBackground},
		{"a busy file over a prompt with background work is past its turn", Input{Status: "busy", Screen: ScreenBackground}, IdleWithBackground},
		{"permission prompt", Input{Status: "waiting", WaitingFor: "permission to run Bash"}, WaitingPermission},
		{"permission, any case", Input{Status: "waiting", WaitingFor: "Permission"}, WaitingPermission},
		{"question", Input{Status: "waiting", WaitingFor: "question"}, Dialog},
		{"usage limit choice", Input{Status: "waiting", WaitingFor: "usage limit"}, Dialog},
		{"waiting for nothing named", Input{Status: "waiting"}, Dialog},
		{"unreadable file", Input{Status: "unknown"}, Unknown},
		{"a status it does not know", Input{Status: "compacting"}, Unknown},
		{"turn working beats an idle file", Input{Status: "idle", Turn: TurnWorking}, Working},
		{"turn working beats no file", Input{Turn: TurnWorking}, Working},
		{"turn idle beats a busy file", Input{Status: "busy", Turn: TurnIdle}, Idle},
		{"turn idle beats a prompt", Input{Status: "waiting", WaitingFor: "permission", Turn: TurnIdle}, Idle},
		{"turn idle with background work", Input{Status: "busy", Turn: TurnIdle, Screen: ScreenBackground}, IdleWithBackground},
	} {
		if got := AgentState(c.in); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// Each narrower question is a method on the one state: the answers over every state.
func TestFoldsOverEveryState(t *testing.T) {
	all := []State{Unknown, Working, IdleWithBackground, Idle, WaitingPermission, Dialog, Closed}
	busy := map[State]bool{Working: true}
	blocked := map[State]bool{WaitingPermission: true, Dialog: true}
	safe := map[State]bool{Idle: true}
	past := map[State]bool{IdleWithBackground: true}
	typeable := map[State]bool{Idle: true, IdleWithBackground: true}
	for _, s := range all {
		engaged := s != Idle && s != Closed
		if s.Busy() != busy[s] || s.Blocked() != blocked[s] || s.SafeToMove() != safe[s] || s.PastTurn() != past[s] ||
			s.Typeable() != typeable[s] || s.Engaged() != engaged {
			t.Errorf("state %d: busy %v blocked %v safe %v past %v typeable %v engaged %v", s, s.Busy(), s.Blocked(), s.SafeToMove(),
				s.PastTurn(), s.Typeable(), s.Engaged())
		}
	}
}
