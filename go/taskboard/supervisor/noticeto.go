package supervisor

import (
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
)

// NoticeUntold is the event a notice about agent leaves when nobody on the team can be told it: the founder is not told the team's own problems.
const NoticeUntold = "notice_untold"

// NoticeTarget is who hears a notice about agent that db.NoticeTo or db.AgentNoticeTo addressed to to: to when it is a registered agent
// other than agent, else agent's workspace contact when that is a registered agent other than agent, else "" (no one; never the founder).
func (e *Env) NoticeTarget(q db.Q, to, agent string) string {
	if to != agent && !actor.IsPerson(to) && e.registered(to) {
		return to
	}
	t, err := team.LoadTeam(e.Home)
	if err != nil {
		e.log("  %s: no contact read for a notice: %v", agent, err)
		return ""
	}
	if c := t.ContactOf(t.TeamOf(agent)); c != "" && c != agent && e.registered(c) {
		return c
	}
	return ""
}

// TellAbout tells NoticeTarget of to text about agent and its task tid (0 for none). With a task, the founder hears once if that task has
// not moved an hour later (SweepNoticeWatches). With no one to tell, only the log and a NoticeUntold event keep it.
func (e *Env) TellAbout(q db.Q, to, agent string, tid int64, text, reason string, now int64) (err error) {
	defer Catch(&err)
	to = e.NoticeTarget(q, to, agent)
	if to == "" {
		must(db.AddEvent(q, agent, NoticeUntold, db.KV{K: "task_id", V: tid}, db.KV{K: "reason", V: reason}, db.KV{K: "text", V: text}))
		e.log("  %s: %s told no one (no opener and no contact)", agent, reason)
		return nil
	}
	rid := must(e.AskNotice(q, to, text, reason))
	if tid != 0 {
		check(db.LinkRequest(q, tid, rid))
		check(db.WatchNotice(q, tid, to, text, now))
	}
	return nil
}

// SweepNoticeWatches tells the founder, once, of each task notice whose receiver has not moved the task in an hour, and drops the founder
// notices that are over.
func (e *Env) SweepNoticeWatches(now int64) (err error) {
	defer Catch(&err)
	q := db.Q(e.DB)
	check(db.ClearOverFounderNotices(q))
	for _, w := range must(db.DueNoticeWatches(q, now)) {
		text := fmt.Sprintf("T%d has not moved for 1h", w.Task)
		if t := must(db.GetTask(q, w.Task)); t != nil && strings.TrimSpace(t.Title) != "" {
			text += ": " + strings.Join(strings.Fields(t.Title), " ")
		}
		check(db.NoteFounderNotice(q, db.FounderNotice{Agent: w.To, Task: w.Task, Reason: "unmoved", At: now, Text: text}))
	}
	return nil
}
