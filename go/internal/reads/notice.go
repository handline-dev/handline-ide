package reads

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/scheduler/sysres"
	"github.com/handline/handline/go/taskboard/rulesfold"
)

// The notice kinds: what the founder is asked to do. Each has its switch (noticeSwitch).
const (
	NoticeAllow  = "allow"
	NoticeDecide = "decide"
	NoticeReview = "review"
	NoticeDone   = "done"
	NoticeByHand = "by_hand"
	noticeMost   = 180
)

// NoticeKinds is every notice kind, in the order the settings list them.
var NoticeKinds = []string{NoticeAllow, NoticeDecide, NoticeReview, NoticeDone, NoticeByHand}

// noticeOfNeed is the switch a notice of each need is under.
var noticeOfNeed = map[string]string{NeedPermission: NoticeAllow, NeedProposal: NoticeAllow, NeedDecision: NoticeDecide, NeedQuestion: NoticeDecide,
	NeedApproval: NoticeReview, NeedAlert: NoticeByHand, NeedNote: NoticeByHand}

// needVerb is what a notice of each need says to do: the word of its Requests row.
var needVerb = map[string]string{NeedApproval: "Approve", NeedDecision: "Decide", NeedQuestion: "Answer", NeedPermission: "Allow",
	NeedProposal: "Allow", NeedAlert: "Do by hand", NeedNote: "Do by hand"}

// What a proposal of each kind asks to allow; a kind not here is "a change".
var allowWhat = map[string]string{"run": "a command", "rules": "a rules change", "context": "a prompt change", "team": "a new workspace",
	"add": "a team change", "retire": "a team change", "rename": "a team change", "settings": "a settings change",
	"schedule": "a schedule", "sandbox": "a sandbox change", "secret": "secrets", "hang": "a thing to hang", "call": "a change"}

var (
	noticeFence = regexp.MustCompile("(?s)```.*?(```|$)")
	noticeCode  = regexp.MustCompile("`[^`\n]*`")
	noticeHex   = regexp.MustCompile(`^[0-9a-fA-F]{7,64}$`)
	noticeRef   = regexp.MustCompile(`^(?:T|#)\d+$`)
	noticeKey   = regexp.MustCompile(`^[A-Za-z0-9_-]{20,}$`)
	noticeTrim  = "()[]{}<>,.;:!?\"'"
)

// noticeSwitch is the setting that switches notices of each kind on and off.
var noticeSwitch = map[string]config.Flag{NoticeAllow: config.PushAllow, NoticeDecide: config.PushDecide, NoticeReview: config.PushReview,
	NoticeDone: config.PushDone, NoticeByHand: config.PushByHand}

// NoticeID is the id of the notice of For you item it: one per task, so a newer notice of a task takes the older one's place.
func (e *Env) NoticeID(it map[string]any) (string, error) {
	kind, id := fmt.Sprint(it["kind"]), fmt.Sprint(it["id"])
	if kind == "comment" {
		tid, err := e.commentTask(id)
		if err != nil || tid != 0 {
			return "task:" + strconv.FormatInt(tid, 10), err
		}
	}
	return kind + ":" + id, nil
}

// Notice is the notice of For you item it for the person the reads are for: {id, kind, title, body, silent}; nil when its kind is
// switched off.
func (e *Env) Notice(it map[string]any) (map[string]any, error) {
	need := fmt.Sprint(it["need"])
	kind := noticeOfNeed[need]
	if it["kind"] == KindMacAsk { // an alert, but what it tells of is a permission
		kind = NoticeAllow
	}
	if kind == "" || (it["kind"] != "proposal" && !e.noticeOn(kind)) {
		return nil, nil
	}
	id, err := e.NoticeID(it)
	if err != nil {
		return nil, err
	}
	agent, _ := it["agent"].(string)
	verb, where, body := needVerb[need], "", ""
	switch it["kind"] {
	case "task":
		tid, _ := strconv.ParseInt(fmt.Sprint(it["id"]), 10, 64)
		where, body, err = e.taskNotice(tid, agent)
	case "comment":
		if t, onTask := strings.CutPrefix(id, "task:"); onTask {
			tid, _ := strconv.ParseInt(t, 10, 64)
			where, body, err = e.taskNotice(tid, agent)
		} else {
			where, body = e.agentWorkspace(agent), e.said(agent, fmt.Sprint(it["title"]))
		}
	case "prompt":
		where = e.agentWorkspace(agent)
		if need == NeedPermission {
			verb += " a command"
		}
		var tid int64
		if tid, _, err = db.CurrentTask(e.DB, agent); err == nil {
			body, err = e.taskTitle(tid)
			body = e.said(agent, body)
		}
	case "proposal":
		return e.proposalNotice(id, kind, fmt.Sprint(it["id"]))
	case "machine":
		where, body = sysres.MachineName(), addr.RenderFor(e.DB, e.person(), fmt.Sprint(it["title"]))
	case KindMacAsk:
		verb, body, err = e.macAskNotice(fmt.Sprint(it["id"]))
	}
	if err != nil {
		return nil, err
	}
	return e.notice(id, kind, verb, where, body), nil
}

