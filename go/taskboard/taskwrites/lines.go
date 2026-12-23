package taskwrites

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/jsontext"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
)

// lineEdit is one change of a task's done lines: n 0 adds text as the next number; text "" drops line n.
type lineEdit struct {
	n    int64
	text string
}

// linesParam is lines: a list of {n?, text}, each text one line.
func linesParam(p map[string]any) ([]lineEdit, error) {
	v, has := p["lines"]
	if !has || v == nil {
		return nil, nil
	}
	items, ok := v.([]any)
	if !ok {
		return nil, rpc.BadParam("lines is a list of {n, text}", "lines")
	}
	var out []lineEdit
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			return nil, rpc.BadParam("lines is a list of {n, text}", "lines")
		}
		raw, isText := m["text"].(string)
		if !isText {
			return nil, rpc.BadParam("a line's text is text: empty drops line n", "lines")
		}
		var e lineEdit
		if m["n"] != nil {
			n, ok := rpc.AsInt(m["n"])
			if !ok || n < 1 {
				return nil, rpc.BadParam("a line's n is its number, 1 or more", "lines")
			}
			e.n = n
		}
		e.text = strings.TrimSpace(textsafe.Text(raw))
		if strings.ContainsAny(e.text, "\r\n") {
			return nil, rpc.BadParam("a done line is one line: no line break", "lines")
		}
		if e.n == 0 && e.text == "" {
			return nil, rpc.BadParam("a new line needs its text", "lines")
		}
		if e.text == "" && raw != "" { // only an empty text drops a line
			return nil, rpc.BadParam(fmt.Sprintf("line %d's text is blank: an empty text drops it", e.n), "lines")
		}
		out = append(out, e)
	}
	return out, nil
}

