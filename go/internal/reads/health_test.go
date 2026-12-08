package reads

import (
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
)

func TestHealthIsHeldByTheFirstCauseThenOK(t *testing.T) {
	cases := []struct {
		name        string
		in          healthIn
		level, text string
	}{
		{"nothing", healthIn{}, "ok", ""},
		{"paused first", healthIn{paused: "P", startHold: "L", needs: []string{"D"}, waiting: []string{"full"}}, "held", "P"},
		{"then the load", healthIn{startHold: "L", needs: []string{"D"}, waiting: []string{"full"}}, "held", "L"},
		{"then a need", healthIn{needs: []string{"D", "E"}, waiting: []string{"full"}}, "held", "D"},
		{"one agent waits", healthIn{waiting: []string{"wall"}}, "held", "1 agent waits for an account: a usage limit"},
		{"two wait", healthIn{waiting: []string{"wall", "full"}}, "held", "2 agents wait for an account: a usage limit"},
		{"three wait", healthIn{waiting: []string{"full", "wall", "full"}}, "held", "3 agents wait for an account: no room to start"},
	}
	for _, c := range cases {
		if level, text := healthOf(c.in); level != c.level || text != c.text {
			t.Errorf("%s: %s %q, want %s %q", c.name, level, text, c.level, c.text)
		}
	}
}

func TestHealthSinceIsTheStartUntilTheLevelChanges(t *testing.T) {
	var none *HealthClock
	if got := none.at("held", 50, 10); got != 10 {
		t.Fatalf("no clock: %d", got)
	}
	h := &HealthClock{}
	if got := h.at("ok", 50, 10); got != 10 {
		t.Fatalf("first read: %d", got)
	}
	if got := h.at("ok", 60, 10); got != 10 {
		t.Fatalf("same level: %d", got)
	}
	if got := h.at("held", 70, 10); got != 70 {
		t.Fatalf("a new level: %d", got)
	}
	if got := h.at("held", 80, 10); got != 70 {
		t.Fatalf("it holds: %d", got)
	}
}

// A need is said in a line that does not move with its figure: the disk's free space is not in it.
func TestANeedIsSaidInALineThatStaysWhileItDoes(t *testing.T) {
	if got := needLine(map[string]any{"kind": "disk", "text": "4123 MB free"}); got != "The disk is too full for builds." {
		t.Fatal(got)
	}
	if got := needLine(map[string]any{"kind": "other", "text": "do this"}); got != "do this" {
		t.Fatal(got)
	}
}

// Health counts an agent whose status reason is full or wall, each alone, and no other reason; its text has no figure.
func TestHealthCountsAnAgentWaitingOnEachAccountReason(t *testing.T) {
	for reason, line := range map[string]string{"full": "no room to start", "wall": "a usage limit", "pace": "", "load": ""} {
		e := testEnv(t)
		teamtest.Seed(t, e.Home, "bob")
		run(t, e, `INSERT INTO agent_view(agent, view, updated) VALUES(?, ?, 1)`, teamtest.Key(t, e.Home, "bob"),
			`{"status":{"state":"stopped","reason":"`+reason+`","text":"until 04:00 (12%)"}}`)
		h, err := e.Health()
		if err != nil {
			t.Fatal(err)
		}
		want := Health{Level: "ok"}
		if line != "" {
			want = Health{Level: "held", Text: "1 agent waits for an account: " + line}
		}
		if h.Level != want.Level || h.Text != want.Text {
			t.Errorf("%s: %s %q, want %s %q", reason, h.Level, h.Text, want.Level, want.Text)
		}
	}
}
