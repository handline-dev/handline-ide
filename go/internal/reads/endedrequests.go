package reads

import (
	"cmp"
	"slices"
)

// An ended request is a request of the founder's (a task that is its own request: a message of theirs made it, or they opened it) whose whole tree has ended: the
// root and the tasks that serve it. A root done with "handed to X" is open until that task ends. Its end is the last end in the tree. A root the
// founder decided on is the decisions', not listed here.

// endedRequest is one ended request: its root, how the last task of its tree ended, and whether the founder has not seen it.
type endedRequest struct {
	root         int64
	title, state string
	by, line     string
	at           int64
	unseen       bool
	lastTask     int64
}

const endedRequestsSQL = "WITH RECURSIVE roots(id) AS (SELECT id FROM tasks WHERE request = id AND " + endedSQL +
	" AND id NOT IN (SELECT " + eventTask + " FROM events WHERE agent = ? AND " + decisionSQL + " AND " + eventTask + " IS NOT NULL)), " +
	"tree(root, id) AS (SELECT id, id FROM roots UNION SELECT request, id FROM tasks WHERE request IN (SELECT id FROM roots) " +
	"UNION SELECT tree.root, k.id FROM tree JOIN tasks k ON k.parent_task = tree.id) " +
	"SELECT tree.root, t.id, t.title, t.owner, t.done_evidence, t.discarded_by, t.discard_reason, " + endedAt + " FROM tree JOIN tasks t ON t.id = tree.id"

// endedRequests is the ended requests of the last requestWindowS seconds, newest end first. One is unseen when its end is after the floor and
// after the person's mark on its root and on the task that ended last.
func (e *Env) endedRequests(clock int64) ([]endedRequest, error) {
	since := clock - requestWindowS
	rows, err := query(e.DB, endedRequestsSQL, since, since, e.person())
	if err != nil {
		return nil, err
	}
	seen, err := e.resultMarks()
	if err != nil {
		return nil, err
	}
	byRoot := map[int64]*endedRequest{}
	open := map[int64]bool{}
	for _, r := range rows {
		root := r.i("root")
		if !r.set("done_evidence") && !r.set("discarded_by") { // a task of the tree still open
			open[root] = true
			continue
		}
		x := byRoot[root]
		if x == nil {
			x = &endedRequest{root: root}
			byRoot[root] = x
		}
		if root == r.i("id") {
			x.title, x.state = oneline(r.str("title")), "done"
			if r.set("discarded_by") {
				x.state = "discarded"
			}
		}
		if at := r.i("ended"); at > x.at || at == x.at && r.i("id") > x.lastTask {
			x.at, x.lastTask, x.by = at, r.i("id"), r.str("owner")
			x.by, x.line = r.str("owner"), r.str("done_evidence")
			if r.set("discarded_by") {
				x.by, x.line = r.str("discarded_by"), r.str("discard_reason")
			}
		}
	}
	var out []endedRequest
	for root, x := range byRoot {
		if open[root] {
			continue
		}
		x.line = oneline(x.line)
		x.unseen = x.at > seen.floor && x.at > seen.at[root] && x.at > seen.at[x.lastTask]
		out = append(out, *x)
	}
	slices.SortFunc(out, func(a, b endedRequest) int { // newest end first
		return cmp.Or(cmp.Compare(b.at, a.at), cmp.Compare(b.root, a.root))
	})
	return out, nil
}

// view is the request as requests.view shows it, in ended and in decided.
func (x endedRequest) view() map[string]any {
	return map[string]any{"task": x.root, "title": x.title, "state": x.state, "at": ts(x.at), "by": x.by, "line": x.line, "unseen": x.unseen}
}