// DoneNotice is the notice that task tid is done: silent, by the agent that owns it; nil when done notices are switched off.
func (e *Env) DoneNotice(tid int64) (map[string]any, error) {
	if !e.noticeOn(NoticeDone) {
		return nil, nil
	}
	where, body, err := e.taskNotice(tid, "")
	if err != nil {
		return nil, err
	}
	return e.notice("task:"+strconv.FormatInt(tid, 10), NoticeDone, "Done", where, body), nil
}

// DoneFor is the person told that task tid is done: its asker when a person asked for it, its TaskPerson for a story (a task with
// sub-tasks) no person asked for; "" for a sub-task, any other task, or none.
func (e *Env) DoneFor(tid int64) (string, error) {
	t, err := queryOne(e.DB, "SELECT parent_task, reporter, opened_by, (SELECT COUNT(*) FROM tasks c WHERE c.parent_task = t.id) AS children "+
		"FROM tasks t WHERE id = ?", tid)
	if err != nil || t == nil || t.set("parent_task") {
		return "", err
	}
	asker := t.str("reporter")
	if asker == "" {
		asker = t.str("opened_by")
	}
	switch {
	case actor.IsPerson(asker):
		return asker, nil
	case t.i("children") > 0:
		return addr.Decider(e.DB, tid)
	}
	return "", nil
}

// DoneStands is whether notice id is a task's done notice for the person the reads are for, which a closing item must not withdraw.
func (e *Env) DoneStands(id string) (bool, error) {
	t, ok := strings.CutPrefix(id, "task:")
	tid, err := strconv.ParseInt(t, 10, 64)
	if !ok || err != nil || !e.noticeOn(NoticeDone) {
		return false, nil
	}
	done, err := queryOne(e.DB, "SELECT 1 AS n FROM tasks WHERE id = ? AND done_at IS NOT NULL", tid)
	if err != nil || done == nil {
		return false, err
	}
	person, err := e.DoneFor(tid)
	return person == e.person(), err
}

func (e *Env) notice(id, kind, verb, where, body string) map[string]any {
	title := verb
	if where != "" {
		title += " · " + where
	}
	silent := kind == NoticeDone || !config.PushSound.Of(e.Home)
	return map[string]any{"id": id, "kind": kind, "title": title, "body": noticeLine(body), "silent": silent}
}

func (e *Env) noticeOn(kind string) bool {
	return e.Home == "" || noticeSwitch[kind].Of(e.Home)
}

// taskNotice is where task tid is (its agent's workspace, by name) and "<agent>: <title>", the agent being agent or else the task's owner.
func (e *Env) taskNotice(tid int64, agent string) (string, string, error) {
	where, said, err := e.taskSpace(tid, agent)
	return where.name, said, err
}

// taskSpace is the workspace task tid is in (its owner's, else agent's, else its opener's) and "<agent>: <title>".
func (e *Env) taskSpace(tid int64, agent string) (space, string, error) {
	t, err := queryOne(e.DB, "SELECT title, owner, opened_by FROM tasks WHERE id = ?", tid)
	if err != nil || t == nil {
		return e.agentSpace(agent), "", err
	}
	title, owner, opener := t.str("title"), t.str("owner"), t.str("opened_by")
	if agent == "" || actor.IsPerson(agent) {
		agent = owner
	}
	var where space
	for _, a := range []string{owner, agent, opener} {
		if where = e.agentSpace(a); where.key != "" {
			break
		}
	}
	return where, e.said(agent, title), nil
}

func (e *Env) taskTitle(tid int64) (string, error) {
	t, err := queryOne(e.DB, "SELECT title FROM tasks WHERE id = ?", tid)
	return t.str("title"), err
}

// proposalNotice words the notice and adds the subject when the proposal can be allowed from the notice.
func (e *Env) proposalNotice(id, kind, wire string) (map[string]any, error) {
	var found *proposal
	for _, candidate := range e.visibleProposals() {
		if fmt.Sprint(candidate.wireID) != wire {
			continue
		}
		if found != nil {
			// The wire id is ambiguous, so the notice cannot identify a version to allow.
			found = nil
			break
		}
		found = &candidate
	}
	if found != nil && found.text("kind") == rulesfold.ReviewKind {
		kind = NoticeReview
	}
	if !e.noticeOn(kind) {
		return nil, nil
	}
	if found == nil {
		return e.notice(id, kind, "Allow a change", "", ""), nil
	}
	p := *found
	proposalKind := p.text("kind")
	verb := "Allow " + allowWhat[proposalKind]
	switch {
	case proposalKind == rulesfold.ReviewKind:
		verb = "Review your preferences"
	case proposalKind == "bundle":
		verb = fmt.Sprintf("Allow %d changes", len(p.items()))
	case proposalKind == "context":
		if keys, _ := p.sets(); len(keys) == 1 && keys[0] == db.PartRules {
			verb = "Allow a rules change"
		}
	case allowWhat[proposalKind] == "":
		verb = "Allow a change"
	}
	agent := p.text("requested_by")
	if !p.truthy("requested_by") {
		agent = p.text("agent")
	}
	text := firstLine(p.text("why"))
	if t, _ := p.get("task").(int64); t > 0 {
		title, err := e.taskTitle(t)
		if err != nil {
			return nil, err
		}
		if title != "" {
			text = title
		}
	}
	notice := e.notice(id, kind, verb, e.agentWorkspace(agent), e.said(agent, text))
	if p.state == "open" && allowsFromNotice(p) {
		notice["subject"] = p.subject()
	}
	return notice, nil
}

