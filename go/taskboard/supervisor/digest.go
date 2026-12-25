package supervisor

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/kit/addr"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/taskboard/attachments"
)

// Results told to whoever opened the work reach them in one digest, not one wake each.
//
// A notice (delivery.ClassBatch: a done, a child's result, a task change, a comment) is information: never typed mid-turn, it rides on the
// target's next delivery. Once the notice digest window has run from the first, the waiting ones are typed as one digest at the target's
// prompt, if it has worked since they landed: an idle agent is not woken (a turn rereads its whole conversation), nor a closed one. A
// notice that asks it to act (db.NoticeAsks: a held task's time box, a blocker) is typed at its prompt either way.

// What goes wrong is not information. A task that ends FAIL, blocked or FATAL is told to the agents waiting on it at once, as their own
// message, not held for a digest. An agent the daemon finds stopped is the exception: it is told only once its stop needs a person (not
// while it still reads "Retrying (n/3)", and not for a stop only a person or the account ends, which reaches the owner through its own
// card), and as a notice that wakes no one; the notice is taken back if the agent runs again before it was delivered. All are read as
// levels from the database each tick. So is a done that leaves its assignee with nothing it can start: its reporter is told at once
// (tellAssigneeIdle).

const (
	DigestMaxLines = 20
	ResultShown    = 80
)

var resultNotice = regexp.MustCompile(`(?s)\AT(\d+) (done|discarded) by (.+?):\s*(.*)\z`)

// heldNotice is a notice about a task its holder holds (the time box's): `T<n> (<title>), held by <agent>, <what and how long>.`, then
// perhaps `Behind it: ...`, then what to do.
var heldNotice = regexp.MustCompile(`\AT(\d+) \((.*)\), (held by \S+, [^.]+\.)( Behind it: [^.]+\.)?(?: |\z)`)

// TitleMin is the shortest a held notice's title is cut to in the digest.
const TitleMin = 20

// say writes one message to `to` from the task board, written and queued: not a notice, so it wakes a closed agent once told.
func (e *Env) say(q db.Q, to, text, reason string) int64 {
	rid := must(db.AddRequest(q, db.NewRequest{Requester: db.NoticeRequester, Target: to, Body: text, Kind: "say"}))
	must(db.AddEvent(q, db.NoticeRequester, "notice_told", db.KV{K: "request_id", V: rid}, db.KV{K: "to", V: to}, db.KV{K: "reason", V: reason}))
	return rid
}

// Notice writes one notice from the task board to `to` (delivery.ClassBatch) that asks nothing: it waits for the next digest or rides on the
// next delivery.
func (e *Env) Notice(q db.Q, to, text, reason string) (rid int64, err error) {
	return e.notice(q, db.NewRequest{Target: to, Body: text, Notice: true})
}

// AskNotice is Notice for a notice that asks `to` to act: its digest is typed at an idle agent's prompt too.
func (e *Env) AskNotice(q db.Q, to, text, reason string) (rid int64, err error) {
	return e.notice(q, db.NewRequest{Target: to, Body: text, Asks: true})
}

func (e *Env) notice(q db.Q, n db.NewRequest) (rid int64, err error) {
	defer Catch(&err)
	if actor.IsPerson(n.Target) { // the board tells the founder nothing
		return 0, nil
	}
	n.Requester, n.Kind = db.NoticeRequester, "say"
	return must(db.AddRequest(q, n)), nil
}

// BoardSay is say for a caller outside the supervisor; After then tells it once the caller's write has committed.
func (e *Env) BoardSay(q db.Q, to, text, reason string) (rid int64, err error) {
	defer Catch(&err)
	return e.say(q, to, text, reason), nil
}

// After tells target about request rid off the caller (TellNow), the way a sent message is told.
func (e *Env) After(rid int64, target string) { e.after(rid, target) }

func (e *Env) tellNowSay(q db.Q, to, text, reason string) {
	rid := e.say(q, to, text, reason)
	must(e.TellNow(q, rid))
}

