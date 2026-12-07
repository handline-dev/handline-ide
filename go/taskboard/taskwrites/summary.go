package taskwrites

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/jsontext"
	"github.com/handline/handline/go/kit/textsafe"
)

// summaryParam is task.new's and task.edit's summary, the task's one line for the founder: nil when not given, "" to clear it.
func summaryParam(p map[string]any) (*string, error) {
	v, given := p["summary"]
	if !given || v == nil {
		return nil, nil
	}
	s, ok := v.(string)
	if !ok {
		return nil, badParam("summary is text", "summary")
	}
	line := strings.TrimSpace(textsafe.Text(s))
	if strings.Contains(line, "\n") {
		return nil, badParam("summary is one line: what the task changes for the founder", "summary")
	}
	return &line, nil
}

// setSummary writes task tid's summary with its edit_task event, which keeps the line it replaced. A summary is the founder's to read
// on the task: nobody is told it changed. An unchanged one writes nothing and says nothing ("" msg).
func setSummary(tx *sql.Tx, tid int64, by, line string) (string, string, error) {
	var cur sql.NullString
	if err := tx.QueryRowContext(context.Background(), "SELECT summary FROM tasks WHERE id = ?", tid).Scan(&cur); err == sql.ErrNoRows {
		return fmt.Sprintf("no task T%d", tid), "", nil
	} else if err != nil {
		return "", "", err
	}
	if cur.String == line {
		return "", "", nil
	}
	if _, err := tx.ExecContext(context.Background(), "UPDATE tasks SET summary = NULLIF(?, ''), edited_by = ?, edited_at = ? WHERE id = ?", line, by, db.Now(), tid); err != nil {
		return "", "", err
	}
	if err := addEvent(tx, by, "edit_task", kv{"task_id", tid}, kv{"summary", jsontext.Pairs{{K: "old", V: cur.String}, {K: "new", V: line}}}); err != nil {
		return "", "", err
	}
	return "", fmt.Sprintf("task T%d edited by %s: summary %s -> %s", tid, addr.Ref(by), quote(cur.String), quote(line)), nil
}
