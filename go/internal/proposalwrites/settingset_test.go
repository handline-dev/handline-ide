package proposalwrites

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

func (r *rig) settingSet(as, params, rid string) map[string]any {
	r.t.Helper()
	params = fmt.Sprintf(`{%s,"request_id":%q}`, params, rid)
	if as == "" {
		return r.call("setting.set", params)
	}
	return r.callAs(as, "setting.set", params)
}

func (r *rig) item(key, scope, name string) settingsreg.Item {
	r.t.Helper()
	d, _ := settingsreg.Lookup(key)
	target, err := r.e.Settings.Target(scope, name)
	if err != nil {
		r.t.Fatal(err)
	}
	it, err := r.e.Settings.Item(d, scope, target)
	if err != nil {
		r.t.Fatal(err)
	}
	return it
}

// asked is the answer to an agent's change: nothing is made, a proposal waits for the owner, and its id is returned.
func asked(t *testing.T, res map[string]any) string {
	t.Helper()
	m, _ := res["result"].(map[string]any)
	n, _ := m["proposal"].(float64)
	if m == nil || m["accepted"] != false || n == 0 || !strings.HasPrefix(fmt.Sprint(m["said"]), "Waiting for the owner: ") {
		t.Fatalf("not asked: %v", res)
	}
	return fmt.Sprintf("%08x", int64(n))
}

func accepted(t *testing.T, res map[string]any) {
	t.Helper()
	if m, _ := res["result"].(map[string]any); m["accepted"] != true {
		t.Fatalf("not accepted: %v", res)
	}
}

func TestAChangeIsRecordedWithWhoMadeItAndResetUndoesIt(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	accepted(t, r.settingSet("", `"key":"dev_mode","value":true`, "s1"))
	it := r.item("dev_mode", settingsreg.Cluster, "")
	if it.Value != true || !it.Differs || it.ChangedBy != actor.OwnerKey || it.ChangedAt == 0 {
		t.Fatalf("cluster: %+v", it)
	}
	accepted(t, r.settingSet("", `"key":"compact_at_task_end","agent":"bob","value":true`, "s2"))
	if it := r.item("compact_at_task_end", settingsreg.Agent, "bob"); it.Value != true || !it.Differs || it.ChangedBy != actor.OwnerKey {
		t.Fatalf("another agent's: %+v", it)
	}
	if it := r.item("compact_at_task_end", settingsreg.Cluster, ""); len(it.Differ) != 1 || it.Differ[0] != r.who("bob") {
		t.Fatalf("the cluster's differ: %+v", it.Differ)
	}
	accepted(t, r.settingSet("", `"key":"compact_at_task_end","agent":"bob","reset":true`, "s3"))
	if it := r.item("compact_at_task_end", settingsreg.Agent, "bob"); it.Value != false || it.Differs || it.ChangedBy != actor.OwnerKey {
		t.Fatalf("reset: %+v", it)
	}
	accepted(t, r.settingSet("", `"key":"effort","agent":"bob","value":"high"`, "s4"))
	accepted(t, r.settingSet("", `"key":"effort","agent":"bob","reset":true`, "s5"))
	if it := r.item("effort", settingsreg.Agent, "bob"); it.Value != it.Default || it.Differs {
		t.Fatalf("a field's reset: %+v", it)
	}
	accepted(t, r.settingSet("", `"key":"agent_cap","value":3`, "s6"))
	if it := r.item("agent_cap", settingsreg.Cluster, ""); !settingsreg.Same(it.Value, 3) || it.ChangedBy != actor.OwnerKey {
		t.Fatalf("a rule: %+v", it)
	}
	accepted(t, r.settingSet("", `"key":"agent_cap","reset":true`, "s7"))
	if it := r.item("agent_cap", settingsreg.Cluster, ""); it.Value != nil || it.Differs {
		t.Fatalf("a rule's reset: %+v", it)
	}
}

func TestTheUpdateChannelIsTheTeams(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	if it := r.item("update_channel", settingsreg.Cluster, ""); it.Value != nil {
		t.Fatalf("before any app told one: %+v", it)
	}
	accepted(t, r.settingSet("", `"key":"update_channel","value":"nightly"`, "c1"))
	if it := r.item("update_channel", settingsreg.Cluster, ""); it.Value != "nightly" || it.ChangedBy != actor.OwnerKey {
		t.Fatalf("set: %+v", it)
	}
	for i, p := range []string{`"value":"beta"`, `"reset":true`, `"device":"","value":"canary"`} {
		if d := errOf(t, r.settingSet("", `"key":"update_channel",`+p, fmt.Sprint("c2", i))); d["code"] != "bad_request" {
			t.Fatalf("%s: %v", p, d)
		}
	}
}

func TestSettingSetRefusesWhatTheSettingDoesNotTake(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	for i, p := range []string{`"key":"nope","value":1`, `"key":"push_sound","agent":"bob","value":true`, `"key":"push_sound"`,
		`"key":"push_sound","value":"loud"`, `"key":"repo","agent":"bob","reset":true`,
		`"key":"push_sound","value":true,"reset":true`, `"key":"sandbox","agent":"bob","value":"on"`} {
		if d := errOf(t, r.settingSet("alice", p, fmt.Sprintf("b%d", i))); d["code"] != "bad_request" {
			t.Errorf("%s: %v", p, d)
		}
	}
	if d := errOf(t, r.settingSet("alice", `"key":"effort","agent":"gone","value":"high"`, "b9")); d["code"] != "not_found" {
		t.Errorf("an agent that is not there: %v", d)
	}
	if d := errOf(t, r.settingSet("alice", `"key":"nope","value":1`, "b10")); d["unknown"] != "setting" {
		t.Errorf("an unknown key says so in its data: %v", d)
	}
	if d := errOf(t, r.settingSet("alice", `"key":"push_sound","value":"loud"`, "b11")); d["unknown"] != nil {
		t.Errorf("a known key with a bad value is no unknown setting: %v", d)
	}
}

