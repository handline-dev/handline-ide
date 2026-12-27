package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestWithdrawReadAndInboxAnswer(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{
		"request.withdraw": `{"accepted":true,"said":"#7 withdrawn"}`,
		"request.read": `{"id":7,"name":"msg_0102030","requester":"a.one","target":"b.two","kind":"say","state":"landed","created":"2026-10-16T00:00:00Z","parent":null,
			"chain_depth":0,"body":"hello","answer":"fine","parts":[],"refs":[{"path":"/w/a.md","folder":false},{"path":"/w/docs","folder":true}]}`,
		"inbox.queue": `{"newest":9,"head":{"id":9,"name":"msg_0405060","requester":"a.one","chain_depth":1,"body":"do it","more_waiting_line":"","how_to_close":"answer with hl say"},"history":[]}`,
	})
	if out, _, code := r.run(asAgent, "withdraw", "7", "--reason", "oops"); code != 0 || out != "#7 withdrawn\n" {
		t.Errorf("withdraw: %d %q", code, out)
	}
	out, _, code := r.run(asAgent, "read", "7")
	if code != 0 || !strings.Contains(out, "msg_0102030  a.one → b.two  say  landed") || !strings.Contains(out, "hello") ||
		!strings.Contains(out, "hello\n[file 1: /w/a.md]\n[folder 2: /w/docs]\n") || !strings.Contains(out, "--- reply from b.two ---\nfine") {
		t.Errorf("read: %d %q", code, out)
	}
	out, _, code = r.run(asAgent, "inbox")
	if code != 0 || !strings.Contains(out, "msg_0405060 from a.one  depth=1\n\ndo it\n") {
		t.Errorf("inbox: %d %q", code, out)
	}
	want := []string{`request.withdraw {"id":7,"reason":"oops"}`, `request.read {"id":7,"wait_s":0}`,
		`inbox.queue {"all":false,"whose":"a.one"}`, `inbox.mark_read {"ids":[9]}`}
	if got := sent(calls()); !reflect.DeepEqual(got, want) {
		t.Errorf("calls\n got  %v\n want %v", got, want)
	}
}

// Requests whose task waits on another are listed under the head, or alone when nothing can be acted on.
func TestInboxListsWhatIsOnHoldAndWhatItWaitsOn(t *testing.T) {
	r := newRig(t)
	r.daemon(map[string]string{"inbox.queue": `{"newest":9,"head":null,"on_hold":[{"id":4,"name":"msg_0a0b0c0","task":12,"on":[13,14]},` +
		`{"id":5,"name":"msg_0d0e0f0","task":15,"on":[]}]}`})
	out, _, code := r.run(asAgent, "inbox")
	if want := "a.one: nothing to act on now\nmsg_0a0b0c0 (T12) waits on T13, T14\nmsg_0d0e0f0 (T15) waits on an ask of yours\n"; code != 0 || out != want {
		t.Errorf("inbox: %d %q", code, out)
	}
}

func TestReadTakesAMessageByNameOrHashAndPassesAHashMarkOnToBeRefused(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{"request.read": "error:#7 is PR 7; a message is named msg_<hash>"})
	// a hash may be all digits: only digits shorter than a printed name are an id
	for _, arg := range []string{"MSG_0102030", "0a1b2c3", "3412789", "39568", "#7"} {
		r.run(asAgent, "read", arg)
	}
	want := []string{`request.read {"id":"0102030","wait_s":0}`, `request.read {"id":"0a1b2c3","wait_s":0}`,
		`request.read {"id":"3412789","wait_s":0}`, `request.read {"id":39568,"wait_s":0}`, `request.read {"id":"#7","wait_s":0}`}
	if got := sent(calls()); !reflect.DeepEqual(got, want) {
		t.Errorf("calls\n got  %v\n want %v", got, want)
	}
}

