package placement

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/status"
	"github.com/handline/handline/go/kit/storetest"
)

// mixed is bob of shop, and codie of plans, a Codex agent; bob's account is the Claude one, codie's the Codex one, each starting where a
// login of its vendor is not refused.
func mixed(t *testing.T, p *Placer) []string {
	t.Helper()
	storetest.Exec(t, p.DB, "INSERT INTO workspaces(id, name, folder, created_at, machine) VALUES(2, 'plans', '/plans', 1, 'm0')")
	storetest.Exec(t, p.DB, "INSERT INTO agents(id, workspace, name, owner, created_at, vendor) VALUES(2, 2, 'codie', 'p1', 1, 'codex')")
	p.Reg.StartsOn = func(agent, node string) (bool, team.AccountOff) {
		if node == "" {
			return true, team.AccountOff{}
		}
		want := map[string]string{"a1": "", "a2": "codex"}[agent]
		b, _, _ := p.Reg.Heard(node)
		for _, a := range b.Accounts {
			if a.Vendor == want && !a.LoginFailed {
				return true, team.AccountOff{}
			}
		}
		return false, team.AccountOff{}
	}
	return []string{"a1", "a2"}
}

// beat is r1's heartbeat with the CLIs and the logins given.
func beat(p *Placer, clis []string, accounts ...runner.BeatAccount) {
	p.Reg.Hear("r1", runner.Beat{Version: "v1", Has: runner.Has{CLIs: clis}, Accounts: accounts}, p.Reg.Now())
}

func blocks(t *testing.T, what string, got []Blocker, want ...Blocker) {
	t.Helper()
	if want == nil {
		want = []Blocker{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s:\n got %+v\nwant %+v", what, got, want)
	}
}

var (
	both    = []string{"claude", "codex"}
	claude  = runner.BeatAccount{Name: "k1", Email: "a@x", Dir: "accounts/k1"}
	refused = runner.BeatAccount{Name: "k1", Email: "a@x", Dir: "accounts/k1", LoginFailed: true}
	codex   = runner.BeatAccount{Name: "c1", Vendor: "codex", Dir: "accounts/c1"}
)

// A machine is stopped by what stops the agents whose workspace is there, and by what stops every agent of the team when none could
// start there; a machine no workspace is on is stopped by nothing, as no agent starts there.
func TestBlockersAreWhatStopsEachAgentsStart(t *testing.T) {
	p, _, _ := rig(t)
	all := mixed(t, p)
	beat(p, both)
	blocks(t, "no login at all, no workspace there", p.Blockers("r1", all))
	beat(p, nil, claude, codex)
	blocks(t, "no CLI at all, no workspace there", p.Blockers("r1", all))
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = NULL")
	p.Reg.Hear("m0", runner.Beat{Version: "v1", Has: runner.Has{CLIs: []string{"codex"}}}, p.Reg.Now())
	if got := p.Blockers("m0", all); len(got) == 0 {
		t.Fatal("the master, its workspaces naming no machine, lost its blockers")
	}
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'm0'")

	storetest.Exec(t, p.DB, "INSERT INTO workspaces(id, name, folder, created_at, machine) VALUES(3, 'empty', '/empty', 1, 'r1')")
	beat(p, both)
	blocks(t, "no login at all, a workspace with no agent there", p.Blockers("r1", all),
		Blocker{Kind: nodes.WhyLogin, Text: "No Claude login", Vendor: "claude", Agents: []string{}, All: true})
	beat(p, nil, claude, codex)
	blocks(t, "no CLI at all, a workspace with no agent there", p.Blockers("r1", all),
		Blocker{Kind: BlockCLI, Text: "claude not installed", Vendor: "claude", Agents: []string{}, All: true})
	beat(p, both, codex)
	blocks(t, "a Codex login alone, none of its agents' workspaces there", p.Blockers("r1", all))
	beat(p, []string{"claude"}, claude)
	blocks(t, "no codex, the Codex agent elsewhere", p.Blockers("r1", all))

	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r1' WHERE id = 2")
	beat(p, both, codex)
	blocks(t, "a Codex login alone, the Codex agent there", p.Blockers("r1", all))
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r1'")
	beat(p, both, refused, codex)
	refusedRow := Blocker{Kind: nodes.WhyLogin, Text: "Claude login refused", Vendor: "claude", Agents: []string{"a1"}}
	blocks(t, "the Claude login refused", p.Blockers("r1", all), refusedRow)
	storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, terminal) VALUES('a1', 'IDLE', 1, 'r1:%1')")
	blocks(t, "with a session open the agent is not stopped", p.Blockers("r1", all))
}

