package lifecycle

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/kit/sqltext"
)

// The first fresh start after a committed move says what stayed on the old machine; the second does not; a move back says it again with
// the machines swapped.
func TestTheFirstStartAfterAMoveIsToldWhatStayedOnTheOldMachineOnce(t *testing.T) {
	const fresh, resumed = false, true
	m, _, _ := newManager(t)
	for _, q := range []sqltext.SQL{
		"INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_m0', 'p1', 'Mac mini', 'h0', 1), ('dev_r1', 'p1', 'MacBook Air', 'h1', 1)",
		"INSERT INTO nodes(id, device, joined_at, working) VALUES('m0', 'dev_m0', 1, 1), ('r1', 'dev_r1', 2, 1)",
		"INSERT INTO workspaces(id, name, folder, created_at, machine) VALUES(1, 'shop', '/w/shop', 1, 'r1')",
		"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'bob', 'p1', 1), (2, 1, 'ann', 'p1', 1)",
	} {
		if _, err := m.Q.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	prompt := func(agent string) string {
		got, err := m.WakePrompt(agent, fresh, WakePromptIn{WasClosed: true})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := prompt("a1"); strings.Contains(got, "stayed on") {
		t.Fatalf("no move yet: %q", got)
	}
	moved := func(from, to string, at int64) {
		row, _, err := actions.Begin(m.Q, "move", "w1", "", "wait", map[string]any{"from": from, "to": to}, at-5)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := actions.End(m.Q, row.ID, actions.Done, "moved", at); err != nil {
			t.Fatal(err)
		}
	}
	moved("m0", "r1", 1_767_225_600) // 2026-01-01
	want := "Your workspace moved from Mac mini to MacBook Air on 2026-01-01; files in your agent folder there other than memory and the handoff note stayed on Mac mini."
	if got := prompt("a1"); !strings.Contains(got, want) {
		t.Fatalf("the first start: %q", got)
	}
	if got := prompt("a1"); strings.Contains(got, "stayed on") {
		t.Fatalf("told twice: %q", got)
	}
	if got := prompt("a2"); !strings.Contains(got, want) {
		t.Fatalf("another agent of the workspace is told too: %q", got)
	}
	moved("r1", "m0", 1_767_312_000) // 2026-01-02
	back := "Your workspace moved from MacBook Air to Mac mini on 2026-01-02; files in your agent folder there other than memory and the handoff note stayed on MacBook Air."
	if got := prompt("a1"); !strings.Contains(got, back) {
		t.Fatalf("a move back: %q", got)
	}
	if got, _ := m.WakePrompt("a1", resumed, WakePromptIn{Waiting: "msg"}); got != "msg" {
		t.Fatalf("a resume is told nothing of it: %q", got)
	}
}
