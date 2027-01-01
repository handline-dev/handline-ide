package clustertest

import (
	"fmt"
	"strings"

	"github.com/handline/handline/go/internal/cluster"
	"github.com/handline/handline/go/kit/joined"
)

// runnerRoundTrip moves the same live task between two runners and back.
func runnerRoundTrip(r *rig) seen {
	first, second := r.c.Runners[0], r.c.Runners[1]
	master := joined.NodeIDOf(r.c.Master.Home)
	id := r.newTask(r.t, master)
	move := func(from, to *cluster.Node, request string) string {
		start := r.startedUnder(to)
		fromID, toID := joined.NodeIDOf(from.Home), joined.NodeIDOf(to.Home)
		if fromID != master && !until(func() bool {
			var count int
			return r.q.QueryRow("SELECT count(*) FROM task_refs WHERE task = ? AND reported_node = ? AND reported_agent = 'a91' AND reported_folder != '' AND closed_at IS NULL", id, fromID).Scan(&count) == nil && count == 1
		}) {
			return "the source did not report its work folder"
		}
		if _, err := r.c.Master.Call("task.move", map[string]any{"task": id, "from": fromID, "to": toID, "request_id": request}); err != nil {
			return "move refused: " + err.Error()
		}
		var state, said string
		if !until(func() bool {
			return r.q.QueryRow("SELECT state, COALESCE(said, '') FROM actions WHERE request_id = ?", request).Scan(&state, &said) == nil &&
				(state == "failed" || state == "cancelled" || state == "done" && r.nodeOf() == toID && r.startedUnder(to) > start && r.live() == 1)
		}) || state != "done" {
			return fmt.Sprintf("move %s: state %q, said %q, node %q, starts %d, live %d", request, state, said, r.nodeOf(), r.startedUnder(to), r.live())
		}
		return ""
	}
	if why := move(r.c.Master, first, "rig-direction-first"); why != "" {
		return seen{why, false}
	}
	if why := move(first, second, "rig-direction-second"); why != "" {
		return seen{why, false}
	}
	if why := move(second, first, "rig-direction-return"); why != "" {
		return seen{why, false}
	}
	message := "a unique message after the round trip"
	if _, err := r.c.Master.Call("chat.send", map[string]any{"agent": "typist", "body": message, "request_id": "rig-direction-message"}); err != nil {
		return seen{"message refused: " + err.Error(), false}
	}
	if !until(func() bool { return r.takenIn(message) > 0 }) || r.takenIn(message) != 1 {
		return seen{fmt.Sprintf("the round-trip message was taken in %d times", r.takenIn(message)), false}
	}
	out := r.sessionSays(rigSessionGit + fmt.Sprintf("git commit -q --allow-empty -m work && git rev-parse HEAD && hl task comment T%d add 'from the returned session'", id))
	if !strings.HasSuffix(strings.TrimSpace(out), "rc=0") {
		return seen{"returned session could not commit and comment: " + out, false}
	}
	lines := strings.Split(out, "\n")
	if len(lines) < 2 || len(strings.TrimSpace(lines[1])) != 40 {
		return seen{"could not read the returned session's commit: " + out, false}
	}
	commit := strings.TrimSpace(lines[1])
	if !until(func() bool {
		var n int
		return r.q.QueryRow("SELECT count(*) FROM task_refs WHERE task = ? AND reported_node = ? AND reported_sha = ? AND sha = ? AND closed_at IS NULL", id, joined.NodeIDOf(first.Home), commit, commit).Scan(&n) == nil && n == 1
	}) {
		return seen{"the returned session's commit was not copied", false}
	}
	out = r.sessionSays(fmt.Sprintf("hl task done T%d 'done after the round trip'", id))
	ok := strings.Contains(out, "ran under "+first.Home+"/") && strings.HasSuffix(strings.TrimSpace(out), "rc=0") && r.takenIn(message) == 1
	return seen{fmt.Sprintf("runner to runner and back; message taken %d time(s); finish: %s", r.takenIn(message), out), ok}
}