// Every writer of a setting refuses through the registry's one check, in its words: a context limit below its bound (which only the
// registry knows) on setting.set, a settings proposal and a bundle's settings step, a mode_max no mode has on a workspace rule.
func TestEveryWriterRefusesThroughTheOneCheck(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	d, _ := settingsreg.Lookup("context_k")
	_, says := d.Check(settingsreg.Agent, int64(5))
	if says == "" {
		t.Fatal("the registry takes a context limit of 5")
	}
	if m := r.settingSet("", `"key":"context_k","agent":"bob","value":5`, "c0"); refusalOf(m) != says {
		t.Errorf("setting.set: %v", m)
	}
	if m := r.callAs("alice", "proposal.propose", `{"kind":"settings","args":{"agent":"bob","sets":{"context_k":"5"}},"why":"w","request_id":"c1"}`); !strings.Contains(fmt.Sprint(m), says) {
		t.Errorf("a settings proposal: %v", m)
	}
	if m := r.callAs("alice", "proposal.propose", `{"kind":"bundle","args":{"name":"1","changes":[{"kind":"settings","name":"bob","sets":{"context_k":"5"}}]},"why":"w","request_id":"c2"}`); !strings.Contains(fmt.Sprint(m), says) {
		t.Errorf("a bundle's settings step: %v", m)
	}
	mm, _ := settingsreg.Lookup(team.RuleModeMax)
	_, says = mm.Check(settingsreg.Workspace, "bypass")
	if m := r.call("setting.set", `{"key":"mode_max","value":"bypass","request_id":"c3"}`); says == "" || refusalOf(m) != says {
		t.Errorf("setting.set of a rule: %v", m)
	}
	if it := r.item("context_k", settingsreg.Agent, "bob"); settingsreg.Same(it.Value, 5) {
		t.Fatalf("written: %+v", it)
	}
}

// An agent's mode is shown as its sessions start with it: held down to its workspace's mode_max, set after the agent was made.
func TestAnAgentsModeIsShownUnderItsWorkspacesCap(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	accepted(t, r.settingSet("", `"key":"mode_max","value":"default"`, "c1"))
	if it := r.item("mode", settingsreg.Agent, "bob"); it.Value != "default" || it.Default != "default" || it.Differs {
		t.Fatalf("no mode of its own: %+v", it)
	}
	accepted(t, r.settingSet("", `"key":"mode","agent":"bob","value":"plan"`, "c2"))
	if it := r.item("mode", settingsreg.Agent, "bob"); it.Value != "plan" || !it.Differs {
		t.Fatalf("under the cap: %+v", it)
	}
	// A reset leaves the row no mode of its own: not the cap, which would outlast it.
	accepted(t, r.settingSet("", `"key":"mode","agent":"bob","reset":true`, "c3"))
	accepted(t, r.settingSet("", `"key":"mode_max","reset":true`, "c4"))
	if it := r.item("mode", settingsreg.Agent, "bob"); it.Value != team.DefaultMode || it.Differs {
		t.Fatalf("reset, then the cap gone: %+v", it)
	}
	// A mode the cap hides is still its own, so it can be reset.
	accepted(t, r.settingSet("", `"key":"mode","agent":"bob","value":"acceptEdits"`, "c5"))
	accepted(t, r.settingSet("", `"key":"mode_max","value":"default"`, "c6"))
	if it := r.item("mode", settingsreg.Agent, "bob"); it.Value != "default" || !it.Differs {
		t.Fatalf("over the cap: %+v", it)
	}
	accepted(t, r.settingSet("", `"key":"mode","agent":"bob","reset":true`, "c7"))
	if it := r.item("mode", settingsreg.Agent, "bob"); it.Differs {
		t.Fatalf("reset under the cap: %+v", it)
	}
}

// Every change an agent makes of a setting, at any scope and in either direction, takes the owner's OK; the owner's own is written.
func TestAnAgentsChangeOfAnySettingTakesTheOwnersOK(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	changes := []string{`"key":"sandbox","agent":"bob","value":true`, `"key":"review_required","value":true`, `"key":"mode","agent":"bob","value":"plan"`,
		`"key":"tools_deny","value":["WebFetch"]`, `"key":"sandbox","agent":"bob","value":false`, `"key":"review_required","reset":true`,
		`"key":"sandbox_allow","agent":"bob","value":"2026-01-02 host pypi.org"`, `"key":"push_sound","value":false`,
		`"key":"effort","agent":"alice","value":"high"`, `"key":"icon","workspace":"bob","value":"rocket"`, `"key":"env.TOKEN","value":"x"`}
	for i, p := range changes {
		res := r.settingSet("alice", p, fmt.Sprintf("a%d", i))
		if strings.Contains(p, `"key":"sandbox_allow"`) { // one entry of an agent's list is asked by its own spelling
			if d := errOf(t, res); !strings.Contains(fmt.Sprint(d["reason"]), "hl propose sandbox <kind>") {
				t.Errorf("%s: the ask: %v", p, d)
			}
			continue
		}
		e, _ := res["error"].(map[string]any)
		if d, _ := e["data"].(map[string]any); d != nil && d["gate"] == "proposal" && strings.Contains(fmt.Sprint(d["reason"]), "already so") {
			continue // asked for what is so already: nothing to ask
		}
		pid := asked(t, res)
		if v := r.e.ProposalView(pid); v["state"] != "open" || v["kind"] != "settings" {
			t.Errorf("%s: the card: %v", p, v)
		}
	}
	if it := r.item("sandbox", settingsreg.Agent, "bob"); it.Differs {
		t.Fatalf("a refused change was written: %+v", it)
	}
	for i, p := range changes[:4] {
		accepted(t, r.settingSet("", p, fmt.Sprintf("f%d", i)))
	}
	if it := r.item("sandbox", settingsreg.Agent, "bob"); it.Value != true || it.ChangedBy != actor.OwnerKey {
		t.Fatalf("the owner's change: %+v", it)
	}
	if v := r.e.ProposalView(asked(t, r.settingSet("alice", `"key":"dev_mode","value":true`, "cl"))); v["diff"] != "dev_mode: off -> on" {
		t.Errorf("a cluster value's card: %v", v)
	}
}

