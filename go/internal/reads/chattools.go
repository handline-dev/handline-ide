package reads

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/transcript"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/session"
)

func (e *Env) chatToolRows(agent string, window transcript.ToolWindow) ([]transcript.Tool, error) {
	return transcript.Tools(e.DB, agent, window, db.TranscriptParent)
}

// toolItems are agent's tool calls and thinking blocks as chat items: only what a folded row shows (a call's first line, its
// line count and the size of its file change, whether it still runs); chat.step reads the rest. A plan call is the plan item of its turn,
// the same item for each call of the turn (onePlanItem drops the repeats). A step a subagent made names the item of
// the call that ran it. turn is whether the agent's turn runs.
func (e *Env) toolItems(agent string, tools []transcript.Tool, turn bool) ([]map[string]any, error) {
	run, err := e.runningOf(agent, tools, turn)
	if err != nil {
		return nil, err
	}
	ran, err := e.ranOn(tools)
	if err != nil {
		return nil, err
	}
	plans, err := e.planItems(agent, tools)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]any, 0, len(tools))
	for _, t := range tools {
		if plan := plans[t.ID]; plan != nil {
			items = append(items, plan)
			continue
		}
		item := map[string]any{"id": t.ID, "at": ts(t.At), "kind": "tool", "tool": t.Name, "text": rowText(t.Text)}
		if t.Thinking {
			item = map[string]any{"id": t.ID, "at": ts(t.At), "kind": "thinking"}
			if n := transcript.LinesIn(t.Text); n > 0 {
				item["lines"] = n
			}
		}
		if t.Desc != "" && !t.Thinking {
			item["description"] = t.Desc
		}
		if t.Parent != 0 {
			item["parent"] = t.Parent
		}
		if t.Output != nil {
			if n := transcript.LinesIn(*t.Output); n > 0 {
				item["lines"] = n
			}
			if t.Dropped > 0 {
				item["dropped_lines"] = t.Dropped
			}
		}
		if t.Diff != nil {
			item["added"], item["removed"] = t.Added, t.Removed
		}
		if t.Failed && !t.Thinking {
			item["failed"] = true
		}
		if !t.Thinking && run.running(t) {
			item["running"] = true
		}
		if on := ran[t.UseID]; on != "" && !t.Thinking {
			item["ran_on"] = on
		}
		items = append(items, item)
	}
	return items, nil
}

// ranOn is the machine each of tools' Bash calls that ran hl use sent its heavy run to, by tool_use id: the lent_run events naming the
// call as theirs that ran there (no home).
func (e *Env) ranOn(tools []transcript.Tool) (map[string]string, error) {
	var uses []any
	for _, t := range tools {
		if t.Name == "Bash" && t.UseID != "" && strings.Contains(t.Text, "hl use") {
			uses = append(uses, t.UseID)
		}
	}
	if len(uses) == 0 {
		return nil, nil
	}
	rs, err := query(e.DB, "SELECT json_extract(payload, '$.use') AS use, json_extract(payload, '$.machine') AS machine FROM events "+
		"WHERE kind = 'lent_run' AND COALESCE(json_extract(payload, '$.home'), '') = '' AND json_extract(payload, '$.use') IN ("+
		sqltext.Marks(len(uses))+")", uses...)
	out := map[string]string{}
	for _, r := range rs {
		out[r.str("use")] = r.str("machine")
	}
	return out, err
}

// rowMax is how many characters of a call's first line a transcript item carries.
const rowMax = 200

// rowText is s as a folded row shows it: its first line that is not blank, cut to rowMax code points.
func rowText(s string) string {
	for line := range strings.Lines(s) {
		if strings.TrimSpace(line) != "" {
			s = strings.TrimRight(line, "\r\n")
			break
		}
	}
	s, _, _ = strings.Cut(s, "\n")
	if r := []rune(s); len(r) > rowMax {
		return string(r[:rowMax])
	}
	return s
}

