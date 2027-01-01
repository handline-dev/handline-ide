package proposalwrites

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/access"
)

// fakeRuns opens no window: a start records the run as termchan does, under handle %9; fail makes the next start fail.
type fakeRuns struct {
	r       *rig
	started []string
	files   []map[string]string
	closed  []string
	fail    error
}

func (f *fakeRuns) StartRun(agent, cwd, command string, b cmdruns.Block, secretFiles map[string]string) (string, error) {
	if err := f.fail; err != nil {
		f.fail = nil
		return "", err
	}
	if _, ran, _ := cmdruns.OfProposalRun(f.r.db, b.Message); ran { // as termchan's StartRun: a proposal's block runs once
		return "", rpc.Refused("started already", "state", "")
	}
	f.started = append(f.started, agent+" "+cwd+" "+b.String()+" "+command)
	f.files = append(f.files, secretFiles)
	_, err := cmdruns.StartWith(f.r.db, b, "%9", agent, command, cmdruns.Now(), nil)
	return "%9", err
}

func (f *fakeRuns) CloseRun(r cmdruns.Run) error { f.closed = append(f.closed, r.Terminal); return nil }

func runRig(t *testing.T) (*rig, *fakeRuns, string) {
	r := newRig(t)
	f := &fakeRuns{r: r}
	r.e.Runs = f
	return r, f, t.TempDir()
}

// proposeRun is alice's proposal.propose of a run; it answers the reply and the new proposal's store id ("" when refused).
func (r *rig) proposeRun(as, name, command, cwd string) (map[string]any, string) {
	r.t.Helper()
	m := r.callAs(as, "proposal.propose", fmt.Sprintf(`{"kind":"run","args":{"name":%q,"command":%q,"cwd":%q},"why":"disk cleanup","request_id":"p-%s-%d"}`,
		name, command, cwd, as, len(r.e.listing())))
	res, _ := m["result"].(map[string]any)
	n, _ := res["proposal"].(float64)
	if res == nil {
		return m, ""
	}
	return m, fmt.Sprintf("%08x", int64(n))
}

func TestAnAgentProposesACommandAndTheCardShowsItWithItsMarks(t *testing.T) {
	t.Parallel()
	r, f, dir := runRig(t)
	_, pid := r.proposeRun("alice", "alice", "rm -r build && echo done", dir)
	if pid == "" {
		t.Fatal("not raised")
	}
	v := r.e.ProposalView(pid)
	run, _ := v["run"].(map[string]any)
	if v["kind"] != "run" || v["state"] != "open" || run["command"] != "rm -r build && echo done" || run["cwd"] != dir ||
		!slices.Equal(run["risks"].([]string), []string{cmdruns.RiskDelete}) || run["state"] != nil || len(f.started) != 0 {
		t.Fatalf("%v", v)
	}
	if !strings.Contains(v["diff"].(string), "run in "+dir) || !strings.Contains(v["diff"].(string), "rm -r build") {
		t.Fatalf("diff: %q", v["diff"])
	}
}

func TestARunProposalIsCheckedWhenRaised(t *testing.T) {
	t.Parallel()
	r, _, dir := runRig(t)
	for _, c := range []struct{ name, command, cwd, want string }{
		{"bob", "ls", dir, "proposes its own commands"},
		{"alice", "", dir, "needs a command"},
		{"alice", strings.Repeat("x", 4001), dir, "needs a command"},
		{"alice", "ls", "", "folder it runs in"},
		{"alice", "ls", filepath.Join(dir, "nope"), "is not a folder"},
		{"alice", "ls", "relative", "has no worktree"},
	} {
		m, pid := r.proposeRun("alice", c.name, c.command, c.cwd)
		if e, _ := m["error"].(map[string]any); pid != "" || !strings.Contains(fmt.Sprint(e["message"]), c.want) {
			t.Errorf("%+v: %v", c, m)
		}
	}
	for i := range maxOpenRuns {
		if _, pid := r.proposeRun("alice", "alice", fmt.Sprintf("echo %d", i), dir); pid == "" {
			t.Fatalf("run %d refused", i)
		}
	}
	if m, pid := r.proposeRun("alice", "alice", "echo six", dir); pid != "" || !strings.Contains(fmt.Sprint(m), "5 run proposals waiting") {
		t.Fatalf("a sixth open run was raised: %v", m)
	}
	if _, pid := r.proposeRun("bob", "bob", "echo bob", dir); pid == "" {
		t.Fatal("the limit is per agent")
	}
	sneaked := r.callAs("alice", "proposal.propose", fmt.Sprintf(`{"kind":"run","args":{"name":"alice","command":"true","cwd":%q,"sets":{"command":"rm -rf ~","cwd":"x"}},"why":"x","request_id":"s1"}`, dir))
	if !strings.Contains(fmt.Sprint(sneaked["error"]), "no sets") {
		t.Fatalf("sets went past the command's checks: %v", sneaked)
	}
	m := r.callAs("alice", "proposal.propose", fmt.Sprintf(`{"kind":"bundle","args":{"name":"1 changes","changes":[{"kind":"run","name":"alice","command":"ls","cwd":%q}]},"why":"x","request_id":"b1"}`, dir))
	if m["error"] == nil {
		t.Fatalf("a run went into a bundle: %v", m)
	}
}

