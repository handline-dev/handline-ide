package clustertest

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/joined"
)

func remoteFinishRig(t *testing.T) (*rig, int64) {
	t.Helper()
	r := newRig(t)
	first := r.newTask(t, joined.NodeIDOf(r.c.Master.Home))
	if !until(func() bool {
		var state string
		return r.startedUnder(r.c.Master) > 0 && r.live() == 1 && r.q.QueryRow("SELECT state FROM agent_state WHERE agent = 'a91'").Scan(&state) == nil && state == "IDLE"
	}) {
		t.Fatal("the source session did not become idle")
	}
	// The source is idle for the move; the runner remains in one turn while it starts and finishes both tasks.
	r.flag("hold-turn")
	if _, err := r.q.Exec("INSERT INTO agents(id, workspace, name, owner, created_at, session_mode) VALUES(92, 90, 'receiver', 'p1', 1, 'terminal')"); err != nil {
		t.Fatal(err)
	}
	if err := team.SetRule(r.q, 90, team.RuleLandBy, "a92", "p1", 1); err != nil {
		t.Fatal(err)
	}
	runner := r.c.Runners[0]
	remote := joined.NodeIDOf(runner.Home)
	if _, err := r.c.Master.Call("agent.device.move", map[string]any{"agent": "typist", "from": joined.NodeIDOf(r.c.Master.Home), "to": remote, "request_id": "pick-runner"}); err != nil {
		t.Fatal(err)
	}
	if !until(func() bool { return r.nodeOf() == remote && r.startedUnder(runner) > 0 && r.live() == 1 }) {
		t.Fatal("the runner session did not start")
	}
	out := r.sessionSays(fmt.Sprintf("hl task start T%d", first))
	if !strings.Contains(out, "rc=0") {
		t.Fatalf("start the first task: %s", out)
	}
	// The fixture has received its first task; its initial request must not be delivered again during this turn.
	if _, err := r.q.Exec("UPDATE board_requests SET state = 'landed', queue_order = NULL WHERE id IN (SELECT request_id FROM task_requests WHERE task_id = ?)", first); err != nil {
		t.Fatal(err)
	}
	if _, err := r.q.Exec("UPDATE tasks SET queued_by = NULL, queued_at = NULL WHERE id = ?", first); err != nil {
		t.Fatal(err)
	}
	return r, first
}

func TestRemoteFinishFollowsTheStartedTask(t *testing.T) {
	r, first := remoteFinishRig(t)
	shaFrom := func(out string) string {
		t.Helper()
		sha := regexp.MustCompile(`(?m)^[0-9a-f]{40}$`).FindString(out)
		if sha == "" || !strings.Contains(out, "rc=0") {
			t.Fatalf("commit failed: %s", out)
		}
		return sha
	}
	old := shaFrom(r.sessionSays(rigSessionGit + "git checkout -q -b remote-finish && git commit -q --allow-empty -m old && git rev-parse HEAD"))
	copyAt := func(task int64, sha string) bool {
		var got string
		return r.q.QueryRow("SELECT COALESCE(sha, '') FROM task_refs WHERE task = ? ORDER BY claim DESC LIMIT 1", task).Scan(&got) == nil && got == sha
	}
	if !until(func() bool { return copyAt(first, old) }) {
		t.Fatal("the first task's old commit was not copied")
	}
	created, err := r.q.Exec("INSERT INTO tasks(title, owner, opened_by, created_at, delivered_at) VALUES('other work', 'a91', 'p1', 1, 1)")
	if err != nil {
		t.Fatal(err)
	}
	second, err := created.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	out := r.sessionSays(fmt.Sprintf("hl task start T%d", second))
	if !strings.Contains(out, "rc=0") {
		t.Fatalf("start the other task: %s", out)
	}
	newSHA := shaFrom(r.sessionSays("git commit -q --allow-empty -m new && git rev-parse HEAD"))
	if !until(func() bool { return copyAt(second, newSHA) }) {
		t.Fatal("the other task did not get the misfiled commit")
	}
	var current int64
	if err := r.q.QueryRow("SELECT current_task FROM agent_state WHERE agent = 'a91'").Scan(&current); err != nil || current != second {
		t.Fatalf("current task = %d, want %d: %v", current, second, err)
	}
	t.Run("refuse the non-current handoff", func(t *testing.T) {
		out := r.sessionSays(fmt.Sprintf("hl task handoff T%d receiver 'finished' --branch remote-finish", first))
		if !strings.Contains(out, fmt.Sprintf("hl task start T%d", first)) || strings.Contains(out, "rc=0") {
			t.Fatalf("the non-current handoff must be refused: %s", out)
		}
	})
	out = r.sessionSays(fmt.Sprintf("hl task handoff T%d receiver 'finished' --branch remote-finish", second))
	if !strings.Contains(out, "rc=0") {
		t.Fatalf("the current task could not claim the commit: %s", out)
	}
	var recorded string
	if err := r.q.QueryRow("SELECT tip FROM task_changes WHERE task_id = ?", second).Scan(&recorded); err != nil || recorded != newSHA {
		t.Fatalf("recorded tip = %q, want %q: %v", recorded, newSHA, err)
	}
	out = r.sessionSays(fmt.Sprintf("hl task start T%d", first))
	if !strings.Contains(out, "rc=0") || !until(func() bool { return copyAt(first, newSHA) }) {
		t.Fatalf("the new commit did not follow the start: %s", out)
	}
	out = r.sessionSays(fmt.Sprintf("hl task handoff T%d receiver 'finished' --branch remote-finish", first))
	if !strings.Contains(out, fmt.Sprintf("recorded for T%d", second)) || strings.Contains(out, "rc=0") {
		t.Fatalf("the first task used the other task's commit: %s", out)
	}
}

