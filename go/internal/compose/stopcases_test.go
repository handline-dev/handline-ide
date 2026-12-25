package compose

import (
	"encoding/json"
	"fmt"
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/states/statestest"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/hooks"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/agentview"
	"github.com/handline/handline/go/scheduler/lifecycle"
)

// The stop cases: how an agent that is not running reads at each step, on today's code, in the four places a person or the daemon reads it:
// the agent_state row, the needs-you card, the status line and the stored agent_view row. A case the model of one stop record per agent
// changes is skipped with the build that unskips it.

// tickTerminals is the daemon ticking terminal agents, as the cases need.
const tickTerminals = true

// stopSpawn is the launcher a start goes through: ok says whether the next start brings a session up, said why it did not.
type stopSpawn struct {
	ok    bool
	said  string
	calls map[string]int // starts tried, by agent
}

func (s *stopSpawn) WorktreePath(string) string { return "" }
func (s *stopSpawn) Trust(string, string)       {}
func (s *stopSpawn) StartIn(agent, _, _ string) (bool, string, error) {
	s.calls[agent]++
	return s.ok, s.said, nil
}
func (s *stopSpawn) SpawnWith(agent, _ string, _ lifecycle.SpawnOpts) (bool, string, error) {
	s.calls[agent]++
	return s.ok, s.said, nil
}

// repoAgents is the agents port with a repository for every agent, so a start has somewhere to go.
type repoAgents struct{ lifecycle.AgentsPort }

func (repoAgents) RepoOf(string) string { return "/repo" }

// stopRig is a terminal agent, closed, whose starts go through spawn.
type stopRig struct {
	t     *testing.T
	p     *Parts
	agent string
	wt    string
	spawn *stopSpawn
	ft    *fakeTerminals
	tk    *Tick
	view  *agentview.Env
}

func newStopRig(t *testing.T) *stopRig {
	t.Helper()
	p, ft, wt := termTickRig(t)
	bob := teamtest.Key(t, p.home, "bob")
	sp := &stopSpawn{said: "launcher said no", calls: map[string]int{}}
	p.LC.Manager.Spawn = sp
	p.LC.Manager.Agents = repoAgents{p.LC.Manager.Agents}
	if err := db.SetTerminal(p.db, bob, "", wt); err != nil { // a closed agent's pane went with its session
		t.Fatal(err)
	}
	delete(ft.live, "%1")
	if err := db.SetClosed(p.db, bob, ""); err != nil {
		t.Fatal(err)
	}
	tu := tickUsage{p: p, u: p.LC.usage, roster: p.LC.roster}
	tk := p.Tick(cfgOf(p), TickConfig{Terminals: tickTerminals}) // the tick's own wiring: the view the daemon's calls refresh is set here
	return &stopRig{t: t, tk: tk, ft: ft, p: p, agent: bob, wt: wt, spawn: sp, view: p.agentView(cfgOf(p), tickTerminals, tu)}
}

// snap is one step's reading of the agent in the four places.
type snap struct {
	row    *db.AgentState
	need   *agentview.NeedsYou
	status string // the status line's text
	stored map[string]any
}

// look stores a fresh agent_view, as the tick does, and reads the four places.
func (r *stopRig) look() snap {
	r.t.Helper()
	r.view.RefreshOne(r.agent)
	return r.read()
}

// read is the four places as the writers left them, with no refresh of the stored view.
func (r *stopRig) read() snap {
	r.t.Helper()
	s := snap{need: r.p.needsYou()(r.agent)}
	s.row, _ = db.GetAgentState(r.p.db, r.agent)
	var raw string
	if err := r.p.db.QueryRow("SELECT view FROM agent_view WHERE agent = ?", r.agent).Scan(&raw); err == nil {
		s.stored = viewMap(r.t, raw)
		if st, ok := s.stored["status"].(map[string]any); ok {
			s.status, _ = st["text"].(string)
		}
	}
	return s
}