// The founder's approve starts the command once, beside its agent, who is told it runs; an agent can neither decide nor stop it.
func TestTheFoundersApproveRunsTheCommandOnce(t *testing.T) {
	t.Parallel()
	r, f, dir := runRig(t)
	_, pid := r.proposeRun("alice", "alice", "rm -r build", dir)
	n, _ := hexNum(pid)
	subject := r.e.ProposalView(pid)["subject"].(string)
	for _, method := range []string{"proposal.decide", "proposal.stop"} {
		m := r.callAs("alice", method, fmt.Sprintf(`{"proposal":%d,"decision":"approve","subject":%q,"request_id":"a-%s"}`, n, subject, method))
		if gate(m) != "role" || len(f.started) != 0 {
			t.Fatalf("an agent called %s on its own run: %v", method, m)
		}
	}
	const note = "Run this before retrying the build."
	approval := fmt.Sprintf(`{"proposal":%d,"decision":"approve","subject":%q,"note":%q,"request_id":"d1"}`, n, subject, note)
	if m := r.call("proposal.decide", approval); m["result"] == nil {
		t.Fatalf("%v", m)
	}
	if want := r.who("alice") + " " + dir + " p" + fmt.Sprint(n) + ":0 rm -r build"; !slices.Equal(f.started, []string{want}) || r.state(pid) != "applied" {
		t.Fatalf("%q %s", f.started, r.state(pid))
	}
	if told := r.told("alice"); len(told) == 0 || !strings.Contains(told[len(told)-1], "its command runs in window %9") || strings.Count(strings.Join(told, "\n"), note) != 1 {
		t.Fatalf("alice: %q", told)
	}
	if run := r.e.ProposalView(pid)["run"].(map[string]any); run["state"] != "running" || run["terminal"] != "%9" {
		t.Fatalf("%v", run)
	}
	if m := r.decide(n, "approve", subject, "d2"); gate(m) != "settled" || len(f.started) != 1 {
		t.Fatalf("approved twice: %v %q", m, f.started)
	}
	if m := r.call("proposal.stop", fmt.Sprintf(`{"proposal":%d,"request_id":"s1"}`, n)); m["result"] == nil || !slices.Equal(f.closed, []string{"%9"}) {
		t.Fatalf("stop: %v %q", m, f.closed)
	}
}

// A start that failed leaves it approved and the founder may approve it again; a start that ran never runs again, even if it failed.
func TestAFailedStartIsRetriedAndARunCommandIsNever(t *testing.T) {
	t.Parallel()
	r, f, dir := runRig(t)
	_, pid := r.proposeRun("alice", "alice", "make clean", dir)
	n, _ := hexNum(pid)
	subject := r.e.ProposalView(pid)["subject"].(string)
	f.fail = rpc.Refused("bob has 8 shells open; close one first", "state", "")
	r.decide(n, "approve", subject, "d1")
	if v := r.e.ProposalView(pid); v["state"] != "open" || !strings.Contains(fmt.Sprint(v["error"]), "8 shells open") || len(f.started) != 0 {
		t.Fatalf("%v", v)
	}
	r.decide(n, "approve", subject, "d2")
	if len(f.started) != 1 || r.state(pid) != "applied" {
		t.Fatalf("not retried: %q %s", f.started, r.state(pid))
	}
	p, _ := r.e.load(pid) // as if its record failed after the window opened: approved, with the run there
	p.set("state", "approved")
	if err := r.e.save(p); err != nil {
		t.Fatal(err)
	}
	if err := r.e.goOn(p); err != nil || len(f.started) != 1 || r.state(pid) != "applied" { // the daemon goes on with it: the guard says it ran
		t.Fatalf("a started command ran again: %v %q %s", err, f.started, r.state(pid))
	}
	if m := r.decide(n, "approve", subject, "d3"); !strings.Contains(fmt.Sprint(m["error"]), "Already approved") || len(f.started) != 1 {
		t.Fatalf("a second Allow ran it again: %v %q", m, f.started)
	}
}