// Another version stops every agent and says which; commits not copied stop no start. Neither an account an agent may not use nor the CPU limit
// reads as a login to make.
func TestBlockersSayVersionAccountLoadMove(t *testing.T) {
	p, here, _ := rig(t)
	all := mixed(t, p)
	if got := p.Blockers("r9", all); len(got) != 0 {
		t.Fatalf("a machine never heard: %v", got)
	}
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r1' WHERE id = 1")
	p.Reg.Hear("r1", runner.Beat{Version: "v0"}, time.Now())
	blocks(t, "another version", p.Blockers("r1", all),
		Blocker{Kind: nodes.WhyVersion, Text: "Other version", Detail: "Runs Handline v0, too old for this main computer: update it to take work", Agents: []string{"a1"}, All: true})

	beat(p, both, claude, codex)
	stops := map[string]team.AccountOff{"a1": {Cause: team.OffPaused, Why: "Paused: Work", Account: "k1"}}
	p.Reg.StartsOn = func(agent, _ string) (bool, team.AccountOff) {
		off, stopped := stops[agent]
		return !stopped, off
	}
	none := "None of their accounts can start here"
	paused := Blocker{Kind: nodes.WhyAccount, Text: none, Detail: "Paused: Work", Account: "k1", Cause: "paused", Agents: []string{"a1"}}
	blocks(t, "logged in, but on no account of the agent's", p.Blockers("r1", all), paused)
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r1'")
	stops["a2"] = team.AccountOff{Cause: team.OffPinnedPaused, Why: "it is pinned to Own, which is paused", Account: "c1"}
	paused.All = true
	blocks(t, "a row for each account", p.Blockers("r1", all), paused,
		Blocker{Kind: nodes.WhyAccount, Text: none, Detail: "Pinned to Own, which is paused", Account: "c1", Cause: "pinned_paused", Agents: []string{"a2"}})
	stops["a2"] = stops["a1"]
	paused.Agents = []string{"a1", "a2"}
	blocks(t, "one row for one account", p.Blockers("r1", all), paused)
	stops["a1"] = team.AccountOff{Cause: team.OffRule, Why: "Not in the workspace's accounts rule: Work", Account: "k1"}
	stops["a2"] = stops["a1"]
	ruled := func(ws, agent string) Blocker {
		return Blocker{Kind: nodes.WhyAccount, Text: none, Detail: stops["a1"].Why, Account: "k1", Cause: "rule", Workspace: ws, Agents: []string{agent}}
	}
	first := ruled("w1", "a1")
	first.All = true
	blocks(t, "a row for each workspace whose rule it is", p.Blockers("r1", all), first, ruled("w2", "a2"))

	p.Reg.StartsOn = nil
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'm0'")
	limit(t, p, "m0", 50)
	here.CPU = 60
	working(t, p, "m0")
	p.Hold("w2", "plans is moving to MacBook Air")
	storetest.Exec(t, p.DB, "UPDATE agents SET vendor = 'claude'")
	blocks(t, "at its CPU limit, no start held: the row says new sessions wait and lists none", p.Blockers("m0", all),
		Blocker{Kind: BlockLoad, Text: "At its CPU limit", Agents: []string{}},
		Blocker{Kind: BlockMoving, Text: "plans is moving to MacBook Air", Agents: []string{"a2"}})
	heldView, _ := json.Marshal(map[string]any{"status": map[string]string{"reason": status.Load, "text": "Waiting: m0 is at its CPU limit. It starts by itself when it calms down."}})
	storetest.Exec(t, p.DB, "INSERT INTO agent_view(agent, view, updated) VALUES('a1', ?, 1)", string(heldView))
	storetest.Exec(t, p.DB, "INSERT INTO agent_view(agent, view, updated) VALUES('a3', '{\"status\":{\"reason\":\"idle\",\"text\":\"\"}}', 1)")
	blocks(t, "the one start the limit holds is listed", p.Blockers("m0", all),
		Blocker{Kind: BlockLoad, Text: "At its CPU limit", Agents: []string{"a1"}},
		Blocker{Kind: BlockMoving, Text: "plans is moving to MacBook Air", Agents: []string{"a2"}})
	storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, terminal) VALUES('a1', 'IDLE', 1, '%1'), ('a2', 'IDLE', 1, '%2') ON CONFLICT(agent) DO UPDATE SET terminal = excluded.terminal")
	blocks(t, "every agent has its session: the limit still holds new ones", p.Blockers("m0", all),
		Blocker{Kind: BlockLoad, Text: "At its CPU limit", Agents: []string{}})
}

