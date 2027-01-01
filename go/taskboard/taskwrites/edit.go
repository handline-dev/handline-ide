package taskwrites

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/store"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/jsontext"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/kit/timefmt"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/watch"
)

// Edited is what a committed task.edit leaves for the telling layer.
type Edited struct {
	Task     int64
	By       string
	Body     bool     // a body was given: the holder of a doing task is told it changed
	WasOwner string   // the owner before the edit, when an owner was given: a task that changed hands is sent on
	Freed    []string // the owners whose last blocker the edit cleared, or whose current task it blocked: their turn is reconsidered
	Stopped  []Retired
}

// quote quotes a string for a message: single quotes unless it holds one and no double quote, the quote and \ escaped.
func quote(s string) string {
	q := byte('\'')
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		q = '"'
	}
	var b strings.Builder
	b.WriteByte(q)
	for _, r := range s {
		switch {
		case r == rune(q) || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\x%02x`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte(q)
	return b.String()
}

func priorityRef(n int64) string { return fmt.Sprintf("P%d", n) }

// pointsRef is an estimate as an edit records it: "" for none.
func pointsRef(n int64) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("%d points", n)
}

// estimatePoints are the story points a task may be estimated at.
var estimatePoints = map[int64]bool{1: true, 2: true, 3: true, 5: true, 8: true, 13: true}

// estimateParam is the estimate param: its points, 0 for an explicit null (clear it), and whether it was given at all.
func estimateParam(p map[string]any) (int64, bool, error) {
	v, given := p["estimate"]
	if !given {
		return 0, false, nil
	}
	if v == nil {
		return 0, true, nil
	}
	n, ok := rpc.AsInt(v)
	if !ok || !estimatePoints[n] {
		return 0, false, rpc.BadParam("estimate is story points: 1, 2, 3, 5, 8 or 13", "estimate")
	}
	return n, true, nil
}

type change struct {
	key      string
	old, new string
	kept     bool // the words are kept apart from the event's text (a body, a result): the reply says only that they changed
}

// undeliverable is why task t cannot be moved to agent to, or "": the move asks to on behalf of whoever asked the old owner, or the
// tick does as whoever queued it, and with no edge from them to to that ask is denied and the task sits unread (the supervisor's sendMovedTask).
func undeliverable(tx *sql.Tx, t *task, to, home, by string) (string, error) {
	asker := t.QueuedBy.String
	live, err := db.LiveDelivery(tx, t.ID, t.Acting)
	if err != nil {
		return "", err
	}
	if live != nil {
		asker = live.Requester
	}
	asker = db.MoveRequester(asker, t.QueuedBy.String, by)
	if asker == "" || asker == to {
		return "", nil
	}
	tm, err := team.LoadTeam(home)
	if err != nil {
		return "", err
	}
	if d := tm.Route(asker, to, 0); !d.Allowed {
		return fmt.Sprintf("T%d cannot go to %s: its brief is sent on %s's behalf, and %s", t.ID, addr.Ref(to), addr.Ref(asker), d.Reason), nil
	}
	return "", nil
}

// waitIsOwnBookkeeping: a wait on a task held inside the waiting task's own team is the team's own bookkeeping and tells no one; a blocker the
// founder, another team or nobody holds is news, told as the edit's other changes are.
func waitIsOwnBookkeeping(tx *sql.Tx, home string, tid, other int64) (bool, error) {
	t, err := getTask(tx, tid)
	if err != nil || t == nil {
		return false, err
	}
	b, err := getTask(tx, other)
	if err != nil || b == nil {
		return false, err
	}
	if b.Owner == "" || actor.IsPerson(b.Owner) {
		return false, nil
	}
	if b.Owner == t.Owner || b.Owner == db.Gate { // a wait on its own PR is its owner's own
		return true, nil
	}
	tm, err := team.LoadTeam(home)
	if err != nil {
		return false, nil // no team file: nothing says it is internal, so it is told
	}
	group := tm.TeamOf(t.Owner)
	return group != "" && tm.TeamOf(b.Owner) == group, nil
}

// editTask changes a task's owner, reporter, title, priority, estimate (0 clears it), timeout and/or body changed by anyone;
// every change is kept as an edit_task event under who made it. It answers the refusal ("" when it edited) and the message.
func editTask(tx *sql.Tx, tid int64, by string, home string, owner, reporter, title, body, evidence *string, priority, estimate, timeoutS *int64) (string, string, error) {
	t, err := getTask(tx, tid)
	if err != nil {
		return "", "", err
	}
	if t == nil {
		return fmt.Sprintf("no task T%d", tid), "", nil
	}
	if why, err := personRefusal(tx, home, tid, by, "edit"); err != nil || why != "" {
		return why, "", err
	}
	reshape := title != nil || priority != nil || estimate != nil || timeoutS != nil || body != nil || evidence != nil
	if owner != nil && *owner != t.Owner && !actor.IsPerson(*owner) {
		if why, err := undeliverable(tx, t, *owner, home, by); err != nil || why != "" {
			return why, "", err
		}
	}
	if owner == nil && reporter == nil && !reshape {
		return "edit needs a new assignee, a new owner, a new title, a new priority, an estimate, --timeout, a new body, a new result, or any of them", "", nil
	}
	var changes []change
	var newBody *string
	var bodyRID int64
	if body != nil {
		text := strings.TrimSpace(textsafe.Text(*body))
		rid, requester, old, err := db.TaskBrief(tx, tid)
		if err != nil {
			return "", "", err
		}
		if rid == 0 || requester != t.OpenedBy {
			return fmt.Sprintf("task T%d has no brief its opener wrote to edit - a task begun from a message, or linked to someone else's request, keeps those words as they are", tid), "", nil
		}
		if why := personWordsRefusal(by, requester); why != "" {
			return why, "", nil
		}
		if text != strings.TrimSpace(old) {
			if err := claimImages(tx, home, by, text, old, "body"); err != nil {
				return "", "", err
			}
			newBody, bodyRID = &text, rid
			changes = append(changes, change{key: "body", old: old, new: text, kept: true})
		}
	}
	var newEvidence *string
	if evidence != nil {
		if !t.done() {
			return fmt.Sprintf("task T%d is not done - it has no result to edit yet; its result is what hl task done writes", tid), "", nil
		}
		text := strings.TrimSpace(textsafe.Text(*evidence))
		if text == "" {
			return fmt.Sprintf("a done task keeps a result - an empty one would reopen T%d", tid), "", nil
		}
		if !actor.IsPerson(by) { // merge tooling lands a PR on this text: an agent adds a comment, it does not rewrite the result
			return fmt.Sprintf("only a person can change the result of a done task; add a comment to T%d instead", tid), "", nil
		}
		if text != strings.TrimSpace(t.DoneEvidence.String) {
			newEvidence = &text
			changes = append(changes, change{key: "evidence", old: t.DoneEvidence.String, new: text, kept: true})
		}
	}
	var newOwner *string
	if owner != nil && *owner != t.Owner {
		if !contains(paths.ListAgents(home), *owner) {
			return "no agent named " + *owner, "", nil
		}
		newOwner = owner
		changes = append(changes, change{key: "owner", old: t.Owner, new: *owner})
	}
	var newReporter *string
	if reporter != nil && *reporter != t.reporter() {
		if ok, err := assignable(tx, home, *reporter); err != nil || !ok {
			return "no agent named " + *reporter, "", err
		}
		newReporter = reporter
		changes = append(changes, change{key: "reporter", old: t.reporter(), new: *reporter})
	}
	var newTitle *string
	if title != nil {
		clean := strings.TrimSpace(textsafe.Oneline(*title))
		if clean == "" {
			return "a task needs a title", "", nil
		}
		if clean != t.Title {
			newTitle = &clean
			changes = append(changes, change{key: "title", old: t.Title, new: clean})
		}
	}
	var newPriority *int64
	if priority != nil {
		if *priority < 1 || *priority > 3 {
			return fmt.Sprintf("%d is not a priority - P1, P2 or P3", *priority), "", nil
		}
		var cur int64
		if err := tx.QueryRow("SELECT priority FROM tasks WHERE id = ?", tid).Scan(&cur); err != nil {
			return "", "", err
		}
		if *priority != cur {
			newPriority = priority
			changes = append(changes, change{key: "priority", old: priorityRef(cur), new: priorityRef(*priority)})
		}
	}
	if estimate != nil {
		var cur sql.NullInt64
		if err := tx.QueryRow("SELECT estimate FROM tasks WHERE id = ?", tid).Scan(&cur); err != nil {
			return "", "", err
		}
		if *estimate != cur.Int64 {
			changes = append(changes, change{key: "estimate", old: pointsRef(cur.Int64), new: pointsRef(*estimate)})
		} else {
			estimate = nil
		}
	}
	doing := false
	if timeoutS != nil {
		switch {
		case *timeoutS <= 0:
			return "a task timeout is at least 1s - it counts time still to run, not none", "", nil
		case *timeoutS > db.MaxTaskTimeoutS:
			return fmt.Sprintf("a task timeout is at most %s - %s is longer", timefmt.Span(db.MaxTaskTimeoutS, false), timefmt.Span(*timeoutS, false)), "", nil
		}
		if doing, err = db.IsDoing(tx, t.ID); err != nil {
			return "", "", err
		}
		was := "none"
		if t.TimeoutS.Valid && t.TimeoutS.Int64 != 0 {
			was = timefmt.Span(t.TimeoutS.Int64, false)
		}
		now := timefmt.Span(*timeoutS, false) + ", once it is doing"
		if doing {
			now = timefmt.Span(*timeoutS, false) + ", from now"
		}
		changes = append(changes, change{key: "timeout", old: was, new: now})
	}
	if len(changes) == 0 {
		return fmt.Sprintf("task T%d already reads that way - nothing to edit", tid), "", nil
	}
	if err := db.EditTask(tx, tid, by, db.TaskEdit{Owner: newOwner, Reporter: newReporter, Title: newTitle, Priority: newPriority, Estimate: estimate, TimeoutS: timeoutS, IsDoing: doing}); err != nil {
		return "", "", err
	}
	if newOwner != nil {
		if err := letGoDevice(tx, &Handover{Task: tid, From: t.Owner, To: *newOwner}); err != nil {
			return "", "", err
		}
	}
	if newEvidence != nil {
		if _, err := tx.Exec("UPDATE tasks SET done_evidence = ? WHERE id = ?", *newEvidence, tid); err != nil {
			return "", "", err
		}
	}
	if newBody != nil {
		if _, err := store.ExecRequests(tx, "UPDATE @requests SET body = ? WHERE id = ?", *newBody, bodyRID); err != nil {
			return "", "", err
		}
	}
	payload := []kv{{"task_id", tid}}
	var said []string
	for _, c := range changes {
		payload = append(payload, kv{c.key, jsontext.Pairs{{K: "old", V: c.old}, {K: "new", V: c.new}}})
		if c.kept {
			said = append(said, c.key+" changed")
		} else {
			said = append(said, fmt.Sprintf("%s %s -> %s", saidAs(c.key), quote(c.old), quote(c.new)))
		}
	}
	if err := addEvent(tx, by, "edit_task", payload...); err != nil {
		return "", "", err
	}
	return "", fmt.Sprintf("task T%d edited by %s: %s", tid, addr.Ref(by), strings.Join(said, ", ")), nil
}

// prParam is task.edit's pr and pr_repo: a pull request number, and the repository it is in when the caller knows it.
func prParam(p map[string]any) (pr int64, repo string, err error) {
	if p["pr"] != nil {
		n, ok := rpc.AsInt(p["pr"])
		if !ok || n <= 0 {
			return 0, "", rpc.BadParam("pr is a pull request number", "pr")
		}
		pr = n
	}
	if p["pr_repo"] != nil {
		s, ok := p["pr_repo"].(string)
		if !ok || !watch.PullRepo(s) || pr == 0 { // owner/name as GitHub names a repository, host/path elsewhere, never a step of a path
			return 0, "", rpc.BadParam("pr_repo is the repository of pr as owner/name, or host/path off GitHub, given with pr", "pr_repo")
		}
		repo = s
	}
	return pr, repo, nil
}

// prWords is a task's pull request in words: "#418", or "owner/name#418" (a GitLab "host/path!418") when its repository is known; ""
// for none.
func prWords(repo string, pr sql.NullInt64) string {
	if !pr.Valid {
		return ""
	}
	if repo != "" {
		_, target := watch.PullTarget(repo, pr.Int64)
		return target
	}
	return fmt.Sprintf("#%d", pr.Int64)
}

// setPR names the pull request an open task's work merges in (task.edit pr), in repo when the caller says which ("" forgets the one
// it had: a bare number is read in the repository its holder works in).
func setPR(tx *sql.Tx, tid int64, by string, pr int64, repo string) (string, string, error) {
	t, err := getTask(tx, tid)
	if err != nil || t == nil {
		return fmt.Sprintf("no task T%d", tid), "", err
	}
	if t.done() || t.DiscardedBy.String != "" {
		return fmt.Sprintf("task T%d is already finished - its PR no longer matters", tid), "", nil
	}
	if t.PR.Int64 == pr && (repo == "" || repo == t.PRRepo) {
		return fmt.Sprintf("task T%d already names PR #%d - nothing to edit", tid, pr), "", nil
	}
	return linkPR(tx, t, by, pr, repo)
}

// linkPR writes task t's pull request, pr in repo, with its event; nothing when it already names that one. task.wait links the pull
// request it is told to watch through this, in its own write, so the link is never a guess from a branch.
func linkPR(tx *sql.Tx, t *task, by string, pr int64, repo string) (string, string, error) {
	if t.PR.Valid && t.PR.Int64 == pr && t.PRRepo == repo {
		return "", "", nil
	}
	old, now := prWords(t.PRRepo, t.PR), prWords(repo, sql.NullInt64{Int64: pr, Valid: true})
	if _, err := tx.Exec("UPDATE tasks SET pr = ?, pr_repo = NULLIF(?, ''), edited_by = ?, edited_at = ? WHERE id = ?", pr, repo, by, db.Now(), t.ID); err != nil {
		return "", "", err
	}
	if err := addEvent(tx, by, "edit_task", kv{"task_id", t.ID}, kv{"pr", jsontext.Pairs{{K: "old", V: old}, {K: "new", V: now}}}); err != nil {
		return "", "", err
	}
	return "", fmt.Sprintf("task T%d edited by %s: pr %s -> %s", t.ID, addr.Ref(by), quote(old), quote(now)), nil
}

// saidAs is how an edit's reply names a field: the owner column holds who works the task (its assignee), the reporter who answers for it
// (its owner). The event keeps the column names.
func saidAs(key string) string {
	switch key {
	case "owner":
		return "assignee"
	case "reporter":
		return "owner"
	}
	return key
}

// editMethod is task.edit: every part in one transaction, so a later refusal undoes the earlier parts.
func editMethod(home string, tell Teller) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		req, err := editParams(c.Server().DB, p, home)
		if err != nil {
			return nil, err
		}
		e := &editRun{editReq: req, home: home, tell: tell, me: c.Caller.Actor()}
		out, err := c.Effect(e.write)
		e.after(err)
		return out, err
	}
}