func allowsFromNotice(p proposal) bool {
	for _, step := range p.steps() {
		kind := step.text("kind")
		if kind == "context" || kind == rulesfold.ReviewKind || (kind == "secret" && len(step.secretAsk().adds) > 0) {
			return false
		}
	}
	return true
}

// said is "<agent>: <text>" with the agent by the name the person uses and each ref in text written out; text alone with no agent.
func (e *Env) said(agent, text string) string {
	text = addr.RenderFor(e.DB, e.person(), text)
	if _, _, ok := actor.Parse(agent); !ok || actor.IsPerson(agent) {
		return text
	}
	name := addr.For(e.DB, e.person(), agent)
	if strings.TrimSpace(text) == "" {
		return name
	}
	return name + ": " + text
}

// agentWorkspace is the name of the workspace agent (a key) is in, "" when it is no agent.
func (e *Env) agentWorkspace(agent string) string { return e.agentSpace(agent).name }

// space is a workspace by its key and its name.
type space struct{ key, name string }

// agentSpace is the workspace agent (a key) is in; empty when it is no agent.
func (e *Env) agentSpace(agent string) space {
	k, id, ok := actor.Parse(agent)
	if !ok || k != actor.Agent {
		return space{}
	}
	w, _ := queryOne(e.DB, "SELECT w.id, w.name FROM agents a JOIN workspaces w ON w.id = a.workspace WHERE a.id = ?", id)
	if w == nil {
		return space{}
	}
	return space{key: actor.Key(actor.Workspace, w.i("id")), name: w.str("name")}
}

// commentTask is the task comment id is on, 0 when it is none (an ask on no task is named by its request's ref).
func (e *Env) commentTask(id string) (int64, error) {
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return 0, nil
	}
	c, err := queryOne(e.DB, "SELECT task_id FROM task_comments WHERE id = ?", n)
	return c.i("task_id"), err
}

// noticeLine is text as a notice's one line of plain words: no code block or span (a command), task or comment number, sha, path, link
// or key-like word, cut near noticeMost characters at a word.
func noticeLine(text string) string {
	text = plainLine(noticeCode.ReplaceAllString(noticeFence.ReplaceAllString(text, ""), ""))
	var words []string
	for _, w := range strings.Fields(text) {
		if !unshown(w) {
			words = append(words, w)
		}
	}
	s := strings.Join(words, " ")
	if r := []rune(s); len(r) > noticeMost {
		cut := string(r[:noticeMost])
		if i := strings.LastIndex(cut, " "); i > noticeMost/2 {
			cut = cut[:i]
		}
		s = strings.TrimRight(cut, " ,;:") + "…"
	}
	return s
}

// unshown is whether word is one a notice never shows: a task or comment number, a sha, a path, a link, or a key (a long run of letters
// and digits, or an assignment).
func unshown(word string) bool {
	bare := strings.TrimSuffix(strings.TrimSuffix(strings.Trim(word, noticeTrim), "'s"), "’s")
	if _, v, ok := strings.Cut(bare, "="); ok && v != "" {
		return true // an assignment: a setting or a key
	}
	digits, letters := strings.ContainsAny(bare, "0123456789"), strings.IndexFunc(bare, unicode.IsLetter) >= 0
	switch {
	case bare == "":
		return false
	case noticeRef.MatchString(bare), strings.Contains(bare, "://"):
		return true
	case noticeHex.MatchString(bare) && digits && letters:
		return true
	case noticeKey.MatchString(bare) && (digits || strings.ContainsAny(bare, "_")):
		return true
	case strings.HasPrefix(bare, "/"), strings.HasPrefix(bare, "~/"), strings.HasPrefix(bare, "./"):
		return true
	}
	// a relative path: a folder and a file (go/x.go), or folders (apps/web/src)
	if i := strings.Index(bare, "/"); i > 0 && i < len(bare)-1 {
		return strings.Count(bare, "/") > 1 || strings.Contains(bare[i:], ".")
	}
	return false
}