// With no agent able to start, the row said to stop them all is of an agent whose workspace is there, not of one elsewhere.
func TestTheRowThatStopsEveryAgentIsOfTheAgentsThere(t *testing.T) {
	p, _, _ := rig(t)
	all := mixed(t, p)
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r1' WHERE id = 2")
	beat(p, both, refused)
	blocks(t, "no Codex login for the agent there", p.Blockers("r1", all),
		Blocker{Kind: nodes.WhyLogin, Text: "No Codex login", Vendor: "codex", Agents: []string{"a2"}, All: true})
}

// An agent with a session open is not stopped, so its reason, though more of the team have it, is not the row said to stop them all while
// another agent is stopped there.
func TestTheRowThatStopsEveryAgentStopsOneNow(t *testing.T) {
	p, _, _ := rig(t)
	all := append(mixed(t, p), "a3")
	storetest.Exec(t, p.DB, "INSERT INTO agents(id, workspace, name, owner, created_at, vendor) VALUES(3, 2, 'cora', 'p1', 1, 'codex')")
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r1'")
	storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, terminal) VALUES('a2', 'IDLE', 1, 'r1:%1'), ('a3', 'IDLE', 1, 'r1:%2')")
	beat(p, both)
	blocks(t, "no login at all, the Codex agents running", p.Blockers("r1", all),
		Blocker{Kind: nodes.WhyLogin, Text: "No Claude login", Vendor: "claude", Agents: []string{"a1"}, All: true})
}

