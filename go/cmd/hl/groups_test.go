package main

import (
	"slices"
	"strings"
	"testing"
)

const groupsWorkspaces = `{"workspaces":[{"key":"w1","name":"gp","lead":"a1","groups":[{"id":4,"name":"Core"},{"id":2,"name":"App"},{"id":5,"name":"Solo"}]}]}`

func groupsRig(t *testing.T) (*rig, func() []string) {
	r := newRig(t)
	calls := r.daemon(map[string]string{
		"whoami":          `{"caller":{"kind":"agent","key":"a1","name":"a1"}}`,
		"team.get":        `{"agents":[{"key":"a1","name":"one"},{"key":"a2","name":"ui"},{"key":"a3","name":"api"},{"key":"a4","name":"ops"}]}`,
		"agents.list":     `{"agents":[{"key":"a1","workspace":"w1","group":5},{"key":"a2","group":2},{"key":"a3","group":4},{"key":"a4"}]}`,
		"workspaces.list": groupsWorkspaces,
		"groups.change":   `{"change":7,"said":"moved ui from App to Core"}`,
		"groups.undo":     `{"change":8,"said":"undid: moved ui from App to Core"}`,
		"groups.changes": `{"changes":[{"id":8,"at":"2026-10-01T10:00:00Z","by":"a3","what":"undid: made Core with api","said":"too early","undoes":7},
			{"id":7,"at":"2026-10-01T09:00:00Z","by":"a1","what":"made Core with api","said":"","undone_by":8}]}`,
	})
	return r, func() []string { return sent(calls()) }
}

func TestTeamListsAgentsUnderTheirGroups(t *testing.T) {
	r, _ := groupsRig(t)
	out, errs, code := r.run(asAgent, "team")
	want := "you are one, in group Solo\n\nyour workspace:\n  ops         peer        never started - no repo\n" +
		"  Core\n    api         peer        never started - no repo\n  App\n    ui          peer        never started - no repo\n\n"
	if code != 0 || !strings.Contains(out, want) {
		t.Fatalf("%d %q\n%s", code, errs, out)
	}
}

func TestGroupChangesAreSentByTheGroupsIds(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string // the call, "" for a command line refused
	}{
		{[]string{"new", "Ops", "ops", "ui", "--say", "why"}, `"op":{"agents":["ops","ui"],"name":"Ops","op":"make"}`},
		{[]string{"move", "ui", "core"}, `"op":{"agent":"ui","group":4,"op":"move"}`},
		{[]string{"move", "ui", "None"}, `"op":{"agent":"ui","group":null,"op":"move"}`},
		{[]string{"rename", "App", "Apps"}, `"op":{"group":2,"name":"Apps","op":"rename"}`},
		{[]string{"remove", "App"}, `"op":{"group":2,"op":"remove"}`},
		{[]string{"undo", "7"}, `groups.undo {"change":7`},
		{[]string{"new", "Ops"}, ""},
		{[]string{"move", "ui"}, ""},
		{[]string{"remove", "App", "Core"}, ""},
		{[]string{"undo", "last"}, ""},
		{[]string{"lead", "ui"}, ""},
	} {
		r, calls := groupsRig(t)
		out, errs, code := r.run(asAgent, append([]string{"group"}, c.args...)...)
		if c.want == "" {
			if code != 2 {
				t.Errorf("%v: exit %d, want 2", c.args, code)
			}
			continue
		}
		got := calls()
		if code != 0 || !slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, c.want) && strings.Contains(s, `"workspace":"w1"`) }) {
			t.Errorf("%v: %d %q %q\n%v", c.args, code, out, errs, got)
		}
	}
	r, _ := groupsRig(t)
	if out, _, code := r.run(asAgent, "group", "move", "ui", "Cor"); code != 1 || !strings.Contains(out, "no group Cor: the groups are Core, App, Solo") {
		t.Errorf("a group that is not there: %d %q", code, out)
	}
}

func TestGroupHistoryIsOneLineAChange(t *testing.T) {
	r, _ := groupsRig(t)
	out, _, code := r.run(asAgent, "group", "history")
	want := "8  2026-10-01T10:00:00Z  a3  undid: made Core with api: too early\n7  2026-10-01T09:00:00Z  a1  made Core with api  (undone by 8)\n"
	if code != 0 || out != want {
		t.Fatalf("%d\n%s", code, out)
	}
}

func TestTheOldTeamWordsAnswerWithTheGroupCommand(t *testing.T) {
	for _, sub := range []string{"new", "move", "rename", "remove", "undo", "history"} {
		r, calls := groupsRig(t)
		out, _, code := r.run(asAgent, "team", sub, "x")
		if code != 1 || !strings.Contains(out, "is now hl group "+sub) || len(calls()) != 0 {
			t.Errorf("%s: %d %q", sub, code, out)
		}
	}
}

func TestTeamTemplatesListsAKeyAndALineEachAndShowsOneWhole(t *testing.T) {
	const reply = `{"teams":[{"key":"two-repos","title":"Two repos","line":"Two repos and a reviewer.","text":"Grow it later.","agents":[{"title":"Lead","does":"Takes every request."}]}]}`
	r := newRig(t)
	r.daemon(map[string]string{"team.templates": reply})
	if out, _, code := r.run(asAgent, "team", "templates"); code != 0 || out != "two-repos  (1 agents)  Two repos and a reviewer.\n" {
		t.Fatalf("list: %d %q", code, out)
	}
	r = newRig(t)
	r.daemon(map[string]string{"team.templates": reply})
	if out, _, code := r.run(asAgent, "team", "templates", "two-repos"); code != 0 || out != "# Two repos\n\nTwo repos and a reviewer.\n\n- Lead: Takes every request.\n\nGrow it later.\n" {
		t.Fatalf("show: %d %q", code, out)
	}
}