// DigestLine is `T<n> · who · result (msg_<hash>)` for a result notice; any other notice is its own text. A comment's file lines follow, one each, so
// every path can be read whole.
func DigestLine(q db.Q, r *db.Request) string {
	text, files := attachments.SplitFileLines(r.Body)
	line := digestSummary(text, r.Name(q))
	for _, f := range files {
		line += "\n  " + textsafe.Oneline(f)
	}
	return line
}

func digestSummary(text, name string) string {
	body := oneSpace(textsafe.Oneline(text))
	if h := heldNotice.FindStringSubmatch(body); h != nil {
		// the title gives way, never what happened, how long or what waits behind; what to do is left out
		facts := h[3] + h[4]
		title := []rune(h[2])
		if keep := max(TitleMin, ResultShown+30-len([]rune(facts))-len(h[1])-7); len(title) > keep { // T, " (", "…), "
			title = append([]rune(strings.TrimRight(string(title[:keep]), " ")), '…')
		}
		return fmt.Sprintf("T%s (%s), %s (%s)", h[1], string(title), facts, name)
	}
	m := resultNotice.FindStringSubmatch(body)
	if m == nil {
		return fmt.Sprintf("%s (%s)", textsafe.Cut(body, ResultShown+30), name)
	}
	tid, how, who, result := m[1], m[2], m[3], m[4]
	if how != "done" {
		result = "discarded: " + result
	}
	if utf8.RuneCountInString(result) > ResultShown {
		result = strings.TrimRight(string([]rune(result)[:ResultShown]), " \t\n\r\v\f") + "…"
	}
	return fmt.Sprintf("T%s · %s · %s (%s)", tid, who, result, name)
}

// DigestText is the one message of a waiting agent's results.
func DigestText(q db.Q, rows []*db.Request) string {
	shown := rows
	if len(shown) > DigestMaxLines {
		shown = rows[:DigestMaxLines]
	}
	left := len(rows) - len(shown)
	plural := "s"
	if len(rows) == 1 {
		plural = ""
	}
	head := fmt.Sprintf("%s%d result%s since %s - `hl read <id>` shows one whole:", db.DigestHead, len(rows), plural,
		time.Unix(rows[0].LandedAt.Int64, 0).Format("15:04"))
	lines := []string{head}
	for _, r := range shown {
		lines = append(lines, DigestLine(q, r))
	}
	if left > 0 {
		lines = append(lines, fmt.Sprintf("(+%d more: `hl inbox --all`)", left))
	}
	return strings.Join(lines, "\n")
}

// atPrompt: a live session at its prompt, not mid-turn and not closed. Background work it left running does not hold a digest back.
func (e *Env) atPrompt(q db.Q, agent string) bool {
	row := stateOf(q, agent)
	return row != nil && row.State == states.Idle && !(row.ClosedAt.Valid && row.ClosedAt.Int64 != 0) && e.sessionPresent(agent)
}

// SweepDigests types one digest to each agent whose oldest waiting notice has run its window out, once it is at its prompt: an agent mid-turn
// waits for the turn's end.
func (e *Env) SweepDigests(now int64) (err error) {
	defer Catch(&err)
	q := db.Q(e.DB)
	for _, w := range must(db.AgentsWithNotices(q)) {
		if !e.registered(w.Agent) || now-w.Since < states.NoticeDigestS || !e.atPrompt(q, w.Agent) {
			continue
		}
		rows := must(db.PendingNotices(q, w.Agent))
		if len(rows) == 0 || !anyAsks(rows) && e.idleThrough(q, w.Agent, w.Since) {
			continue
		}
		// Written and marked before it is told: a tell that raises leaves the digest queued for TellUndelivered, and no second digest is built.
		rid := e.say(q, w.Agent, DigestText(q, rows), "notice digest")
		ids := requestIDs(rows)
		check(db.MarkNoticesDigested(q, ids))
		must(db.AddEvent(q, db.NoticeRequester, "notices_digested", db.KV{K: "request_id", V: rid}, db.KV{K: "to", V: w.Agent}, db.KV{K: "notices", V: ids}))
		must(e.TellNow(q, rid))
		e.log("  %s: %d waiting result(s) told in one digest (request %d)", w.Agent, len(rows), rid)
	}
	return nil
}

func anyAsks(rows []*db.Request) bool {
	for _, r := range rows {
		if r.Notice.Int64 == db.NoticeAsks {
			return true
		}
	}
	return false
}

