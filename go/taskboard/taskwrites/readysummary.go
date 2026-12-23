package taskwrites

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
)

// readySummary is what changes for the founder, as a finish handed to the land_by agent tells it: a line, how it was, why (the cause a fix
// found, else when the founder meets it and what it is for) and how it is now.
type readySummary struct {
	line, before, why, now string
}

// summaryOf is task.handoff's summary, before, why and now: one line each, all four or none.
func summaryOf(p map[string]any) (readySummary, error) {
	var s readySummary
	for _, f := range []struct {
		key string
		to  *string
	}{{"summary", &s.line}, {"before", &s.before}, {"why", &s.why}, {"now", &s.now}} {
		v, err := optText(p, f.key)
		if err != nil {
			return s, err
		}
		v = strings.TrimSpace(textsafe.Text(v))
		if strings.ContainsAny(v, "\r\n") {
			return s, rpc.BadParam(f.key+" is one line", f.key)
		}
		*f.to = v
	}
	if n := s.count(); n != 0 && n != 4 {
		return s, rpc.BadParam("summary, before, why and now go together", "summary")
	}
	return s, nil
}

func (s readySummary) count() int {
	n := 0
	for _, v := range []string{s.line, s.before, s.why, s.now} {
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
	return db.ReadySummaryFields(s.line, s.before, s.why, s.now)
}

// leads is told with the summary's line first, when there is one.
func (s readySummary) leads(told string) string {
	if !s.given() {
		return told
	}
	return s.line + "\n\n" + told
}

// summaryRefusal is why by's handoff of task tid may not go with s, or "": where the task's workspace keeps summary_required, an agent's
// finish that makes a Ready (readies) carries one. A summary on any other handoff is kept on its event.
func summaryRefusal(tx *sql.Tx, tid int64, by string, readies bool, s readySummary) (string, error) {
	if s.given() || !readies || actor.IsPerson(by) {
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
	return fmt.Sprintf("T%d's workspace keeps %s: hand it off with --summary \"<what changes for the owner, one line>\" "+
		"--before \"<how it was>\" --why \"<for a fix the cause found, else when the owner meets it and what it is for>\" "+
		"--now \"<how it is now>\", written for the owner, in their language", tid, rules[i].Words()), nil
}
