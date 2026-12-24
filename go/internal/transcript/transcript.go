// Package transcript reads an agent's stored transcript rows for chat: its replies and tool calls.
// RecordUnder writes chat rows from a session's transcript.
package transcript

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/kit/sqltext"
)

// Item sources of a chat item's id, and the id itself: the time in seconds, a source, and a number within it.
const (
	ItemReply   = 0
	ItemTool    = 3 // 1 is the prompts', 2 the task events'; a tool item takes its tool_use event's seq
	ItemSession = 4 // a session start; its number is the session_starts row
	ItemBash    = 5 // a person's ! line; its number is its place in the session's transcript
)

func ItemID(at, source, n int64) int64 { return at*1_000_000 + source*100_000 + n%100_000 }

// RepliesIn are agent's reply items from second from up to, not in, second to: the newest limit of them, all for 0.
func RepliesIn(db *sql.DB, agent string, from, to int64, limit int) ([]Reply, error) {
	out, err := replies(db, "agent = ? AND at >= ? AND at < ? ORDER BY seq DESC LIMIT ?", agent, from, to, orAll(limit))
	slices.Reverse(out)
	return out, err
}

// orAll is limit as SQL's LIMIT, where 0 is none.
func orAll(limit int) int {
	if limit == 0 {
		return -1
	}
	return limit
}

// RepliesAt are agent's reply items among its rows seqs.
func RepliesAt(db *sql.DB, agent string, seqs []int64) ([]Reply, error) {
	return replies(db, "agent = ? AND seq IN (SELECT value FROM json_each(?)) ORDER BY seq", agent, jsonList(seqs))
}

// jsonList is ns as a JSON array, for json_each.
func jsonList(ns []int64) string {
	b, _ := json.Marshal(ns) // numbers always encode
	return string(b)
}

