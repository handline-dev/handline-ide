package nodes

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/sqltext"
)

// ready is a shared Mac that qualifies: shared with the team, plugged in, a little busy, with memory to spare.
func ready(node string, cpu float64) Lent {
	return Lent{Node: node, Name: node, Up: true, On: true, Same: true, Share: Share{Mode: config.ShareTeam}, For: "p1",
		Beat: runner.Beat{Load: runner.Load{CPU: &cpu, RAMFree: LentRAMFree}}}
}

// Always sends a heavy run to a lent Mac whenever one qualifies, When busy only while the main computer is busy, Never not at all;
// with none that qualifies it stays here.
func TestPlaceFollowsThePolicy(t *testing.T) {
	mini := []Lent{ready("mini", 10)}
	for _, c := range []struct {
		policy string
		busy   bool
		lent   []Lent
		want   string
	}{
		{config.ShareAlways, false, mini, "mini"},
		{config.ShareAlways, true, mini, "mini"},
		{config.ShareBusy, false, mini, ""},
		{config.ShareBusy, true, mini, "mini"},
		{config.ShareNever, true, mini, ""},
		{config.ShareAlways, true, nil, ""},
		{config.ShareAlways, true, []Lent{func() Lent { l := ready("mini", 10); l.Up = false; return l }()}, ""},
	} {
		if got := Place(c.policy, c.busy, c.lent); got != c.want {
			t.Errorf("%s busy=%v %d lent: %q, want %q", c.policy, c.busy, len(c.lent), got, c.want)
		}
	}
}

// A desktop goes before a laptop however busy, then the least busy.
func TestPlacePutsALaptopLast(t *testing.T) {
	air, mini, studio := ready("air", 5), ready("mini", 40), ready("studio", 20)
	air.Beat.Laptop = true
	const idle = false
	if got := Place(config.ShareAlways, idle, []Lent{air, mini, studio}); got != "studio" {
		t.Fatalf("placed on %q", got)
	}
	if got := Place(config.ShareAlways, idle, []Lent{air}); got != "air" {
		t.Fatalf("a laptop alone: %q", got)
	}
}

