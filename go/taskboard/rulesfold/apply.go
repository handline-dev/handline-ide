package rulesfold

import (
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/lessons"
)

// apply writes the new rules and automatic updates to existing rules.
func apply(q db.Q, person string, res Result) error {
	var revs []lessons.Revision
	for _, r := range res.Rules {
		if ref, ok := strings.CutPrefix(r.QuoteRef, db.MsgPrefix); ok && len(ref) > db.MsgMinPrefix {
			r.QuoteRef = db.MsgNameOf(q, ref)
		}
		if r.stored != "" {
			if len(r.For) != 0 {
				if err := lessons.SetRuleScope(q, r.ID, r.For); err != nil {
					return err
				}
			}
			continue
		}
		revs = append(revs, r.revision())
	}
	return lessons.ReviseLessons(q, person, revs, By)
}

func (r Rule) revision() lessons.Revision {
	revision := lessons.Revision{IDs: r.from, Text: r.Line(), Task: r.Task, For: r.For}
	if r.Quote == "" {
		revision.Said = r.QuoteRef
	}
	return revision
}

// same is whether a rule came back as it was kept: then its lesson is left as it is, in whatever form a person wrote it.
func same(a, b Rule) bool {
	return a.Text == b.Text && a.Count == b.Count && a.Quote == b.Quote && a.QuoteRef == b.QuoteRef
}
