package reads

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/addr"
)

func putProposal(t *testing.T, e *Env, id, body string) {
	t.Helper()
	dir := filepath.Join(e.Home, "proposals")
	os.MkdirAll(dir, 0o755)
	if err := os.WriteFile(filepath.Join(dir, id+".yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func proposalFile(id, state string, created, at int64, extra string) string {
	s := fmt.Sprintf("id: \"%s\"\nkind: retire\nagent: old\nrequested_by: boss\nwhy: \"it is idle: \\\"really\\\"\"\ncreated: %d\nstate: %s\n", id, created, state)
	if at != 0 {
		s += fmt.Sprintf("applied: %d\n", at)
	}
	return s + extra
}

func proposalIDs(t *testing.T, e *Env, params map[string]any) []int64 {
	t.Helper()
	got, err := e.proposalList(nil, params)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got)
	var out struct{ Proposals []map[string]any }
	json.Unmarshal(b, &out)
	ids := []int64{}
	for _, p := range out.Proposals {
		ids = append(ids, int64(p["id"].(float64)))
	}
	return ids
}

func TestProposalReadsShareAnIsolatedSnapshotUntilFilesChange(t *testing.T) {
	env := &Env{Home: t.TempDir()}
	putRun := func(id, state string, task int) {
		t.Helper()
		putProposal(t, env, id, fmt.Sprintf("id: %q\nkind: run\nagent: builder\nstate: %s\ntask: %d\n", id, state, task))
	}
	putRun("aa", "proposed", 1)
	list := env.proposals()
	if len(list) != 1 {
		t.Fatalf("proposals = %v, want one", list)
	}
	snapshot := env.proposalSnapshot()
	list[0].keys[0], list[0].m["agent"], list[0].state = "", "changed", "withdrawn"
	runs := env.taskRuns(1)
	if len(runs) != 1 || runs[0].keys[0] != "id" || runs[0].text("agent") != "builder" || runs[0].state != "open" {
		t.Fatalf("task runs changed with caller's copy: %v", runs)
	}
	runs[0].m["agent"] = "changed"
	if env.proposals()[0].text("agent") != "builder" || env.proposalSnapshot() != snapshot {
		t.Fatal("unchanged files should keep the original parsed snapshot")
	}

	answer := env.oneAnswer()
	if got := answer.proposals(); len(got) != 1 || got[0].state != "open" {
		t.Fatalf("proposal before rewrite = %v, want open", got)
	}
	putRun("aa", "applied", 2)
	if len(answer.taskRuns(1)) != 1 || len(answer.taskRuns(2)) != 0 {
		t.Fatal("one answer used different snapshots for proposals and task runs")
	}
	if got := env.proposals(); len(got) != 1 || got[0].state != "approved" {
		t.Fatalf("rewritten proposal = %v, want approved", got)
	}
	if len(env.taskRuns(1)) != 0 || len(env.taskRuns(2)) != 1 {
		t.Fatal("rewrite did not move the run to the new task")
	}
	putRun("bb", "proposed", 2)
	if got := env.taskRuns(2); len(got) != 2 {
		t.Fatalf("task runs after adding a file = %v, want two", got)
	}
	if err := os.Remove(filepath.Join(env.Home, "proposals", "aa.yaml")); err != nil {
		t.Fatal(err)
	}
	if got := env.proposals(); len(got) != 1 || got[0].text("id") != "bb" {
		t.Fatalf("proposals after removal = %v, want bb", got)
	}
}

func TestHrListServesWaitingOldestFirstThenSettledNewestFirstWithinAWeek(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	now := time.Now().Unix()
	day := int64(86400)
	putProposal(t, e, "0000000b", proposalFile("0000000b", "proposed", now-10, 0, ""))
	putProposal(t, e, "0000000a", proposalFile("0000000a", "approved", now-50, now-5, "error: no room\n"))
	putProposal(t, e, "0000000c", proposalFile("0000000c", "applied", now-20*day, now-9*day, ""))
	putProposal(t, e, "0000000d", proposalFile("0000000d", "rejected", now-3*day, now-2*day, ""))
	putProposal(t, e, "0000000e", proposalFile("0000000e", "withdrawn", now-3*day, now-day, ""))
	putProposal(t, e, "0000000f", proposalFile("0000000f", "enacting", now-3*day, now-day, ""))                        // not a state it serves
	putProposal(t, e, "00000010", proposalFile("00000010", "applied", now-3*day, now-day, "")+"requested_by: human\n") // the founder's own, listed as any other
	putProposal(t, e, "bad", "id: [\n")
	putProposal(t, e, "notone", "kind: nothing\n")
	if got, want := proposalIDs(t, e, map[string]any{}), []int64{10, 11, 16, 14, 13}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if got, want := proposalIDs(t, e, map[string]any{"state": "approved"}), []int64{16, 12}; !reflect.DeepEqual(got, want) {
		t.Fatalf("a state has no window: got %v want %v", got, want)
	}
	if got := proposalIDs(t, e, map[string]any{"state": "no_such_state"}); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
	if _, err := e.proposalList(nil, map[string]any{"state": json.Number("5")}); err == nil {
		t.Fatal("a state that is not text was served")
	}
}

func TestAnApplyingProposalWaitsUnsettledAndNamesWhoseTurnItWaitsOn(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	now := time.Now().Unix()
	putProposal(t, e, "00000001", proposalFile("00000001", "applied", now-50, now-5, ""))
	putProposal(t, e, "00000002", proposalFile("00000002", "applying", now-10, 0, "waiting_on: old,older\n"))
	if got, want := proposalIDs(t, e, map[string]any{}), []int64{2, 1}; !reflect.DeepEqual(got, want) {
		t.Fatalf("it waits, so it comes first: got %v want %v", got, want)
	}
	v := e.ProposalView("00000002")
	if v["state"] != "applying" || v["settled"] != nil || !reflect.DeepEqual(v["waiting_on"], []any{"old", "older"}) {
		t.Fatalf("%v", v)
	}
	if _, has := e.ProposalView("00000001")["waiting_on"]; has {
		t.Fatal("waiting_on is only for applying")
	}
}

func TestHrListSettledAreAtMostFifty(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	now := time.Now().Unix()
	for i := 1; i <= 60; i++ {
		id := fmt.Sprintf("%08x", i)
		putProposal(t, e, id, proposalFile(id, "rejected", now-1000, now-int64(i), ""))
	}
	ids := proposalIDs(t, e, map[string]any{})
	if len(ids) != 50 || ids[0] != 1 {
		t.Fatalf("%d, first %d", len(ids), ids[0])
	}
}

func TestHrListProposalFields(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	putProposal(t, e, "000000aa", proposalFile("000000aa", "approved", 100, 200, "error: team.yaml is read-only\nvendor: codex\nset.model: opus\n"))
	got, _ := e.proposalList(nil, map[string]any{})
	p := got.(map[string]any)["proposals"].([]any)[0].(map[string]any)
	if p["state"] != "open" || p["error"] != "team.yaml is read-only" || p["settled"] != nil ||
		p["reason"] != `it is idle: "really"` || p["requested_by"] != "boss" || p["title"] != "retire old" {
		t.Fatalf("%v", p)
	}
	// a retire asks for no sets, whatever else the file holds
	if want := map[string]any{"vendor": "codex"}; !reflect.DeepEqual(p["asked"], want) {
		t.Fatalf("%v", p["asked"])
	}
	if len(p["subject"].(string)) != 64 {
		t.Fatalf("%v", p["subject"])
	}
}

// A decided proposal reads the founder's note; the verdict alone is no note.
func TestHrListServesTheFoundersNoteOnADecision(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	now := time.Now().Unix()
	putProposal(t, e, "000000b1", proposalFile("000000b1", "rejected", now-20, now-10, "verdict: \"not now: wait for the redesign\"\nnote: \"not now: wait for the redesign\"\n"))
	putProposal(t, e, "000000b2", proposalFile("000000b2", "applied", now-20, now-5, "verdict: approved\n"))
	got, _ := e.proposalList(nil, map[string]any{})
	notes := map[int64]any{}
	for _, p := range got.(map[string]any)["proposals"].([]any) {
		m := p.(map[string]any)
		notes[m["id"].(int64)] = m["note"]
	}
	if want := map[int64]any{0xb1: "not now: wait for the redesign", 0xb2: nil}; !reflect.DeepEqual(notes, want) {
		t.Fatalf("%v", notes)
	}
}

// A proposal's diff is what approving does, in words, one change per line (the spec's Proposal.diff).
func TestProposalDiffIsOneChangePerLineInTheSpecsWords(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, file, want string }{
		{"retire", "kind: retire\nagent: old\n", "retire old"},
		{"add", "kind: add\nagent: new\ngroup: eng\nmodel: opus\nvendor: codex\n", "register new, group eng, model opus, vendor codex"},
		{"add kept before groups were called groups", "kind: add\nagent: new\nteam: eng\nmodel: opus\n", "register new, group eng, model opus"},
		{"a bundled add kept before groups were called groups", "kind: bundle\nagent: x\ni1.kind: add\ni1.agent: new\ni1.team: eng\n", "register new, group eng"},
		{"settings", "kind: settings\nagent: w\nset.model: opus\nset.effort: \"\"\n", "set model of w to opus\nset effort of w to (none)"},
		{"settings with the value it had", "kind: settings\nagent: w\nset.effort: high\nwas.effort: medium\nset.model: opus\nwas.model: \"\"\n",
			"effort: medium -> high\nmodel: (none) -> opus"},
		{"settings, one with no old value", "kind: settings\nagent: w\nset.effort: high\nwas.effort: medium\nset.model: opus\n",
			"effort: medium -> high\nset model of w to opus"},
		{"a bundle's settings say whose", "kind: bundle\nagent: x\ni1.kind: settings\ni1.agent: ann\ni1.set.effort: max\ni1.was.effort: low\n" +
			"i2.kind: settings\ni2.agent: bob\ni2.set.effort: max\ni2.was.effort: high\n",
			addr.Ref("ann") + " effort: low -> max\n" + addr.Ref("bob") + " effort: high -> max"},
		{"settings with nothing set", "kind: settings\nagent: w\n", "change the settings of w"},
		{"an agent by key is a mention", "kind: settings\nagent: a7\n", "change the settings of <@a7>"},
		{"team", "kind: team\nagent: eng\nrepo: r\nmembers: \"a,b\"\n", "create workspace eng (working in r) with members a, b"},
		{"context", "kind: context\nagent: w\nset.role: \"\\\"x\\\"\"\n", "replace role of w"},
		{"rename", "kind: rename\nagent: a\nto: b\n", "rename a to b"},
		{"schedule add", "kind: schedule\nagent: old\nset.action: add\nset.cron: \"0 9 * * 1\"\nset.message: review\n", "schedule every Monday at 09:00: review for old"},
		{"schedule edit", "kind: schedule\nagent: old\nset.action: edit\nset.cron: \"0 8 * * 1\"\nset.message: review\nset.cron_was: \"0 9 * * 1\"\nset.message_was: look\n",
			"change old's schedule every Monday at 09:00: look\n  to every Monday at 08:00: review"},
		{"schedule remove", "kind: schedule\nagent: old\nset.action: remove\nset.cron_was: \"0 9 * * 1\"\nset.message_was: look\n", "stop old's schedule every Monday at 09:00: look"},
		{"bundle, in the order it is applied", "kind: bundle\nagent: x\ni1.kind: retire\ni1.agent: old\ni2.kind: add\ni2.agent: new\ni3.kind: rename\ni3.agent: a\ni3.to: b\n",
			"register new\nrename a to b\nretire old"},
	}
	for _, c := range cases {
		f, err := parseFlat("id: \"0000000a\"\nrequested_by: boss\ncreated: 1\nstate: proposed\n" + c.file)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := f.diff(); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestAskedSetsAreOnlyForSettingsAndABundleNamesItsChanges(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	putProposal(t, e, "0000000a", "id: \"0000000a\"\nkind: retire\nagent: old\nrequested_by: boss\ncreated: 1\nstate: proposed\nset.model: opus\n")
	putProposal(t, e, "0000000b", "id: \"0000000b\"\nkind: settings\nagent: w\nrequested_by: boss\ncreated: 1\nstate: proposed\nset.model: opus\n")
	putProposal(t, e, "0000000c", "id: \"0000000c\"\nkind: bundle\nagent: x\nrequested_by: boss\ncreated: 1\nstate: proposed\ni1.kind: retire\ni1.agent: old\ni2.kind: add\ni2.agent: new\n")
	got := map[int64]map[string]any{}
	for _, v := range e.ProposalList(true) {
		got[v["id"].(int64)] = v
	}
	if _, has := got[10]["asked"]; has {
		t.Errorf("a retire asks for no sets: %v", got[10]["asked"])
	}
	if a, _ := got[11]["asked"].(map[string]any); a["sets"] == nil {
		t.Errorf("a settings proposal asks for its sets: %v", got[11]["asked"])
	}
	if got[12]["agent"] != "2 changes" || got[12]["title"] != "bundle 2 changes" {
		t.Errorf("a bundle is named by its changes: %v %v", got[12]["agent"], got[12]["title"])
	}
}

func TestSubjectIsTheDigest(t *testing.T) {
	t.Parallel()
	f, err := parseFlat("id: \"000000aa\"\nkind: settings\nagent: w\nrequested_by: boss\nwhy: \"caf\\\\u00e9 é\"\ncreated: 100\nstate: proposed\nset.model: opus\nset.effort: high\n")
	if err != nil {
		t.Fatal(err)
	}
	// the recorded subject hash of the same file
	if got, want := f.subject(), "ecff39fd732ccef23c73b274d54e0d300cb12883da074b728d950ed75be70191"; got != want {
		t.Fatalf("%s", got)
	}
}

func TestHrListCutsAnErrorAt400Characters(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	long := ""
	for i := 0; i < 500; i++ {
		long += "é"
	}
	putProposal(t, e, "000000bb", proposalFile("000000bb", "approved", 100, 200, "error: "+long+"\n"))
	got, _ := e.proposalList(nil, map[string]any{})
	p := got.(map[string]any)["proposals"].([]any)[0].(map[string]any)
	if n := len([]rune(p["error"].(string))); n != 400 || p["kind"] != "retire" {
		t.Fatalf("%d %v", n, p["kind"])
	}
}

func TestHrListServesAScheduleProposalWithItsWords(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	putProposal(t, e, "0000000d", "id: \"0000000d\"\nkind: schedule\nagent: old\nrequested_by: boss\nwhy: w\ncreated: 5\nstate: proposed\nset.action: add\nset.cron: \"30 9 * * 1-5\"\nset.message: morning\n")
	got, err := e.proposalList(nil, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	list := got.(map[string]any)["proposals"].([]any)
	if len(list) != 1 {
		t.Fatalf("it is listed: %v", list)
	}
	if d := list[0].(map[string]any)["diff"]; d != "schedule every weekday at 09:30: morning for old" {
		t.Fatalf("%q", d)
	}
}

func TestAProposalWhoseIdLooksLikeAnExponentIsListed(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	putProposal(t, e, "149628e2", "id: 149628e2\nkind: retire\nagent: handline.daemon\nrequested_by: handline.architect\ncreated: 1792426073\nstate: proposed\n")
	if ids := proposalIDs(t, e, map[string]any{}); len(ids) != 1 || ids[0] != 0x149628e2 {
		t.Fatalf("%v", ids)
	}
	if _, err := parseFlat("id: \"0000000a\"\nn: 1.5\n"); err == nil {
		t.Fatal("a float is still no field value")
	}
	if _, err := parseFlat("id: \"0000000a\"\nn: [a]\n"); err == nil {
		t.Fatal("a flow value is still no field value")
	}
}

func TestAContextChangeCarriesItsFileTextBeforeAndAfterWhileItWaits(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "w", "Old role.")
	ctx := "kind: context\nagent: w\nset.role: \"\\\"New role.\\\\n\\\"\"\n"
	putProposal(t, e, "0000000a", "id: \"0000000a\"\nrequested_by: boss\ncreated: 1\nstate: proposed\n"+ctx)
	putProposal(t, e, "0000000b", "id: \"0000000b\"\nrequested_by: boss\ncreated: 1\nstate: applied\napplied: 2\n"+ctx)
	putProposal(t, e, "0000000c", "id: \"0000000c\"\nkind: bundle\nagent: x\nrequested_by: boss\ncreated: 1\nstate: proposed\n"+
		"i1.kind: context\ni1.agent: w\ni1.set.role: \"\\\"New role.\\\"\"\ni2.kind: retire\ni2.agent: old\n")
	key := teamtest.Key(t, e.Home, "w")
	rules, _ := db.InstructionOwner(e.DB, key, db.PartRules)
	if _, err := db.SetInstruction(e.DB, rules, db.PartRules, "Old rules.", "p1", "", 1); err != nil {
		t.Fatal(err)
	}
	putProposal(t, e, "0000000d", "id: \"0000000d\"\nkind: context\nagent: w\nrequested_by: boss\ncreated: 1\nstate: proposed\nset.rules: \"\\\"New rules.\\\"\"\n")
	got := map[int64][]any{}
	for _, v := range e.ProposalList(true) {
		got[v["id"].(int64)] = v["changes"].([]any)
	}
	open := map[string]any{"kind": "context", "agent": "w", "file": "role", "diff": "replace role of w", "before": "Old role.", "after": "New role."}
	if !reflect.DeepEqual(got[10], []any{open}) {
		t.Errorf("open: %v", got[10])
	}
	settled := map[string]any{"kind": "context", "agent": "w", "file": "role", "diff": "replace role of w", "after": "New role."}
	if !reflect.DeepEqual(got[11], []any{settled}) {
		t.Errorf("settled: no before, the file now is its after: %v", got[11])
	}
	retire := map[string]any{"kind": "retire", "agent": "old", "diff": "retire old"}
	if !reflect.DeepEqual(got[12], []any{retire, open}) {
		t.Errorf("bundle, in the order it is applied: %v", got[12])
	}
	if c := got[13][0].(map[string]any); c["before"] != "Old rules." || c["after"] != "New rules." {
		t.Errorf("rules are the workspace's: %v", c)
	}
}

func TestAScheduleNoSentenceSaysIsApprovedByItsNextTimes(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.Local)
	if got, want := customTimes("0 9 13-31/2 * *", now), "at custom times (next Sun 13 Dec 09:00, Tue 15 Dec 09:00 and Thu 17 Dec 09:00)"; got != want {
		t.Fatalf("%q, want %q", got, want)
	}
	if got := customTimes("0 9 30 2 *", now); got != "at custom times" {
		t.Fatalf("a time that never comes: %q", got)
	}
}