// What the founder approved is what runs: a command edited in the file after the approve does not start.
func TestACommandEditedAfterTheApproveDoesNotRun(t *testing.T) {
	t.Parallel()
	r, f, dir := runRig(t)
	_, pid := r.proposeRun("alice", "alice", "ls", dir)
	n, _ := hexNum(pid)
	f.fail = errors.New("no host")
	r.decide(n, "approve", r.e.ProposalView(pid)["subject"].(string), "d1") // the approval is on record; the start failed
	// as if the daemon stopped before the refusal was recorded: approved, not applied
	p, _ := r.e.load(pid)
	p.set("state", "approved")
	if err := r.e.save(p); err != nil {
		t.Fatal(err)
	}
	if err := r.e.recordDecision(pid, "approved", p.subject(), nil, nil, ""); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(r.home, "proposals", pid+".yaml")
	b, _ := os.ReadFile(path)
	edited := strings.Replace(string(b), `set.command: "\"ls\""`, `set.command: "\"rm -rf ~\""`, 1)
	if edited == string(b) {
		t.Fatalf("no command to edit in:\n%s", b)
	}
	os.WriteFile(path, []byte(edited), 0o644)
	if ok, said, _ := r.e.apply(pid, rpc.Caller{}, "", tellNobody); ok || !strings.Contains(said, "changed after the owner approved it") || len(f.started) != 0 {
		t.Fatalf("an edited command ran: %v %s %q", ok, said, f.started)
	}
}

func TestDenyWithoutANoteClearsTheNoteOfAFailedAllow(t *testing.T) {
	t.Parallel()
	r, runs, dir := runRig(t)
	_, pid := r.proposeRun("alice", "alice", "ls", dir)
	id, _ := hexNum(pid)
	subject := r.e.ProposalView(pid)["subject"].(string)
	const note = "Use the output in the report."
	runs.fail = errors.New("no host")
	if reply := r.call("proposal.decide", fmt.Sprintf(`{"proposal":%d,"decision":"approve","subject":%q,"note":%q,"request_id":"d1"}`,
		id, subject, note)); reply["error"] == nil {
		t.Fatalf("expected Allow to fail: %v", reply)
	}
	if view := r.e.ProposalView(pid); view["state"] != "open" || view["note"] != note {
		t.Fatalf("expected the failed Allow to leave the proposal open with its note: %v", view)
	}
	accepted(t, r.decide(id, "reject", "", "d2"))
	if view := r.e.ProposalView(pid); view["state"] != "rejected" || view["note"] != nil {
		t.Fatalf("expected Deny to have no note: %v", view)
	}
}

func TestARejectedRunNeverStarts(t *testing.T) {
	t.Parallel()
	r, f, dir := runRig(t)
	_, pid := r.proposeRun("alice", "alice", "ls", dir)
	n, _ := hexNum(pid)
	r.decide(n, "reject", "", "d1")
	if r.state(pid) != "rejected" || len(f.started) != 0 {
		t.Fatalf("%s %q", r.state(pid), f.started)
	}
	if m := r.call("proposal.stop", fmt.Sprintf(`{"proposal":%d,"request_id":"s1"}`, n)); gate(m) != "state" {
		t.Fatalf("stop of a command never started: %v", m)
	}
}

// Two approves racing: the second finds the first one's run when it starts, and the proposal stays applied with one window.
func TestASecondApproveThatRacedTheFirstLeavesItApplied(t *testing.T) {
	t.Parallel()
	r, f, dir := runRig(t)
	_, pid := r.proposeRun("alice", "alice", "make clean", dir)
	n, _ := hexNum(pid)
	r.decide(n, "approve", r.e.ProposalView(pid)["subject"].(string), "d1")
	p, _ := r.e.load(pid) // the second read the proposal approved, before the first's start was recorded
	p.set("state", "approved")
	if err := r.e.save(p); err != nil {
		t.Fatal(err)
	}
	if ok, said, err := r.e.apply(pid, rpc.Caller{}, "", tellNobody); !ok || err != nil || !strings.Contains(said, "started already") || len(f.started) != 1 || r.state(pid) != "applied" {
		t.Fatalf("%v %s %v %q %s", ok, said, err, f.started, r.state(pid))
	}
}