func TestHrProposesThroughTheDaemonAndTakesOneBack(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{"proposal.propose": `{"accepted":true,"proposal":3,"said":"proposal 00000003 raised."}`,
		"proposal.withdraw": `{"accepted":true,"said":"proposal 0000000a withdrawn"}`})
	file := r.home + "/role.md"
	if err := os.WriteFile(file, []byte("the role"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"propose", "add", "c.three", "--why", "w", "--repo", "/r", "--effort", "huge", "--group", "Server"}, // the daemon checks the effort
		{"propose", "retire", "c.three", "--why", "w"},
		{"propose", "context", "b.two", "--role-file", file, "--why", "w"},
		{"propose", "withdraw", "a"},
	} {
		if out, errs, code := r.run(asAgent, args...); code != 0 || errs != "" || out == "" {
			t.Errorf("%v: %d %q %q", args, code, out, errs)
		}
	}
	want := []string{
		`proposal.propose {"args":{"effort":"huge","group":"Server","name":"c.three","repo":"/r"},"kind":"add","why":"w"}`,
		`proposal.propose {"args":{"name":"c.three"},"kind":"retire","why":"w"}`,
		`proposal.propose {"args":{"name":"b.two","sets":{"role":"the role"}},"kind":"context","why":"w"}`,
		`proposal.withdraw {"proposal":10}`,
	}
	if got := sent(calls()); !reflect.DeepEqual(got, want) {
		t.Errorf("calls\n got  %v\n want %v", got, want)
	}
}

