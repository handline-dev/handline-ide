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

// ready is a lent Mac that qualifies: lent when idle, five minutes untouched, plugged in, a little busy, with memory to spare.
func ready(node string, cpu float64) Lent {
	idle := int64(LentIdleS)
	return Lent{Node: node, Name: node, Up: true, On: true, Same: true, Lend: config.LendIdle,
		Beat: runner.Beat{IdleS: &idle, Load: runner.Load{CPU: &cpu, RAMFree: LentRAMFree}}}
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
	idle := func(s int64) *int64 { return &s }
	for _, c := range []struct {
		name, want string
		change     func(*Lent)
	}{
		{"as made", "", func(*Lent) {}},
		{"lent always, in use", "", func(l *Lent) { l.Lend, l.Beat.IdleS = config.LendAlways, idle(0) }},
		{"lent never", "not lent", func(l *Lent) { l.Lend = config.LendNever }},
		{"offline", "offline", func(l *Lent) { l.Up = false }},
		{"off", "turned off", func(l *Lent) { l.On = false }},
		{"another version", "not on the main computer's version", func(l *Lent) { l.Same = false }},
		{"running one", "running another", func(l *Lent) { l.Running = true }},
		{"on the relay", "on the relay", func(l *Lent) { l.Relayed = true }},
		{"on phone data", "on phone data", func(l *Lent) { l.Beat.Metered = true }},
		{"on battery", "on battery", func(l *Lent) { l.Beat.Battery = true }},
		{"at the CPU ceiling", "busy", func(l *Lent) { cpu := float64(LentCPUMax); l.Beat.Load.CPU = &cpu }},
		{"no CPU reading", "busy", func(l *Lent) { l.Beat.Load.CPU = nil }},
		{"a byte short", "short of memory", func(l *Lent) { l.Beat.Load.RAMFree = LentRAMFree - 1 }},
		{"touched a second ago", "in use", func(l *Lent) { l.Beat.IdleS = idle(LentIdleS - 1) }},
		{"no input reading", "in use", func(l *Lent) { l.Beat.IdleS = nil }},
	} {
		l := ready("mini", LentCPUMax-1)
		c.change(&l)
		if got := l.Why(); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// The registry weighs each linked machine by its newest heartbeat and its lend, and reads the policy from config.yaml: When busy holds a
// run here until an ask waits for a lease or the main computer's CPU is past MainBusyCPUs; heavy runs are steered only while a linked
// machine is lent.
func TestRegistryPlacesByItsMachinesAndThePolicy(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	lend := config.LendIdle
	r.LendOf = func(string) (string, error) { return lend, nil }
	waiting, cpu, mainCPU := false, 10.0, 0.0
	r.LeaseWaiting = func() bool { return waiting }
	r.OwnLoad = func() runner.Beat { return runner.Beat{Load: runner.Load{CPU: &mainCPU}} }
	idle := int64(LentIdleS)
	r.Hear("n1", runner.Beat{Version: "v1", Wire: runner.Wire, MinWire: runner.MinWire, IdleS: &idle,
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
	lend = config.LendNever
	if got := place(); got != "" || r.SharesHeavy() {
		t.Fatalf("not lent: %q, steered %v", got, r.SharesHeavy())
	}
	lend = config.LendAlways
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

// A lent Mac on the relay or on phone data takes no new heavy run, and takes one again once its link is direct and not metered.
func TestPlaceSkipsARelayedOrMeteredMacAndResumes(t *testing.T) {
	const mainBusy = true
	l := ready("mini", 10)
	l.Relayed = true
	if got := Place(config.ShareAlways, mainBusy, []Lent{l}); got != "" {
		t.Fatalf("on the relay: %q", got)
	}
	l.Relayed, l.Beat.Metered = false, true
	if got := Place(config.ShareAlways, mainBusy, []Lent{l}); got != "" {
		t.Fatalf("on phone data: %q", got)
	}
	l.Beat.Metered = false
	if got := Place(config.ShareAlways, mainBusy, []Lent{l}); got != "mini" {
		t.Fatalf("direct and not metered again: %q", got)
	}
}
