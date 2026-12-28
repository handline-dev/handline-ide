package transcript

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
)

// ResultMax is the most of a tool's output a row keeps, in bytes; Keep is how many rows an agent keeps, the oldest pruned every 500.
const (
	ResultMax = 16 << 10
	Keep      = 4000
)

// Row is one transcript_events row before it is numbered: its kind and body, in the shape Replies and Tools read.
type Row struct {
	Kind string         `json:"kind"`
	Body map[string]any `json:"body"`
}

// RecordUnder stores what one line of a session transcript holds for chat: an assistant entry's text blocks (kind text, each a
// reply item), thinking and tool calls (tool_use), and a user entry's tool results (tool_result, their output cut to ResultMax). A
// subagent's line is stored only from its own transcript, under parent, the tool call that started it; its text is no reply. parent ""
// is the session's own line.
func RecordUnder(q *sql.DB, agent, parent string, line []byte) error {
	at, rows := RowsUnder(line, parent)
	if len(rows) == 0 {
		return nil
	}
	return Write(q, agent, at, rows)
}

// RowsUnder is what Record stores of line, and when the line was written; none for a line that holds nothing for chat. A runner reads its
// sessions' lines with it, and the master writes the rows (Write). For a subagent's line each row names parent, the tool call that started
// the subagent; "" is the main thread.
func RowsUnder(line []byte, parent string) (at int64, rows []Row) {
	var e struct {
		Type      string `json:"type"`
		Sidechain bool   `json:"isSidechain"`
		Timestamp string `json:"timestamp"`
		Message   struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
		Result  json.RawMessage `json:"toolUseResult"` // an object for most tools; a string or a list for an error or an MCP tool
		Payload json.RawMessage `json:"payload"`       // Codex rollout items
	}
	if json.Unmarshal(line, &e) != nil {
		return 0, nil
	}
	switch e.Type {
	case "event_msg":
		rows = codexRows(e.Payload)
	case "assistant", "user":
		if e.Sidechain != (parent != "") {
			return 0, nil
		}
		rows = claudeRows(e.Type, e.Message.Content, e.Result)
	}
	if len(rows) == 0 {
		return 0, nil
	}
	if parent != "" {
		for _, r := range rows {
			r.Body["parent"] = parent
		}
	}
	at = time.Now().Unix()
	if ts, err := time.Parse(time.RFC3339Nano, e.Timestamp); err == nil {
		at = ts.Unix()
	}
	return at, rows
}

func claudeRows(kind string, content, toolResult json.RawMessage) (rows []Row) {
	var parts []struct {
		Type      string          `json:"type"`
		Text      string          `json:"text"`
		Thinking  string          `json:"thinking"`
		ID        string          `json:"id"`
		Name      string          `json:"name"`
		Input     map[string]any  `json:"input"`
		ToolUseID string          `json:"tool_use_id"`
		Content   json.RawMessage `json:"content"`
		IsError   bool            `json:"is_error"`
	}
	if json.Unmarshal(content, &parts) != nil { // a plain-string content is a person's prompt, which chat has already
		return nil
	}
	results := 0 // a line's file change belongs to its result only when it holds one
	for _, p := range parts {
		if p.Type == "tool_result" {
			results++
		}
	}
	for _, p := range parts {
		switch {
		case kind == "assistant" && p.Type == "text" && strings.TrimSpace(p.Text) != "":
			rows = append(rows, Row{"text", map[string]any{"text": p.Text}})
		case kind == "assistant" && p.Type == "thinking" && strings.TrimSpace(p.Thinking) != "":
			rows = append(rows, Row{"thinking", map[string]any{"text": p.Thinking}})
		case kind == "assistant" && p.Type == "tool_use" && p.ID != "":
			rows = append(rows, Row{"tool_use", map[string]any{"tool_use": map[string]any{"id": p.ID, "tool": p.Name, "input": p.Input}}})
		case kind == "user" && p.Type == "tool_result" && p.ToolUseID != "":
			text, dropped := FitOutput(resultText(p.Content), ResultMax)
			result := map[string]any{"tool_use_id": p.ToolUseID, "ok": !p.IsError, "text": text, "truncated": dropped > 0, "dropped_lines": dropped}
			var change struct {
				Patch []patchHunk `json:"structuredPatch"`
			}
			if json.Unmarshal(toolResult, &change) == nil && len(change.Patch) > 0 && results == 1 {
				result["diff"], result["added"], result["removed"] = diffOf(change.Patch)
			}
			rows = append(rows, Row{"tool_result", map[string]any{"tool_result": result}})
		}
	}
	return rows
}

// patchHunk is a hunk of a file change as Claude Code writes it on an Edit, MultiEdit or Write result line (toolUseResult.structuredPatch).
type patchHunk struct {
	OldStart int      `json:"oldStart"`
	NewStart int      `json:"newStart"`
	Lines    []string `json:"lines"`
}

