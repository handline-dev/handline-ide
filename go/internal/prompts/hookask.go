package prompts

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	agentpkg "github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/promptrows"
	"github.com/handline/handline/go/internal/hooks"
	"github.com/handline/handline/go/kit/jsontext"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/access"
)

// HookWaitS is how long a permission question from the PermissionRequest hook waits for the founder. With no answer by then the hook
// returns nothing and the agent's own dialog shows in its terminal.
const HookWaitS = 3600

// HookSource marks a prompt row raised by the hook: it is answered by returning the decision to the waiting call, not by typing.
const HookSource = "hook"

// Decision is the founder's answer to a hook's permission question.
type Decision struct {
	Allow bool
	Note  string // why not, for a deny
	Rule  string // an always-allowed rule the running session applies from now (Tool(content)), "" for none
	// Answer is a question's answer: the picked labels or the typed text.
	Answer string
}

// keepGrants keeps each of grant as agent's always grant, all or none, as the founder's settings change: a kept grant lifts a hide only
// at launch, so the session starts fresh with it at its next idle moment (tick.ApplySettings).
func (e *Env) keepGrants(agent, by string, grant []string) error {
	tx, err := e.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := e.now().Unix()
	for _, g := range grant {
		if _, err := access.Put(tx, agent, g, "always", now); err != nil {
			return err
		}
	}
	if len(grant) > 0 {
		if err := db.SetMeta(tx, db.SettingsByMeta(agent), by); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Grant is the folders an "Allow always" of this hook question stores as grants; nil when it offers none.
func (b *Block) Grant() []string {
	list, _ := b.Detail["grant"].([]any)
	var out []string
	for _, g := range list {
		if s, ok := g.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// AskPermission raises agent's permission question as a prompt row and waits for the founder's answer: answered false when ctx ends or
// HookWaitS passes first. A question already waiting for the same agent is waited out first, as a screen shows one at a time.
// The same exact Bash command asked again is offered as Always allow. ask is the key the hook's run sends on each of its tries, so a
// try after a daemon restart takes back the row of the one before.
func (e *Env) AskPermission(ctx context.Context, agent, ask, tool string, input map[string]any) (d Decision, answered bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, HookWaitS*time.Second)
	defer cancel()
	q, err := e.permissionQuestion(agent, HookSource, tool, input)
	if err != nil {
		return d, false, err
	}
	q.setAsk(ask, -1)
	return e.raise(ctx, q, true)
}

// question is one prompt row to raise and wait on.
type question struct {
	agent, kind, title string
	panel              []string
	detail             map[string]any
	offered            string       // the rule an Always allow keeps, "" for none
	keep               func() error // what else an Always allow keeps (a capture's app), nil for nothing
	labels             []string     // a question's options
	// ask is the key of the call that asks (a stream ask's request id, a hook run's key), and part which of its questions this is (-1
	// for a permission): a call that asks again with both takes the row back.
	ask  string
	part int
}

func (q *question) setAsk(ask string, part int) {
	q.ask, q.part = ask, part
	q.detail["ask"] = ask
	if part >= 0 {
		q.detail["part"] = part
	}
}

// permissionQuestion is agent's ask to use tool as a prompt row from source: an Always allow is offered for a read of another agent's
// files, and for the same exact Bash command asked before.
func (e *Env) permissionQuestion(agent, source, tool string, input map[string]any) (q question, err error) {
	command, reason := hooks.ToolCommand(input)
	title := ToolTitle(tool)
	panel := []string{title}
	if command != "" {
		panel = append(panel, command)
	}
	if reason != "" {
		panel = append(panel, reason)
	}
	vendor := e.vendorOf(agent)
	detail := map[string]any{"agent": agent, "vendor": vendor, "source": source, "tool": tool, "command": command,
		"reason": reason, "title": title, "lines": panel}
	q = question{agent: agent, kind: term.PromptPermission, title: title, panel: panel, detail: detail}
	// Codex rejects permission decisions carrying updatedPermissions.
	if vendor == codex.Vendor {
		return q, nil
	}
	if grant := e.ReadGrant(tool, input); grant != nil {
		detail["grant"] = grant
	} else if r, ok := e.exactRule(tool, input); ok {
		// Offered only when this agent was asked the same rule before: a one-off question keeps Allow and Deny.
		detail["rule"] = r.String()
		if detail["offer_rule"], err = e.askedBefore(agent, r.String()); err != nil {
			return q, err
		}
		if detail["offer_rule"] == true {
			q.offered = r.String()
		}
	}
	return q, nil
}

// raise opens q's row, once no other of its agent's is open, and waits for its answer until ctx ends; the row closes when the wait does,
// with how it ended. An open row of the same ask that no call waits on is taken back: the same row, its text from q. With movedOn, a
// turn's end or a new prompt of the agent's after the row opened ends the wait too: it was answered at its own dialog. A wait that ends
// because this daemon stops, or because the Chat reader went while the CLI still waits, leaves the row open for the call that asks again.
// One whose hour ran out leaves it standing while the agent waits at its own dialog (callOver).
func (e *Env) raise(ctx context.Context, q question, movedOn bool) (d Decision, answered bool, err error) {
	agent := q.agent
	var since int64 // the agent's latest event now: a turn event after it means the agent has moved on from this question
	_ = e.DB.QueryRow("SELECT COALESCE(MAX(id), 0) FROM events WHERE agent = ?", agent).Scan(&since)
	var id, opened int64
	var ch chan Decision
	for id == 0 {
		now := e.now().Unix()
		id, ch, err = e.hooks.open(func(waited func(int64) bool) (int64, error) {
			if id, err := e.takeBack(q, now, waited); id != 0 || err != nil {
				return id, err
			}
			// The agent and the time are in the fingerprint: the same command asked by another, or again, is another question.
			return e.insertBlock(agent, &q, now)
		}, q.offered, q.keep, q.labels)
		if err != nil {
			return d, false, err
		}
		if id != 0 {
			opened = now
			break
		}
		if err := e.closeOrphans(agent, q.ask, now); err != nil {
			return d, false, err
		}
		select { // another prompt of this agent's is open: wait for it to go
		case <-ctx.Done():
			return d, false, nil
		case <-time.After(time.Second):
		}
	}
	e.changed(agent)
	ended, cut := Withdrawn, false // cut: the wait ended on ctx
	defer func() {
		if cut && movedOn && !e.stopping() && e.outlives(ctx, id) && e.callOver(id, agent) {
			return
		}
		e.hooks.take(id)
		now := e.now().Unix()
		if cut && (e.stopping() || errors.Is(context.Cause(ctx), agentpkg.ErrAskHeld)) {
			e.graceStarts(agent, now)
			return
		}
		e.hooks.unlessWaited(id, func() { _ = e.closeRow(id, now, ended) })
		e.changed(agent)
	}()
	every := e.Refresh
	if every == 0 {
		every = StaleS / 3 * time.Second
	}
	tick := time.NewTicker(every) // seen as fresh, as the screen watch keeps a screen's row
	defer tick.Stop()
	for {
		select {
		case d := <-ch:
			ended = "" // prompt.answer writes how it was answered
			return d, true, nil
		case <-ctx.Done():
			cut = true
			return d, false, nil
		case <-tick.C:
			seen, err := e.touch(id, e.now().Unix(), nil, callWaits)
			if err != nil {
				return d, false, err
			}
			// Closed under it, as stale after a sleep or a slow pass: nobody can answer it now, so the agent's own dialog shows instead.
			if !seen {
				return d, false, nil
			}
			if !movedOn {
				continue
			}
			// An agent blocked on this call ends no turn and takes no prompt. One that has done either was answered at its own dialog, or
			// stopped, so the question is nobody's now. The event's own time is checked too: a spooled hook replays late with a new id.
			var moved int
			_ = e.DB.QueryRow("SELECT COUNT(*) FROM events WHERE agent = ? AND id > ? AND kind IN "+
				"('Stop', 'StopFailure', 'UserPromptSubmit', 'SessionEnd', 'SessionStart') AND ts >= ?", agent, since, opened).Scan(&moved)
			if moved > 0 {
				ended = hooks.AnsweredInTerminal
				return d, false, nil
			}
		}
	}
}

// takeBack is the id of q's agent's open row of the same ask that no call waits on, taken back: its text rewritten from q, seen now,
// and any answer written on it that never reached a call cleared; 0 when there is none. The row's own text is never kept: every agent
// can write the database.
func (e *Env) takeBack(q question, now int64, waited func(int64) bool) (int64, error) {
	source, _ := q.detail["source"].(string)
	id, err := promptrows.OpenOfAsk(context.Background(), e.DB, q.agent, q.kind, source, q.ask, q.part)
	if id == 0 || err != nil || waited(id) {
		return 0, err
	}
	if ok, err := e.touch(id, now, &q, callWaits); !ok || err != nil {
		return 0, err
	}
	return id, nil
}

// insertBlock opens the question q of agent in the store of the person whose account runs it, and gives its id: 0 when another question of the
// agent's is open there.
func (e *Env) insertBlock(agent string, q *question, now int64) (int64, error) {
	if err := store.AttachOwnerOfAgent(e.DB, agent); err != nil {
		return 0, err
	}
	schema, err := store.AgentSchema(e.DB, agent)
	if err != nil {
		return 0, err
	}
	if open, err := e.OpenOf(agent); err != nil || open != nil {
		return 0, err // one question is open at a time, in whichever store holds it: the index of a store sees only its own
	}
	defer store.LockWrites()() // the id is one past the highest of every store, read in the statement that uses it
	next, err := store.NextIDExpr(e.DB, "prompt_blocks")
	if err != nil {
		return 0, err
	}
	// The agent and the time are in the fingerprint: the same command asked by another, or again, is another question.
	res, err := e.DB.ExecContext(context.Background(), string(sqltext.ReplaceAll(sqltext.ReplaceAll("INSERT OR IGNORE INTO @store.prompt_blocks(id, agent, kind, fingerprint, title, panel, detail, answerable, first_seen, last_seen) "+
		"VALUES(@next,?,?,?,?,?,?,1,?,?)", "@store", schema), "@next", next)), agent, q.kind, Fingerprint(q.kind, append(slices.Clone(q.panel), agent, fmt.Sprint(now))), q.title,
		jsonText(q.panel), jsonText(q.detail), now, now)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, nil
	}
	return res.LastInsertId()
}

// touch marks open row id seen at now and answerable as call says, false when it is closed; with q, it takes the row back for q: q's text, and no answer.
func (e *Env) touch(id, now int64, q *question, call callState) (bool, error) {
	var title, panel, detail any
	if q != nil {
		title, panel, detail = q.title, jsonText(q.panel), jsonText(q.detail)
	}
	n, err := store.ExecEach(e.DB, "UPDATE @store.prompt_blocks SET last_seen = ?1, answerable = ?6, title = COALESCE(?2, title), "+
		"panel = COALESCE(?3, panel), detail = COALESCE(?4, detail), answered_at = CASE WHEN ?2 IS NULL THEN answered_at END, "+
		"answer_ok = CASE WHEN ?2 IS NULL THEN answer_ok END, "+
		"answer_label = CASE WHEN ?2 IS NULL THEN answer_label END, answer_note = CASE WHEN ?2 IS NULL THEN answer_note END, "+
		"answer_by = CASE WHEN ?2 IS NULL THEN answer_by END WHERE id = ?5 AND gone_at IS NULL", now, title, panel, detail, id, call)
	return n == 1, err
}

// answerHook hands the founder's choice to the call waiting on row.
func (e *Env) answerHook(row *Block, c Choice) (bool, string) {
	if !e.hooks.waiting(row.ID) {
		return false, row.Agent + ": the question is no longer waiting - nothing sent"
	}
	rule, kept := "", false
	if c.Always { // kept whole before the call is let go, so a failure leaves the question to answer again
		if rule = e.hooks.rule(row.ID); rule != "" {
			if err := e.keepRule(row.Agent, rule); err != nil {
				return false, row.Agent + ": the rule was not kept - nothing sent: " + err.Error()
			}
		} else if keep := e.hooks.keep(row.ID); keep != nil {
			if err := keep(); err != nil {
				return false, row.Agent + ": the app was not kept - nothing sent: " + err.Error()
			}
			kept = true
		} else if err := e.keepGrants(row.Agent, c.Who, row.Grant()); err != nil {
			return false, row.Agent + ": the grant was not kept - nothing sent: " + err.Error()
		}
	}
	ch := e.hooks.take(row.ID)
	if ch == nil {
		return false, row.Agent + ": the question is no longer waiting - nothing sent"
	}
	said := row.Agent + ": denied"
	switch {
	case row.Kind == "question" && c.Yes:
		said = row.Agent + ": answered: " + c.Answer
	case row.Kind == "question":
		said = row.Agent + ": cancelled"
	case rule != "":
		said = row.Agent + ": allowed always: " + rule
	case kept:
		said = row.Agent + ": allowed always, for every agent"
	case c.Always:
		said = row.Agent + ": allowed always, from its next session"
	case c.Yes:
		said = row.Agent + ": allowed"
	}
	// Recorded before the call is let go: the view it writes on closing reads the answer (answered_at) to end the waits it stood for.
	ok, said := e.delivered(row, c, said)
	ch <- Decision{Allow: c.Yes, Note: c.Note, Rule: rule, Answer: c.Answer}
	return ok, said
}

// permissionAsk is permission.ask: the caller's own session asks, and the call returns the founder's decision, or no decision once the
// wait is over.
func (e *Env) permissionAsk(c *rpc.Conn, params map[string]any) (any, error) {
	if c.Caller.Role != "agent" {
		return nil, rpc.Refused("only an agent's own session asks for a permission", "role", "")
	}
	agent := c.Caller.Actor()
	if e.Chat != nil && e.Chat(agent) { // its session asks on its stream at the same moment, and that ask is the one prompt
		return map[string]any{"behavior": nil}, nil
	}
	tool, _ := params["tool"].(string)
	if tool == "" {
		return nil, rpc.BadParam("tool is the tool's name", "tool")
	}
	input, ok := params["input"].(map[string]any)
	if !ok {
		return nil, rpc.BadParam("input is the tool call's input object", "input")
	}
	ask, _ := params["ask"].(string)
	if ask == "" {
		return nil, rpc.BadParam("ask is the key the hook's run sends on each of its tries", "ask")
	}
	ctx, cancel := c.WaitContext()
	defer cancel()
	d, answered, err := e.AskPermission(ctx, agent, ask, tool, input)
	if err != nil || !answered {
		return map[string]any{"behavior": nil}, err
	}
	if r, ok := ParseRule(d.Rule); d.Allow && ok {
		return map[string]any{"behavior": "allow", "rule": map[string]any{"tool": r.Tool, "content": r.Content}}, nil
	}
	if d.Allow {
		return map[string]any{"behavior": "allow"}, nil
	}
	return map[string]any{"behavior": "deny", "message": denyMessage(d.Note)}, nil
}

func jsonText(v any) string { return jsontext.Spaced(v, true, true) }

// Withdrawn is how a row ends that nobody answered and whose call went: cancelled, its turn or session ended, or no call
// took it back after a daemon restart.
const Withdrawn = "Withdrawn"

// closeOrphans settles agent's open hook and stream questions no call of this daemon waits on: their call went with a daemon that
// stopped, with a Chat reader, or with its hour. ask is the question asking now, "" for the sweep; "" for agent is every agent.
func (e *Env) closeOrphans(agent, ask string, now int64) error {
	open, err := promptrows.OpenAsks(context.Background(), e.DB, agent, HookSource, StreamSource, CaptureSource)
	if err != nil {
		return err
	}
	for _, rows := range open {
		for _, r := range rows {
			if err := e.settle(r, ask, now); err != nil {
				return err
			}
		}
	}
	return nil
}

// SweepOrphans settles every agent's open hook and stream questions that no call waits on (closeOrphans).
func (e *Env) SweepOrphans() error { return e.closeOrphans("", "", e.now().Unix()) }

// closeRow closes row id with how it ended, label, unless an answer already wrote one; "" writes none.
func (e *Env) closeRow(id, now int64, label string) error {
	_, err := store.ExecEach(e.DB, "UPDATE @store.prompt_blocks SET gone_at = ?, answer_label = COALESCE(answer_label, NULLIF(?, '')) "+
		"WHERE id = ? AND gone_at IS NULL", now, label, id)
	return err
}
