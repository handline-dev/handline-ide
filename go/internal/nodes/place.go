package nodes

import (
	"cmp"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/runner"
)

// What a lent Mac needs to take a heavy run, and when the main computer counts as busy under config.ShareBusy: fixed, no settings.
const (
	LentCPUMax   = 80      // percent of the whole machine: a lent Mac busier than this takes none
	LentRAMFree  = 2 << 30 // bytes of memory a lent Mac has free
	LentIdleS    = 300     // seconds with no keyboard or pointer input on a Mac lent When idle
	MainBusyCPUs = 80      // percent of the whole main computer past which it is busy
)

// Lent is another machine of the cluster as heavy-run placement weighs it.
type Lent struct {
	Node, Name string
	Up         bool // linked and heard from now
	On         bool // its person's switch
	Same       bool // it runs the main computer's version, on its wire
	Beat       runner.Beat
	Lend       string // its lend in force (Registry.LendOf)
	Running    bool   // a heavy run of the main computer's runs there now
}

// Why is "" when l may take a heavy run now, else why not.
func (l Lent) Why() string {
	b := l.Beat
	switch {
	case l.Lend == config.LendNever:
		return "not lent"
	case !l.Up:
		return "offline"
	case !l.On:
		return "turned off"
	case !l.Same:
		return "not on the main computer's version"
	case l.Running:
		return "running another"
	case b.Battery:
		return "on battery"
	case b.Load.CPU == nil || *b.Load.CPU >= LentCPUMax:
		return "busy"
	case b.Load.RAMFree < LentRAMFree:
		return "short of memory"
	case l.Lend == config.LendIdle && (b.IdleS == nil || *b.IdleS < LentIdleS):
		return "in use"
	}
	return ""
}

// Place is the machine of lent a heavy run goes to under policy (config.Sharing), mainBusy being whether the main computer is busy;
// "" runs it at home. Of those that qualify (Lent.Why) a desktop goes before a laptop, then the least busy.
func Place(policy string, mainBusy bool, lent []Lent) string {
	if policy == config.ShareNever || policy == config.ShareBusy && !mainBusy {
		return ""
	}
	var ok []Lent
	for _, l := range lent {
		if l.Why() == "" {
			ok = append(ok, l)
		}
	}
	if len(ok) == 0 {
		return ""
	}
	slices.SortFunc(ok, func(a, b Lent) int {
		if a.Beat.Laptop != b.Beat.Laptop {
			if a.Beat.Laptop {
				return 1
			}
			return -1
		}
		return cmp.Or(cmp.Compare(*a.Beat.Load.CPU, *b.Beat.Load.CPU), strings.Compare(a.Node, b.Node))
	})
	return ok[0].Node
}

// lent is every other machine linked now, as placement weighs it.
func (r *Registry) lent() ([]Lent, error) {
	var out []Lent
	for _, node := range r.Linked() {
		if node == r.Self {
			continue
		}
		lend := config.LendNever
		if r.LendOf != nil {
			var err error
			if lend, err = r.LendOf(node); err != nil {
				return nil, err
			}
		}
		on, err := r.IsOn(node)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		b, _, _ := r.Heard(node)
		r.mu.Lock()
		running := r.lentNow[node] > 0
		r.mu.Unlock()
		out = append(out, Lent{Node: node, Name: r.NodeName(node), Up: r.State(node).Up, On: on, Lend: lend, Beat: b, Running: running,
			Same: b.Version != "" && (r.Version == "" || b.Version == r.Version) && runner.Compatible(b.Wire, b.MinWire)})
	}
	return out, nil
}

// SharesHeavy is whether heavy runs are steered through hl use now: the policy is not never and another machine linked now is lent,
// On and on the main computer's version, so could take one.
func (r *Registry) SharesHeavy() bool {
	if config.Sharing.Of(r.Home) == config.ShareNever {
		return false
	}
	lent, err := r.lent()
	if err != nil {
		r.log("nodes: the lent machines cannot be read, so heavy runs stay here: %v", err)
	}
	return slices.ContainsFunc(lent, func(l Lent) bool { return l.Lend != config.LendNever && l.On && l.Same })
}

// mainBusy is whether the main computer is busy: an ask waits for a lease, or its CPU is past MainBusyCPUs.
func (r *Registry) mainBusy() bool {
	if r.LeaseWaiting != nil && r.LeaseWaiting() {
		return true
	}
	cpu := r.LoadOn(r.Self).Load.CPU
	return cpu != nil && *cpu > MainBusyCPUs
}

// placeHeavy is the machine a heavy run goes to now by the sharing policy, "" for here, counted as running there until end is called:
// the pick and the count are one step, so two runs at once never take the same machine.
func (r *Registry) placeHeavy() (node string, end func()) {
	policy := config.Sharing.Of(r.Home)
	if policy == config.ShareNever || policy == config.ShareBusy && !r.mainBusy() {
		return "", nil
	}
	lent, err := r.lent()
	if err != nil {
		r.log("nodes: the lent machines cannot be read, so the heavy run stays here: %v", err)
		return "", nil
	}
	for range lent {
		node := Place(policy, policy == config.ShareBusy, lent) // busy, under ShareBusy, to come here
		if node == "" {
			return "", nil
		}
		if end, ok := r.reserve(node); ok {
			return node, end
		}
		for i := range lent { // another run took it since lent was read
			if lent[i].Node == node {
				lent[i].Running = true
			}
		}
	}
	return "", nil
}

// running counts a heavy run on node while it runs: the answer ends it.
func (r *Registry) running(node string) (end func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.count(node)
}

// reserve is running, unless a heavy run is on node already.
func (r *Registry) reserve(node string) (end func(), ok bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.lentNow[node] > 0 {
		return nil, false
	}
	return r.count(node), true
}

// count adds a heavy run on node, which end takes away; r.mu is held.
func (r *Registry) count(node string) (end func()) {
	if r.lentNow == nil {
		r.lentNow = map[string]int{}
	}
	r.lentNow[node]++
	return func() {
		r.mu.Lock()
		r.lentNow[node]--
		r.mu.Unlock()
	}
}

// callServed is the tool call of agent's that ran hl use and so this run: its newest Bash call naming hl use, "" when none is kept.
func (r *Registry) callServed(agent string) string {
	id, err := db.HlUseCall(r.DB, agent)
	if err != nil {
		r.log("nodes: the tool call of %s's heavy run cannot be read: %v", agent, err)
	}
	return id
}
