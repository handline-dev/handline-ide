package taskwrites

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
)

// revisesParam is the comment a new comment revises (task.comment.add revises); 0 for none.
func revisesParam(p map[string]any) (int64, error) {
	return optCommentID(p, "revises", "revises is the id of a comment of yours on the task")
}

// checkRevises refuses a revision of comment mid by `by` on task tid unless mid is by's own comment there and has no revision yet.
func checkRevises(tx *sql.Tx, tid int64, by string, mid int64) error {
	m, err := db.GetComment(tx, mid)
	switch {
	case err != nil:
		return err
	case m == nil || m.TaskID != tid:
		return refusal(fmt.Sprintf("T%d has no comment %d to revise", tid, mid))
	case m.Author != by:
		return refusal(fmt.Sprintf("comment %d is %s's: you revise only a comment of your own", mid, m.Author))
	}
	newest, err := db.NewestRevision(tx, mid)
	if err != nil {
		return err
	}
	if newest != mid {
		return refusal(fmt.Sprintf("comment %d is revised already: revise its newest version, comment %d", mid, newest))
	}
	return nil
}

// quotes is whether text has a line outside a code fence that starts with `>`: a quoted passage.
func quotes(text string) bool {
	fenced := false
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "```"):
			fenced = !fenced
		case !fenced && strings.HasPrefix(line, ">"):
			return true
		}
	}
	return false
}

// reviseHint is the line that ends the delivery of the founder's answer (note) to the agent below the turn it passes (top): when the
// answer quotes a passage and the turn was put on with a comment of that agent's, the agent revises that comment rather than writing a new
// one beside it. "" otherwise, and for a turn that holds the agent's done or handoff (held), whose comment the daemon wrote.
func reviseHint(tx *sql.Tx, tid int64, below, note string, top db.Turn, held bool) (string, error) {
	if held || top.Comment == 0 || !quotes(note) {
		return "", nil
	}
	m, err := db.GetComment(tx, top.Comment)
	if err != nil || m == nil || m.Author != below {
		return "", err
	}
	return fmt.Sprintf("The answer quotes your comment %d: revise it with `hl task comment T%d add --revises %d --turn human --file -`, its changed text whole, rather than writing a new one beside it.",
		top.Comment, tid, top.Comment), nil
}
