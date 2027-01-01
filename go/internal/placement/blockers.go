package placement

import (
	"cmp"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	teams "github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/status"
)

// Blocker is one reason agents cannot start on a machine, beyond its switch and its link, which its row says itself: Kind is what the app
// pairs with its fix, Text the reason in words and Detail what more is known of it.
type Blocker struct {
	Kind   string `json:"kind"`
	Text   string `json:"text"`
	Detail string `json:"detail,omitempty"`
	// Vendor is the vendor whose login or CLI is missing, on a login or a cli only.
	Vendor string `json:"vendor,omitempty"`
	// Account is the account Detail is about, on an account only.
	Account string `json:"account,omitempty"`
	// Cause is what keeps the agents off Account (team.AccountOff), and Workspace the key of the one whose rule does, on an account only.
	Cause     string `json:"cause,omitempty"`
	Workspace string `json:"workspace,omitempty"`
	// Agents is each agent whose workspace is on the machine that it stops, by key; one with a session open is not stopped.
	Agents []string `json:"agents"`
	// All is that no agent of the team could start there if it were On: only then is turning it On of no use.
	All          bool           `json:"all"`
	CanUpdate    *bool          `json:"can_update,omitempty"`
	UpdateAction map[string]any `json:"update_action,omitempty"`
}

// The kinds of Blocker besides nodes' own.
const (
	BlockCLI    = "cli"
	BlockOldCLI = "cli_old" // an account's model list lacks the agent's model, and a newer CLI on another machine has it
	BlockLoad   = "load"    // busy (its CPU limit or memory pressure), which passes by itself
	BlockMoving = "moving"  // the agents' workspace is moving, which ends by itself
	BlockCopy   = "copy"    // commits made there the main computer does not hold yet: no start is stopped, the work is only there
)

// Blockers is what stops the agents of team, by key, on node: the answer each one's start gets (unfit, full, Hold), read as if the machine
// were On and linked. A runner not heard from yet, or one no workspace is on, where no agent starts, has only the row of its work not
// copied yet: a task of a workspace on the main computer may have run there.
func (p *Placer) Blockers(node string, team []string) []Blocker {
	b, _, heard := p.Reg.Heard(node)
	rows := &blockers{list: []Blocker{}}
	if why := p.uncopied(node); why != "" {
		rows.list = append(rows.list, Blocker{Kind: BlockCopy, Text: "Commits only on " + p.name(node), Detail: why, Agents: []string{}})
	}
	if node != p.Reg.Self && (!heard || b.Version == "" || !p.holdsWorkspace(node)) {
		return rows.list
	}
	open := p.withSession()
	var held map[string]bool // by agent, whose start the busy machine holds now
	p.mu.Lock()
	full := ""
	if p.Reg.State(node).Up {
		full = p.full(node)
	}
	p.mu.Unlock()
	if full != "" {
		held = p.loadHeld()
	}
	olds := map[[2]string]string{} // by vendor and model, what tooOld said, asked once for each
	lacking := func(n need) nodes.Why {
		why := p.lacking(node, n, b, heard)
		if why.Cause == teams.OffNoModel {
			key := [2]string{n.cli, why.Model}
			old, asked := olds[key]
			if !asked {
				old = p.tooOld(node, n.cli, why.Model, b)
				olds[key] = old
			}
			why.Old = old
			if old != "" {
				why.Vendor = n.cli
			}
		}
		return why
	}
	var needs []need
	whys := map[string]nodes.Why{} // of the agents read so far, by key
	if full != "" {
		// The limit passes by itself and holds only a start that was asked: the row is there while it holds new sessions, naming none
		// when every agent has its session.
		rows.row(nodes.Why{Kind: BlockLoad, Text: full})
	}
	for _, a := range team {
		n, err := p.needOf(a)
		if err != nil {
			p.log("placement: %s: %v - it is left out of what stops %s", a, err, node)
			continue
		}
		if n.wait.HoldsAll() { // no device takes its task: none is what stops it
			continue
		}
		needs = append(needs, n)
		if n.machine != node || open[n.agent] {
			continue
		}
		p.mu.Lock()
		moving := p.holds[n.workspace]
		p.mu.Unlock()
		why := lacking(n)
		whys[n.agent] = why
		switch {
		case why.Text != "":
			rows.add(why, n.agent)
		case moving != "" && n.workspace != "":
			rows.add(nodes.Why{Kind: BlockMoving, Text: moving}, n.agent)
		case full != "":
			// An idle agent is on the row only once its start is held, the set the status bar counts.
			row := rows.row(nodes.Why{Kind: BlockLoad, Text: full})
			if held[n.agent] {
				row.Agents = append(row.Agents, n.agent)
			}
		}
	}
	p.markAll(rows, node, needs, whys, lacking)
	for i := range rows.list {
		blocker := &rows.list[i]
		if blocker.Kind != BlockOldCLI {
			continue
		}
		if can, ok := b.Has.CLIUpdates[blocker.Vendor]; ok {
			blocker.CanUpdate = &can
		}
		if action, found, err := actions.Last(p.DB, actions.KindCLIUpdate, node+":"+blocker.Vendor); err != nil {
			p.log("placement: update action for %s on %s could not be read: %v", blocker.Vendor, node, err)
		} else if found {
			blocker.UpdateAction = action.Listed()
		}
	}
	slices.SortStableFunc(rows.list, func(a, b Blocker) int { return cmp.Compare(a.order(), b.order()) })
	return rows.list
}

