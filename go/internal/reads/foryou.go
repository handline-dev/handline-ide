package reads

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/internal/prefs"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/taskboard/requestref"
)

func forYouItem(kind, id string, task int64, agent any, title, need string, since any) map[string]any {
	var on any
	if task != 0 {
		on = task
	}
	return map[string]any{"kind": kind, "id": id, "task": on, "agent": agent, "title": title, "need": need, "since": since}
}

// ForYou is the open items waiting on the founder, newest first, whatever each is made of, so a badge, a push and Later share one set;
// and the count of the rows they make (TurnCount), the number every badge shows. An item of a draft is left out: its turn shows on the
// draft, and in here once it is queued.
func (e *Env) ForYou() ([]map[string]any, int, error) {
	b, err := e.loadBoard()
	if err != nil {
		return nil, 0, err
	}
	var items []map[string]any
	have := map[string]bool{}
	add := func(it map[string]any, task int64) error {
		key := it["kind"].(string) + "\x00" + it["id"].(string)
		if have[key] {
			return nil
		}
		if draft, err := e.isDraft(b, task); err != nil || draft {
			return err
		}
		have[key] = true
		items = append(items, it)
		return nil
	}

	// Asks to the founder, one item for a task whatever number of requests are open on it. A say asks nothing.
	mail, err := e.mailboxRowsKept(false)
	if err != nil {
		return nil, 0, err
	}
	for _, m := range mail {
		if m.kind == "say" {
			continue
		}
		linked, err := queryOne(e.DB, "SELECT t.id, t.title FROM tasks t JOIN task_requests l ON l.task_id = t.id WHERE l.request_id = ? ORDER BY t.id LIMIT 1", m.id)
		if err != nil {
			return nil, 0, err
		}
		kind, id, title, task := "comment", m.ref, firstLine(withoutLead(m.body)), int64(0)
		if linked != nil {
			task = linked.i("id")
		}
		switch {
		case m.comment != 0:
			id = strconv.FormatInt(m.comment, 10)
			if task == 0 {
				on, err := queryOne(e.DB, "SELECT task_id FROM task_comments WHERE id = ?", m.comment)
				if err != nil {
					return nil, 0, err
				}
				if on != nil {
					task = on.i("task_id")
				}
			}
		case task != 0:
			kind, id, title = "task", strconv.FormatInt(task, 10), linked.str("title")
		}
		need := NeedQuestion
		if kind != "comment" {
			if need, err = e.taskNeed(task); err != nil {
				return nil, 0, err
			}
		}
		if err := add(forYouItem(kind, id, task, m.from, title, need, ts(m.ts)), task); err != nil {
			return nil, 0, err
		}
	}

	// Tasks with the founder's own turn on top that no ask above already stands for.
	open, err := e.openTasks()
	if err != nil {
		return nil, 0, err
	}
	ids := make([]int64, len(open))
	for i, t := range open {
		ids[i] = t.i("id")
	}
	asked, err := e.asksOn(ids, e.person())
	if err != nil {
		return nil, 0, err
	}
	for _, t := range open {
		a := asked[t.i("id")]
		if a == nil || !a.turn {
			continue
		}
		need, err := e.taskNeed(t.i("id"))
		if err != nil {
			return nil, 0, err
		}
		from := t.str("reporter")
		if from == "" {
			from = t.str("opened_by")
		}
		if err := add(forYouItem("task", strconv.FormatInt(t.i("id"), 10), t.i("id"), from, t.str("title"), need, ts(a.since)), t.i("id")); err != nil {
			return nil, 0, err
		}
	}

	owner, err := e.personIsOwner()
	if err != nil {
		return nil, 0, err
	}

	waits, err := e.waitItems(owner)
	if err != nil {
		return nil, 0, err
	}
	for _, it := range waits {
		task, _ := it["task"].(int64)
		if err := add(it, task); err != nil {
			return nil, 0, err
		}
	}

	// proposals that wait for the founder (a client counts the dot from open, never applying), and a run he started while it runs.
	for _, p := range e.proposals() {
		if owner && (p.state == "open" || e.running(p)) {
			if err := add(forYouItem("proposal", fmt.Sprint(p.wireID), 0, p.shownAgent(), p.title(), NeedProposal, ts(p.created)), 0); err != nil {
				return nil, 0, err
			}
		}
	}

	// What the daemon needs and cannot do itself.
	var warnings []founderWarning
	if owner {
		if warnings, err = e.founderWarnings(); err != nil {
			return nil, 0, err
		}
	}
	for _, w := range warnings {
		if err := add(forYouItem("machine", w.id, w.task, nil, w.title, w.need(), w.since), w.task); err != nil {
			return nil, 0, err
		}
	}

	deferred, err := prefs.LaterOf(e.DB, e.person())
	if err != nil {
		return nil, 0, err
	}
	now := time.Now()
	for _, it := range items {
		l, ok := deferred[it["kind"].(string)+":"+it["id"].(string)]
		if ok && !l.Over(now, e.taskIsOpen) {
			it["later"] = laterView(l)
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if as, bs := fmt.Sprint(a["since"]), fmt.Sprint(b["since"]); as != bs {
			return as > bs
		}
		if a["kind"] != b["kind"] {
			return a["kind"].(string) > b["kind"].(string)
		}
		return a["id"].(string) > b["id"].(string)
	})
	return items, TurnCount(items), nil
}