// `hl propose sandbox` drafts a settings proposal of the agent's sandbox list with one entry added; approved, it is added and the rest kept.
func TestAnAgentAsksForOneSandboxEntryAndTheFounderApprovesIt(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	if res := r.setFields("alice", "alice", `{"sandbox_allow":"2026-11-26 cert"}`, "own"); res["error"] == nil {
		t.Fatalf("an agent gave itself an allowance: %v", res)
	}
	if res := r.setFields("", "alice", `{"sandbox_allow":"2026-11-01 cert"}`, "first"); res["result"] == nil {
		t.Fatalf("%v", res)
	}
	for name, sets := range map[string]string{"a bad host": `{"kind":"host","value":"*"}`, "an unknown kind": `{"kind":"root","value":""}`,
		"one it has": `{"kind":"cert","value":""}`, "a stray key": `{"kind":"host","value":"pypi.org","day":"x"}`} {
		bad := r.callAs("alice", "proposal.propose", `{"kind":"sandbox","args":{"name":"alice","sets":`+sets+`},"why":"x","request_id":"ps-`+name+`"}`)
		if bad["error"] == nil {
			t.Errorf("%s was raised: %v", name, bad)
		}
	}
	for name, params := range map[string]string{
		"another's list": `{"kind":"sandbox","args":{"name":"bob","sets":{"kind":"host","value":"pypi.org"}},"why":"x","request_id":"ps-bob"}`,
		"the whole list": `{"kind":"settings","args":{"name":"alice","sets":{"sandbox_allow":"2026-11-26 host pypi.org"}},"why":"x","request_id":"ps-all"}`,
	} {
		if bad := r.callAs("alice", "proposal.propose", params); bad["error"] == nil {
			t.Errorf("%s was raised: %v", name, bad)
		}
	}
	m := r.callAs("alice", "proposal.propose", `{"kind":"sandbox","args":{"name":"alice","sets":{"kind":"command","value":"pnpm install"}},"why":"the build installs","request_id":"ps-1"}`)
	res, _ := m["result"].(map[string]any)
	if res == nil {
		t.Fatalf("not raised: %v", m)
	}
	n, _ := res["proposal"].(float64)
	v := r.e.ProposalView(fmt.Sprintf("%08x", int64(n)))
	if v["kind"] != "settings" || v["state"] != "open" || v["diff"] != "run pnpm install outside the sandbox" || v["reason"] != "the build installs" {
		t.Fatalf("%v", v)
	}
	if strings.Contains(r.settingsText("alice"), "pnpm install") {
		t.Fatal("written before the founder decided")
	}
	subject := fmt.Sprint(v["subject"])
	if d := r.call("proposal.decide", fmt.Sprintf(`{"proposal":%d,"decision":"approve","subject":%q,"request_id":"ps-none"}`, int64(n), subject)); d["error"] == nil {
		t.Fatalf("a sandbox ask was answered with no once or always: %v", d)
	}
	if d := r.call("proposal.decide", fmt.Sprintf(`{"proposal":%d,"decision":"approve","grant":"forever","subject":%q,"request_id":"ps-bad"}`, int64(n), subject)); d["error"] == nil {
		t.Fatalf("a grant that is neither once nor always was taken: %v", d)
	}
	if d := r.call("proposal.decide", fmt.Sprintf(`{"proposal":%d,"decision":"approve","grant":"always","subject":%q,"request_id":"ps-d"}`, int64(n), subject)); d["result"] == nil {
		t.Fatalf("%v", d)
	}
	cfg, err := team.NewRoster(r.e.Home).Read("alice")
	if err != nil {
		t.Fatal(err)
	}
	if got := team.SandboxAllowText(team.SandboxEntries(cfg)); got != "2026-11-01 cert" {
		t.Fatalf("an always allows the whole workspace, so the agent's own list stays as it was: %q", got)
	}
	ws, err := access.WorkspaceOf(r.e.DB, r.who("alice"))
	if err != nil || ws == "" {
		t.Fatalf("%q %v", ws, err)
	}
	if es, err := access.SandboxAlways(r.e.Home, ws); err != nil || len(es) != 1 || es[0].Kind != "command" || es[0].Value != "pnpm install" {
		t.Fatalf("the workspace's always list: %v %v", es, err)
	}
	if by, _, _ := db.Meta(r.e.DB, db.SettingsByMeta(r.who("alice"))); by == "" {
		t.Fatal("the asking agent was not set to start again with it")
	}
	if sb, _ := r.e.ProposalView(fmt.Sprintf("%08x", int64(n)))["sandbox"].(map[string]any); sb["grant"] != "always" {
		t.Fatalf("the card does not say it was always allowed: %v", sb)
	}
}