// idleThrough: the agent has done nothing since before since, so no turn of its own saw those notices land.
func (e *Env) idleThrough(q db.Q, agent string, since int64) bool {
	last, ok := e.idleSince(q, agent)
	return !ok || last < since
}

// waitingOn is who is waiting on the agent: whoever opened a task it owns, or asked it something still queued.
func (e *Env) waitingOn(q db.Q, agent string) []string {
	known := map[string]bool{}
	for _, a := range e.agents() {
		known[a] = true
	}
	var who []string
	for _, t := range must(db.OpenTasks(q)) {
		if t.Acting == agent {
			who = append(who, t.OpenedBy)
		}
	}
	for _, r := range must(db.QueuedFor(q, agent)) {
		who = append(who, r.Requester)
	}
	var out []string
	seen := map[string]bool{}
	for _, w := range who {
		if known[w] && w != agent && !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	return out
}

// stoppedTolds is the cursor under which the notice request rid, about agent's stop, is kept so the spell's end can take it back.
func stoppedTolds(agent string) string { return "stopped_told:notice:" + agent + ":" }

// SweepStopped: an agent whose stop needs a person is told once per spell, as a notice, to whoever waits on it; the mark ends with the
// spell, and a notice not yet delivered by then is taken back.
func (e *Env) SweepStopped(now int64) (err error) {
	defer Catch(&err)
	q := db.Q(e.DB)
	stalled := map[string]*db.AgentState{}
	for _, r := range must(db.AllAgentStates(q)) {
		if r.State == states.Stalled {
			stalled[r.Agent] = r
		}
	}
	agents := append([]string(nil), e.agents()...)
	sortStrings(agents)
	for _, agent := range agents {
		key := "stopped_told:fatal:" + agent
		r, in := stalled[agent]
		if !in {
			if must(db.Cursor(q, key)) != 0 {
				e.takeBackStopped(q, agent)
				check(db.SetCursor(q, key, 0))
			}
			continue
		}
		// Retrying, or a stop only a person or the account ends: no one waiting can act on it.
		if must(db.Cursor(q, key)) != 0 || !r.StopNeeded() || verdict.ParseStuckKind(r.StopKind.String).Immediate() {
			continue
		}
		check(db.SetCursor(q, key, 1))
		detail := textsafe.Cut(oneSpace(textsafe.Oneline(r.Detail.String)), 300)
		text := fmt.Sprintf("%s is FATAL: %s", addr.Ref(agent), detail)
		for _, who := range e.stoppedTold(q, agent) {
			rid, err := e.Notice(q, who, text, "is FATAL")
			check(err)
			if rid != 0 {
				check(db.SetCursor(q, stoppedTolds(agent)+strconv.FormatInt(rid, 10), rid))
				e.log("  %s: noticed that %s is FATAL", who, agent)
			}
		}
	}
	return nil
}

// stoppedTold is who a stop of agent is told to: whoever waits on it, or, for a temp with no work in hand, the agent it was hired from, which
// is the one that can look into it.
func (e *Env) stoppedTold(q db.Q, agent string) []string {
	if parent, isTemp := must(team.Temps(q))[agent]; isTemp && !must(team.Holds(q, agent)) {
		return []string{parent}
	}
	return e.waitingOn(q, agent)
}

// takeBackStopped withdraws the notices about agent's stop that no one has been given yet, now that it runs again.
func (e *Env) takeBackStopped(q db.Q, agent string) {
	for name, rid := range must(db.CursorsWithPrefix(q, stoppedTolds(agent))) {
		if rid == 0 {
			continue
		}
		must(db.RetireIfUndelivered(q, rid, "withdrawn", "withdrawn: "+addr.Ref(agent)+" runs again"))
		check(db.ClearCursor(q, name))
	}
}

// SweepNotices runs the notice passes in order: stopped sessions, the digests, the held comments and the founder notices that are over.
func (e *Env) SweepNotices(now int64) error {
	if err := e.SweepStopped(now); err != nil {
		return err
	}
	if err := e.SweepDigests(now); err != nil {
		return err
	}
	return db.ClearOverFounderNotices(db.Q(e.DB))
}
