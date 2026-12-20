package taskwrites

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// While an agent's run proposal is its task's turn, the agent's own ask of the person is refused, the person's comment leaves it, and
// no one pops it by hand: only the proposal's answer ends it.
func TestARunProposalsTurnEndsOnlyWithItsAnswer(t *testing.T) {
	t.Parallel()
	d, run := laterEnv(t)
	okSaid(t, run("worker", "a", "task.comment.add", `,"text":"allow it","turn":"human"`))
	exec(t, d, "UPDATE task_turns SET on_pass = 'run', evidence = '38b31793'")
	h, _ := homes.Load(d)
	file := filepath.Join(h.(string), "proposals", "38b31793.yaml")
	state := func(s string) {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil || os.WriteFile(file, []byte("id: 38b31793\nkind: run\nstate: "+s+"\n"), 0o644) != nil {
			t.Fatal(err)
		}
	}
	state("proposed")
	comments := count(t, d, "SELECT COUNT(*) FROM task_comments")
	r := run("worker", "b", "task.comment.add", `,"text":"waiting for the owner to approve","turn":"human"`)
	if !strings.Contains(stringOf(r["error"]), "your run proposal 38b31793 already asks") || count(t, d, "SELECT COUNT(*) FROM task_comments") != comments {
		t.Fatalf("the agent asked again beside its run proposal: %v", r)
	}
	okSaid(t, run("human", "c", "task.comment.add", `,"text":"OK"`))
	if n := count(t, d, "SELECT COUNT(*) FROM task_turns WHERE on_pass = 'run'"); n != 1 {
		t.Fatalf("the person's comment took the run's turn off: %d left", n)
	}
	for _, who := range []string{"human", "worker"} {
		r := run(who, "p-"+who, "task.turn.pop", `,"outcome":"pass","note":"done"`)
		if !strings.Contains(stringOf(r["error"]), "waits on run proposal 38b31793") {
			t.Fatalf("%s popped the run's turn: %v", who, r)
		}
	}
	state("rejected") // its answer did not take the turn off: a plain turn now, which the person passes
	okSaid(t, run("human", "d", "task.turn.pop", `,"outcome":"pass"`))
	if n := count(t, d, "SELECT COUNT(*) FROM task_turns"); n != 0 {
		t.Fatalf("a settled proposal's turn stayed: %d", n)
	}
}

func stringOf(v any) string {
	if v == nil {
		return ""
	}
	m, _ := v.(map[string]any)
	s, _ := m["message"].(string)
	return s
}
