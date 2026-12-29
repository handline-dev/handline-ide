package reads

import (
	"context"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/transcript"
	"github.com/handline/handline/go/kit/sqltext"
)

// The cursors of the watcher that tells the chat's lines, one for each source of them.
const (
	LinesTouched = "stream:line_touched"
	LinesEvents  = "stream:line_events"
	LinesRows    = "stream:line_rows" // the transcript's
	LinesPrompts = "stream:line_prompts"
	LinesStarts  = "stream:line_starts"
)

// LinesNewest is where each cursor begins: the newest row of its source.
var LinesNewest = map[string]sqltext.SQL{
	LinesTouched: "SELECT COALESCE((SELECT COALESCE(state_at, ts) AS touched FROM requests ORDER BY touched DESC LIMIT 1), 0)",
	LinesEvents:  "SELECT COALESCE(MAX(id), 0) FROM events",
	LinesRows:    "SELECT COALESCE(MAX(rowid), 0) FROM transcript_events",
	LinesPrompts: "SELECT COALESCE(MAX(id), 0) FROM prompt_blocks",
	LinesStarts:  "SELECT COALESCE(MAX(id), 0) FROM session_starts",
}

// TranscriptRow is a stored transcript row by its number in the table, which only grows; Use is the tool_use id a tool_result answers.
type TranscriptRow struct {
	ID, Seq    int64
	Agent, Use string
}

func transcriptRows(rs []row) []TranscriptRow {
	out := make([]TranscriptRow, len(rs))
	for i, r := range rs {
		out[i] = TranscriptRow{ID: r.i("id"), Seq: r.i("seq"), Agent: r.str("agent"), Use: r.str("use")}
	}
	return out
}

// TranscriptAfter are the rows of every agent's transcript stored after the one numbered after, up to limit of them.
func (l *LiveChat) TranscriptAfter(after int64, limit int) ([]TranscriptRow, error) {
	rs, err := query(l.e.DB, "SELECT rowid AS id, agent, seq, CASE WHEN kind = 'tool_result' THEN json_extract(body, '$.tool_result.tool_use_id') END AS use "+
		"FROM transcript_events WHERE rowid > ? ORDER BY rowid LIMIT ?", after, limit)
	return transcriptRows(rs), err
}

// CallsSince are the rows of the tool calls made from second at on, of every agent. Rows are stored about as they are made, so the newest
// by number hold them, which spares reading the rest.
func (l *LiveChat) CallsSince(at int64) ([]TranscriptRow, error) {
	rs, err := query(l.e.DB, "SELECT rowid AS id, agent, seq FROM transcript_events WHERE rowid > (SELECT COALESCE(MAX(rowid), 0) FROM transcript_events) - 20000 "+
		"AND kind = 'tool_use' AND at >= ?", at)
	return transcriptRows(rs), err
}

// settling is whether how a request reads still changes with no new state, as its delivery is marked or what holds it back changes.
var settling = "(" + reachedSQL + " AND " + db.Settling("") + ")"

// Settling are the messages sent from second since on that are settling.
func (l *LiveChat) Settling(since int64) ([]int64, error) {
	return db.IDs(l.e.DB, "SELECT id FROM requests WHERE ts >= ? AND "+settling, since)
}

// CallOf is the transcript row of the tool call or thinking block item id of agent's chat, 0 when it is gone.
func (l *LiveChat) CallOf(agent string, id int64) (int64, error) {
	tools, err := l.e.chatToolRows(agent, transcript.ToolWindow{ID: id, Limit: 1})
	if err != nil || len(tools) == 0 {
		return 0, err
	}
	return tools[0].Seq, nil
}

// PromptsOf are the prompt blocks of agent first seen in the second of prompt item id.
func (l *LiveChat) PromptsOf(agent string, id int64) ([]int64, error) {
	return db.IDs(l.e.DB, "SELECT id FROM prompt_blocks WHERE agent = ? AND first_seen = ?", agent, id/1_000_000)
}

// EventsAfter are the events after id seen that are lines or change one, and the newest event of any kind.
func (l *LiveChat) EventsAfter(seen int64) (ids []int64, top int64, err error) {
	if err := l.e.DB.QueryRowContext(context.Background(), string(LinesNewest[LinesEvents])).Scan(&top); err != nil || top <= seen {
		return nil, seen, err
	}
	kinds := append(lineKinds(), "task_turn_pop", "task_unblocked", "comment_edit", "comment_delete")
	// +kind: the rows after the cursor by id, not every row of each kind by the kind's index.
	ids, err = db.IDs(l.e.DB, "SELECT id FROM events WHERE id > ? AND id <= ? AND +kind IN ("+sqltext.Marks(len(kinds))+") ORDER BY id",
		append([]any{seen, top}, anySlice(kinds)...)...)
	return ids, top, err
}

// PromptsAfter are the prompt blocks after id seen, and those open.
func (l *LiveChat) PromptsAfter(seen int64) ([]int64, error) {
	return db.IDs(l.e.DB, "SELECT id FROM prompt_blocks WHERE id > ? OR gone_at IS NULL ORDER BY id", seen)
}

// StartsAfter are the session starts after id seen, and those from second since on whose session is still to be bound.
func (l *LiveChat) StartsAfter(seen, since int64) ([]int64, error) {
	return db.IDs(l.e.DB, "SELECT id FROM session_starts WHERE id > ? OR (resumed = 0 AND session_id IS NULL AND ts >= ?) ORDER BY id", seen, since)
}

// StartsSince are the session starts from second since on whose session was to be bound, bound by now or not.
func (l *LiveChat) StartsSince(since int64) ([]int64, error) {
	return db.IDs(l.e.DB, "SELECT id FROM session_starts WHERE resumed = 0 AND ts >= ? ORDER BY id", since)
}

// ToldLine is a chat.line or chat.line_removed event of the log.
type ToldLine struct {
	Agent   string
	Data    []byte
	Removed bool
}

// Told gives each of the log's line events to f, oldest first.
func (l *LiveChat) Told(f func(ToldLine) error) error {
	rows, err := l.e.DB.QueryContext(context.Background(), "SELECT agent, data, type = 'chat.line_removed' FROM stream_log WHERE topic = 'chat' AND type IN ('chat.line', 'chat.line_removed') ORDER BY id")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var t ToldLine
		if err := rows.Scan(&t.Agent, &t.Data, &t.Removed); err != nil {
			return err
		}
		if err := f(t); err != nil {
			return err
		}
	}
	return rows.Err()
}