// copiedWhen is when the commits a machine holds are copied, by what keeps them from it now (nodes.Registry.PullWait).
var copiedWhen = map[string]string{
	nodes.PullOffline:   "Copied when it is back online",
	nodes.PullRelay:     "Copied once it connects directly",
	runner.MarkCellular: "Copied when it is off cellular data",
	runner.MarkLowData:  "Copied when it is off Low Data Mode",
}

// uncopied is when commits node reported are copied to the main computer, "" when none wait or they can be pulled now.
func (p *Placer) uncopied(node string) string {
	when := copiedWhen[p.Reg.PullWait(node)]
	if node == p.Reg.Self || when == "" {
		return ""
	}
	pending, err := workrefs.Pending(p.DB)
	if err != nil {
		p.log("placement: the commits not copied yet could not be read: %v", err)
		return ""
	}
	for _, w := range pending {
		if w.ReportedNode == node {
			return when
		}
	}
	return ""
}

// loadHeld is the agents whose start a busy machine holds now, by key: those whose served status says so, which the status bar counts.
func (p *Placer) loadHeld() map[string]bool {
	out := map[string]bool{}
	statuses, err := teams.AgentStatuses(p.DB)
	if err != nil {
		p.log("placement: which agents a busy machine holds could not be read: %v", err)
	}
	for agent, st := range statuses {
		if st.Reason == status.Load || st.Reason == status.DevicesBusy {
			out[agent] = true
		}
	}
	return out
}

// holdsWorkspace is whether a workspace is on node, a member; one whose workspaces cannot be read counts as holding one.
func (p *Placer) holdsWorkspace(node string) bool {
	n, err := teams.WorkspacesOn(p.DB, node)
	if err != nil {
		p.log("placement: the workspaces on %s could not be read: %v", node, err)
		return true
	}
	return n > 0
}

// markAll marks one row when none of needs could start on node: of the rows that stop an agent there now, the one whose reason holds the
// most of the team, else the same of the agents whose workspace is there, else of them all, which is then added. whys is what was read already, by agent, and lacking
// reads the rest.
func (p *Placer) markAll(rows *blockers, node string, needs []need, whys map[string]nodes.Why, lacking func(need) nodes.Why) {
	counts := map[nodes.Why]int{}
	var all, here, stopped []nodes.Why
	for _, n := range needs {
		why, read := whys[n.agent]
		if !read {
			why = lacking(n)
		}
		if why.Text == "" {
			return
		}
		counts[why]++
		all = append(all, why)
		if n.machine == node {
			here = append(here, why)
		}
		if read {
			stopped = append(stopped, why)
		}
	}
	switch {
	case len(stopped) > 0:
		all = stopped
	case len(here) > 0:
		all = here
	}
	if len(all) == 0 {
		return
	}
	rows.row(slices.MaxFunc(all, func(a, b nodes.Why) int { return cmp.Compare(counts[a], counts[b]) })).All = true
}

// order sorts what stops every agent first, then what a person must fix, then what passes by itself.
func (b Blocker) order() int {
	switch {
	case b.All:
		return 0
	case b.Kind == BlockLoad || b.Kind == BlockMoving || b.Kind == BlockCopy:
		return 2
	}
	return 1
}

// blockers is the rows made so far, one for each reason.
type blockers struct{ list []Blocker }

func (r *blockers) add(why nodes.Why, agent string) {
	b := r.row(why)
	b.Agents = append(b.Agents, agent)
}

// row is why's row, made when there is none.
func (r *blockers) row(why nodes.Why) *Blocker {
	b := Blocker{Kind: why.Kind, Text: why.Text, Vendor: why.Vendor, Agents: []string{}}
	switch why.Kind {
	case BlockCLI, BlockMoving: // they begin with a name, which stays as it is typed
	case nodes.WhyVersion:
		b.Text, b.Detail = "Other version", sentence(why.Text)
	case nodes.WhyAccount:
		b.Text, b.Detail = "None of their accounts can start here", sentence(why.Detail)
		b.Account, b.Cause, b.Workspace = why.Account, why.Cause, why.Workspace
		if why.Old != "" {
			b.Kind, b.Text, b.Detail, b.Vendor = BlockOldCLI, why.Old, "Cannot run "+why.Model, why.Vendor
		}
	default:
		b.Text = sentence(why.Text)
	}
	for i := range r.list {
		if o := &r.list[i]; o.Kind == b.Kind && o.Text == b.Text && o.Detail == b.Detail && o.Account == b.Account && o.Cause == b.Cause && o.Workspace == b.Workspace {
			return o
		}
	}
	r.list = append(r.list, b)
	return &r.list[len(r.list)-1]
}

// sentence is why said of no machine by name: "it is at its CPU limit" is "At its CPU limit".
func sentence(why string) string {
	for _, lead := range []string{"it is ", "it "} {
		if rest, ok := strings.CutPrefix(why, lead); ok {
			why = rest
			break
		}
	}
	if why == "" {
		return why
	}
	return strings.ToUpper(why[:1]) + why[1:]
}

// withSession is the agents with a session open, by key.
func (p *Placer) withSession() map[string]bool {
	out := map[string]bool{}
	open, err := db.OpenSessions(p.DB)
	if err != nil {
		p.log("placement: which agents have a session could not be read: %v", err)
	}
	for _, s := range open {
		out[s.Agent] = true
	}
	return out
}
