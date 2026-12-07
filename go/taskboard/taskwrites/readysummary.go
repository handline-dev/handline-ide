package taskwrites

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/textsafe"
)

// readySummary is what changes for the founder, as a finish handed to the land_by agent tells it: a line, how it was and how it is now.
type readySummary struct {
	line, before, now string
}

// summaryOf is task.handoff's summary, before and now: one line each, all three or none.
func summaryOf(p map[string]any) (readySummary, error) {
	var s readySummary
	for _, f := range []struct {
		key string
		to  *string
	}{{"summary", &s.line}, {"before", &s.before}, {"now", &s.now}} {
		v, err := optText(p, f.key)
		if err != nil {
			return s, err
		}
		v = strings.TrimSpace(textsafe.Text(v))
		if strings.ContainsAny(v, "\r\n") {
			return s, badParam(f.key+" is one line", f.key)
		}
		*f.to = v
	}
	if n := s.count(); n != 0 && n != 3 {
		return s, badParam("summary, before and now go together", "summary")
	}
	return s, nil
}

func (s readySummary) count() int {
	n := 0
	for _, v := range []string{s.line, s.before, s.now} {
		if v != "" {
			n++
		}
	}
	return n
}

func (s readySummary) given() bool { return s.line != "" }

// fields are the summary as the Ready event keeps it, none when it was not given.
func (s readySummary) fields() []db.KV {
	if !s.given() {
		return nil
	}
	return []db.KV{{K: db.ReadySummary, V: s.line}, {K: db.ReadyBefore, V: s.before}, {K: db.ReadyNow, V: s.now}}
}

// leads is told with the summary's line first, when there is one.
func (s readySummary) leads(told string) string {
	if !s.given() {
		return told
	}
	return s.line + "\n\n" + told
}

// summaryRefusal is why by's handoff of task tid to `to` may not go with s, or "": only a finish to the land_by agent that adds a Ready
// (ready, the land_by agent readyFor gave) carries a summary, and where the task's workspace keeps summary_required, an agent's must.
func summaryRefusal(tx *sql.Tx, tid int64, by, to, ready string, s readySummary) (string, error) {
	if s.given() && ready == "" {
		landBy, err := landByOf(tx, tid)
		switch {
		case err != nil:
			return "", err
		case landBy == "":
			return fmt.Sprintf("only a finish to the land_by agent carries a summary, and T%d's workspace has none", tid), nil
		case !actor.IsPerson(to) && goesToLandBy(tx, tid, to):
			return fmt.Sprintf("T%d goes to %s without coming before the founder, so it carries no summary: hand it off without one", tid, addr.Ref(landBy)), nil
		}
		return fmt.Sprintf("only a finish to %s carries a summary", addr.Ref(landBy)), nil
	}
	if s.given() || ready == "" || actor.IsPerson(by) {
		return "", nil
	}
	rules, err := rulesOf(tx, tid)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(rules, func(r team.KeptRule) bool { return r.Key == team.RuleSummaryRequired && team.RuleOn(r.Value) })
	if i < 0 {
		return "", nil
	}
	return fmt.Sprintf("T%d's workspace keeps %s: hand it off with --summary \"<what changes for the founder, one line>\" "+
		"--before \"<how it was>\" --now \"<how it is now>\", written for the founder, in their language", tid, rules[i].Words()), nil
}