func replies(db *sql.DB, where sqltext.SQL, args ...any) ([]Reply, error) {
	rows, err := db.QueryContext(context.Background(), string("SELECT item, at, body FROM transcript_events WHERE kind = 'text' AND item IS NOT NULL AND "+where), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Reply
	for rows.Next() {
		var r Reply
		var body string
		if err := rows.Scan(&r.ID, &r.At, &body); err != nil {
			return nil, err
		}
		var b struct {
			Text string `json:"text"`
		}
		json.Unmarshal([]byte(body), &b)
		r.Text = b.Text
		out = append(out, r)
	}
	return out, rows.Err()
}

// ReplyByID is reply item id and the agent it is of; ok is false when there is no such reply.
func ReplyByID(db *sql.DB, id int64) (r Reply, agent string, ok bool, err error) {
	var body string
	err = db.QueryRow("SELECT agent, at, body FROM transcript_events WHERE kind = 'text' AND item = ? ORDER BY seq DESC LIMIT 1", id).Scan(&agent, &r.At, &body)
	if err == sql.ErrNoRows {
		return r, "", false, nil
	}
	if err != nil {
		return r, "", false, err
	}
	var b struct {
		Text string `json:"text"`
	}
	json.Unmarshal([]byte(body), &b)
	r.ID, r.Text = id, b.Text
	return r, agent, true, nil
}

// IsReply is whether item id is one of agent's reply items (a text event with that item id).
func IsReply(db *sql.DB, agent string, id int64) (bool, error) {
	var n int
	err := db.QueryRow("SELECT count(*) FROM transcript_events WHERE agent = ? AND kind = 'text' AND item = ?", agent, id).Scan(&n)
	return n > 0, err
}

type Reply struct {
	ID, At int64
	Text   string
}

// Tool is a tool call as the chat's tool item, the call with its result when one came, or a thinking block (Thinking, its text in
// Text). Output is nil with no result; Dropped is the lines the store cut from the end of the output. Parent is the item id of the call
// that started the subagent that made it, 0 for the session's own. Diff, Added and Removed are the file change its result made.
type Tool struct {
	ID, At     int64
	Seq        int64 // its row's
	Thinking   bool
	Name       string
	Text       string
	Desc       string // the call's own one-line description (Bash's `description`), when it gave one
	Output     *string
	Failed     bool // the result came back as an error
	Dropped    int64
	UseID      string
	Background bool // the call asked to run in the background
	Parent     int64
	Diff       map[string]any
	Steps      []PlanStep // a plan call's steps; nil for any other call, and for a subagent's plan call
	Added      int64
	Removed    int64
}

// ToolWindow is which of an agent's tool calls are read: those from second From up to, not in, second To, those among the agent's rows
// numbered Seqs, or the one item ID. Limit keeps the newest of them, 0 all.
type ToolWindow struct {
	ID       int64
	From, To int64
	Seqs     []int64
	Plan     bool // only the main thread's plan calls
	Limit    int
}

// toolItemSQL is a tool_use row's item id (ItemID of its second, ItemTool and seq), as SQL.
var toolItemSQL = "(at * 1000000 + " + sqltext.Int(ItemTool*100000) + " + seq % 100000)"

// parentLookup finds the tool call that started a subagent whose rows were read without the call.
type parentLookup func(*sql.DB, string, string, int64) (seq, at int64, err error)

// Tools are agent's tool_use and thinking events in the window, a call paired by tool_use_id with its tool_result, oldest first. A call
// with no result yet is an item with no output. Only the results of the calls read are read. A thinking block takes the tool items'
// numbers: its seq is its own.
func Tools(db *sql.DB, agent string, w ToolWindow, findParent parentLookup) ([]Tool, error) {
	var query sqltext.SQL = "SELECT seq, at, kind, body FROM transcript_events WHERE agent = ? AND kind IN ('tool_use', 'thinking')"
	args := []any{agent}
	if len(w.Seqs) > 0 {
		query, args = query+" AND seq IN (SELECT value FROM json_each(?))", append(args, jsonList(w.Seqs))
	} else if w.To > 0 {
		query, args = query+" AND at >= ? AND at < ?", append(args, w.From, w.To)
	} else if w.ID > 0 {
		query, args = query+" AND at = ? AND "+toolItemSQL+" = ?", append(args, w.ID/1_000_000, w.ID)
	}
	if w.Plan {
		query += " AND kind = 'tool_use' AND json_extract(body, '$.parent') IS NULL AND json_extract(body, '$.tool_use.tool') IN (" + sqltext.Marks(len(PlanTools)) + ")"
		for _, tool := range PlanTools {
			args = append(args, tool)
		}
	}
	rows, err := db.QueryContext(context.Background(), string(query+" ORDER BY seq DESC LIMIT ?"), append(args, orAll(w.Limit))...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Tool
	byUse := map[string]int{}
	var ids []any
	parents := map[string][]child{} // the tool_use id of the call that started a subagent -> the items that subagent made
	oldest := int64(0)
	for rows.Next() {
		var seq, at int64
		var kind, body string
		if err := rows.Scan(&seq, &at, &kind, &body); err != nil {
			return nil, err
		}
		var b struct {
			Text   string `json:"text"`
			Parent string `json:"parent"`
			Use    struct {
				ID    string         `json:"id"`
				Tool  string         `json:"tool"`
				Input map[string]any `json:"input"`
			} `json:"tool_use"`
		}
		json.Unmarshal([]byte(body), &b)
		if b.Parent != "" {
			parents[b.Parent] = append(parents[b.Parent], child{len(out), seq})
		}
		if oldest == 0 || seq < oldest {
			oldest = seq
		}
		if kind == "thinking" {
			out = append(out, Tool{ID: ItemID(at, ItemTool, seq), At: at, Seq: seq, Thinking: true, Text: b.Text})
			continue
		}
		byUse[b.Use.ID] = len(out)
		ids = append(ids, b.Use.ID)
		out = append(out, Tool{ID: ItemID(at, ItemTool, seq), At: at, Seq: seq, Name: b.Use.Tool, Text: turns.ToolText(b.Use.Input), UseID: b.Use.ID,
			Desc:       description(b.Use.Input),
			Background: b.Use.Tool == "Bash" && b.Use.Input["run_in_background"] == true})
		if b.Parent == "" {
			out[len(out)-1].Steps = PlanSteps(b.Use.Tool, b.Use.Input)
		}
	}
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	if err := parentItems(db, agent, parents, byUse, out, findParent); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		slices.Reverse(out)
		return out, nil
	}
	res, err := db.QueryContext(context.Background(), string("SELECT body FROM transcript_events WHERE agent = ? AND kind = 'tool_result' AND seq > ? AND json_extract(body, '$.tool_result.tool_use_id') IN ("+
		sqltext.Marks(len(ids))+") ORDER BY seq"), append([]any{agent, oldest}, ids...)...)
	if err != nil {
		return nil, err
	}
	defer res.Close()
	for res.Next() {
		var body string
		if err := res.Scan(&body); err != nil {
			return nil, err
		}
		var b struct {
			Result struct {
				ID      string         `json:"tool_use_id"`
				Text    string         `json:"text"`
				OK      *bool          `json:"ok"`
				Cut     bool           `json:"truncated"`
				Dropped int64          `json:"dropped_lines"`
				Diff    map[string]any `json:"diff"`
				Added   int64          `json:"added"`
				Removed int64          `json:"removed"`
			} `json:"tool_result"`
		}
		json.Unmarshal([]byte(body), &b)
		if i, ok := byUse[b.Result.ID]; ok && out[i].Output == nil {
			text := b.Result.Text
			out[i].Output, out[i].Dropped = &text, b.Result.Dropped
			out[i].Failed = b.Result.OK != nil && !*b.Result.OK
			out[i].Diff, out[i].Added, out[i].Removed = b.Result.Diff, b.Result.Added, b.Result.Removed
			if b.Result.Cut && out[i].Dropped < 1 {
				out[i].Dropped = 1 // a row written before the count was kept: a cut output never reads as whole
			}
		}
	}
	if err := res.Err(); err != nil {
		return nil, err
	}
	slices.Reverse(out)
	return out, nil
}

// child is an item a subagent made: its place in the items read and its row's seq.
type child struct {
	i   int
	seq int64
}

// CallSeq is the row of the call with tool_use id use that a row at seq came of, and its second: the newest before it, read back from there;
// 0 when it is no longer kept.
func CallSeq(db *sql.DB, agent string, seq int64, use string) (call, at int64, err error) {
	err = db.QueryRowContext(context.Background(), "SELECT seq, at FROM transcript_events WHERE agent = ? AND seq < ? AND kind = 'tool_use' AND "+
		"json_extract(body, '$.tool_use.id') = ? ORDER BY seq DESC LIMIT 1", agent, seq, use).Scan(&call, &at)
	if err == sql.ErrNoRows {
		return 0, 0, nil
	}
	return call, at, err
}

// parentItems sets each subagent item's Parent to the call that started it.
// A Codex parent's watcher and a child's stop hook can store their rows in either order.
func parentItems(conn *sql.DB, agent string, parents map[string][]child, byUse map[string]int, out []Tool, findParent parentLookup) error {
	for use, children := range parents {
		item := int64(0)
		if i, ok := byUse[use]; ok {
			item = out[i].ID
		} else {
			first := children[0].seq
			for _, c := range children {
				first = min(first, c.seq)
			}
			seq, at, err := findParent(conn, agent, use, first)
			if err != nil {
				return err
			}
			if seq == 0 {
				continue
			}
			item = ItemID(at, ItemTool, seq)
		}
		for _, c := range children {
			out[c.i].Parent = item
		}
	}
	return nil
}

// FitOutput is text cut to at most max bytes at a character boundary, and the lines the cut left out (0 when nothing was).
func FitOutput(text string, max int) (string, int64) {
	kept, cut := cutText(text, max)
	if !cut {
		return text, 0
	}
	return kept, int64(LinesIn(text[len(kept):]))
}

// cutText is s cut to at most max bytes at a character boundary, and whether it was cut.
func cutText(s string, max int) (string, bool) {
	if len(s) <= max {
		return s, false
	}
	s = s[:max]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s, true
}

// LinesIn is how many lines s holds, a last one with no newline included: a cut that leaves anything out cuts at least one.
func LinesIn(s string) int {
	n := strings.Count(s, "\n")
	if s != "" && !strings.HasSuffix(s, "\n") {
		n++
	}
	return n
}

func description(input map[string]any) string {
	v, _ := input["description"].(string)
	return v
}
