package reads

import (
	"cmp"
	"slices"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
)

type EndedMark struct {
	At, LastTask int64
}

// UnseenEnded is the person's Done section with each end time captured; a repeat end in the same second shares the old marker.
func (e *Env) UnseenEnded(person, workspace string) (map[int64]EndedMark, error) {
	view := e.For(person).oneAnswer()
	board, err := view.loadBoard()
	if err != nil {
		return nil, err
	}
	ended, err := view.endedRequests(time.Now().Unix(), board)
	if err != nil {
		return nil, err
	}
	spaces := map[string]string{}
	marks := map[int64]EndedMark{}
	for _, request := range ended {
		if !request.unseen {
			continue
		}
		if workspace != "" {
			where, err := view.seenAgentSpace(request.by, spaces)
			if err != nil {
				return nil, err
			}
			if where != workspace {
				continue
			}
		}
		marks[request.root] = EndedMark{At: request.at, LastTask: request.lastTask}
	}
	return marks, nil
}

func (e *Env) seenAgentSpace(agent string, spaces map[string]string) (string, error) {
	if where, found := spaces[agent]; found {
		return where, nil
	}
	id, err := team.WorkspaceOfAgent(e.DB, agent)
	if err != nil {
		return "", err
	}
	where := ""
	if id != 0 {
		where = actor.Key(actor.Workspace, id)
	}
	spaces[agent] = where
	return where, nil
}

// An ended request is a request of the founder's (a task that is its own request: a message of theirs made it, or they opened it) whose whole tree has ended: the
// root and the tasks that serve it. A root done with "handed to X" is open until that task ends. Its end is the last end in the tree.

// endedRequest is one ended request: its root, how the last task of its tree ended, and whether the founder has not seen it.
type endedRequest struct {
	root         int64
	title, state string
	by, line     string
	at           int64
	unseen       bool
	lastTask     int64
}

// withoutDecidedRequests leaves a seen request with an answer as its task decision, not a second request row.
func (e *Env) withoutDecidedRequests(requests []endedRequest) ([]endedRequest, error) {
	if len(requests) == 0 {
		return requests, nil
	}
	ids := make([]int64, len(requests))
	for index, request := range requests {
		ids[index] = request.root
	}
	args := append([]any{e.person()}, anySlice(ids)...)
	rows, err := query(e.DB, "SELECT DISTINCT "+eventTask+" AS task FROM events WHERE agent = ? AND "+decisionSQL+" AND "+eventTask+" IN ("+sqltext.Marks(len(ids))+")", args...)
	if err != nil {
		return nil, err
	}
	decided := map[int64]bool{}
	for _, r := range rows {
		decided[r.i("task")] = true
	}
	out := make([]endedRequest, 0, len(requests))
	for _, request := range requests {
		if !decided[request.root] {
			out = append(out, request)
		}
	}
	return out, nil
}

var endedRequestsSQL = "WITH roots(id) AS (SELECT id FROM tasks WHERE request = id AND (done_evidence IS NOT NULL OR discarded_by IS NOT NULL)" +
	" AND EXISTS (SELECT 1 FROM tasks recent WHERE recent.request = tasks.id AND (recent.done_at >= ? OR recent.discarded_at >= ?))" +
	"), " +
	"tree(root, id) AS (SELECT id, id FROM roots UNION SELECT request, id FROM tasks WHERE request IN (SELECT id FROM roots) " +
	") SELECT tree.root, t.*, " + taskActingT + ", " + endedAt + " FROM tree JOIN tasks t ON t.id = tree.id"

func endedRequestWork(r row, root int64, begun bool) bool {
	return r.i("id") == root || requestAgent(r) != "" && (r.set("queued_by") || r.set("sent_at") || begun)
}

// endedRequests is the ended requests of the last requestWindowS seconds, newest end first. One is unseen when its end is after the floor and
// after the person's mark on its root and on the task that ended last.
func (e *Env) endedRequests(clock int64, board *board) ([]endedRequest, error) {
	since := clock - requestWindowS
	rows, err := query(e.DB, endedRequestsSQL, since, since)
	if err != nil {
		return nil, err
	}
	seen, err := e.resultMarks()
	if err != nil {
		return nil, err
	}
	byRoot := map[int64]*endedRequest{}
	roots := map[int64]row{}
	open := map[int64]bool{}
	for _, r := range rows {
		root := r.i("root")
		if !endedRequestWork(r, root, board.begun[r.i("id")]) {
			continue
		}
		if !r.set("done_evidence") && !r.set("discarded_by") {
			if requestAgent(r) != "" && board.state(r) != "draft" {
				open[root] = true
			}
			continue
		}
		x := byRoot[root]
		if x == nil {
			x = &endedRequest{root: root}
			byRoot[root] = x
		}
		if root == r.i("id") {
			roots[root] = r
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
	ids := make([]int64, 0, len(roots))
	for id := range roots {
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	origins, err := e.originsIn(ids)
	if err != nil {
		return nil, err
	}
	senders, err := e.personsIn(ids)
	if err != nil {
		return nil, err
	}
	people, err := queryOne(e.DB, "SELECT COUNT(*) AS n FROM people WHERE join_state = 'joined'")
	if err != nil {
		return nil, err
	}
	var out []endedRequest
	for root, x := range byRoot {
		if open[root] || x.at < since || (people.i("n") > 1 && requestedBy(roots[root], origins[root], senders[root]) != e.person()) {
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