func TestRemoteFinishNamesAnotherBranch(t *testing.T) {
	for _, mode := range []string{"detached", "other worktree"} {
		t.Run(mode, func(t *testing.T) {
			r, task := remoteFinishRig(t)
			var script string
			if mode == "detached" {
				script = "git checkout -q -b alternate && git commit -q --allow-empty -m named && git rev-parse HEAD && git checkout -q --detach HEAD^ && git rev-parse HEAD"
			} else {
				script = "git worktree add -q -b alternate ../alternate-worktree && git -C ../alternate-worktree commit -q --allow-empty -m named && git -C ../alternate-worktree rev-parse HEAD && git rev-parse HEAD"
			}
			out := r.sessionSays(rigSessionGit + script)
			shas := regexp.MustCompile(`(?m)^[0-9a-f]{40}$`).FindAllString(out, -1)
			if len(shas) != 2 || !strings.Contains(out, "rc=0") {
				t.Fatalf("prepare branches: %s", out)
			}
			if !until(func() bool {
				var got string
				return r.q.QueryRow("SELECT COALESCE(sha, '') FROM task_refs WHERE task = ? ORDER BY claim DESC LIMIT 1", task).Scan(&got) == nil && got == shas[1]
			}) {
				t.Fatal("the checked-out commit was not copied")
			}
			out = r.sessionSays(fmt.Sprintf("hl task handoff T%d receiver 'finished' --branch missing-branch", task))
			if !strings.Contains(out, "no branch missing-branch on this device") || strings.Contains(out, "rc=0") {
				t.Fatalf("missing branch: %s", out)
			}
			out = r.sessionSays(fmt.Sprintf("hl task handoff T%d receiver 'finished' --branch alternate", task))
			if !strings.Contains(out, "rc=0") {
				t.Fatalf("handoff: %s", out)
			}
			var tip, branch, held string
			if err := r.q.QueryRow("SELECT tip, branch FROM task_changes WHERE task_id = ?", task).Scan(&tip, &branch); err != nil || tip != shas[0] || branch != "alternate" {
				t.Fatalf("recorded tip=%q branch=%q: %v", tip, branch, err)
			}
			if err := r.q.QueryRow("SELECT COALESCE(sha, '') FROM task_refs WHERE task = ? ORDER BY claim DESC LIMIT 1", task).Scan(&held); err != nil || held != shas[1] {
				t.Fatalf("claim HEAD=%q: %v", held, err)
			}
			if got := gitrun.Run(r.folder, "rev-parse", "refs/heads/alternate").Stdout; strings.TrimSpace(got) != shas[0] {
				t.Fatalf("published branch=%q, want %q", got, shas[0])
			}
		})
	}
}