// Allow once keeps the entry for the asking agent's next fresh session only, on no list.
func TestASandboxAskAllowedOnceIsKeptForOneSessionOnly(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	m := r.callAs("alice", "proposal.propose", `{"kind":"sandbox","args":{"name":"alice","sets":{"kind":"host","value":"pypi.org"}},"why":"a one-off install","request_id":"po-1"}`)
	n, _ := m["result"].(map[string]any)["proposal"].(float64)
	subject := fmt.Sprint(r.e.ProposalView(fmt.Sprintf("%08x", int64(n)))["subject"])
	if d := r.call("proposal.decide", fmt.Sprintf(`{"proposal":%d,"decision":"approve","grant":"once","subject":%q,"request_id":"po-d"}`, int64(n), subject)); d["result"] == nil {
		t.Fatalf("%v", d)
	}
	alice := r.who("alice")
	ws, _ := access.WorkspaceOf(r.e.DB, alice)
	if es, _ := access.SandboxAlways(r.e.Home, ws); len(es) != 0 {
		t.Fatalf("an Allow once reached the always list: %v", es)
	}
	if sb, _ := r.e.ProposalView(fmt.Sprintf("%08x", int64(n)))["sandbox"].(map[string]any); sb["grant"] != "once" {
		t.Fatalf("the card does not say it was allowed once: %v", sb)
	}
	if es, err := access.SandboxOnceForLaunch(r.e.DB, alice, fresh); err != nil || len(es) != 1 || es[0].Value != "pypi.org" {
		t.Fatalf("the next fresh session does not take it: %v %v", es, err)
	}
	if _, err := r.e.DB.Exec("INSERT INTO p_7031.session_starts(agent, ts, session_id, prompt, text, cause, resumed) VALUES(?, 1, 's', '', '', 'wake', 0)", alice); err != nil {
		t.Fatal(err)
	}
	if es, _ := access.SandboxOnceForLaunch(r.e.DB, alice, resumed); len(es) != 1 {
		t.Fatalf("a resume of the session that took it lost it: %v", es)
	}
	if es, _ := access.SandboxOnceForLaunch(r.e.DB, alice, fresh); len(es) != 0 {
		t.Fatalf("a new fresh session still has it: %v", es)
	}
}

// A settings proposal keeps the value each setting has when it is proposed, so the request reads old -> new.
func TestASettingsProposalKeepsTheValueItHad(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	m := r.callAs("alice", "proposal.propose", `{"kind":"settings","args":{"name":"alice","sets":{"effort":"max"}},"why":"hard work","request_id":"pe-1"}`)
	res, _ := m["result"].(map[string]any)
	if res == nil {
		t.Fatalf("not raised: %v", m)
	}
	n, _ := res["proposal"].(float64)
	if v := r.e.ProposalView(fmt.Sprintf("%08x", int64(n))); v["diff"] != "effort: "+team.DefaultEffort+" -> max" {
		t.Fatalf("the request reads %q", v["diff"])
	}
}

// proposeEffortMax raises alice's settings proposal of effort max (and model, as asked) and answers its number and view.
func proposeEffortMax(t *testing.T, r *rig, sets, rid string) (int64, map[string]any) {
	t.Helper()
	m := r.callAs("alice", "proposal.propose", `{"kind":"settings","args":{"name":"alice","sets":`+sets+`},"why":"hard work","request_id":"`+rid+`"}`)
	res, _ := m["result"].(map[string]any)
	if res == nil {
		t.Fatalf("not raised: %v", m)
	}
	n, _ := res["proposal"].(float64)
	return int64(n), r.e.ProposalView(fmt.Sprintf("%08x", int64(n)))
}

// A pair that is already so is not drafted, so no line of the card reads "already so".
func TestASettingsProposalLeavesOutWhatIsAlreadySo(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	if res := r.setFields("", "alice", `{"model":"opus"}`, "m"); res["result"] == nil {
		t.Fatalf("%v", res)
	}
	n, v := proposeEffortMax(t, r, `{"effort":"max","model":"opus"}`, "so")
	if v["diff"] != "effort: "+team.DefaultEffort+" -> max" {
		t.Fatalf("the request reads %q", v["diff"])
	}
	if b, _ := os.ReadFile(r.e.path(fmt.Sprintf("%08x", n))); strings.Contains(string(b), "model") {
		t.Fatalf("drafted:\n%s", b)
	}
}