// Each rule a lent Mac must meet, at its edge.
func TestLentQualifies(t *testing.T) {
	for _, c := range []struct {
		name, want string
		change     func(*Lent)
	}{
		{"as made", "", func(*Lent) {}},
		{"in use", "", func(l *Lent) { idle := int64(0); l.Beat.IdleS = &idle }},
				{"not shared", "not shared", func(l *Lent) { l.Share.Mode = config.ShareOff }},
		{"people, the owner not named", "not shared with the main computer's owner", func(l *Lent) { l.Share = Share{Mode: config.SharePeople, With: []string{"p3"}, Person: "p2"} }},
		{"people, the owner named", "", func(l *Lent) { l.Share = Share{Mode: config.SharePeople, With: []string{"p1"}, Person: "p2"} }},
		{"no owner to place for", "not shared with the main computer's owner", func(l *Lent) { l.For = "" }},
		{"offline", "offline", func(l *Lent) { l.Up = false }},
		{"off", "turned off", func(l *Lent) { l.On = false }},
		{"another version", "not on the main computer's version", func(l *Lent) { l.Same = false }},
		{"running one", "running another", func(l *Lent) { l.Running = true }},
		{"on the relay", "on the relay", func(l *Lent) { l.Relayed = true }},
		{"held on cellular data", "on cellular data", func(l *Lent) { l.Beat.Metered, l.Held = true, true }},
		{"held in Low Data Mode", "in Low Data Mode", func(l *Lent) { l.Beat.Metered, l.Beat.LowData, l.Held = true, true, true }},
		{"cellular data with the limit off", "", func(l *Lent) { l.Beat.Metered = true }},
		{"the relay with the limit off", "on the relay", func(l *Lent) { l.Beat.Metered, l.Relayed = true, true }},
		{"on battery", "on battery", func(l *Lent) { l.Beat.Battery = true }},
		{"at the CPU ceiling", "busy", func(l *Lent) { cpu := float64(LentCPUMax); l.Beat.Load.CPU = &cpu }},
		{"no CPU reading", "busy", func(l *Lent) { l.Beat.Load.CPU = nil }},
		{"a byte short", "short of memory", func(l *Lent) { l.Beat.Load.RAMFree = LentRAMFree - 1 }},
	} {
		l := ready("mini", LentCPUMax-1)
		c.change(&l)
		if got := l.Why(); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// The registry weighs each linked machine by its newest heartbeat and what it shares, and reads the policy from config.yaml: When busy holds a
// run here until an ask waits for a lease or the main computer's CPU is past MainBusyCPUs; heavy runs are steered only while a linked
// machine is shared.
func TestRegistryPlacesByItsMachinesAndThePolicy(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	run(t, r, "INSERT INTO people(id, display_name, role, created_at) VALUES(1, 'Owner', 'owner', 0)")
	share := Share{Mode: config.ShareTeam, Person: "p2"}
	r.ShareOf = func(string) (Share, error) { return share, nil }
	waiting, cpu, mainCPU := false, 10.0, 0.0
	r.LeaseWaiting = func() bool { return waiting }
	r.OwnLoad = func() runner.Beat { return runner.Beat{Load: runner.Load{CPU: &mainCPU}} }
	r.Hear("n1", runner.Beat{Version: "v1", Wire: runner.Wire, MinWire: runner.MinWire,
		Load: runner.Load{CPU: &cpu, RAMFree: LentRAMFree}}, now)
	policy := func(p string) {
		if err := os.WriteFile(filepath.Join(r.Home, "config.yaml"), []byte("sharing: "+p+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	place := func() string {
		node, end := r.placeHeavy()
		if end != nil {
			end()
		}
		return node
	}
	if got := place(); got != "" || !r.SharesHeavy() {
		t.Fatalf("busy by default, the main computer idle: %q, steered %v", got, r.SharesHeavy())
	}
	waiting = true
	if got := place(); got != "n1" {
		t.Fatalf("an ask waits: %q", got)
	}
	waiting, mainCPU = false, MainBusyCPUs+1
	if got := place(); got != "n1" {
		t.Fatalf("the main computer's CPU past the ceiling: %q", got)
	}
	node, end := r.placeHeavy()
	if again, _ := r.placeHeavy(); node != "n1" || again != "" {
		t.Fatalf("a second run at once: %q, then %q", node, again)
	}
	end()
	policy(config.ShareAlways)
	mainCPU = 0
	if got := place(); got != "n1" {
		t.Fatalf("always: %q", got)
	}
	policy(config.ShareNever)
	if got := place(); got != "" || r.SharesHeavy() {
		t.Fatalf("never: %q, steered %v", got, r.SharesHeavy())
	}
	policy(config.ShareAlways)
	share.Mode = config.ShareOff
	if got := place(); got != "" || r.SharesHeavy() {
		t.Fatalf("not shared: %q, steered %v", got, r.SharesHeavy())
	}
	share = Share{Mode: config.SharePeople, With: []string{"p3"}, Person: "p2"}
	if got := place(); got != "" || r.SharesHeavy() {
		t.Fatalf("shared with others, not the owner: %q, steered %v", got, r.SharesHeavy())
	}
	share.With = []string{"p1"}
	if got := place(); got != "n1" || !r.SharesHeavy() {
		t.Fatalf("shared with the owner: %q, steered %v", got, r.SharesHeavy())
	}
	share = Share{Mode: config.ShareTeam, Person: "p2"}
	run(t, r, "UPDATE nodes SET working = 0 WHERE id = 'n1'")
	if r.SharesHeavy() {
		t.Fatal("steered to a Mac turned off")
	}
}

func run(t *testing.T, r *Registry, q sqltext.SQL) {
	t.Helper()
	if _, err := r.DB.Exec(string(q)); err != nil {
		t.Fatal(err)
	}
}

// A lent Mac on the relay or held on cellular data takes no new heavy run, and takes one again once its link is direct and not held.
func TestPlaceSkipsARelayedOrMeteredMacAndResumes(t *testing.T) {
	const mainBusy = true
	l := ready("mini", 10)
	l.Relayed = true
	if got := Place(config.ShareAlways, mainBusy, []Lent{l}); got != "" {
		t.Fatalf("on the relay: %q", got)
	}
	l.Relayed, l.Held = false, true
	if got := Place(config.ShareAlways, mainBusy, []Lent{l}); got != "" {
		t.Fatalf("held: %q", got)
	}
	l.Held = false
	if got := Place(config.ShareAlways, mainBusy, []Lent{l}); got != "mini" {
		t.Fatalf("direct and not metered again: %q", got)
	}
}

// A machine is shared with its own person, the whole team under team, and only the people named under people.
func TestShareAllowsWhoItNames(t *testing.T) {
	for _, c := range []struct {
		share  Share
		person string
		want   bool
	}{
		{Share{Mode: config.ShareOff, Person: "p1"}, "p1", true},
		{Share{Mode: config.ShareOff, Person: "p1"}, "p2", false},
		{Share{Mode: config.ShareTeam, Person: "p1"}, "p2", true},
		{Share{Mode: config.SharePeople, Person: "p1", With: []string{"p2"}}, "p2", true},
		{Share{Mode: config.SharePeople, Person: "p1", With: []string{"p2"}}, "p3", false},
	} {
		if got := c.share.Allows(c.person); got != c.want {
			t.Errorf("%+v for %s: %v", c.share, c.person, got)
		}
	}
}