func viewMap(t *testing.T, raw string) map[string]any {
	t.Helper()
	out := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (s snap) String() string {
	return fmt.Sprintf("state %s kind %q tries %d card %q stored card %q status %q", s.row.State, s.row.StopKind.String, s.row.StopTries, s.card(), s.storedCard(), s.status)
}

func (s snap) card() string {
	if s.need == nil {
		return ""
	}
	return s.need.Kind
}

// storedCard is the needs_you kind the stored agent_view row holds.
func (s snap) storedCard() string {
	ny, _ := s.stored["needs_you"].(map[string]any)
	kind, _ := ny["kind"].(string)
	return kind
}

// start is one start for waiting work, as the tick asks for it.
func (r *stopRig) start() string {
	r.t.Helper()
	said, err := r.p.LC.Manager.StartForWork(r.agent)
	if err != nil {
		r.t.Fatal(err)
	}
	return said
}

// up brings a session up in the agent's pane and lets the sweep see it, as a start that worked does.
func (r *stopRig) up() {
	r.t.Helper()
	if err := db.SetTerminal(r.p.db, r.agent, "%1", r.wt); err != nil {
		r.t.Fatal(err)
	}
	r.ft.live["%1"] = true
	writeSession(r.t, r.p, "a1", os.Getpid(), `{"cwd":"`+r.wt+`","sessionId":"s1","status":"idle"}`)
	var actions []string
	r.tk.Tick.Reconcile.Sweep(r.p.db, &actions)
}

// failStarts runs n starts that fail with why, and says the reason the launcher gave.
func (r *stopRig) failStarts(n int, why string) {
	r.t.Helper()
	r.spawn.ok, r.spawn.said = false, why
	for range n {
		r.start()
	}
}

// Case 1: a start fails, then the next start works: no card at any step.
func TestStopCase1AStartFailsThenTheNextSucceeds(t *testing.T) {
	r := newStopRig(t)
	r.failStarts(1, "launcher said no")
	s := r.look()
	if s.row.StopTries != 1 || s.row.State == states.Stalled || s.card() != "" || s.storedCard() != "" {
		t.Fatalf("one failed start is a try, not a card: %v", s)
	}
	r.spawn.ok = true
	r.start()
	r.up()
	s = r.look()
	if s.row.State == states.Stalled || s.card() != "" || s.storedCard() != "" {
		t.Fatalf("a start that worked leaves no card: %v", s)
	}
}

// Case 1, the tries: the model ends the record, its tries too, on the start that worked. Today the streak waits for the turn after it.
func TestStopCase1TheTriesEndWithTheStartThatWorked(t *testing.T) {
	r := newStopRig(t)
	r.failStarts(1, "launcher said no")
	r.spawn.ok = true
	r.start()
	r.up()
	if s := r.look(); s.row.StopTries != 0 {
		t.Fatalf("tries left after the start: %d", s.row.StopTries)
	}
}

// stalled is three failed starts: the card says the start failed, with the launcher's reason beside it.
func (r *stopRig) stalled(why string) {
	r.t.Helper()
	r.failStarts(verdict.MaxTries, why)
	s := r.look()
	if s.row.State != states.Stalled || s.card() != "start_failed" || s.storedCard() != "start_failed" || s.need.Detail != why {
		r.t.Fatalf("three failed starts stall it with a card: %v", s)
	}
	if want := "needs you: Could not start: " + why + "."; s.status != want {
		r.t.Fatalf("status %q, want %q", s.status, want)
	}
}

// byHand is what a person's restart does first: the stall is cleared as agent.unstall clears it.
func (r *stopRig) byHand() {
	r.t.Helper()
	if err := db.RetryNow(r.p.db, r.agent, "cleared by a human"); err != nil {
		r.t.Fatal(err)
	}
}

// Case 2: three failed starts show the card; a restart by hand that starts it takes the card away.
func TestStopCase2ARestartByHandThatStartsEndsTheCard(t *testing.T) {
	r := newStopRig(t)
	r.stalled("launcher said no")
	r.byHand()
	r.spawn.ok = true
	r.start()
	r.up()
	if s := r.look(); s.row.State == states.Stalled || s.card() != "" || s.storedCard() != "" || s.row.StopKind.Valid {
		t.Fatalf("%v", s)
	}
}

// Case 2b: the hand restart fails too: the card stays, with 4 tries and the newest reason. Today the hand restart zeroes the streak, so one
// failure reads as the first and no card shows.
func TestStopCase2bARestartByHandThatFailsKeepsTheCardWithTheNewestReason(t *testing.T) {
	r := newStopRig(t)
	r.stalled("launcher said no")
	r.byHand()
	r.failStarts(1, "launcher said no again")
	s := r.look()
	if s.row.StopTries != verdict.MaxTries+1 || s.card() != "start_failed" || s.need.Detail != "launcher said no again" || s.storedCard() != "start_failed" {
		t.Fatalf("%v", s)
	}
}

// machineRig puts the rig's workspace on machine "box", which is up or down as the test says: the manager and the reconciler read it.
func (r *stopRig) machineRig() *bool {
	r.t.Helper()
	var workspace int64
	if err := r.p.db.QueryRow("SELECT workspace FROM agents WHERE 'a' || id = ?", r.agent).Scan(&workspace); err != nil {
		r.t.Fatal(err)
	}
	if err := team.SetWorkspaceMachine(r.p.db, workspace, "box"); err != nil {
		r.t.Fatal(err)
	}
	up := new(bool)
	r.p.LC.Manager.MachineUp = func(string) bool { return *up }
	r.tk.Tick.Reconcile.(tickReconciler).r.Ports.MachineUp = func(string) bool { return *up }
	return up
}

// Case 3: its machine goes offline mid-start, then comes back. The card names the machine being offline; once it is back the daemon retries
// by itself and the start ends the card. A stop whose machine is still down keeps its backoff.
func TestStopCase3AMachineThatComesBackStartsTheAgentAgain(t *testing.T) {
	r := newStopRig(t)
	up := r.machineRig()
	if _, err := db.AddRequest(r.p.db, db.NewRequest{Requester: "p1", Target: r.agent, Body: "hello", Kind: "ask"}); err != nil {
		t.Fatal(err)
	}
	r.failStarts(verdict.MaxTries, "node 3a4b5c6d7e8f is not linked to this main computer")
	s := r.look()
	if s.card() != "start_failed" || s.need.Text != "Could not start: its machine is offline." || s.storedCard() != "start_failed" {
		t.Fatalf("while it is offline: %v", s)
	}
	tried := r.spawn.calls[r.agent]
	r.tk.Tick.StartWaiting()
	if r.spawn.calls[r.agent] != tried {
		t.Fatalf("a retry came while the machine was still down: %d starts, %d before", r.spawn.calls[r.agent], tried)
	}
	*up = true // the machine is back
	r.spawn.ok = true
	r.tk.Tick.StartWaiting()
	if r.spawn.calls[r.agent] != tried+1 {
		t.Fatalf("no retry came by itself: %d starts, %d before", r.spawn.calls[r.agent], tried)
	}
	r.up()
	if s := r.look(); s.card() != "" || s.storedCard() != "" || s.row.State == states.Stalled {
		t.Fatalf("%v", s)
	}
}

// A machine coming back does not move a stop that did not name it: a start that failed with its machine up keeps its backoff.
func TestAMachineComingBackLeavesAStopThatDidNotNameItAlone(t *testing.T) {
	r := newStopRig(t)
	up := r.machineRig()
	*up = true
	r.failStarts(1, "launcher said no") // one try: backing off, with the machine up
	before := r.look().row
	if !before.StopRetryAt.Valid || before.StopFactsMap()["machine"] != "" {
		t.Fatalf("%v", before)
	}
	r.tk.Tick.Sweep()
	after := r.look().row
	if after.StopRetryAt.Int64 != before.StopRetryAt.Int64 {
		t.Fatalf("the backoff moved: %d -> %d", before.StopRetryAt.Int64, after.StopRetryAt.Int64)
	}
}

// loggedOutRig is a session running on account a1, whose login the daemon found expired: the account's stall file and the agent's stall as
// the tick leaves them when no other account can take it.
func loggedOutRig(t *testing.T) *stopRig {
	t.Helper()
	r := newStopRig(t)
	r.up()
	cred := filepath.Join(teamtest.AccountDir(t, r.p.home, "a1"), ".claude", ".credentials.json")
	if err := os.Chtimes(cred, time.Now().Add(-time.Hour), time.Now().Add(-time.Hour)); err != nil { // the login that expired is an hour old
		t.Fatal(err)
	}
	if _, err := (team.Accounts{Home: r.p.home}).StallAccount("a1", "authentication_failed", "turn failed", time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := statestest.Stalled(r.p.db, r.agent, string(verdict.StuckLogin), "log in, or wake it, in the app's AI accounts page", nil); err != nil {
		t.Fatal(err)
	}
	if s := r.look(); s.row.State != states.Stalled || s.row.StopKind.String != string(verdict.StuckLogin) {
		t.Fatalf("the login is out: %v", s)
	}
	return r
}

// sessionEnds is the agent's session ending: its pane and session file go and the row is closed.
func (r *stopRig) sessionEnds() {
	r.t.Helper()
	if err := db.SetTerminal(r.p.db, r.agent, "", r.wt); err != nil {
		r.t.Fatal(err)
	}
	if err := db.SetClosed(r.p.db, r.agent, ""); err != nil {
		r.t.Fatal(err)
	}
	delete(r.ft.live, "%1")
	if err := os.Remove(filepath.Join(teamtest.AccountDir(r.t, r.p.home, "a1"), ".claude", "sessions", strconv.Itoa(os.Getpid())+".json")); err != nil {
		r.t.Fatal(err)
	}
}

// loggedIn is the account's credential written anew, and one sweep of the reconciler.
func (r *stopRig) loggedIn() {
	r.t.Helper()
	cred := filepath.Join(teamtest.AccountDir(r.t, r.p.home, "a1"), ".claude", ".credentials.json")
	if err := os.Chtimes(cred, time.Now(), time.Now()); err != nil {
		r.t.Fatal(err)
	}
	(team.Accounts{Home: r.p.home}).CredentialChanged("a1") // as the daemon does when a login wrote it
	var acts []string
	r.tk.Tick.Reconcile.Sweep(r.p.db, &acts)
}

// Case 4, a running agent: the login comes back and the stall ends with no message from a person.
func TestStopCase4ALoginThatComesBackLiftsARunningAgent(t *testing.T) {
	r := loggedOutRig(t)
	var acts []string
	r.tk.Tick.Reconcile.Sweep(r.p.db, &acts) // with the login still out, a sweep leaves the stall
	if s := r.look(); s.row.State != states.Stalled {
		t.Fatalf("lifted before the login came back: %v", s)
	}
	r.loggedIn()
	if s := r.look(); s.row.State == states.Stalled || s.card() != "" || s.storedCard() != "" {
		t.Fatalf("%v", s)
	}
}

// Case 4, a closed agent: the sweep lifts a login stall only for a session that is alive, so a closed agent stays stalled after the login.
func TestStopCase4ALoginThatComesBackLiftsAClosedAgentToo(t *testing.T) {
	r := loggedOutRig(t)
	r.sessionEnds() // its session ended while the login was out
	r.loggedIn()
	if s := r.look(); s.row.State == states.Stalled {
		t.Fatalf("%v", s)
	}
}

// Case 5: the daemon restarts while a card is up. The card stays, one retry runs, and only a start ends it. Today the daemon's start clears a
// start stall, so the card goes with nothing fixed.
func TestStopCase5TheDaemonRestartKeepsTheCardAndRetriesOnce(t *testing.T) {
	r := newStopRig(t)
	if _, err := db.AddRequest(r.p.db, db.NewRequest{Requester: "p1", Target: r.agent, Body: "hello", Kind: "ask"}); err != nil {
		t.Fatal(err)
	}
	r.stalled("launcher said no")
	if err := RetryStopsAtStart(r.p.db, t.Logf); err != nil {
		t.Fatal(err)
	}
	if s := r.look(); s.card() != "start_failed" || s.storedCard() != "start_failed" {
		t.Fatalf("the card went with the restart: %v", s)
	}
	tried := r.spawn.calls[r.agent]
	r.tk.Tick.StartWaiting()
	if r.spawn.calls[r.agent] != tried+1 {
		t.Fatalf("one retry after the restart: %d before, %d now", tried, r.spawn.calls[r.agent])
	}
}

// Case 7: two failures in a row after a lift count from one. Today the lift the sweep makes when it sees the session leaves the streak at
// three, so the next single failure raises the card at once.
func TestStopCase7FailuresAfterALiftCountFromOne(t *testing.T) {
	r := newStopRig(t)
	r.stalled("launcher said no")
	r.up() // the session came up after all: the sweep lifts the stall
	if s := r.look(); s.row.State == states.Stalled {
		t.Fatalf("not lifted: %v", s)
	}
	r.sessionEnds() // and it went again
	r.failStarts(1, "launcher said no")
	if s := r.look(); s.row.StopTries != 1 || s.card() != "" || s.storedCard() != "" {
		t.Fatalf("one failure after a lift is the first try: failures %d card %q", s.row.StopTries, s.card())
	}
}

// Case 8: a runner-hosted agent's start failed, then its forwarded SessionStart arrives: no card. The sweep lifts a start stall only for a
// session with a process id of its own, which a runner's session does not give.
func TestStopCase8ARunnerAgentsForwardedSessionStartEndsTheCard(t *testing.T) {
	r := newStopRig(t)
	r.stalled("launcher said no")
	if err := db.SetTerminal(r.p.db, r.agent, "box:%3", r.wt); err != nil {
		t.Fatal(err)
	}
	r.ft.live["box:%3"] = true
	if _, err := r.p.db.Exec("INSERT INTO nodes(id, joined_at, working) VALUES('box', 1, 1)"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.p.db.Exec("INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES(?, 'box', '%3', 1)", r.agent); err != nil {
		t.Fatal(err)
	}
	if err := hooks.Apply(r.p.db, r.p.home, r.agent, "SessionStart", map[string]any{"session_id": "s9"}, "forwarded-1", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	var acts []string
	r.tk.Tick.Reconcile.Sweep(r.p.db, &acts)
	if s := r.look(); s.row.State == states.Stalled || s.card() != "" || s.storedCard() != "" {
		t.Fatalf("%v", s)
	}
}

// Case 9: the healer gives up through the stop record, then the agent runs a turn: the turn ends the card.
func TestStopCase9ATurnAfterTheHealerGaveUpEndsItsCard(t *testing.T) {
	r := newStopRig(t)
	r.up()
	now := time.Now().Unix()
	if _, _, err := db.Stop(r.p.db, r.agent, db.Cause{Kind: verdict.StuckStuck, What: "stuck after restarts", Why: "its turn is hung"}); err != nil {
		t.Fatal(err)
	}
	if s := r.look(); s.card() != "stuck" || s.storedCard() != "stuck" {
		t.Fatalf("the healer's card is up: %v", s)
	}
	if err := hooks.Apply(r.p.db, r.p.home, r.agent, "UserPromptSubmit", map[string]any{}, "turn-1", now); err != nil {
		t.Fatal(err)
	}
	if s := r.look(); s.card() != "" || s.storedCard() != "" || s.row.State == states.Stalled {
		t.Fatalf("%v", s)
	}
}

// Case 10: a dialog or trust stop, a person answers in the terminal: the session is running and the next sweep ends the card.
func TestStopCase10APersonAnsweringTheDialogEndsTheCard(t *testing.T) {
	for kind, facts := range map[verdict.StuckKind]map[string]string{
		verdict.StuckDialog: {"ask": "which theme to use"},
		verdict.StuckTrust:  {"folder": "/repo"},
	} {
		t.Run(string(kind), func(t *testing.T) {
			r := newStopRig(t)
			r.up()
			if err := statestest.Stalled(r.p.db, r.agent, string(kind), "waiting on a person", facts); err != nil {
				t.Fatal(err)
			}
			if s := r.look(); s.card() != string(kind) || s.storedCard() != string(kind) {
				t.Fatalf("the card is up: %v", s)
			}
			var acts []string
			r.tk.Tick.Reconcile.Sweep(r.p.db, &acts) // the session runs and its screen shows no dialog (the fake terminal shows a shell prompt)
			if s := r.look(); s.row.State == states.Stalled || s.card() != "" || s.storedCard() != "" {
				t.Fatalf("%v %v", s, acts)
			}
		})
	}
}

// Case 11: right after a stop is raised or ended, the stored agent_view already says so, without waiting for a tick.
func TestStopCase11TheStoredViewFollowsEachStopAtOnce(t *testing.T) {
	r := newStopRig(t)
	r.look() // the view the app holds before the stop
	r.failStarts(verdict.MaxTries, "launcher said no")
	if s := r.read(); s.storedCard() != "start_failed" {
		t.Fatalf("the stop is not in the stored view yet: %v", s)
	}
	r.up() // a session came up: the sweep ends the stall
	if s := r.read(); s.storedCard() != "" || s.stored["state"] == "stalled" {
		t.Fatalf("the end is not in the stored view yet: %v", s)
	}
}

// Case 6, part of the workspace-move scenario matrix: a workspace moves to another machine while a stop is up. An agent's machine is its
// workspace's, so the stop stays the one record on the master's agent_state: the move's own steps (letting each agent go, flipping the
// workspace's machine, dropping the old conversation) leave it as it was and write no copy of it.
func TestStopCase6AMoveKeepsTheMastersStopRecordAndWritesNoCopy(t *testing.T) {
	r := newStopRig(t)
	r.stalled("launcher said no")
	before := r.look()
	var workspace int64
	if err := r.p.db.QueryRow("SELECT workspace FROM agents WHERE 'a' || id = ?", r.agent).Scan(&workspace); err != nil {
		t.Fatal(err)
	}
	if ok, said, err := r.p.LC.Manager.LetGo(r.agent); err != nil || !ok {
		t.Fatalf("let go: %v %q %v", ok, said, err)
	}
	if err := team.SetWorkspaceMachine(r.p.db, workspace, "box"); err != nil {
		t.Fatal(err)
	}
	if err := r.p.LC.Manager.ForgetConversation(r.agent); err != nil {
		t.Fatal(err)
	}
	after := r.look()
	if after.String() != before.String() || after.need == nil || after.need.Detail != before.need.Detail || after.status != before.status {
		t.Fatalf("the move touched the stop:\nbefore %v\nafter  %v", before, after)
	}
	var rows, onNode int
	if err := r.p.db.QueryRow("SELECT COUNT(*), COALESCE(SUM(COALESCE(node, '') != ''), 0) FROM agent_state WHERE agent = ?", r.agent).Scan(&rows, &onNode); err != nil {
		t.Fatal(err)
	}
	if rows != 1 || onNode != 0 {
		t.Fatalf("one record, naming no machine: %d rows, %d naming one", rows, onNode)
	}
}