// coversParam is covers: the numbers of the parent's lines a sub-task carries, sorted, repeats once; given true for an empty list too.
func coversParam(p map[string]any) ([]int64, bool, error) {
	v, has := p["covers"]
	if !has || v == nil {
		return nil, false, nil
	}
	items, ok := v.([]any)
	if !ok {
		return nil, false, rpc.BadParam("covers is a list of line numbers", "covers")
	}
	out := []int64{}
	for _, it := range items {
		n, ok := rpc.AsInt(it)
		if !ok || n < 1 {
			return nil, false, rpc.BadParam("covers is a list of line numbers", "covers")
		}
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out, true, nil
}

// lineChange is one line as an event keeps it.
type lineChange struct {
	n        int64
	old, now string
}

func (c lineChange) pairs() jsontext.Pairs {
	return jsontext.Pairs{{K: "n", V: c.n}, {K: "old", V: c.old}, {K: "new", V: c.now}}
}

// numbersText is line numbers as a reply and an event write them: "1, 3", "" for none.
func numbersText(ns []int64) string {
	s := make([]string, len(ns))
	for i, n := range ns {
		s[i] = fmt.Sprint(n)
	}
	return strings.Join(s, ", ")
}

// linesText is a task's lines for a refusal: `1. text; 3. text`, or that it has none.
func linesText(tid int64, lines []db.TaskLine) string {
	if len(lines) == 0 {
		return fmt.Sprintf("T%d has no done lines", tid)
	}
	s := make([]string, len(lines))
	for i, l := range lines {
		s[i] = fmt.Sprintf("%d. %s", l.N, l.Text)
	}
	return fmt.Sprintf("T%d's lines: %s", tid, strings.Join(s, "; "))
}

func lineOf(lines []db.TaskLine, n int64) (db.TaskLine, bool) {
	i := slices.IndexFunc(lines, func(l db.TaskLine) bool { return l.N == n })
	if i < 0 {
		return db.TaskLine{}, false
	}
	return lines[i], true
}

// writeLines applies edits to tid's done lines in order. It answers the refusal ("" when it wrote), the changes for the event, the reply,
// and the sub-tasks that lost a cover with a dropped line, by number.
func writeLines(tx *sql.Tx, tid int64, edits []lineEdit) (why string, changes []lineChange, said []string, lost map[int64][]int64, err error) {
	lines, err := db.TaskLines(tx, tid)
	if err != nil {
		return "", nil, nil, nil, err
	}
	for _, e := range edits {
		if e.n == 0 {
			n, err := db.AddTaskLine(tx, tid, e.text)
			if err != nil {
				return "", nil, nil, nil, err
			}
			lines = append(lines, db.TaskLine{N: n, Text: e.text})
			changes = append(changes, lineChange{n: n, now: e.text})
			said = append(said, fmt.Sprintf("line %d added", n))
			continue
		}
		cur, has := lineOf(lines, e.n)
		if !has {
			return fmt.Sprintf("T%d has no line %d - %s", tid, e.n, linesText(tid, lines)), nil, nil, nil, nil
		}
		if e.text == cur.Text {
			continue
		}
		if e.text != "" {
			if err := db.SetTaskLine(tx, tid, e.n, e.text); err != nil {
				return "", nil, nil, nil, err
			}
			lines[slices.Index(lines, cur)].Text = e.text
			changes = append(changes, lineChange{n: e.n, old: cur.Text, now: e.text})
			said = append(said, fmt.Sprintf("line %d changed", e.n))
			continue
		}
		gone, err := db.DropTaskLine(tx, tid, e.n)
		if err != nil {
			return "", nil, nil, nil, err
		}
		lines = slices.DeleteFunc(lines, func(l db.TaskLine) bool { return l.N == e.n })
		changes = append(changes, lineChange{n: e.n, old: cur.Text})
		msg := fmt.Sprintf("line %d dropped", e.n)
		if len(gone) > 0 {
			if lost == nil {
				lost = map[int64][]int64{}
			}
			refs := make([]string, len(gone))
			for i, k := range gone {
				lost[k] = append(lost[k], e.n)
				refs[i] = fmt.Sprintf("T%d", k)
			}
			msg += ", and from the covers of " + strings.Join(refs, ", ")
		}
		said = append(said, msg)
	}
	return "", changes, said, lost, nil
}

// coversWhy is the refusal of covers ns on a task under parent (0 for none), "" when they stand.
func coversWhy(tx *sql.Tx, parent int64, ns []int64) (string, error) {
	if len(ns) == 0 {
		return "", nil
	}
	if parent == 0 {
		return "a task with no parent covers no line: covers name the lines of the story it sits under", nil
	}
	lines, err := db.TaskLines(tx, parent)
	if err != nil {
		return "", err
	}
	for _, n := range ns {
		if _, has := lineOf(lines, n); !has {
			return fmt.Sprintf("T%d has no line %d - %s", parent, n, linesText(parent, lines)), nil
		}
	}
	return "", nil
}

// setCovers makes ns the lines of its parent tid covers, kept as an edit_task event under by. It answers the refusal ("" when it set
// them, or they were already so) and the reply.
func setCovers(tx *sql.Tx, tid int64, by string, ns []int64) (string, string, error) {
	t, err := getTask(tx, tid)
	if err != nil || t == nil {
		return fmt.Sprintf("no task T%d", tid), "", err
	}
	if why, err := coversWhy(tx, t.Parent.Int64, ns); err != nil || why != "" {
		return why, "", err
	}
	old, err := db.TaskCovers(tx, tid)
	if err != nil {
		return "", "", err
	}
	if slices.Equal(old, ns) {
		return "", fmt.Sprintf("task T%d already covers %s", tid, coversWords(ns)), nil
	}
	if err := db.SetTaskCovers(tx, tid, t.Parent.Int64, ns); err != nil {
		return "", "", err
	}
	if err := coversEvent(tx, by, tid, t.Parent.Int64, old, ns); err != nil {
		return "", "", err
	}
	return "", fmt.Sprintf("task T%d covers %s of T%d", tid, coversWords(ns), t.Parent.Int64), nil
}

func coversWords(ns []int64) string {
	switch len(ns) {
	case 0:
		return "no line"
	case 1:
		return "line " + numbersText(ns)
	}
	return "lines " + numbersText(ns)
}

// coversEvent keeps a change of tid's covers as an edit_task event, and marks tid and its parent edited: both read differently now.
func coversEvent(tx *sql.Tx, by string, tid, parent int64, old, now []int64) error {
	if err := addEvent(tx, by, "edit_task", kv{"task_id", tid}, kv{"covers", jsontext.Pairs{{K: "old", V: numbersText(old)}, {K: "new", V: numbersText(now)}}}); err != nil {
		return err
	}
	return db.MarkTasksEdited(tx, by, tid, parent)
}

// editLines writes edits to tid's lines with their edit_task event, and one for each sub-task whose cover lost a dropped line. It answers
// the refusal ("" when it wrote) and the reply.
func editLines(tx *sql.Tx, tid int64, by string, edits []lineEdit) (string, string, error) {
	if ok, err := hasTask(tx, tid); err != nil || !ok {
		return fmt.Sprintf("no task T%d", tid), "", err
	}
	why, changes, said, lost, err := writeLines(tx, tid, edits)
	if err != nil || why != "" {
		return why, "", err
	}
	if len(changes) == 0 {
		return fmt.Sprintf("task T%d's lines already read that way - nothing to edit", tid), "", nil
	}
	ev := make([]any, len(changes))
	for i, c := range changes {
		ev[i] = c.pairs()
	}
	if err := addEvent(tx, by, "edit_task", kv{"task_id", tid}, kv{"lines", ev}); err != nil {
		return "", "", err
	}
	if err := db.MarkTasksEdited(tx, by, tid); err != nil {
		return "", "", err
	}
	kids := make([]int64, 0, len(lost))
	for k := range lost {
		kids = append(kids, k)
	}
	slices.Sort(kids)
	for _, k := range kids {
		now, err := db.TaskCovers(tx, k)
		if err != nil {
			return "", "", err
		}
		was := slices.Sorted(slices.Values(append(slices.Clone(now), lost[k]...)))
		if err := coversEvent(tx, by, k, tid, was, now); err != nil {
			return "", "", err
		}
	}
	return "", fmt.Sprintf("task T%d edited by %s: %s", tid, addr.Ref(by), strings.Join(said, ", ")), nil
}

// dropCovers takes away the covers tid holds of the lines of parent, the parent it is leaving, with their event; it answers the numbers.
func dropCovers(tx *sql.Tx, tid int64, by string, parent int64) ([]int64, error) {
	old, err := db.TaskCovers(tx, tid)
	if err != nil || parent == 0 {
		return nil, err
	}
	if err := db.SetTaskCovers(tx, tid, 0, nil); err != nil || len(old) == 0 {
		return nil, err
	}
	return old, coversEvent(tx, by, tid, parent, old, nil)
}
