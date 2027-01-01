package reads

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/internal/prefs"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/owners"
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
// and the count of the rows they make (TurnCount), the number every badge shows. An ask on a draft is left out while its story (the
// draft's parent) has an item, which asks for the draft's Run and so stands for it; else it is an item of its own.
func (e *Env) ForYou() ([]map[string]any, int, error) {
	if e.once == nil {
		e = e.oneAnswer()
	}
	b, err := e.loadBoard()
	if err != nil {
		return nil, 0, err
	}
	var items []map[string]any
	type draftItem struct {
		it    map[string]any
		story int64
	}
	var drafts []draftItem
	have := map[string]bool{}
	asks := map[string]string{} // when each item's newest ask was made
	from := map[string]int64{}  // the time an item's agent dated it from
	add := func(it map[string]any, task int64) error {
		key := forYouKey(it)
		asks[key] = max(asks[key], fmt.Sprint(it["since"]))
		if have[key] {
			return nil
		}
		have[key] = true
		draft, story, err := e.draftStory(b, task)
		if err != nil {
			return err
		}
		if draft {
			drafts = append(drafts, draftItem{it, story})
		} else {
			items = append(items, it)
		}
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
	owner, err := e.personIsOwner()
	if err != nil {
		return nil, 0, err
	}
	runs := e.runsAsking(owner)
	for _, t := range open {
		a := asked[t.i("id")]
		if a == nil || !a.turn || runs[a.run] { // a run proposal's turn: the proposal's own item stands for it
			continue
		}
		need, err := e.taskNeed(t.i("id"))
		if err != nil {
			return nil, 0, err
		}
		by := t.str("reporter")
		if by == "" {
			by = t.str("opened_by")
		}
		it := forYouItem("task", strconv.FormatInt(t.i("id"), 10), t.i("id"), by, t.str("title"), need, ts(a.since))
		if key := forYouKey(it); !have[key] {
			from[key] = a.from
		}
		if err := add(it, t.i("id")); err != nil {
			return nil, 0, err
		}
		asks[forYouKey(it)] = max(asks[forYouKey(it)], ts(a.asked).(string))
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

	// proposals that wait for the founder (a client counts the dot from open, never applying), and a run he started while it runs, listed
	// in no count. A run proposal is on the task its agent raised it on: that task's ask.
	for _, p := range e.visibleProposals() {
		if !owner || p.state != "open" && !e.running(p) {
			continue
		}
		need, task := NeedProposal, int64(0)
		if p.text("kind") == "run" {
			task, _ = p.get("task").(int64)
			if p.state != "open" {
				need = NeedRunning
			}
		}
		if err := add(forYouItem("proposal", fmt.Sprint(p.wireID), task, p.shownAgent(), e.titleOf(p), need, ts(p.created)), task); err != nil {
			return nil, 0, err
		}
	}

	// What the daemon needs and cannot do itself.
	var warnings []founderWarning
	if owner {
		if warnings, err = e.founderWarnings(); err != nil {
			return nil, 0, err
		}
	} else {
		if warnings, err = e.founderWarnings(); err != nil {
			return nil, 0, err
		}
		warnings = slices.DeleteFunc(warnings, func(w founderWarning) bool { return w.view["kind"] != "github" })
	}
	for _, w := range warnings {
		it := forYouItem("machine", w.id, w.task, nil, w.title, w.need(), w.since)
		if m, ok := w.view["machine"]; ok {
			it["machine"] = m
		}
		if err := add(it, w.task); err != nil {
			return nil, 0, err
		}
	}
	if e.OfflineDevices != nil {
		offline, err := e.OfflineDevices(e.DB, e.person())
		if err != nil {
			return nil, 0, err
		}
		for _, it := range offline {
			if err := add(it, 0); err != nil {
				return nil, 0, err
			}
		}
	}

	stories := map[int64]bool{} // the tasks with an item, which stands for their drafts
	for _, it := range items {
		if task, _ := it["task"].(int64); task != 0 {
			stories[task] = true
		}
	}
	for _, d := range drafts {
		if !stories[d.story] && d.it["kind"] != "machine" { // a warning about a draft waits until it is queued
			items = append(items, d.it)
		}
	}

	deferred, err := prefs.LaterOf(e.DB, e.person())
	if err != nil {
		return nil, 0, err
	}
	for _, it := range items {
		key := forYouKey(it)
		var entry *prefs.Later
		if l, ok := deferred[key]; ok {
			entry = &l
		}
		if err := e.putOff(it, entry, asks[key], from[key]); err != nil {
			return nil, 0, err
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

// runsAsking is the run proposals that wait for the person or run, by id, when they are an owner: each is its own item, which stands
// for the turn on its task.
func (e *Env) runsAsking(owner bool) map[string]bool {
	out := map[string]bool{}
	if !owner {
		return out
	}
	for _, p := range e.proposals() {
		if p.text("kind") == "run" && (p.state == "open" || e.running(p)) {
			out[p.text("id")] = true
		}
	}
	return out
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

// forYouKey names a For you item as the keys of NavPrefs.later do.
func forYouKey(it map[string]any) string { return it["kind"].(string) + ":" + it["id"].(string) }

// Waiting is the For you items that wait on person, put off or not, by forYouKey.
func (e *Env) Waiting(person string) (map[string]bool, error) {
	items, _, err := e.For(person).ForYou()
	out := map[string]bool{}
	for _, it := range items {
		out[forYouKey(it)] = true
	}
	return out, err
}

// putOff gives item it its later while it is put off, and else dates it from when it came back. The person's entry says when, for the ask
// it was given for (asked: when the newest was made); a newer ask ends it. With none, the time the agent dated the ask from does.
func (e *Env) putOff(it map[string]any, entry *prefs.Later, asked string, from int64) error {
	var back int64
	view := map[string]any{"until": ts(from)}
	switch {
	case entry != nil && entry.At >= asked:
		var open bool
		var err error
		if back, open, err = e.laterEnd(*entry); err != nil {
			return err
		}
		view = laterView(*entry)
		if open {
			it["later"] = view
			return nil
		}
	case from != 0:
		back = from
	case entry != nil:
		it["since"] = asked
		return nil
	}
	if back > time.Now().Unix() {
		it["later"] = view
	} else if at := ts(back).(string); at > fmt.Sprint(it["since"]) {
		it["since"] = at
	}
	return nil
}

// laterEnd is when deferral l ends or ended: its time, or when its task was done or discarded, 0 for a task that is none; open while that
// task is open.
func (e *Env) laterEnd(l prefs.Later) (at int64, open bool, err error) {
	if until, ok := l.UntilUnix(); ok {
		return until, false, nil
	}
	t, err := queryOne(e.DB, "SELECT "+openTask+" AS open, COALESCE(done_at, discarded_at, 0) AS ended FROM tasks WHERE id = ?", l.AfterTask)
	if err != nil || t == nil {
		return 0, false, err
	}
	return t.i("ended"), t.i("open") == 1, nil
}

// laterView is a deferral as the contract's Later.
func laterView(l prefs.Later) map[string]any {
	if l.AfterTask > 0 {
		return map[string]any{"after_task": l.AfterTask}
	}
	return map[string]any{"until": l.Until}
}

// draftStory says whether task (0: none) is a draft, and its story: its parent, 0 for none.
func (e *Env) draftStory(b *board, task int64) (bool, int64, error) {
	if task == 0 {
		return false, 0, nil
	}
	t, err := queryOne(e.DB, "SELECT *, "+taskActing+" FROM tasks WHERE id = ?", task)
	if err != nil || t == nil || b.state(t) != "draft" {
		return false, 0, err
	}
	return true, t.i("parent_task"), nil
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
	return owners.Is(e.Home, e.person()), nil
}
