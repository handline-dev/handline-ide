package main

import (
	"slices"
	"strings"
	"testing"
)

const teamsWorkspaces = `{"workspaces":[{"key":"w1","name":"gp","lead":"a1","teams":[{"id":4,"name":"Core"},{"id":2,"name":"App"},{"id":5,"name":"Solo"}]}]}`

func teamsRig(t *testing.T) (*rig, func() []string) {
	r := newRig(t)
	calls := r.daemon(map[string]string{
		"whoami":          `{"caller":{"kind":"agent","key":"a1","name":"a1"}}`,
		"team.get":        `{"agents":[{"key":"a1","name":"one"},{"key":"a2","name":"ui"},{"key":"a3","name":"api"},{"key":"a4","name":"ops"}]}`,
		"agents.list":     `{"agents":[{"key":"a1","workspace":"w1","team":5},{"key":"a2","team":2},{"key":"a3","team":4},{"key":"a4"}]}`,
		"workspaces.list": teamsWorkspaces,
		"teams.change":    `{"change":7,"said":"moved ui from App to Core"}`,
		"teams.undo":      `{"change":8,"said":"undid: moved ui from App to Core"}`,
		"teams.changes": `{"changes":[{"id":8,"at":"2026-10-01T10:00:00Z","by":"a3","what":"undid: made Core with api","said":"too early","undoes":7},
			{"id":7,"at":"2026-10-01T09:00:00Z","by":"a1","what":"made Core with api","said":"","undone_by":8}]}`,
	})
	return r, func() []string { return sent(calls()) }
}

func TestTeamListsAgentsUnderTheirTeams(t *testing.T) {
	r, _ := teamsRig(t)
	out, errs, code := r.run(asAgent, "team")
	want := "you are one, in team Solo\n\nyour workspace:\n  ops         peer        never started - no repo\n" +
		"  Core\n    api         peer        never started - no repo\n  App\n    ui          peer        never started - no repo\n\n"
	if code != 0 || !strings.Contains(out, want) {
		t.Fatalf("%d %q\n%s", code, errs, out)
	}
}

func TestTeamChangesAreSentByTheTeamsIds(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string // the call, "" for a command line refused
	}{
		{[]string{"new", "Ops", "ops", "ui", "--say", "why"}, `"op":{"agents":["ops","ui"],"name":"Ops","op":"make"}`},
		{[]string{"move", "ui", "core"}, `"op":{"agent":"ui","op":"move","team":4}`},
		{[]string{"move", "ui", "None"}, `"op":{"agent":"ui","op":"move","team":null}`},
		{[]string{"rename", "App", "Apps"}, `"op":{"name":"Apps","op":"rename","team":2}`},
		{[]string{"remove", "App"}, `"op":{"op":"remove","team":2}`},
		{[]string{"undo", "7"}, `teams.undo {"change":7`},
		{[]string{"new", "Ops"}, ""},
		{[]string{"move", "ui"}, ""},
		{[]string{"remove", "App", "Core"}, ""},
		{[]string{"undo", "last"}, ""},
		{[]string{"lead", "ui"}, ""},
	} {
		r, calls := teamsRig(t)
		out, errs, code := r.run(asAgent, append([]string{"team"}, c.args...)...)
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
	r, _ := teamsRig(t)
	if out, _, code := r.run(asAgent, "team", "move", "ui", "Cor"); code != 1 || !strings.Contains(out, "no team Cor: the teams are Core, App, Solo") {
		t.Errorf("a team that is not there: %d %q", code, out)
	}
}

func TestTeamHistoryIsOneLineAChange(t *testing.T) {
	r, _ := teamsRig(t)
	out, _, code := r.run(asAgent, "team", "history")
	want := "8  2026-10-01T10:00:00Z  a3  undid: made Core with api: too early\n7  2026-10-01T09:00:00Z  a1  made Core with api  (undone by 8)\n"
	if code != 0 || out != want {
		t.Fatalf("%d\n%s", code, out)
	}
}

func TestTeamCasesListsANameAndALineEachAndShowsOneWhole(t *testing.T) {
	r := newRig(t)
	r.daemon(map[string]string{"team.cases": `{"cases":[{"name":"two-repos","title":"Two repos","line":"Two repos and a reviewer."}]}`})
	if out, _, code := r.run(asAgent, "team", "cases"); code != 0 || out != "two-repos  Two repos and a reviewer.\n" {
		t.Fatalf("list: %d %q", code, out)
	}
	r = newRig(t)
	calls := r.daemon(map[string]string{"team.cases": `{"cases":[{"name":"two-repos","title":"Two repos","line":"l","text":"# Two repos\n\nl"}]}`})
	if out, _, code := r.run(asAgent, "team", "cases", "two-repos"); code != 0 || out != "# Two repos\n\nl\n" {
		t.Fatalf("show: %d %q", code, out)
	}
	if got := sent(calls()); !slices.ContainsFunc(got, func(s string) bool { return strings.Contains(s, `team.cases {"name":"two-repos"}`) }) {
		t.Errorf("%v", got)
	}
}
