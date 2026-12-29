package reads

import (
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
)

func TestHealthIsHeldByTheFirstCauseThenOK(t *testing.T) {
	mini, air := machineWait{"Mac mini is at its CPU limit", "n1"}, machineWait{"Air is at its CPU limit", "n2"}
	cases := []struct {
		name string
		in   healthIn
		want Health
	}{
		{"nothing", healthIn{}, Health{Level: "ok"}},
		{"paused first", healthIn{paused: "P", held: []machineWait{mini}, needs: []needSaid{{line: "D"}}, waiting: []string{"full"}},
			Health{Level: "held", Text: "P", Kind: "pause"}},
		{"then a held start", healthIn{held: []machineWait{mini}, needs: []needSaid{{line: "D"}}, waiting: []string{"full"}},
			Health{Level: "held", Text: "1 agent waits: Mac mini is at its CPU limit", Kind: "machine", Machine: "n1", Count: 1}},
		{"counted on the first one's machine", healthIn{held: []machineWait{mini, air, mini}},
			Health{Level: "held", Text: "2 agents wait: Mac mini is at its CPU limit", Kind: "machine", Machine: "n1", Count: 2}},
		{"then a need", healthIn{needs: []needSaid{{line: "D"}, {line: "E"}}, waiting: []string{"full"}}, Health{Level: "held", Text: "D", Kind: "need"}},
		{"one agent waits", healthIn{waiting: []string{"wall"}}, Health{Level: "held", Text: "1 agent waits for an account: a usage limit", Kind: "account", Count: 1}},
		{"two wait", healthIn{waiting: []string{"wall", "full"}}, Health{Level: "held", Text: "2 agents wait for an account: a usage limit", Kind: "account", Count: 2}},
		{"three wait", healthIn{waiting: []string{"full", "wall", "full"}},
			Health{Level: "held", Text: "3 agents wait for an account: no room to start", Kind: "account", Count: 3}},
	}
	for _, c := range cases {
		if got := healthOf(c.in); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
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
	e := testEnv(t)
	if got := e.needSaid(map[string]any{"kind": "disk", "text": "4123 MB free"}); got.line != e.deviceName()+": disk low" {
		t.Fatal(got)
	}
	if got := e.needSaid(map[string]any{"kind": "other", "text": "do this"}); got != (needSaid{line: "do this"}) {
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

// A machine at its CPU limit holds health only through an agent whose start it holds now, said with the count and the machine's id.
func TestHealthHoldsForAMachineOnlyWhileItHoldsAStart(t *testing.T) {
	e := testEnv(t)
	e.MachineBusy = func() string { return busyText }
	e.AgentMachine = func(string) string { return "n1" }
	teamtest.Seed(t, e.Home, "bob")
	if h, err := e.Health(); err != nil || h.Level != "ok" {
		t.Fatalf("over its limit with no start held: %+v %v", h, err)
	}
	run(t, e, `INSERT INTO agent_view(agent, view, updated) VALUES(?, ?, 1)`, teamtest.Key(t, e.Home, "bob"),
		`{"status":{"state":"waiting","reason":"load","text":"`+busyText+`"}}`)
	h, err := e.Health()
	if err != nil || h.Level != "held" || h.Text != "1 agent waits: Mac mini is at its CPU limit" || h.Kind != "machine" || h.Machine != "n1" {
		t.Fatalf("a held start: %+v %v", h, err)
	}
}

// The count reaches the wire for a hold that counts agents, and is left out when there is none.
func TestHealthViewSaysTheCountOnlyWhenThereIsOne(t *testing.T) {
	if v := (Health{Level: "held", Kind: "account", Count: 2}).view(); v["count"] != 2 {
		t.Errorf("count %v, want 2", v["count"])
	}
	if v := (Health{Level: "held", Kind: "need"}).view(); v["count"] != nil {
		t.Errorf("count %v, want absent", v["count"])
	}
}

const busyText = "Waiting: Mac mini is at its CPU limit. It starts by itself when it calms down."