func TestHrBundleSendsTheChangesAsOneProposalAndAWhyWithAMessageNumberIsRefused(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{"proposal.propose": `{"accepted":true,"proposal":3,"said":"proposal 00000003 raised."}`})
	file := r.home + "/changes.json"
	if err := os.WriteFile(file, []byte(`[{"kind":"retire","name":"a.one"},{"kind":"workspace","name":"shop","members":["sea"],"repo":"/r"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	old := r.home + "/old.json" // the word a new workspace had
	if err := os.WriteFile(old, []byte(`[{"kind":"team","name":"shop","members":["sea"],"repo":"/r"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, errs, code := r.run(asAgent, "propose", "bundle", "--file", file, "--why", "tidy the team"); code != 0 || errs != "" || out == "" {
		t.Errorf("bundle: %d %q %q", code, out, errs)
	}
	if _, errs, _ := r.run(asAgent, "propose", "bundle", "--file", file, "--why", "as asked in msg_8aebff7"); !strings.Contains(errs, "names msg_8aebff7") {
		t.Errorf("a message number in --why: %q", errs)
	}
	for _, args := range [][]string{
		{"propose", "bundle", "--file", file, "--why", "as asked in msg_8aebff7"},
		{"propose", "retire", "a.one", "--why", "per handline-msg 1a2b3c4d"},
		{"propose", "bundle", "--why", "w"},
		{"propose", "bundle", "--file", file},
		{"propose", "bundle", "--file", old, "--why", "w"},
	} {
		if _, errs, code := r.run(asAgent, args...); code != 2 || !strings.Contains(errs, "arguments not understood") {
			t.Errorf("%v: %d %q", args, code, errs)
		}
	}
	want := []string{`proposal.propose {"args":{"changes":[{"kind":"retire","name":"a.one"},{"kind":"team","members":["sea"],"name":"shop","repo":"/r"}],"name":"2 changes"},"kind":"bundle","why":"tidy the team"}`}
	if got := sent(calls()); !reflect.DeepEqual(got, want) {
		t.Errorf("calls\n got  %v\n want %v", got, want)
	}
}

func TestBundleSendsItsCaseAndEachSawLine(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{"proposal.propose": `{"accepted":true,"proposal":3,"said":"proposal 00000003 raised."}`})
	file := r.home + "/changes.json"
	if err := os.WriteFile(file, []byte(`[{"kind":"add","name":"shop/web","job":"Screens in shop-web"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, errs, code := r.run(asAgent, "propose", "bundle", "--file", file, "--why", "w", "--template", "web-product", "--saw", "You fix, daily", "--saw", "Most asks: web"); code != 0 {
		t.Fatalf("%d %q", code, errs)
	}
	want := []string{`proposal.propose {"args":{"changes":[{"job":"Screens in shop-web","kind":"add","name":"shop/web"}],"name":"1 changes","saw":["You fix, daily","Most asks: web"],"template":"web-product"},"kind":"bundle","why":"w"}`}
	if got := sent(calls()); !reflect.DeepEqual(got, want) {
		t.Errorf("calls\n got  %v\n want %v", got, want)
	}
}

func TestReadWithdrawAndSayParentSendARefAsTextAndANumberAsANumber(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{
		"request.withdraw": `{"accepted":true,"said":"withdrawn"}`,
		"request.read": `{"id":7,"name":"msg_0102030","requester":"a.one","target":"b.two","kind":"say","state":"landed","created":"2026-10-16T00:00:00Z","parent":null,
			"relation":"peer","response":"fire_and_forget","chain_depth":0,"body":"hello","answer":null,"dismissal":null,"parts":[]}`,
		"say": `{"accepted":true,"said":"sent"}`,
	})
	r.run(asAgent, "read", "MSG_0100200")
	r.run(asAgent, "read", "7")
	r.run(asAgent, "withdraw", "123456789012")
	r.run(asAgent, "say", "b.two", "hi", "--parent", "c0ffee000001")
	want := []string{`request.read {"id":"0100200","wait_s":0}`, `request.read {"id":7,"wait_s":0}`, `request.withdraw {"id":"123456789012"}`}
	got := sent(calls())
	if len(got) < 4 || !reflect.DeepEqual(got[:3], want) || !strings.Contains(got[3], `"parent":"c0ffee000001"`) {
		t.Errorf("calls\n got  %v\n want %v then a say with the parent ref", got, want)
	}
	for _, bad := range []string{"c0ffe", "nothex", "1234567890123"} {
		if _, errs, code := r.run(asAgent, "read", bad); code != 2 || !strings.Contains(errs, "arguments not understood") {
			t.Errorf("%s: %d %q", bad, code, errs)
		}
	}
}

func TestAVerbRefusesWhatItDoesNotParse(t *testing.T) {
	r := newRig(t)
	r.daemon(nil)
	for _, args := range [][]string{{"say", "--bogus"}, {"task"}, {"task", "new", "--bogus"}, {"read"}, {"propose", "approve"}, {"team", "extra"}} {
		out, errs, code := r.run(asAgent, args...)
		if code != 2 || !strings.Contains(errs, "arguments not understood") {
			t.Errorf("%v: %d %q %q", args, code, out, errs)
		}
	}
}

func TestRenameAndWorkspaceGoThroughTheDaemon(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{"proposal.propose": `{"accepted":true,"proposal":3,"said":"proposal 00000003 raised."}`})
	for _, args := range [][]string{
		{"propose", "rename", "a.one", "--to", "a.uno", "--why", "w"},
		{"propose", "workspace", "zed", "--member", "sea=/s", "--member", "air", "--repo", "/r", "--why", "w"},
	} {
		if out, errs, code := r.run(asAgent, args...); code != 0 || errs != "" || out == "" {
			t.Errorf("%v: %d %q %q", args, code, out, errs)
		}
	}
	want := []string{
		`proposal.propose {"args":{"name":"a.one","to":"a.uno"},"kind":"rename","why":"w"}`,
		`workspaces.list {}`,
		`proposal.propose {"args":{"members":["sea","air"],"name":"zed","repo":"/r","repos":{"zed":"/r","zed/sea":"/s"}},"kind":"team","why":"w"}`,
	}
	if got := sent(calls()); !reflect.DeepEqual(got, want) {
		t.Errorf("calls\n got  %v\n want %v", got, want)
	}
	for _, args := range [][]string{{"propose", "rename", "a.one", "--why", "w"}, {"propose", "workspace", "zed", "--why", "w"},
		{"propose", "rename", "a.one", "--to", "a.uno", "--group", "T", "--why", "w"}, {"propose", "team", "zed", "--member", "sea", "--repo", "/r", "--why", "w"}} {
		if _, errs, code := r.run(asAgent, args...); code != 2 || !strings.Contains(errs, "arguments not understood") {
			t.Errorf("%v: %d %q", args, code, errs)
		}
	}
}

func TestProposeUsageNamesScheduleAndTopLevelHelpSaysWhatProposeIs(t *testing.T) {
	if u, _ := usageOf("propose", nil); !strings.Contains(u[0], "schedule") {
		t.Errorf("propose usage omits schedule: %q", u[0])
	}
	_, errs, _ := newRig(t).run(nil)
	if !strings.Contains(errs, "propose a change the founder approves") {
		t.Errorf("top-level help does not say what propose is: %q", errs)
	}
}

func TestProposeListPadsTheKindColumnForTheLongestKind(t *testing.T) {
	r := newRig(t)
	r.daemon(map[string]string{"proposal.list": `{"proposals":[
		{"id":1,"kind":"schedule","agent":"a.one","state":"open","requested_by":"x"},
		{"id":2,"kind":"team","agent":"b.two","state":"open","requested_by":"x"}]}`})
	out, _, _ := r.run(nil, "propose", "list")
	for _, row := range strings.Split(strings.TrimSpace(out), "\n") {
		if strings.Contains(row, "scheduleb") || strings.Contains(row, "schedulea.") {
			t.Errorf("kind runs into the next field: %q", row)
		}
	}
	rows := strings.Split(strings.TrimSpace(out), "\n")
	if len(rows) != 2 || strings.Index(rows[0], "a.one") != strings.Index(rows[1], "b.two") {
		t.Errorf("agent column does not align:\n%s", out)
	}
	if !strings.Contains(out, "workspace   b.two") {
		t.Errorf("a proposal of a workspace is not listed as one:\n%s", out)
	}
}

// hl propose run asks the founder to run a command for the asking agent, in --cwd or the folder it is typed in; list shows how it runs.
func TestProposeRunSendsTheCommandForTheAskingAgentAndListShowsItsRun(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{"proposal.propose": `{"accepted":true,"proposal":3,"said":"proposal 00000003 raised."}`,
		"proposal.list": `{"proposals":[
		{"id":3,"kind":"run","agent":"a.one","state":"approved","requested_by":"a.one","run":{"command":"rm -r build","cwd":"/w","risks":["delete"],"state":"failed","exit":1}},
		{"id":4,"kind":"run","agent":"a.one","state":"open","requested_by":"a.one","run":{"command":"ls","cwd":"/w","risks":[]}}]}`})
	for _, args := range [][]string{
		{"propose", "run", "rm -r build", "--cwd", "/w", "--why", "frees 2 GB"},
		{"propose", "run", "ls", "--why", "look"},
		{"propose", "run", "make upload", "--cwd", "/w", "--secret", "ASC_KEY", "--secret", "ASC_ID", "--why", "upload"},
	} {
		if out, errs, code := r.run(asAgent, args...); code != 0 || errs != "" || out == "" {
			t.Errorf("%v: %d %q %q", args, code, out, errs)
		}
	}
	for _, args := range [][]string{{"propose", "run", "ls"}, {"propose", "run", "--why", "w"}, {"propose", "run", "a", "b", "--why", "w"}} {
		if _, errs, code := r.run(asAgent, args...); code != 2 || !strings.Contains(errs, "arguments not understood") {
			t.Errorf("%v: %d %q", args, code, errs)
		}
	}
	root, _ := filepath.EvalSymlinks(r.root)
	want := []string{
		`proposal.propose {"args":{"command":"rm -r build","cwd":"/w","name":"a.one"},"kind":"run","why":"frees 2 GB"}`,
		`proposal.propose {"args":{"command":"ls","cwd":"` + root + `","name":"a.one"},"kind":"run","why":"look"}`,
		`proposal.propose {"args":{"command":"make upload","cwd":"/w","name":"a.one","secrets":["ASC_KEY","ASC_ID"]},"kind":"run","why":"upload"}`,
	}
	if got := sent(calls()); !reflect.DeepEqual(got, want) {
		t.Errorf("calls\n got  %v\n want %v", got, want)
	}
	out, _, _ := r.run(nil, "propose", "list")
	if !strings.Contains(out, "failed (exit 1) in /w: rm -r build  [delete]") || !strings.Contains(out, "not started in /w: ls\n") {
		t.Errorf("list:\n%s", out)
	}
}

func TestProposeSettingsAsksTheFounderForAnAgentsSettings(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{"proposal.propose": `{"accepted":true,"proposal":5,"said":"proposal 00000005 raised."}`})
	if out, errs, code := r.run(asAgent, "propose", "settings", "web", "effort=high", "--why", "the build installs"); code != 0 || errs != "" || out == "" {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	for _, c := range []struct {
		args []string
		errs string
	}{
		{[]string{"propose", "settings", "web", "effort=high"}, "--why"},
		{[]string{"propose", "settings", "web", "--why", "w"}, "arguments not understood"},
		{[]string{"propose", "settings", "web", "effort=high", "--workspace", "shop", "--why", "w"}, "not both"},
		{[]string{"propose", "settings", "web", "sandbox", "--why", "w"}, "is not key=value"},
	} {
		if _, errs, code := r.run(asAgent, c.args...); code != 2 || !strings.Contains(errs, c.errs) {
			t.Errorf("%v: %d %q", c.args, code, errs)
		}
	}
	if _, errs, code := r.run(asAgent, "propose", "settings", "agent_cap=2", "--workspace", "shop", "--why", "w"); code != 0 || errs != "" {
		t.Fatalf("a workspace's: %d %q", code, errs)
	}
	want := []string{`proposal.propose {"args":{"agent":"web","sets":{"effort":"high"}},"kind":"settings","why":"the build installs"}`,
		`proposal.propose {"args":{"sets":{"agent_cap":"2"},"workspace":"shop"},"kind":"settings","why":"w"}`}
	if got := sent(calls()); !reflect.DeepEqual(got, want) {
		t.Errorf("calls\n got  %v\n want %v", got, want)
	}
}

func TestProposeRulesAsksTheFounderForAWorkspacesRulesAndListShowsThem(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{"proposal.propose": `{"accepted":true,"proposal":7,"said":"proposal 00000007 raised."}`,
		"proposal.list": `{"proposals":[{"id":7,"kind":"rules","agent":"shop","state":"open","requested_by":"a.one","diff":"land_by: (none) -> @lander\nagent_cap: 2 -> (none)"}]}`})
	if out, errs, code := r.run(asAgent, "propose", "rules", "shop", "land_by=lander", "agent_cap=", "land_check=a=b c", "--comment", "42", "--why", "one lands"); code != 0 || errs != "" || out == "" {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	for _, c := range []struct {
		args []string
		errs string
	}{
		{[]string{"propose", "rules", "shop", "land_by=x"}, "--why"},
		{[]string{"propose", "rules", "shop", "--why", "w"}, "arguments not understood"},
		{[]string{"propose", "rules", "shop", "land_by", "--why", "w"}, "is not key=value"},
		{[]string{"propose", "rules", "shop", "land_by=a", "land_by=b", "--why", "w"}, "given twice"},
		{[]string{"propose", "rules", "shop", "land_by=a", "--comment", "x", "--why", "w"}, "the owner's comment number"},
	} {
		if _, errs, code := r.run(asAgent, c.args...); code != 2 || !strings.Contains(errs, c.errs) {
			t.Errorf("%v: %d %q", c.args, code, errs)
		}
	}
	want := []string{`proposal.propose {"args":{"comment":42,"name":"shop","sets":{"agent_cap":"","land_by":"lander","land_check":"a=b c"}},"kind":"rules","why":"one lands"}`}
	if got := sent(calls()); !reflect.DeepEqual(got, want) {
		t.Errorf("calls\n got  %v\n want %v", got, want)
	}
	if out, _, _ := r.run(nil, "propose", "list"); !strings.Contains(out, "  land_by: (none) -> @lander\n          agent_cap: 2 -> (none)\n") {
		t.Errorf("list:\n%s", out)
	}
}

// hl checks only the shape: which kinds there are and what each takes the daemon says.
func TestProposeSandboxAsksForOneEntryOfTheAgentsOwnList(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{"proposal.propose": `{"accepted":true,"proposal":6,"said":"proposal 00000006 raised."}`})
	for _, args := range [][]string{{"host", "pypi.org"}, {"command", "pnpm", "install"}, {"write", "~/.cargo"}, {"cert"}} {
		if out, errs, code := r.run(asAgent, append(append([]string{"propose", "sandbox"}, args...), "--why", "w")...); code != 0 || errs != "" || out == "" {
			t.Fatalf("%v: %d %q %q", args, code, out, errs)
		}
	}
	for _, c := range []struct {
		args []string
		errs string
	}{
		{[]string{"propose", "sandbox", "host", "pypi.org"}, "--why"},
		{[]string{"propose", "sandbox", "--why", "w"}, "arguments not understood"},
		{[]string{"propose", "sandbox", "cert", "--comment", "x", "--why", "w"}, "the owner's comment number"},
	} {
		if _, errs, code := r.run(asAgent, c.args...); code != 2 || !strings.Contains(errs, c.errs) {
			t.Errorf("%v: %d %q", c.args, code, errs)
		}
	}
	if out, errs, code := r.run(asAgent, "propose", "sandbox", "cert", "--comment", "42", "--why", "w"); code != 0 || errs != "" || out == "" {
		t.Fatalf("with a comment: %d %q %q", code, out, errs)
	}
	got := sent(calls())
	if len(got) != 5 || got[1] != `proposal.propose {"args":{"name":"a.one","sets":{"kind":"command","value":"pnpm install"}},"kind":"sandbox","why":"w"}` ||
		got[4] != `proposal.propose {"args":{"comment":42,"name":"a.one","sets":{"kind":"cert","value":""}},"kind":"sandbox","why":"w"}` {
		t.Errorf("calls %v", got)
	}
}

// A seat is no row of its own: its agent's row says how many of its seats are at work and on which tasks.
func TestTeamListsSeatsUnderTheirAgent(t *testing.T) {
	r := newRig(t)
	r.daemon(map[string]string{
		"team.get": `{"agents":[{"key":"a1","name":"one"},{"key":"a2","name":"ui"},{"key":"a3","name":"ui-2"},{"key":"a4","name":"ui-3"},{"key":"a5","name":"ui-4"}]}`,
		"agents.list": `{"agents":[{"key":"a2","started":true,"has_repo":true,"has_terminal":true,"status":{"state":"running"}},
			{"key":"a3","hired_from":"a2","hired_for":12},{"key":"a4","hired_from":"a2","hired_for":9},
			{"key":"a5","hired_from":"a2","task":{"id":7,"title":"reopened"}}]}`,
		"whoami": `{"caller":{"kind":"agent","name":"a1"}}`,
	})
	out, errs, code := r.run(asAgent, "team")
	if code != 0 || errs != "" {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	if !strings.Contains(out, "RUNNING (+2: T9, T12)") || strings.Contains(out, "ui-2") || strings.Contains(out, "ui-4") {
		t.Fatalf("team:\n%s", out)
	}
}