// waitItems are what agents wait on that the person the reads are for answers, or sees answered elsewhere: the macOS permission windows
// an agent's command raised, while one is up (macOS alone answers them, so they are alerts and in no count), and the prompts that stand,
// each for the person whose turn it is.
func (e *Env) waitItems(owner bool) ([]map[string]any, error) {
	var out []map[string]any
	macs, err := e.macAsksFor(owner)
	if err != nil {
		return nil, err
	}
	for _, r := range macs {
		task, _ := r["task"].(int64)
		it := forYouItem(KindMacAsk, r["id"].(string), task, r["agent"], macAskTitle(r), NeedAlert, r["since"])
		it["macos"] = r
		out = append(out, it)
	}
	prompts, err := query(e.DB, "SELECT * FROM prompt_blocks WHERE gone_at IS NULL AND last_seen >= ? ORDER BY id", time.Now().Unix()-promptStaleS)
	if err != nil {
		return nil, err
	}
	for _, r := range prompts {
		whose, err := requestref.PromptPerson(e.DB, r.str("agent"))
		if err != nil {
			return nil, err
		}
		if whose != e.person() {
			continue
		}
		p := promptOf(r.str("agent"), r)
		title := "needs your answer"
		for _, k := range []string{"command", "tool", "reason"} {
			if s, _ := p[k].(string); s != "" {
				title = s
				break
			}
		}
		need := NeedDecision
		if p["kind"] == "permission" {
			need = NeedPermission
		}
		it := forYouItem("prompt", p["id"].(string), 0, p["agent"], title, need, p["since"])
		if it["prompt"], err = e.promptFor(p); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, nil
}

// laterView is a deferral as the contract's Later.
func laterView(l prefs.Later) map[string]any {
	if l.AfterTask > 0 {
		return map[string]any{"after_task": l.AfterTask}
	}
	return map[string]any{"until": l.Until}
}

// isDraft says whether task (0: none) is a draft.
func (e *Env) isDraft(b *board, task int64) (bool, error) {
	if task == 0 {
		return false, nil
	}
	t, err := queryOne(e.DB, "SELECT *, "+taskActing+" FROM tasks WHERE id = ?", task)
	return t != nil && b.state(t) == "draft", err
}

// taskIsOpen says whether the task exists and is neither done nor discarded.
func (e *Env) taskIsOpen(id int64) bool {
	r, err := queryOne(e.DB, "SELECT 1 AS n FROM tasks WHERE id = ? AND "+openTask, id)
	return err == nil && r != nil
}

// withoutLead is a comment's ask without the leading mention that addressed it (addr.Lead, as the daemon reads whom it is to).
func withoutLead(text string) string {
	t := strings.TrimSpace(text)
	if lead := addr.Lead(t); lead != "" {
		t = strings.TrimPrefix(t, addr.Ref(lead))
	}
	return strings.TrimSpace(t)
}

// personIsOwner is whether the person the reads are for is an owner: the proposals and machine needs are theirs.
func (e *Env) personIsOwner() (bool, error) {
	_, id, _ := actor.Parse(e.person())
	var role string
	err := e.DB.QueryRow("SELECT role FROM people WHERE id = ? AND removed_at IS NULL", id).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return role == "owner", err
}