// The owner's comment on an open task the agent holds approves one settings proposal that names it, applied at once; setting.set from
// an agent takes no comment.
func TestAnOwnersCommentApprovesOneSettingsProposalOnce(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	tid, err := db.NewTask(r.db, "t", r.who("alice"), actor.OwnerKey, 0, 2, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.NewTask(r.db, "u", r.who("bob"), actor.OwnerKey, 0, 2, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	theirs := r.ownersComment(tid, "raise bob's effort")
	agents, _ := db.AddComment(r.db, tid, r.who("bob"), "raise it")
	elsewhere := r.ownersComment(other, "raise it")
	forged, _ := db.AddComment(r.db, tid, actor.OwnerKey, "raise it") // a row an agent wrote straight into the board
	ask := func(mid int64, rid string) map[string]any {
		return r.callAs("alice", "proposal.propose", fmt.Sprintf(`{"kind":"settings","args":{"agent":"bob","sets":{"effort":"high"},"comment":%d},"why":"asked","request_id":%q}`, mid, rid))
	}
	if d := errOf(t, ask(forged, "c9")); !strings.Contains(fmt.Sprint(d["reason"]), "not a comment the owner wrote here") {
		t.Errorf("a comment row with the owner as its author, which the owner never wrote: %v", d)
	}
	for i, mid := range []int64{agents, elsewhere} {
		if d := errOf(t, ask(mid, fmt.Sprintf("c%d", i+1))); d["gate"] != "founder" {
			t.Errorf("comment %d: %v", mid, d)
		}
	}
	if _, err := r.db.Exec("UPDATE tasks SET done_at = 1 WHERE id = ?", tid); err != nil {
		t.Fatal(err)
	}
	if d := errOf(t, ask(theirs, "c4")); d["gate"] != "founder" {
		t.Errorf("a comment on a finished task: %v", d)
	}
	if _, err := r.db.Exec("UPDATE tasks SET done_at = NULL WHERE id = ?", tid); err != nil {
		t.Fatal(err)
	}
	asked(t, r.settingSet("alice", fmt.Sprintf(`"key":"effort","agent":"bob","value":"high","comment":%d`, theirs), "c5")) // asked, not approved by it
	m := ask(theirs, "c6")
	res, _ := m["result"].(map[string]any)
	if res == nil || !strings.Contains(fmt.Sprint(res["said"]), "applied") {
		t.Fatalf("not applied: %v", m)
	}
	if it := r.item("effort", settingsreg.Agent, "bob"); it.Value != "high" || it.ChangedBy != r.who("alice") {
		t.Fatalf("not written: %+v", it)
	}
	n, _ := res["proposal"].(float64)
	if v := r.e.ProposalView(fmt.Sprintf("%08x", int64(n))); v["state"] != "approved" || v["comment"] != theirs {
		t.Fatalf("%v", v)
	}
	accepted(t, r.settingSet("", `"key":"effort","agent":"bob","value":"low"`, "c7"))
	if err := os.Remove(r.e.path(fmt.Sprintf("%08x", int64(n)))); err != nil { // a draft file is any agent's to delete
		t.Fatal(err)
	}
	if d := errOf(t, ask(theirs, "c8")); !strings.Contains(fmt.Sprint(d["reason"]), "a comment approves one proposal") {
		t.Errorf("a comment approved a second proposal: %v", d)
	}
}

// A comment's text is never read, so the owner's remark on an agent's task approves no change of what a session may run, read or reach,
// in any spelling: the proposal waits for the owner as one raised without it, and the comment is still theirs to approve a plain one by.
func TestAnOwnersCommentApprovesNoChangeOfWhatASessionMayDo(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	xdir, err := (team.Accounts{Home: r.home}).Add("cx", "codex")
	if err != nil {
		t.Fatal(err)
	}
	cache := `{"models":[{"slug":"gpt-6-luna","visibility":"list","default_reasoning_level":"medium","supported_reasoning_levels":[{"effort":"medium"}]}]}`
	if err := os.WriteFile(xdir+"/models_cache.json", []byte(cache), 0o644); err != nil {
		t.Fatal(err)
	}
	tid, err := db.NewTask(r.db, "t", r.who("alice"), actor.OwnerKey, 0, 2, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	remark := r.ownersComment(tid, "why is the build red?")
	accepted(t, r.settingSet("", `"key":"sandbox","agent":"alice","value":true`, "w-on"))
	accepted(t, r.settingSet("", `"key":"mode","agent":"alice","value":"plan"`, "w-plan"))
	before := r.settingsText("alice")
	for i, c := range []struct{ kind, args, keys string }{
		{kind: "settings", args: `"agent":"alice","sets":{"sandbox":"off"}`, keys: "sandbox"},
		{kind: "settings", args: `"agent":"alice","sets":{"mode":"auto"}`, keys: "mode"},
		{kind: "settings", args: `"agent":"alice","sets":{"browser":"chrome","effort":"high"}`, keys: "browser"},
		{kind: "settings", args: `"agent":"alice","sets":{"env.PATH":"/tmp/bin"}`, keys: "env.PATH"},
		{kind: "settings", args: `"agent":"alice","sets":{"model":"gpt-6-luna"}`, keys: "model to another tool"},
		{kind: "settings", args: `"sets":{"dev_mode":"on"}`, keys: "dev_mode"},
		{kind: "settings", args: `"workspace":"bob","sets":{"mode_max":"auto"}`, keys: "mode_max"},
		{kind: "settings", args: `"agent":"alice","sets":{},"resets":["sandbox"]`, keys: "sandbox"},
		{kind: "settings", args: `"workspace":"bob","sets":{"session_mode":"terminal"}`, keys: "session_mode"},
		{kind: "rules", args: `"name":"bob","sets":{"review_required":"off","tools_deny":"Bash"}`, keys: "review_required, tools_deny"},
		{kind: "sandbox", args: `"name":"alice","sets":{"kind":"command","value":"pnpm install"}`, keys: "sandbox_allow"},
	} {
		m := r.callAs("alice", "proposal.propose", fmt.Sprintf(`{"kind":%q,"args":{%s,"comment":%d},"why":"asked","request_id":"w%d"}`, c.kind, c.args, remark, i))
		res, _ := m["result"].(map[string]any)
		n, _ := res["proposal"].(float64)
		if res == nil || !strings.HasSuffix(fmt.Sprint(res["said"]), "A comment approves no change of "+c.keys+": the owner decides this one on the proposal itself.") {
			t.Errorf("%s %s: %v", c.kind, c.args, m)
			continue
		}
		if v := r.e.ProposalView(fmt.Sprintf("%08x", int64(n))); v["state"] != "open" || v["comment"] != nil {
			t.Errorf("%s %s: decided, or kept the comment: %v", c.kind, c.args, v)
		}
	}
	if after := r.settingsText("alice"); after != before {
		t.Fatalf("written with no decision of the owner's:\n%s", after)
	}
	if it := r.item("dev_mode", settingsreg.Cluster, ""); it.Value != false {
		t.Fatalf("dev_mode: %+v", it)
	}
	m := r.callAs("alice", "proposal.propose", fmt.Sprintf(`{"kind":"settings","args":{"agent":"alice","sets":{"model":"opus","effort":"high"},"comment":%d},"why":"asked","request_id":"w-plain"}`, remark))
	if res, _ := m["result"].(map[string]any); res == nil || !strings.Contains(fmt.Sprint(res["said"]), "applied") {
		t.Fatalf("a plain setting, by the comment no other proposal used: %v", m)
	}
}

// A reset asks for a setting's own value at its scope to go, so the wider one applies; the card shows the default it falls back to.
func TestASettingsProposalResetsAKeyToItsDefault(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	accepted(t, r.settingSet("", `"key":"effort","agent":"bob","value":"high"`, "c0"))
	m := r.callAs("alice", "proposal.propose", `{"kind":"settings","args":{"agent":"bob","sets":{},"resets":["effort"]},"why":"back","request_id":"r1"}`)
	res, _ := m["result"].(map[string]any)
	if res == nil {
		t.Fatalf("not raised: %v", m)
	}
	n, _ := res["proposal"].(float64)
	v := r.e.ProposalView(fmt.Sprintf("%08x", int64(n)))
	def := r.item("effort", settingsreg.Agent, "bob").Default
	if v["diff"] != fmt.Sprintf("effort: high -> default %v", def) {
		t.Fatalf("%v", v)
	}
	if d := r.decide(int64(n), "approve", fmt.Sprint(v["subject"]), "r2"); d["result"] == nil {
		t.Fatalf("%v", d)
	}
	if it := r.item("effort", settingsreg.Agent, "bob"); it.Differs {
		t.Fatalf("not reset: %+v", it)
	}
	for says, args := range map[string]string{"named twice": `"sets":{"effort":"low"},"resets":["effort"]`, "already so": `"resets":["effort"]`,
		"hl propose secret OPENAI_API_KEY": `"sets":{"OPENAI_API_KEY":"x"}`} {
		m := r.callAs("alice", "proposal.propose", `{"kind":"settings","args":{"agent":"bob",`+args+`},"why":"w","request_id":"`+says+`"}`)
		if !strings.Contains(refusalOf(m), says) {
			t.Errorf("%s: %v", says, m)
		}
	}
}

func TestAnEnvironmentVariableTakesItsNarrowestValueAndResetFallsBackToTheWiderOne(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bob := r.who("bob")
	ws, ok, err := team.AgentWorkspace(r.db, bob)
	if err != nil || !ok {
		t.Fatalf("bob's workspace: %v %v", ok, err)
	}
	var wsName string
	if err := r.db.QueryRow("SELECT name FROM workspaces WHERE id = ?", ws).Scan(&wsName); err != nil {
		t.Fatal(err)
	}
	asked(t, r.settingSet("alice", `"key":"env.PORT","value":"1"`, "e0")) // not set without the founder's OK
	accepted(t, r.settingSet("", `"key":"env.PORT","value":"1"`, "e1"))
	accepted(t, r.settingSet("", `"key":"env.NODE_ENV","value":"production"`, "e2"))
	accepted(t, r.settingSet("", fmt.Sprintf(`"key":"env.PORT","workspace":%q,"value":"2"`, wsName), "e3"))
	accepted(t, r.settingSet("", `"key":"env.PORT","agent":"bob","value":"3"`, "e4"))
	env := func(agent string) map[string]string {
		t.Helper()
		layers, err := team.EnvLayers(r.db, agent)
		if err != nil {
			t.Fatal(err)
		}
		given := map[string]string{}
		for _, m := range layers {
			maps.Copy(given, m)
		}
		return given
	}
	if m := env(bob); m["PORT"] != "3" || m["NODE_ENV"] != "production" {
		t.Fatalf("the agent's own value wins: %v", m)
	}
	if it := r.item("env.PORT", settingsreg.Agent, "bob"); it.Value != "3" || it.Default != "2" || !it.Differs || it.Group != settingsreg.EnvGroup {
		t.Fatalf("bob's item: %+v", it)
	}
	accepted(t, r.settingSet("", `"key":"env.PORT","agent":"bob","reset":true`, "e5"))
	if m := env(bob); m["PORT"] != "2" {
		t.Fatalf("reset falls back to the workspace's: %v", m)
	}
	accepted(t, r.settingSet("", fmt.Sprintf(`"key":"env.PORT","workspace":%q,"reset":true`, wsName), "e6"))
	if m := env(bob); m["PORT"] != "1" {
		t.Fatalf("then the cluster's: %v", m)
	}
	accepted(t, r.settingSet("", `"key":"env.PORT","reset":true`, "e7"))
	if _, has := env(bob)["PORT"]; has {
		t.Fatalf("a cluster reset removes it")
	}
	items, err := r.e.Settings.Items(settingsreg.Agent, bob)
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, it := range items {
		if it.Group == settingsreg.EnvGroup {
			listed = append(listed, it.Key)
		}
	}
	if fmt.Sprint(listed) != "[env.NODE_ENV]" {
		t.Fatalf("the agent's list: %v", listed)
	}
	if m := r.settingSet("", `"key":"env.HANDLINE_AGENT","value":"x"`, "e8"); m["error"] == nil {
		t.Fatalf("Handline's own variables are not settings: %v", m)
	}
}

// A variable set, listed or reset on a helper is its agent's, which the helper's sessions are given, and so is who changed it.
func TestAVariableSetOnAHelperIsItsAgents(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bob := r.who("bob")
	seat, err := team.NewSeat(r.db, bob, 1)
	if err != nil {
		t.Fatal(err)
	}
	accepted(t, r.settingSet("", `"key":"env.AGENTS","agent":"bob","value":"x"`, "h1"))
	accepted(t, r.settingSet("", fmt.Sprintf(`"key":"env.SEATS","agent":%q,"value":"3"`, seat), "h2"))
	for _, who := range []string{bob, seat} {
		items, err := r.e.Settings.Items(settingsreg.Agent, who)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]any{}
		for _, it := range items {
			if it.Group == settingsreg.EnvGroup && it.Differs && it.ChangedBy != "" {
				got[it.Label] = it.Value
			}
		}
		if len(got) != 2 || got["AGENTS"] != "x" || got["SEATS"] != "3" {
			t.Errorf("%s lists %v: want AGENTS=x and SEATS=3, each with who set it", who, got)
		}
	}
	if own, err := team.EnvAt(r.db, settingsreg.Agent, bob); err != nil || own["SEATS"] != "3" {
		t.Errorf("kept for the agent: %v %v", own, err)
	}
	accepted(t, r.settingSet("", fmt.Sprintf(`"key":"env.AGENTS","agent":%q,"reset":true`, seat), "h3"))
	if own, err := team.EnvAt(r.db, settingsreg.Agent, bob); err != nil || len(own) != 1 {
		t.Errorf("after a reset on the helper the agent keeps %v %v: want SEATS alone", own, err)
	}
}

// Who changed a setting set on a helper is kept where its value is: its agent's for most, the helper's own for a model it holds itself.
func TestWhoChangedASettingOnAHelperIsKeptWhereItsValueIs(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bob := r.who("bob")
	seat, err := team.NewSeat(r.db, bob, 1)
	if err != nil {
		t.Fatal(err)
	}
	accepted(t, r.settingSet("", fmt.Sprintf(`"key":"context_k","agent":%q,"value":150`, seat), "c1"))
	accepted(t, r.settingSet("", fmt.Sprintf(`"key":"model","agent":%q,"value":"claude-sonnet-4-5"`, seat), "m1"))
	changed := func(who, key string) string {
		items, err := r.e.Settings.Items(settingsreg.Agent, who)
		if err != nil {
			t.Fatal(err)
		}
		for _, it := range items {
			if it.Key == key {
				return it.ChangedBy
			}
		}
		t.Fatalf("%s lists no %s", who, key)
		return ""
	}
	if at, of := changed(bob, "context_k"), changed(seat, "context_k"); at == "" || at != of {
		t.Errorf("context_k changed by %q at the agent and %q at the helper: want the same, set", at, of)
	}
	if at, of := changed(bob, "model"), changed(seat, "model"); at != "" || of == "" {
		t.Errorf("model changed by %q at the agent and %q at the helper: want the helper's alone", at, of)
	}
	if err := settingsreg.Record(r.db, settingsreg.Agent, seat, "repo", "p9", 1); err != nil {
		t.Fatal(err)
	}
	if at, of := changed(bob, "repo"), changed(seat, "repo"); at != "" || of != "p9" {
		t.Errorf("repo changed by %q at the agent and %q at the helper: want the helper's alone", at, of)
	}
}

// The agents that differ at the cluster leave out a helper for a value that is its agent's, and list one whose own model differs.
func TestTheClusterDifferListsAHelperOnlyForItsOwnValue(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bob := r.who("bob")
	seat, err := team.NewSeat(r.db, bob, 1)
	if err != nil {
		t.Fatal(err)
	}
	accepted(t, r.settingSet("", `"key":"compact_at_task_end","agent":"bob","value":true`, "d1"))
	accepted(t, r.settingSet("", `"key":"env.X","agent":"bob","value":"1"`, "d2"))
	for _, key := range []string{"compact_at_task_end", "env.X"} {
		if got := r.item(key, settingsreg.Cluster, "").Differ; len(got) != 1 || got[0] != bob {
			t.Errorf("%s differs at %v: want the agent alone", key, got)
		}
	}
	accepted(t, r.settingSet("", fmt.Sprintf(`"key":"model","agent":%q,"value":"claude-sonnet-4-5"`, seat), "d3"))
	if got := r.item("model", settingsreg.Cluster, "").Differ; len(got) != 1 || got[0] != seat {
		t.Errorf("model differs at %v: want the helper alone", got)
	}
}

// An agent's look is set of the parts there are only, and a reset takes it away for the daemon to give one again.
func TestALookIsSetOfItsPartsAndResetClearsIt(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	if d := errOf(t, r.settingSet("bob", `"key":"look","agent":"bob","value":"nobody/teal/navy"`, "l1")); d["code"] == nil {
		t.Fatalf("a head nobody has: %v", d)
	}
	accepted(t, r.settingSet("", `"key":"look","agent":"bob","value":"beanie/teal/navy"`, "l2"))
	if it := r.item("look", settingsreg.Agent, "bob"); it.Value != "beanie/teal/navy" || !it.Differs {
		t.Fatalf("set: %+v", it)
	}
	accepted(t, r.settingSet("", `"key":"look","agent":"bob","reset":true`, "l3"))
	if it := r.item("look", settingsreg.Agent, "bob"); it.Value != nil || it.Differs {
		t.Fatalf("reset: %+v", it)
	}
}

// A machine's cellular_limit and cpu_limit_pct are settings the owner sets; an agent's change of either takes the owner's OK, and a member sets
// nothing else.
func TestSettingSetSetsAMachinesLimits(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	if _, err := r.db.Exec("INSERT INTO nodes(id, person, joined_at, cpu_limit_pct) VALUES('n2', NULL, 1, 50)"); err != nil {
		t.Fatal(err)
	}
	type call struct {
		person string
		cell   *bool
		pct    *int64
	}
	var got []call
	var shares []*string
	r.e.SetNode = func(node string, c *rpc.Conn, set devices.NodeSet) error {
		person := c.Caller.Key
		if set.Share != nil {
			shares = append(shares, set.Share)
			_, err := r.db.Exec("UPDATE nodes SET share = NULLIF(?, '') WHERE id = ?", *set.Share, node)
			return err
		}
		got = append(got, call{person, set.CellularLimit, set.CPULimit})
		var cpu any
		if set.CPULimit != nil && *set.CPULimit > 0 {
			cpu = *set.CPULimit
		}
		if set.CellularLimit != nil {
			_, err := r.db.Exec("UPDATE nodes SET cellular_limit = ? WHERE id = ?", *set.CellularLimit, node)
			return err
		}
		_, err := r.db.Exec("UPDATE nodes SET cpu_limit_pct = ? WHERE id = ?", cpu, node)
		return err
	}
	accepted(t, r.settingSet("", `"key":"share","device":"n2","value":"team"`, "l1"))
	if it := r.item("share", settingsreg.Device, "n2"); it.Value != "team" || it.Default != "off" || it.ChangedBy != actor.OwnerKey {
		t.Fatalf("share: %+v", it)
	}
	accepted(t, r.settingSet("", `"key":"share","device":"n2","reset":true`, "l2"))
	if it := r.item("share", settingsreg.Device, "n2"); it.Value != "off" || it.Differs || len(shares) != 2 || *shares[1] != "" {
		t.Fatalf("share reset: %+v %v", it, shares)
	}
	accepted(t, r.settingSet("", `"key":"cellular_limit","device":"n2","value":false`, "o1"))
	accepted(t, r.settingSet("", `"key":"cpu_limit_pct","device":"n2","value":25`, "o2"))
	if len(got) != 2 || got[0].person != actor.OwnerKey || *got[0].cell || *got[1].pct != 25 {
		t.Fatalf("written: %+v", got)
	}
	if m := r.settingSet("", `"key":"cellular_limit","device":"n2","value":false`, "o3"); !strings.Contains(fmt.Sprint(m["result"]), "so already") || len(got) != 2 {
		t.Fatalf("off again is no change: %v %+v", m, got)
	}
	if it := r.item("cellular_limit", settingsreg.Device, "n2"); it.Value != false || !it.Differs || it.ChangedBy != actor.OwnerKey {
		t.Fatalf("cellular_limit: %+v", it)
	}
	for i, p := range []string{`"key":"cellular_limit","device":"n2","value":true`, `"key":"cellular_limit","device":"n2","reset":true`,
		`"key":"cpu_limit_pct","device":"n2","value":75`, `"key":"cpu_limit_pct","device":"n2","value":50`, `"key":"cpu_limit_pct","device":"n2","reset":true`} {
		asked(t, r.settingSet("alice", p, fmt.Sprintf("w%d", i)))
	}
	if d := errOf(t, r.settingSet("alice", `"key":"cpu_limit_pct","device":"n2","value":40`, "b1")); d["code"] != "bad_request" {
		t.Errorf("a limit it does not take: %v", d)
	}
	accepted(t, r.settingSet("", `"key":"cpu_limit_pct","device":"n2","reset":true`, "f1"))
	if it := r.item("cpu_limit_pct", settingsreg.Device, "n2"); !settingsreg.Same(it.Value, int64(90)) || it.Differs || len(got) != 3 || *got[2].pct != 0 {
		t.Fatalf("a reset is the default: %+v %+v", it, got)
	}
	member := &rpc.Conn{Caller: rpc.Caller{Role: "member", Kind: "device", Person: "p2"}}
	_, err := r.e.settingSetMethod(member, map[string]any{"key": "icon", "workspace": "alice", "value": "rocket"})
	if re := (*rpc.Error)(nil); !errors.As(err, &re) || re.Data["gate"] != "role" {
		t.Fatalf("a member set a workspace's icon: %v", err)
	}
}

// A pick of own_tasks is written even when the machine has that value already, since it also ends a Solo on another one.
func TestAPickOfOwnTasksIsWrittenThoughItStays(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	if _, err := r.db.Exec("INSERT INTO nodes(id, person, joined_at) VALUES('n2', NULL, 1)"); err != nil {
		t.Fatal(err)
	}
	var got []string
	r.e.SetNode = func(_ string, _ *rpc.Conn, set devices.NodeSet) error {
		got = append(got, *set.OwnTasks)
		return nil
	}
	accepted(t, r.settingSet("", `"key":"own_tasks","device":"n2","value":"together"`, "s1"))
	accepted(t, r.settingSet("", `"key":"own_tasks","device":"n2","reset":true`, "s2"))
	if !slices.Equal(got, []string{"together", ""}) {
		t.Fatalf("written: %q", got)
	}
}

// A person's account_split is theirs alone: they set it, the owner sets no other person's, an agent asks for none, and setting it tells
// each of their accounts again.
func TestAPersonsAccountSplitIsSetOnlyByThem(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	for _, q := range []sqltext.SQL{"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Mina', 'member', 0)",
		"INSERT INTO accounts(name, owner, created_at) VALUES('mine', '" + actor.OwnerKey + "', 0), ('hers', 'p2', 0)"} {
		if _, err := r.db.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	var told []string
	r.e.AccountChanged = func(a string) { told = append(told, a) }
	if it := r.item("account_split", settingsreg.Person, actor.OwnerKey); it.Value != "manual" || it.Differs {
		t.Fatalf("none of their own is manual: %+v", it)
	}
	accepted(t, r.settingSet("", `"key":"account_split","person":"`+actor.OwnerKey+`","value":"auto"`, "s1"))
	if it := r.item("account_split", settingsreg.Person, actor.OwnerKey); it.Value != "auto" || !it.Differs || it.ChangedBy != actor.OwnerKey ||
		fmt.Sprint(told) != "[mine]" {
		t.Fatalf("set: %+v %v", it, told)
	}
	if d := errOf(t, r.settingSet("", `"key":"account_split","person":"p2","value":"auto"`, "s2")); d["gate"] != "person" {
		t.Fatalf("the owner set another person's: %v", d)
	}
	if pid := asked(t, r.settingSet("alice", `"key":"account_split","person":"`+actor.OwnerKey+`","value":"manual"`, "s3")); pid == "" {
		t.Fatal("an agent's ask raised no proposal")
	}
	if it := r.item("account_split", settingsreg.Person, actor.OwnerKey); it.Value != "auto" {
		t.Fatalf("an agent set it: %+v", it)
	}
	if d := errOf(t, r.settingSet("", `"key":"account_split","person":"`+actor.OwnerKey+`","value":"sometimes"`, "s4")); d["code"] != "bad_request" {
		t.Fatalf("a value it does not take: %v", d)
	}
	if d := errOf(t, r.settingSet("", `"key":"account_split","value":"auto"`, "s5")); d["code"] != "bad_request" {
		t.Fatalf("set at the cluster: %v", d)
	}
	if it := r.item("account_split", settingsreg.Person, "p2"); it.Value != "manual" {
		t.Fatalf("one person's value is another's: %+v", it)
	}
}

// An account's row is set at the account scope, with account.set's checks; an agent's pause or resume takes the owner's OK, and a
// reset puts each value back.
func TestAnAccountsValuesAreSettingsTheOwnerSets(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	if err := os.MkdirAll(teamtest.AccountDir(t, r.home, "main"), 0o755); err != nil {
		t.Fatal(err)
	}
	accepted(t, r.settingSet("", `"key":"label","account":"main","value":"Work"`, "a1"))
	if it := r.item("label", settingsreg.Account, "main"); it.Value != "Work" || !it.Differs || it.ChangedBy != actor.OwnerKey {
		t.Fatalf("label: %+v", it)
	}
	if res := r.settingSet("", `"key":"label","account":"main","value":"Work "`, "a1b"); !strings.Contains(fmt.Sprint(res["result"]), "is so already") ||
		r.item("label", settingsreg.Account, "main").ChangedBy != actor.OwnerKey {
		t.Fatalf("a label equal once trimmed changed it: %v", res)
	}
	accepted(t, r.settingSet("", `"key":"cycle_end","account":"main","value":"2030-01-31"`, "a2"))
	if it := r.item("cycle", settingsreg.Account, "main"); it.Value != true {
		t.Fatalf("an end day turns the cycle on: %+v", it)
	}
	if res := r.settingSet("", `"key":"cycle_end","account":"main","value":"2030-01-31"`, "a2b"); !strings.Contains(fmt.Sprint(res["result"]), "is so already") ||
		r.item("cycle_end", settingsreg.Account, "main").ChangedBy != actor.OwnerKey {
		t.Fatalf("the same value again changed it: %v", res)
	}
	accepted(t, r.settingSet("", `"key":"cycle_end","account":"main","reset":true`, "a2c"))
	if it := r.item("cycle", settingsreg.Account, "main"); it.Value != false || it.ChangedBy != actor.OwnerKey {
		t.Fatalf("no last day leaves the cycle on: %+v", it)
	}
	accepted(t, r.settingSet("", `"key":"plan_fee","account":"main","value":19.5`, "a3"))
	if it := r.item("plan_fee", settingsreg.Account, "main"); !settingsreg.Same(it.Value, 19.5) {
		t.Fatalf("plan fee: %+v", it)
	}
	for _, bad := range []string{`"key":"cycle_end","account":"main","value":"soon"`, `"key":"plan_fee","account":"main","value":-1`,
		`"key":"label","account":"main","value":"two\nlines"`, `"key":"label","account":"nobody","value":"X"`} {
		if res := r.settingSet("", bad, "bad"); res["error"] == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	asked(t, r.settingSet("alice", `"key":"paused","account":"main","value":true`, "a4a"))
	accepted(t, r.settingSet("", `"key":"paused","account":"main","value":true`, "a4"))
	asked(t, r.settingSet("alice", `"key":"paused","account":"main","value":false`, "a5"))
	asked(t, r.settingSet("alice", `"key":"paused","account":"main","reset":true`, "a5b"))
	accepted(t, r.settingSet("", `"key":"paused","account":"main","reset":true`, "a6"))
	accepted(t, r.settingSet("", `"key":"label","account":"main","reset":true`, "a7"))
	accepted(t, r.settingSet("", `"key":"plan_fee","account":"main","reset":true`, "a8"))
	for _, k := range []string{"paused", "label", "plan_fee"} {
		if it := r.item(k, settingsreg.Account, "main"); it.Differs {
			t.Errorf("%s after its reset: %+v", k, it)
		}
	}
}

// An agent's change is asked as its refusal says: that ask raises a proposal, and the founder's Allow sets it.
func TestAnAgentsChangeIsAskedAsTheRefusalSaysAndSetByTheFoundersAllow(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	accepted(t, r.settingSet("", `"key":"sandbox","agent":"bob","value":true`, "f0"))
	pid := asked(t, r.settingSet("alice", `"key":"sandbox","agent":"bob","value":false`, "w0"))
	var n int64
	if _, err := fmt.Sscanf(pid, "%x", &n); err != nil {
		t.Fatal(err)
	}
	v := r.e.ProposalView(pid)
	if v["diff"] != "sandbox: on -> off" {
		t.Fatalf("the card reads %q", v["diff"])
	}
	if it := r.item("sandbox", settingsreg.Agent, "bob"); it.Value != true {
		t.Fatalf("set before the founder decided: %+v", it)
	}
	if out := r.decide(int64(n), "approve", fmt.Sprint(v["subject"]), "a0"); out["result"] == nil {
		t.Fatalf("%v", out)
	}
	if it := r.item("sandbox", settingsreg.Agent, "bob"); it.Value != false || it.ChangedBy != r.who("alice") {
		t.Fatalf("the founder's Allow, the proposer's change: %+v", it)
	}
	if m := r.callAs("alice", "proposal.propose", `{"kind":"settings","args":{"sets":{"no_such_key":"1"}},"why":"w","request_id":"p1"}`); !strings.Contains(fmt.Sprint(m), "no_such_key is not a setting") {
		t.Fatalf("%v", m)
	}
}

// Where a settings proposal sets is part of what the founder approves: a draft whose scope or name is edited after the card was read is
// refused, and nothing is set.
func TestAnAllowSetsOnlyWhereTheCardSaid(t *testing.T) {
	t.Parallel()
	for i, edit := range []func(p *Prop){
		func(p *Prop) { p.set("name", "alice") },
		func(p *Prop) { p.set("scope", settingsreg.Cluster); p.pop("name") },
	} {
		r := newRig(t)
		accepted(t, r.settingSet("", `"key":"compact_at_task_end","value":true`, "f"))
		for j, who := range []string{"bob", "alice"} {
			accepted(t, r.settingSet("", fmt.Sprintf(`"key":"compact_at_task_end","agent":%q,"value":true`, who), fmt.Sprintf("f%d", j)))
		}
		m := r.callAs("alice", "proposal.propose", `{"kind":"settings","args":{"agent":"bob","sets":{"compact_at_task_end":"off"}},"why":"w","request_id":"p0"}`)
		res, _ := m["result"].(map[string]any)
		if res == nil {
			t.Fatalf("not raised: %v", m)
		}
		n, _ := res["proposal"].(float64)
		pid := fmt.Sprintf("%08x", int64(n))
		v := r.e.ProposalView(pid)
		p, err := r.e.load(pid)
		if err != nil || p.subject() != v["subject"] {
			t.Fatalf("the card's subject is not the draft's: %v", err)
		}
		edit(p)
		if err := r.e.save(p); err != nil {
			t.Fatal(err)
		}
		if out := r.decide(int64(n), "approve", fmt.Sprint(v["subject"]), fmt.Sprintf("a%d", i)); !strings.Contains(fmt.Sprint(out), "changed after you read it") {
			t.Errorf("edit %d: approved: %v", i, out)
		}
		for _, who := range []string{"bob", "alice"} {
			if it := r.item("compact_at_task_end", settingsreg.Agent, who); it.Value != true {
				t.Errorf("edit %d: %s set: %+v", i, who, it)
			}
		}
		if it := r.item("compact_at_task_end", settingsreg.Cluster, ""); it.Value != true {
			t.Errorf("edit %d: the cluster set: %+v", i, it)
		}
	}
}

// A model of another tool moves the agent to it in the one write, refused while the agent has no account of that tool it may run on; a
// model of no tool is refused with the reason.
func TestAModelOfAnotherToolMovesTheAgentOnlyToAToolItMayUse(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	xdir, err := (team.Accounts{Home: r.home}).Add("cx", "codex")
	if err != nil {
		t.Fatal(err)
	}
	cache := `{"models":[{"slug":"gpt-6-luna","visibility":"list","default_reasoning_level":"medium","supported_reasoning_levels":[{"effort":"medium"}]}]}`
	if err := os.WriteFile(xdir+"/models_cache.json", []byte(cache), 0o644); err != nil {
		t.Fatal(err)
	}
	tools := []string{"claude"}
	r.e.Tools = func(string) []string { return tools }
	refusal := func(res map[string]any) string {
		e, _ := res["error"].(map[string]any)
		m, _ := e["message"].(string)
		return m
	}
	if got := refusal(r.settingSet("", `"key":"model","agent":"alice","value":"gpt-6-luna"`, "t1")); !strings.Contains(got, "Codex has no account this agent may run on") {
		t.Fatalf("a tool it may not use: %q", got)
	}
	if got := refusal(r.settingSet("", `"key":"model","agent":"alice","value":"llama-9"`, "t2")); !strings.Contains(got, "is not one Claude Code or Codex offers") {
		t.Fatalf("a model of no tool: %q", got)
	}
	tools = []string{"claude", "codex"}
	res := r.settingSet("", `"key":"model","agent":"alice","value":"gpt-6-luna"`, "t3")
	accepted(t, res)
	if said := res["result"].(map[string]any)["said"]; said != "saved: model gpt-6-luna; it moves to Codex" {
		t.Fatalf("said %v", said)
	}
	cfg, err := team.NewRoster(r.home).Read("alice")
	if err != nil {
		t.Fatal(err)
	}
	if v, m, e := team.Parts(cfg); v != "codex" || m != "gpt-6-luna" || e != "medium" {
		t.Fatalf("on codex: %s %s %s", v, m, e)
	}
}

// A proposal's model is set before its effort, which is checked against the model it is set beside.
func TestAProposalSetsTheModelBeforeTheEffort(t *testing.T) {
	var p Prop
	p.set("set.effort", "max")
	p.set("set.model", "opus")
	p.set("set.role", "r")
	if got := p.setPairs(); len(got) != 3 || got[0][0] != "model" || got[1][0] != "effort" || got[2][0] != "role" {
		t.Fatalf("pairs %v, want model first and the rest as written", got)
	}
}

// A bundle's settings step writes an agent's field as setting.set does: the change kept as the proposer's, and the restart named for it.
func TestABundlesSettingsStepWritesAsSettingSetDoes(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	m := r.callAs("alice", "proposal.propose", `{"kind":"bundle","args":{"name":"1","changes":[{"kind":"settings","name":"bob","sets":{"effort":"high"}}]},"why":"w","request_id":"b1"}`)
	res, _ := m["result"].(map[string]any)
	if res == nil {
		t.Fatalf("not raised: %v", m)
	}
	n, _ := res["proposal"].(float64)
	v := r.e.ProposalView(fmt.Sprintf("%08x", int64(n)))
	if d := r.decide(int64(n), "approve", fmt.Sprint(v["subject"]), "b2"); d["result"] == nil {
		t.Fatalf("%v", d)
	}
	if it := r.item("effort", settingsreg.Agent, "bob"); it.Value != "high" || it.ChangedBy != r.who("alice") {
		t.Fatalf("%+v", it)
	}
	if by, _, err := db.Meta(r.db, db.SettingsByMeta(r.who("bob"))); err != nil || by != r.who("alice") {
		t.Fatalf("the restart names %q: %v", by, err)
	}
}

// A model or effort changed under a running session says what that session runs on and that it switches when its turn ends.
func TestAModelChangeSaysTheRunningSessionSwitchesAtTheTurnEnd(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	rec := `{"values": {"model": "opus", "effort": "high", "tool": "claude"}, "model_id": "claude:claude-opus-5-5", "launched_at": 1000}`
	if err := db.SetLaunchParts(r.db, r.who("alice"), rec); err != nil {
		t.Fatal(err)
	}
	const sessionRunning, noSession = true, false
	r.setLive("alice", sessionRunning)
	said := func(params, rid string) string {
		res := r.settingSet("", params, rid)
		accepted(t, res)
		s, _ := res["result"].(map[string]any)["said"].(string)
		return s
	}
	if got := said(`"key":"model","agent":"alice","value":"claude-fable-5-2"`, "m1"); got != "saved: model claude-fable-5-2. Its running session (opus) switches when its turn ends." {
		t.Errorf("a new model: %q", got)
	}
	if got := said(`"key":"model","agent":"alice","value":"claude-opus-5-5"`, "m2"); strings.Contains(got, "running session") {
		t.Errorf("the model it runs on, by its id: %q", got)
	}
	r.setLive("alice", noSession)
	if got := said(`"key":"model","agent":"alice","value":"claude-fable-5-2"`, "m3"); strings.Contains(got, "running session") {
		t.Errorf("no session running: %q", got)
	}
}

// An agent asks for a person's account_split (default manual) as a proposal only that person's Allow applies, and it is recorded as theirs.
func TestAnAgentsAskForAccountSplitIsAnsweredOnlyByThePerson(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	if _, err := r.db.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Mina', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	ask := func(person, value, rid string) (string, int64) {
		pid := asked(t, r.settingSet("alice", `"key":"account_split","person":"`+person+`","value":"`+value+`"`, rid))
		var n int64
		if _, err := fmt.Sscanf(pid, "%x", &n); err != nil {
			t.Fatal(err)
		}
		return pid, n
	}
	pid, n := ask("p2", "auto", "q1")
	if it := r.item("account_split", settingsreg.Person, "p2"); it.Value != "manual" {
		t.Fatalf("set before anyone answered: %+v", it)
	}
	if out := r.decide(n, "approve", fmt.Sprint(r.e.ProposalView(pid)["subject"]), "q2"); out["result"] != nil {
		t.Fatalf("the owner answered another person's: %v", out)
	}
	if it := r.item("account_split", settingsreg.Person, "p2"); it.Value != "manual" {
		t.Fatalf("another's answer set it: %+v", it)
	}
	pid, n = ask(actor.OwnerKey, "auto", "q3")
	if out := r.decide(n, "approve", fmt.Sprint(r.e.ProposalView(pid)["subject"]), "q4"); out["result"] == nil {
		t.Fatalf("the person's own Allow: %v", out)
	}
	if it := r.item("account_split", settingsreg.Person, actor.OwnerKey); it.Value != "auto" || it.ChangedBy != actor.OwnerKey || it.ChangedAt == 0 {
		t.Fatalf("not recorded as theirs: %+v", it)
	}
}

// A model changed under an open session is booked to switch: the last change wins, cancelling puts back what it ran on, and setting
// that back by hand books nothing.
func TestAModelChangeBooksASwitchThatPutsTheEarlierOneBack(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	alice := r.who("alice")
	if _, err := r.db.Exec("INSERT INTO agent_state(agent, state, updated) VALUES(?, 'RUNNING', 1)", alice); err != nil {
		t.Fatal(err)
	}
	accepted(t, r.settingSet("", `"key":"model","agent":"alice","value":"claude-opus-5-5"`, "m0"))
	rec := `{"values": {"model": "claude-opus-5-5", "effort": "medium", "tool": "claude"}, "model_id": "claude:claude-opus-5-5", "launched_at": 1000}`
	if err := db.SetLaunchParts(r.db, alice, rec); err != nil {
		t.Fatal(err)
	}
	change := func(model, rid string) *sessionstate.End {
		t.Helper()
		accepted(t, r.settingSet("", `"key":"model","agent":"alice","value":"`+model+`"`, rid))
		booked, err := sessionstate.BookedSwitch(r.db, alice)
		if err != nil {
			t.Fatal(err)
		}
		return booked
	}
	first := change("claude-fable-5-2", "m1")
	second := change("claude-sonnet-5-6", "m2")
	if first == nil || second == nil || first.ID != second.ID {
		t.Fatalf("not one switch: %+v %+v", first, second)
	}
	target, err := team.SwitchTarget(r.db, r.home, alice, nil)
	if err != nil || target["model"] != "claude-sonnet-5-6" {
		t.Fatalf("the last one wins: %v %v", target, err)
	}
	if deleted, err := sessionstate.DeleteEnd(r.db, *second); err != nil || !deleted {
		t.Fatal(deleted, err)
	}
	if target, err := team.SwitchTarget(r.db, r.home, alice, nil); err != nil || len(target) != 0 {
		t.Fatalf("cancel did not put the model back: %v %v", target, err)
	}
	change("claude-fable-5-2", "m3")
	if booked := change("claude-opus-5-5", "m4"); booked != nil {
		t.Fatalf("set back, still booked: %+v", booked)
	}
	// a model of another tool than the session's names the tool too
	if err := db.SetLaunchParts(r.db, alice, strings.Replace(rec, `"claude:claude-opus-5-5"`, `"codex:gpt-5"`, 1)); err != nil {
		t.Fatal(err)
	}
	change("claude-fable-5-2", "m5")
	if target, err := team.SwitchTarget(r.db, r.home, alice, nil); err != nil || target["tool"] != "claude" {
		t.Fatalf("the tool is not named: %v %v", target, err)
	}
}