// Work a machine reported that the main computer does not hold, on a machine it cannot be pulled from, is one row that stops no start;
// none once it is copied, including for a workspace whose repository lives on another machine.
func TestBlockersSayCommitsNotCopiedYet(t *testing.T) {
	p, _, _ := rig(t)
	storetest.Exec(t, p.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(7, 't', 'a1', 'a1', 0)")
	storetest.Exec(t, p.DB, "INSERT INTO task_refs(task, claim, ref, reported_sha, reported_node, reported_agent) SELECT id, claim, 'refs/handline/work/7', 'abc', 'r1', 'a1' FROM tasks WHERE id = 7")
	// no workspace is on r1 and it was not heard since the start: the row is there all the same
	blocks(t, "not copied", p.Blockers("r1", nil), Blocker{Kind: BlockCopy, Text: "Commits only on " + p.name("r1"), Detail: "Copied when it is back online", Agents: []string{}})
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r1' WHERE id = 1")
	if got := p.uncopied("r1"); got != "Copied when it is back online" {
		t.Fatalf("a workspace kept there still has a copy to wait for: %q", got)
	}
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = '' WHERE id = 1")
	storetest.Exec(t, p.DB, "UPDATE task_refs SET sha = 'abc', folder = '/shop'")
	if got := p.uncopied("r1"); got != "" {
		t.Fatalf("copied: %q", got)
	}
}

// An account whose model list lacks the agent's model, on a machine whose CLI is older than one another machine offers the model with, says
// to update it; with no newer CLI that has the model, it says what it said before.
func TestBlockersSayAToolTooOldWhenANewerOneHasTheModel(t *testing.T) {
	p, _, _ := rig(t)
	all := mixed(t, p)
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r1' WHERE id = 1")
	p.Reg.StartsOn = func(string, string) (bool, team.AccountOff) {
		return false, team.AccountOff{Cause: team.OffNoModel, Why: "gpt-6 is not available there: Work", Account: "k1", Model: "gpt-6"}
	}
	hear := func(node, version string, models ...string) {
		a := claude
		a.Models = models
		b := runner.Beat{Version: "v1", Has: runner.Has{CLIs: both, CLIVersions: map[string]string{"claude": version}}, Accounts: []runner.BeatAccount{a}}
		if node == p.Reg.Self {
			p.Reg.Own = func() runner.Beat { return b }
			return
		}
		p.Reg.Hear(node, b, p.Reg.Now())
	}
	hear("r1", "2.1.0", "sonnet")
	account := Blocker{Kind: nodes.WhyAccount, Text: "None of their accounts can start here", Detail: "Gpt-6 is not available there: Work", Account: "k1", Cause: "no_model", Agents: []string{"a1"}, All: true}
	blocks(t, "no other machine", p.Blockers("r1", all)[:1], account)
	hear("m0", "2.2.0", "sonnet")
	blocks(t, "a newer CLI without the model", p.Blockers("r1", all)[:1], account)
	hear("m0", "2.0.0", "gpt-6")
	blocks(t, "a CLI with the model but not newer", p.Blockers("r1", all)[:1], account)
	hear("m0", "2.2.0", "gpt-6")
	blocks(t, "a newer CLI with the model", p.Blockers("r1", all)[:1],
		Blocker{Kind: BlockOldCLI, Text: "Claude 2.1.0 is too old", Detail: "Cannot run gpt-6", Vendor: "claude", Account: "k1", Cause: "no_model", Agents: []string{"a1"}, All: true})
	if got, want := lacks(t, p, "a1"), "MacBook Air: Claude 2.1.0 is too old for gpt-6"; got != want {
		t.Fatalf("the agent's own status: %q, want %q", got, want)
	}
	old, _, _ := p.Reg.Heard("r1")
	old.Has.CLIUpdates = map[string]bool{"claude": false}
	p.Reg.Hear("r1", old, p.Reg.Now())
	action, _, err := actions.Begin(p.DB, actions.KindCLIUpdate, "r1:claude", "update", "waiting", nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	if err := actions.Count(p.DB, action.ID, 0, 2); err != nil {
		t.Fatal(err)
	}
	blocker := p.Blockers("r1", all)[0]
	if blocker.CanUpdate == nil || *blocker.CanUpdate || blocker.UpdateAction["stage"] != "waiting" {
		t.Fatalf("blocker %+v", blocker)
	}
	why := p.OldTool("a1")
	if !why.OldTool || why.Device != "r1" || why.Vendor != "claude" || why.CanUpdate == nil || *why.CanUpdate {
		t.Fatalf("hold %+v", why)
	}
	old.Has.CLIUpdates["claude"] = true
	p.Reg.Hear("r1", old, p.Reg.Now())
	blocker = p.Blockers("r1", all)[0]
	if blocker.CanUpdate == nil || !*blocker.CanUpdate {
		t.Fatalf("updateable blocker %+v", blocker)
	}
}

func TestOldToolHoldAccountsForAnAlternativeBeingUpdated(t *testing.T) {
	p, _, _ := rig(t)
	p.Copies = copied{}
	storetest.Exec(t, p.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', 'a1', 'p1', 1, 'r1')")
	storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 1)")
	p.Reg.ShareOf = func(string) (nodes.Share, error) { return nodes.Share{Mode: config.ShareOff, Person: "p1"}, nil }
	p.Reg.StartsOn = func(_, node string) (bool, team.AccountOff) {
		if node == "" {
			return true, team.AccountOff{}
		}
		return false, team.AccountOff{Cause: team.OffNoModel, Why: "model unavailable", Account: "k1", Model: "gpt-6"}
	}
	model := claude
	model.Models = []string{"gpt-6"}
	p.Reg.Own = func() runner.Beat {
		return runner.Beat{Version: "v1", Has: runner.Has{CLIs: both, CLIVersions: map[string]string{"claude": "2.2.0"}}, Accounts: []runner.BeatAccount{model}}
	}
	p.Reg.Hear("r1", runner.Beat{Version: "v1", Has: runner.Has{CLIs: both, CLIVersions: map[string]string{"claude": "2.1.0"}}, Accounts: []runner.BeatAccount{claude}}, p.Reg.Now())
	if got := p.OldTool("bob"); got.OldTool {
		t.Fatalf("an available alternative was ignored: %+v", got)
	}
	release := p.HoldVendor("m0", "claude", "updating")
	defer release()
	if got := p.OldTool("bob"); !got.OldTool || got.Device != "r1" {
		t.Fatalf("an updating alternative was counted as available: %+v", got)
	}
	p.Copies = nil
	if got := p.OldTool("bob"); got.OldTool {
		t.Fatalf("a machine without the workspace was offered as a tool fix: %+v", got)
	}
}
