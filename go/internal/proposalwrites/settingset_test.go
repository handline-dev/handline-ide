package proposalwrites

import (
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/actor"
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

func accepted(t *testing.T, res map[string]any) {
	t.Helper()
	if m, _ := res["result"].(map[string]any); m["accepted"] != true {
		t.Fatalf("not accepted: %v", res)
	}
}

func TestAnAgentChangesAValueDirectlyRecordedWithItsNameAndResetUndoesIt(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	accepted(t, r.settingSet("alice", `"key":"push_sound","value":false`, "s1"))
	it := r.item("push_sound", settingsreg.Cluster, "")
	if it.Value != false || !it.Differs || it.ChangedBy != r.who("alice") || it.ChangedAt == 0 {
		t.Fatalf("cluster: %+v", it)
	}
	accepted(t, r.settingSet("alice", `"key":"compact_at_task_end","agent":"bob","value":true`, "s2"))
	if it := r.item("compact_at_task_end", settingsreg.Agent, "bob"); it.Value != true || !it.Differs || it.ChangedBy != r.who("alice") {
		t.Fatalf("another agent's: %+v", it)
	}
	if it := r.item("compact_at_task_end", settingsreg.Cluster, ""); len(it.Differ) != 1 || it.Differ[0] != r.who("bob") {
		t.Fatalf("the cluster's differ: %+v", it.Differ)
	}
	accepted(t, r.settingSet("bob", `"key":"compact_at_task_end","agent":"bob","reset":true`, "s3"))
	if it := r.item("compact_at_task_end", settingsreg.Agent, "bob"); it.Value != false || it.Differs || it.ChangedBy != r.who("bob") {
		t.Fatalf("reset: %+v", it)
	}
	accepted(t, r.settingSet("alice", `"key":"effort","agent":"bob","value":"high"`, "s4"))
	accepted(t, r.settingSet("alice", `"key":"effort","agent":"bob","reset":true`, "s5"))
	if it := r.item("effort", settingsreg.Agent, "bob"); it.Value != it.Default || it.Differs {
		t.Fatalf("a field's reset: %+v", it)
	}
	accepted(t, r.settingSet("alice", `"key":"agent_cap","value":3`, "s6"))
	if it := r.item("agent_cap", settingsreg.Cluster, ""); !settingsreg.Same(it.Value, 3) || it.ChangedBy != r.who("alice") {
		t.Fatalf("a rule: %+v", it)
	}
	accepted(t, r.settingSet("alice", `"key":"agent_cap","reset":true`, "s7"))
	if it := r.item("agent_cap", settingsreg.Cluster, ""); it.Value != nil || it.Differs {
		t.Fatalf("a rule's reset: %+v", it)
	}
	accepted(t, r.settingSet("alice", `"key":"undo_s","device":"","value":12`, "s8"))
	if it := r.item("undo_s", settingsreg.Device, ""); !settingsreg.Same(it.Value, 12) || !it.Differs || it.ChangedBy != r.who("alice") {
		t.Fatalf("a device's: %+v", it)
	}
	accepted(t, r.settingSet("alice", `"key":"undo_s","device":"","reset":true`, "s9"))
	if it := r.item("undo_s", settingsreg.Device, ""); !settingsreg.Same(it.Value, 5) || it.Differs {
		t.Fatalf("a device's reset: %+v", it)
	}
}

func TestSettingSetRefusesWhatTheSettingDoesNotTake(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	for i, p := range []string{`"key":"nope","value":1`, `"key":"push_sound","agent":"bob","value":true`, `"key":"push_sound"`,
		`"key":"push_sound","value":"loud"`, `"key":"update_channel","device":"","value":"beta"`, `"key":"repo","agent":"bob","reset":true`,
		`"key":"push_sound","value":true,"reset":true`, `"key":"sandbox","agent":"bob","value":"on"`} {
		if d := errOf(t, r.settingSet("alice", p, fmt.Sprintf("b%d", i))); d["code"] != "bad_request" {
			t.Errorf("%s: %v", p, d)
		}
	}
	if d := errOf(t, r.settingSet("alice", `"key":"undo_s","device":"gone","value":3`, "b9")); d["code"] != "not_found" {
		t.Errorf("a device that is not there: %v", d)
	}
}

// Each change that widens an agent's power, and the same setting moved the other way, which an agent makes on its own.
func TestOnlyAChangeThatWidensAnAgentsPowerTakesTheFoundersOK(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	for i, p := range []string{`"key":"block_screen_capture","value":true`, `"key":"block_screen_capture","agent":"bob","value":true`,
		`"key":"sandbox","agent":"bob","value":true`, `"key":"review_required","value":true`, `"key":"mode","agent":"bob","value":"plan"`,
		`"key":"tools_deny","value":["WebFetch"]`, `"key":"mode_max","value":"default"`, `"key":"chat_refs_need_grant","value":true`} {
		accepted(t, r.settingSet("alice", p, fmt.Sprintf("n%d", i))) // narrowing is an agent's to do
	}
	widen := []string{`"key":"block_screen_capture","value":false`, `"key":"block_screen_capture","agent":"bob","value":false`,
		`"key":"sandbox","agent":"bob","value":false`,
		`"key":"sandbox_allow","agent":"bob","value":"2026-01-02 host pypi.org"`, `"key":"review_required","value":false`,
		`"key":"review_required","reset":true`, `"key":"mode","agent":"bob","value":"acceptEdits"`, `"key":"mode_max","value":"auto"`,
		`"key":"mode_max","reset":true`, `"key":"tools_deny","value":[]`, `"key":"browser","agent":"bob","value":"chrome"`,
		`"key":"chat_refs_need_grant","value":false`, `"key":"review_flow","value":false`}
	accepted(t, r.settingSet("", `"key":"review_flow","value":true`, "f0"))
	for i, p := range widen {
		if d := errOf(t, r.settingSet("alice", p, fmt.Sprintf("w%d", i))); d["code"] != "refused" || d["gate"] != "founder" {
			t.Errorf("%s: an agent widened an agent's power: %v", p, d)
		}
	}
	if it := r.item("block_screen_capture", settingsreg.Agent, "bob"); it.Value != true {
		t.Fatalf("a refused change was written: %+v", it)
	}
	for i, p := range widen[:2] {
		accepted(t, r.settingSet("", p, fmt.Sprintf("f%d", i+1))) // the founder's own
	}
	if it := r.item("block_screen_capture", settingsreg.Agent, "bob"); it.Value != false || it.ChangedBy != actor.OwnerKey {
		t.Fatalf("the founder's change: %+v", it)
	}
	accepted(t, r.settingSet("", `"key":"block_screen_capture","agent":"bob","value":true`, "f9"))
	if d := errOf(t, r.settingSet("alice", `"key":"block_screen_capture","agent":"bob","reset":true`, "w99")); d["gate"] != "founder" {
		t.Errorf("a reset to the cluster's off widens too: %v", d)
	}
}

func TestTheFoundersCommentThatOrdersTheChangeIsItsOK(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	accepted(t, r.settingSet("", `"key":"sandbox","agent":"bob","value":true`, "c0"))
	tid, err := db.NewTask(r.db, "t", r.who("alice"), actor.OwnerKey, 0, 2, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	other, err := db.NewTask(r.db, "u", r.who("bob"), actor.OwnerKey, 0, 2, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	theirs, _ := db.AddComment(r.db, tid, actor.OwnerKey, "turn bob's sandbox off")
	agents, _ := db.AddComment(r.db, tid, r.who("bob"), "turn it off")
	elsewhere, _ := db.AddComment(r.db, other, actor.OwnerKey, "turn it off")
	off := `"key":"sandbox","agent":"bob","value":false`
	for i, mid := range []int64{agents, elsewhere} {
		if d := errOf(t, r.settingSet("alice", fmt.Sprintf(`%s,"comment":%d`, off, mid), fmt.Sprintf("c%d", i+1))); d["code"] != "refused" || d["gate"] != "founder" {
			t.Errorf("comment %d: %v", mid, d)
		}
	}
	if _, err := r.db.Exec("UPDATE tasks SET done_at = 1 WHERE id = ?", tid); err != nil {
		t.Fatal(err)
	}
	if d := errOf(t, r.settingSet("alice", fmt.Sprintf(`%s,"comment":%d`, off, theirs), "c4")); d["gate"] != "founder" {
		t.Errorf("a comment on a finished task: %v", d)
	}
	if _, err := r.db.Exec("UPDATE tasks SET done_at = NULL WHERE id = ?", tid); err != nil {
		t.Fatal(err)
	}
	accepted(t, r.settingSet("alice", fmt.Sprintf(`%s,"comment":%d`, off, theirs), "c3"))
	if it := r.item("sandbox", settingsreg.Agent, "bob"); it.Value != false || it.ChangedBy != r.who("alice") {
		t.Fatalf("not written: %+v", it)
	}
}