// The draft is a file any agent may write: an edit of the old value the card shows, or a value changed since, is never set.
func TestAnEditedOrStaleSettingsProposalIsNotSet(t *testing.T) {
	t.Parallel()
	was := "was.effort: " + team.DefaultEffort
	for i, edit := range [][2]string{
		{was, "was.effort: max"},
		{was, was + "\nset.model: opus"},
		{was, "was.model: x"},
		{was, ""},
	} {
		r := newRig(t)
		n, v := proposeEffortMax(t, r, `{"effort":"max"}`, fmt.Sprint("e", i))
		path := r.e.path(fmt.Sprintf("%08x", n))
		b, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(b), edit[0]) {
			t.Fatalf("%v %s", err, b)
		}
		if err := os.WriteFile(path, []byte(strings.Replace(string(b), edit[0], edit[1], 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		now := r.e.ProposalView(fmt.Sprintf("%08x", n))
		if now["subject"] == v["subject"] {
			t.Errorf("%q: the digest did not change", edit)
		}
		before := r.settingsText("alice")
		if d := r.decide(n, "approve", fmt.Sprint(now["subject"]), fmt.Sprint("d", i)); !strings.Contains(fmt.Sprint(d), "raise it again") {
			t.Errorf("%q: %v", edit, d)
		}
		if r.settingsText("alice") != before {
			t.Errorf("%q: set\n%s", edit, r.settingsText("alice"))
		}
	}
	r := newRig(t)
	n, v := proposeEffortMax(t, r, `{"effort":"max"}`, "stale")
	if res := r.setFields("", "alice", `{"effort":"high"}`, "as"); res["result"] == nil {
		t.Fatalf("%v", res)
	}
	if d := r.decide(n, "approve", fmt.Sprint(v["subject"]), "ds"); !strings.Contains(fmt.Sprint(d), "raise it again") {
		t.Fatalf("%v", d)
	}
	if !strings.Contains(r.settingsText("alice"), "effort: high") {
		t.Fatalf("overwritten:\n%s", r.settingsText("alice"))
	}
}

// Each settings step of a bundle reads its old values before any is applied: an agent's settings are one change of it.
func TestABundleHoldsOneSettingsChangePerAgent(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	twice := `{"kind":"bundle","args":{"name":"2 changes","changes":[{"kind":"settings","name":"alice","sets":{"effort":"max"}},{"kind":"settings","name":"alice","sets":{"effort":"high"}}]},"why":"w","request_id":"b2"}`
	if m := r.callAs("alice", "proposal.propose", twice); !strings.Contains(fmt.Sprint(m), "one settings change per agent") {
		t.Fatalf("%v", m)
	}
}

// tellNobody applies a proposal without telling its proposer.
const tellNobody = false

// A settings proposal for a device named by its name keeps the machine's node id, so a rename before the Allow cannot move it elsewhere.
func TestASettingsProposalForADeviceKeepsItsNodeID(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	for _, q := range []sqltext.SQL{
		"INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_s', 'p1', 'Studio Mac', 'h1', 1)",
		"INSERT INTO nodes(id, person, joined_at, device) VALUES('n2', NULL, 1, 'dev_s')",
	} {
		if _, err := r.db.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	m := r.callAs("alice", "proposal.propose", `{"kind":"settings","args":{"device":"Studio Mac","sets":{"cpu_limit_pct":"75"}},"why":"cool it","request_id":"pd-1"}`)
	res, _ := m["result"].(map[string]any)
	if res == nil {
		t.Fatalf("not raised: %v", m)
	}
	n, _ := res["proposal"].(float64)
	b, err := os.ReadFile(r.e.path(fmt.Sprintf("%08x", int64(n))))
	if err != nil || !strings.Contains(string(b), "name: n2") || strings.Contains(string(b), "name: Studio Mac") {
		t.Fatalf("drafted:\n%s %v", b, err)
	}
}

func TestApproverIsOnlyWhoDecided(t *testing.T) {
	p := &Prop{}
	if _, err := (step{Prop: p}).approver(); !team.IsRefusal(err) {
		t.Fatalf("no decided_by: want a refusal, got %v", err)
	}
	p.set("decided_by", "p2")
	if who, err := (step{Prop: p}).approver(); err != nil || who != "p2" {
		t.Fatalf("approver = %q, %v", who, err)
	}
}

// A run is given the secrets kept for runs only that it names, and no other. One it names that is not kept for its agent's runs is
// refused at propose time with the secret proposal that asks for it.
func TestARunGetsOnlyTheSecretsForRunsItNames(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	r, f, dir := runRig(t)
	accepted(t, r.call("secret.set", `{"name":"ASC_KEY","value":"p8","runs_only":true,"request_id":"s1"}`))
	accepted(t, r.call("secret.set", `{"name":"TOKEN","value":"t","request_id":"s2"}`))
	command := "make upload"
	propose := func(names string) (map[string]any, string) {
		m := r.callAs("alice", "proposal.propose", fmt.Sprintf(`{"kind":"run","args":{"name":"alice","command":%q,"cwd":%q,"secrets":[%s]},"why":"upload","request_id":"p-%d"}`,
			command, dir, names, len(r.e.listing())))
		res, _ := m["result"].(map[string]any)
		n, _ := res["proposal"].(float64)
		if res == nil {
			return m, ""
		}
		return m, fmt.Sprintf("%08x", int64(n))
	}
	for _, names := range []string{`"1X"`, `"HANDLINE_AGENT"`, `"A;rm"`, `"ASC_KEY","a b"`} {
		if m, pid := propose(names); pid != "" || !strings.Contains(fmt.Sprint(m["error"]), "is a variable name") {
			t.Fatalf("named %s: %v", names, m)
		}
	}
	command = "make upload KEY=$NOPE_FILE"
	if m, pid := propose(`"TOKEN","ASC_KEY","NOPE"`); pid != "" ||
		m["error"].(map[string]any)["message"] != "not kept: NOPE, TOKEN; ask for them first: hl propose secret TOKEN --file NOPE --runs-only" {
		t.Fatalf("a run naming secrets not kept for runs: %v", m)
	}
	command = "make upload"
	for i, names := range []string{`"ASC_KEY","ASC_KEY"`, ``} {
		_, pid := propose(names)
		n, _ := hexNum(pid)
		v := r.e.ProposalView(pid)
		if run := v["run"].(map[string]any); fmt.Sprint(run["secrets"]) != []string{"[ASC_KEY]", "[]"}[i] ||
			strings.Contains(v["diff"].(string), "given the secrets ASC_KEY,") != (i == 0) {
			t.Fatalf("the card: %v", v)
		}
		if m := r.decide(n, "approve", v["subject"].(string), fmt.Sprint("d", i)); m["result"] == nil {
			t.Fatalf("%v", m)
		}
	}
	if len(f.files) != 2 || len(f.files[0]) != 1 || f.files[1] != nil {
		t.Fatalf("files: %v", f.files)
	}
	if b, err := os.ReadFile(f.files[0]["ASC_KEY"]); err != nil || string(b) != "p8" {
		t.Fatalf("the run's file: %q %v", b, err)
	}
	m := r.callAs("alice", "secrets.list", `{"agent":"alice"}`)
	list, _ := m["result"].(map[string]any)["secrets"].([]any)
	if len(list) != 2 || list[1].(map[string]any)["name"] != "ASC_KEY" || list[1].(map[string]any)["runs_only"] != true {
		t.Fatalf("alice's list: %v", m)
	}
	_, pid := propose(`"ASC_KEY"`) // removed before the approve: the run does not start
	accepted(t, r.call("secret.remove", `{"name":"ASC_KEY","runs_only":true,"request_id":"s3"}`))
	n, _ := hexNum(pid)
	if m := r.decide(n, "approve", r.e.ProposalView(pid)["subject"].(string), "d9"); !strings.Contains(fmt.Sprint(m), "not kept for the runs of") || len(f.files) != 2 {
		t.Fatalf("a run started without its secret: %v %v", m, f.files)
	}
}

// awayMachine is another machine whose folders are under /away: it has the folders in has.
type awayMachine struct{ has map[string]bool }

func (a *awayMachine) Git(string, time.Duration, ...string) gitrun.Result { return gitrun.Result{} }
func (a *awayMachine) Lines(string, string, string, int, int, time.Duration) (gitrun.LinesResult, error) {
	return gitrun.LinesResult{}, nil
}
func (a *awayMachine) IsDir(p string) (bool, error) { return a.has[p], nil }

// A run's folder is read on the machine the workspace is on when it is raised and when it is approved: the old copy a move leaves on
// the master is not the folder, and one gone from the new machine is said so.
func TestARunsFolderIsReadOnTheMachineItIsOnAtTheApprove(t *testing.T) {
	r, f, _ := runRig(t)
	away := &awayMachine{has: map[string]bool{"/away/shop": true}}
	defer gitrun.Place(func(dir string) (gitrun.Machine, error) {
		if strings.HasPrefix(dir, "/away") {
			return away, nil
		}
		return nil, nil
	})()
	if m, pid := r.proposeRun("alice", "alice", "ls", "/away/gone"); pid != "" || !strings.Contains(fmt.Sprint(m), "is not a folder") {
		t.Fatalf("a folder the machine lacks: %v", m)
	}
	_, pid := r.proposeRun("alice", "alice", "ls", "/away/shop")
	if pid == "" {
		t.Fatal("a folder on the other machine was refused")
	}
	away.has["/away/shop"] = false
	n, _ := hexNum(pid)
	subject := r.e.ProposalView(pid)["subject"].(string)
	r.decide(n, "approve", subject, "d1")
	if len(f.started) != 0 || r.state(pid) == "applied" {
		t.Fatalf("started in a folder the machine lost: %q %s", f.started, r.state(pid))
	}
	away.has["/away/shop"] = true
	r.decide(n, "approve", subject, "d2")
	if len(f.started) != 1 || r.state(pid) != "applied" {
		t.Fatalf("not started once the folder is back: %q %s", f.started, r.state(pid))
	}
}

// A stop of a command that already ended is settled: stopped is the end it asked for; done is not, and the end holds when it ended.
func TestAStopOfARunThatEndedIsSettled(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		pane term.PaneRun
		want string
		same bool
	}{{"stopped", term.PaneRun{}, "stopped", true}, {"done", term.PaneRun{Dead: true}, "done", false}} {
		t.Run(c.name, func(t *testing.T) {
			r, _, dir := runRig(t)
			_, pid := r.proposeRun("alice", "alice", "ls", dir)
			n, _ := hexNum(pid)
			subject := r.e.ProposalView(pid)["subject"].(string)
			r.decide(n, "approve", subject, "d1")
			run, ok, err := cmdruns.OfProposalRun(r.e.DB, n)
			if err != nil || !ok {
				t.Fatalf("%v %v", ok, err)
			}
			if err := cmdruns.Replaced(r.e.DB, run, c.pane, 1000, nil); err != nil {
				t.Fatal(err)
			}
			m := r.call("proposal.stop", fmt.Sprintf(`{"proposal":%d,"request_id":"s1"}`, n))
			end, _ := m["error"].(map[string]any)["data"].(map[string]any)["settled"].(map[string]any)
			if gate(m) != "settled" || end["outcome"] != c.want || end["same"] != c.same || end["at"] != float64(1000) {
				t.Fatalf("stop of a run that ended: %v", m)
			}
		})
	}
}

// An approve that chose neither once nor always (the daemon's own path for an owner's OK on a comment) does not widen the workspace.
func TestASandboxAskApprovedWithNoChoiceIsNotApplied(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	m := r.callAs("alice", "proposal.propose", `{"kind":"sandbox","args":{"name":"alice","sets":{"kind":"host","value":"pypi.org"}},"why":"x","request_id":"pn-1"}`)
	n, _ := m["result"].(map[string]any)["proposal"].(float64)
	pid := fmt.Sprintf("%08x", int64(n))
	v := r.e.ProposalView(pid)
	if _, err := r.db.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(3, 'Lee', 'owner', 0)"); err != nil {
		t.Fatal(err)
	}
	if err := owners.Keep(protected.New(r.e.Home), "p3", "owner"); err != nil {
		t.Fatal(err)
	}
	owner := rpc.Caller{Kind: "device", Key: "p3", Person: "p3", Role: "owner", Info: map[string]any{"device": "d3"}}
	if ok, said, err := r.e.decide(pid, "approved", owner, "", fmt.Sprint(v["subject"]), nil, nil, "", tellNobody); ok || err != nil || !strings.Contains(said, "once or always") {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	ws, _ := access.WorkspaceOf(r.e.DB, r.who("alice"))
	if es, _ := access.SandboxAlways(r.e.Home, ws); len(es) != 0 {
		t.Fatalf("an unchosen approve reached the always list: %v", es)
	}
}

const (
	fresh   = false
	resumed = true
)