// diffOf is a file change as stored: its hunks (old_start, new_start, lines that start with "+", "-" or " ") cut to ResultMax bytes of
// lines from the start, with the lines left out, and how many lines it adds and removes in all.
func diffOf(patch []patchHunk) (diff map[string]any, added, removed int64) {
	left, dropped := ResultMax, int64(0)
	hunks := []any{}
	for _, h := range patch {
		var kept []string
		for _, l := range h.Lines {
			switch {
			case strings.HasPrefix(l, "+"):
				added++
			case strings.HasPrefix(l, "-"):
				removed++
			}
			if dropped > 0 || len(l) > left { // the start is kept: past the first line that does not fit, none is
				dropped++
				continue
			}
			left -= len(l)
			kept = append(kept, l)
		}
		if len(kept) > 0 {
			hunks = append(hunks, map[string]any{"old_start": h.OldStart, "new_start": h.NewStart, "lines": kept})
		}
	}
	return map[string]any{"hunks": hunks, "dropped_lines": dropped}, added, removed
}

// resultText is a tool result's content as text: a string as it is, a list of blocks as their text parts joined by newlines.
func resultText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var blocks []struct{ Type, Text string }
	json.Unmarshal(raw, &blocks)
	var texts []string
	for _, b := range blocks {
		if b.Type == "text" {
			texts = append(texts, b.Text)
		}
	}
	return strings.Join(texts, "\n")
}

// Write numbers rows after the agent's newest and stores them in one transaction; a text row carries its reply item id.
func Write(q *sql.DB, agent string, at int64, rows []Row) (err error) {
	_, err = write(q, agent, "", 0, at, rows)
	return err
}

// WriteFrom stores a holder record once, advancing its cursor in the same transaction as its rows.
func WriteFrom(q *sql.DB, agent, holder string, recordSeq, at int64, rows []Row) (bool, error) {
	if holder == "" || recordSeq <= 0 {
		return false, fmt.Errorf("holder and positive record sequence required")
	}
	if len(rows) == 0 {
		return false, nil
	}
	return write(q, agent, holder, recordSeq, at, rows)
}

func write(q *sql.DB, agent, holder string, recordSeq, at int64, rows []Row) (written bool, err error) {
	if err = store.AttachOwnerOfAgent(q, agent); err != nil { // the store of a person added since the start is made here
		return false, err
	}
	defer store.LockWrites()() // the rows' ids count across the person stores this machine holds
	tx, err := q.Begin()
	if err != nil {
		return false, err
	}
	defer func() {
		if err != nil {
			tx.Rollback()
		}
	}()
	schema, err := store.AgentSchema(tx, agent) // the rows go to the store of the person whose account runs the agent's session
	if err != nil {
		return false, err
	}
	if holder != "" {
		var previous string
		var previousSeq int64
		err = tx.QueryRowContext(context.Background(), string(sqltext.ReplaceAll("SELECT holder, seq FROM @store.transcript_cursors WHERE agent = ?", "@store", schema)), agent).Scan(&previous, &previousSeq)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
		if err == nil && previous == holder && recordSeq <= previousSeq {
			return false, tx.Rollback()
		}
		err = nil
	}
	var seq int64 // the prune keeps the newest rows, so the largest seq is always there
	if err = tx.QueryRowContext(context.Background(), string(sqltext.ReplaceAll("SELECT COALESCE(MAX(seq), 0) FROM @store.transcript_events WHERE agent = ?", "@store", schema)), agent).Scan(&seq); err != nil {
		return false, err
	}
	id, err := store.NextID(tx, "transcript_events")
	if err != nil {
		return false, err
	}
	for _, r := range rows {
		seq++
		var item any
		if r.Kind == "text" && r.Body["parent"] == nil {
			item = ItemID(at, ItemReply, seq*2) // as the structured sessions' writer numbered them
		}
		body, err := json.Marshal(r.Body)
		if err != nil {
			return false, err
		}
		if _, err = tx.ExecContext(context.Background(), string(sqltext.ReplaceAll("INSERT INTO @store.transcript_events(id, agent, seq, at, kind, item, body) VALUES(?,?,?,?,?,?,?)", "@store", schema)),
			id, agent, seq, at, r.Kind, item, string(body)); err != nil {
			return false, err
		}
		id++
		if err = keepPlan(tx, agent, at, r); err != nil {
			return false, err
		}
		if seq%500 == 0 {
			if _, err = tx.ExecContext(context.Background(), string(sqltext.ReplaceAll("DELETE FROM @store.transcript_events WHERE agent = ? AND seq <= ?", "@store", schema)), agent, seq-Keep); err != nil {
				return false, err
			}
		}
	}
	if holder != "" {
		if _, err = tx.ExecContext(context.Background(), string(sqltext.ReplaceAll("INSERT INTO @store.transcript_cursors(agent, holder, seq) VALUES(?,?,?) ON CONFLICT(agent) DO UPDATE SET holder=excluded.holder, seq=excluded.seq", "@store", schema)), agent, holder, recordSeq); err != nil {
			return false, err
		}
	}
	return true, tx.Commit()
}