// stepItem is one tool or thinking item whole, as chat.step gives it: what toolItems leaves out put back.
func stepItem(t transcript.Tool) map[string]any {
	item := map[string]any{"id": t.ID, "at": ts(t.At), "kind": "tool", "tool": t.Name, "text": t.Text}
	if t.Thinking {
		item = map[string]any{"id": t.ID, "at": ts(t.At), "kind": "thinking", "text": t.Text}
	}
	if t.Parent != 0 {
		item["parent"] = t.Parent
	}
	if t.Thinking {
		return item
	}
	if t.Desc != "" {
		item["description"] = t.Desc
	}
	if t.Output != nil {
		item["output"] = *t.Output
		if n := transcript.LinesIn(*t.Output); n > 0 {
			item["lines"] = n
		}
		if t.Dropped > 0 {
			item["dropped_lines"] = t.Dropped
		}
	}
	if t.Failed {
		item["failed"] = true
	}
	if t.Diff != nil {
		item["diff"], item["added"], item["removed"] = t.Diff, t.Added, t.Removed
	}
	return item
}

// chatStep is chat.step: one of agent's tool or thinking items whole.
func (e *Env) chatStep(c *rpc.Conn, params map[string]any) (any, error) {
	agent, err := e.chatAgent(params, true)
	if err != nil {
		return nil, err
	}
	if agent, err = e.viewSeat(c, agent); err != nil {
		return nil, err
	}
	id, err := rangedInt(params, "item", 1, 0)
	if err != nil {
		return nil, err
	}
	if id == nil {
		return nil, rpc.BadParam("item is required", "item")
	}
	tools, err := e.chatToolRows(agent, transcript.ToolWindow{ID: *id, Limit: 1})
	if err != nil {
		return nil, err
	}
	if len(tools) == 0 {
		nf := rpc.NotFoundError(fmt.Sprintf("%s has no step %d", addr.Ref(agent), *id))
		nf.Data = map[string]any{"what": "item", "name": fmt.Sprint(*id)}
		return nil, nf
	}
	return stepItem(tools[0]), nil
}

// running is what says whether a tool call still runs: whether the agent's turn runs and when it began, and the calls whose background
// job goes on.
type running struct {
	turn       bool
	began      int64 // the agent's newest prompt or turn end: a call before it is of a turn that is over
	background map[string]bool
}

// running is whether call t still runs: a call with no result yet in the turn that is going on, or a Bash call started in the background
// while its job is in the agent's background list.
func (r running) running(t transcript.Tool) bool {
	if t.Background && r.background[t.UseID] {
		return true
	}
	return t.Output == nil && r.turn && t.At >= r.began
}

// turnBeganSQL is when agent's turn began: its newest prompt or turn end (an interrupt writes no Stop), read back from its newest event.
const turnBeganSQL = "SELECT ts FROM events WHERE agent = ? AND kind IN ('UserPromptSubmit', 'Stop') ORDER BY id DESC LIMIT 1"

func (e *Env) runningOf(agent string, tools []transcript.Tool, turn bool) (running, error) {
	r := running{background: map[string]bool{}, turn: turn}
	if r.turn && slices.ContainsFunc(tools, func(t transcript.Tool) bool { return !t.Thinking && t.Output == nil }) {
		if err := e.DB.QueryRow(turnBeganSQL, agent).Scan(&r.began); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return running{}, err
		}
	}
	if e.Delivery == nil || !slices.ContainsFunc(tools, func(t transcript.Tool) bool { return t.Background }) {
		return r, nil
	}
	has, err := e.Delivery.HasBackgroundWork(e.DB, agent)
	if err != nil {
		return running{}, err
	}
	shells, err := (&session.Env{DB: e.DB, Home: e.Home}).BackgroundShells(agent, has)
	if err != nil {
		return running{}, err
	}
	for _, j := range shells {
		if j.ToolUseID != "" {
			r.background[j.ToolUseID] = true
		}
	}
	return r, nil
}
