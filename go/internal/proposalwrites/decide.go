package proposalwrites

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/addr"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/office"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/jsontext"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/worktreepool"
	"github.com/handline/handline/go/taskboard/rulesfold"
	"github.com/handline/handline/go/taskboard/supervisor"
)

// Env is what the decision runs on.
type Env struct {
	DB   *sql.DB
	Home string
	// Say tells the proposer how it went (the telling layer); nil tells nobody. The decision is made either way.
	Say *supervisor.Env
	// Live is the agents with a running session; ok is false when the process table could not be read. An agent's rename needs it, and without it is refused.
	Live func() (sessions map[string]bool, ok bool)
	Log  func(format string, args ...any)
	// ProposalView is the Proposal proposal.list shows for the stored proposal with this id (reads.Env.ProposalView), nil for one it never lists.
	ProposalView func(pid string) map[string]any
	// Moving is whether workspace ws (its id) is being moved to another machine; nil asks the move's action.
	Moving func(ws int64) bool
	// Wait is how long a call that answers with its outcome waits for a held change to be applied; 0 is outcome.Limit.
	Wait time.Duration
	// Disk is the machine an agent's folder is on (nodes.Registry.DiskOf): nil for this one, or why it cannot be reached; a run proposal's
	// folder is looked at there.
	Disk func(agent string) (worktreepool.Disk, string)
	// Runs opens a run proposal's window; nil refuses its apply.
	Runs Runs
	// Settings reads settings by the registry, for setting.set.
	Settings settingsreg.Source
	// ClusterSet writes config.yaml values (adminwrites' SettingsSet): setting.set writes a config.yaml value or an agent's override through; nil refuses those.
	ClusterSet func(c *rpc.Conn, params map[string]any) (any, error)
	// AccountSet writes an account's row by AccountWrite's params and checks, and says what changed ("" for nothing); nil refuses account
	// values.
	AccountSet func(params map[string]any) (string, error)
	// AccountChanged tells the accounts topic an account's row changed (a person's account_split moves its placement_ask); nil tells no one.
	AccountChanged func(account string)
	// SetNode sets a machine's (its node id) limits and share, its CPU limit (0: none), each nil to keep it, for c, who must be the
	// machine's person or work for them. nil refuses it.
	SetNode func(node string, c *rpc.Conn, set devices.NodeSet) error
	// Gone is told an agent key once its retire is committed, to let go of what it held outside the database; nil tells nobody.
	Gone func(agent string)
	// Held is the session calls a held change is carried by (the tick's), false before they exist: a call waiting on a held change
	// carries it itself, so a session already at its prompt is closed within the call. Nil leaves it to the tick.
	Held func() (HeldPorts, bool)
	// Tools is the tools (vendors) an agent may move to (lifecycle.Launcher.UsableTools): setting.set refuses a model of any other tool.
	// nil refuses none.
	Tools func(agent string) []string
	// Turns puts the owner's turn a run proposal on its agent's task is, and takes it off with the proposal's answer; nil leaves every
	// run proposal its own ask.
	Turns RunTurner
	// Emit puts an event on a topic (the agents topic's sandbox.always_changed); nil emits nothing.
	Emit func(topic, typ string, data map[string]any) error
	// srv runs a settings proposal's setting.set calls as the founder (Register sets it).
	srv *rpc.Server
}

func (e *Env) logf(format string, args ...any) {
	if e.Log != nil {
		e.Log(format, args...)
	}
}

// Register adds proposal.decide, setting.set, proposal.withdraw, agent.retire, agent.rename, workspace.set, workspace.delete and the secrets methods to the server's table.
func Register(s *rpc.Server, e *Env) {
	e.srv = s
	s.Register("proposal.decide", rpc.Method{Waits: true, Handler: e.decideMethod})
	s.Register("setting.set", rpc.Method{Waits: true, Handler: e.settingSetMethod}) // a device's value waits for its Mac app
	s.Ask = e.askCall
	s.CheckAsk("workspace.set", func(_ *rpc.Conn, params map[string]any) error {
		_, _, _, _, err := e.workspaceSetParams(params)
		return err
	})
	s.CheckAsk("workspace.delete", func(_ *rpc.Conn, params map[string]any) error {
		_, err := e.workspaceOf(params)
		return err
	})
	s.Register("proposal.propose", rpc.Method{Handler: e.proposeMethod})
	s.Register("proposal.apply_now", rpc.Method{Waits: true, Handler: e.applyNowMethod})
	s.Register("proposal.withdraw", rpc.Method{Waits: true, Handler: e.withdrawMethod}) // behind a held change, which may be closing a session
	s.Register("proposal.stop", rpc.Method{Handler: e.stopMethod})
	s.Register("agent.retire", rpc.Method{Waits: true, Handler: e.retireMethod})
	s.Register("agent.rename", rpc.Method{Waits: true, Handler: e.renameMethod})
	s.Register("workspace.set", rpc.Method{Handler: e.workspaceSet})
	s.Register("workspace.delete", rpc.Method{Waits: true, Handler: e.workspaceDelete})
	s.Register("secrets.list", rpc.Method{Handler: e.secretsListMethod, Read: true})
	s.Register("secret.set", rpc.Method{Unkept: true, Handler: e.secretSetMethod})
	s.Register("secret.remove", rpc.Method{Unkept: true, Handler: e.secretRemoveMethod})
	s.Register("secret.mode", rpc.Method{Handler: e.secretModeMethod})
	s.Register("proposal.secret_save", rpc.Method{Unkept: true, Handler: e.secretSaveMethod}) // its params hold the values
}

const decisionsNS = "proposal-decisions"

// recordDecision keeps the founder's answer where no agent can write it; `call` is "approved" or "rejected" and subject what it was decided
// on. worktrees is their answer, save or force, for each retire step's agent whose worktree holds work (answered reads it).
func (e *Env) recordDecision(pid, call, subject string, worktrees map[string]string, hangPlace map[string]any, grant string) error {
	return e.recordDecisionBy(pid, call, subject, "", worktrees, hangPlace, grant)
}

// recordDecisionBy also keeps who decided, which a sweep that goes on with the approval applies as.
func (e *Env) recordDecisionBy(pid, call, subject, by string, worktrees map[string]string, hangPlace map[string]any, grant string) error {
	m := map[string]any{"task": 0, "call": call, "subject": subject, "at": time.Now().Unix()}
	if by != "" {
		m["by"] = by
	}
	if len(worktrees) > 0 {
		said := map[string]any{}
		for agent, answer := range worktrees {
			said[agent] = answer
		}
		m["worktrees"] = said
	}
	if hangPlace != nil {
		m["hang_place"] = hangPlace
	}
	if grant != "" {
		m["grant"] = grant
	}
	const sortKeys, ascii = true, true
	return protected.New(e.Home).Put(decisionsNS, pid, jsontext.Spaced(m, sortKeys, ascii))
}

func (e *Env) decisionOf(pid string) map[string]any {
	raw, ok := protected.New(e.Home).Get(decisionsNS, pid)
	if !ok {
		return nil
	}
	var m map[string]any
	if json.Unmarshal([]byte(raw), &m) != nil {
		return nil
	}
	return m
}

// open is (proposal, refusal) for a proposal that can be read at all.
func (e *Env) open(pid string) (*Prop, string) {
	p, err := e.load(pid)
	if err != nil {
		return nil, fmt.Sprintf("proposal %s cannot be read: %v", pid, err)
	}
	if p == nil {
		return nil, "no proposal " + pid
	}
	if !isProposal(p) {
		return nil, pid + " is not a proposal this process knows"
	}
	return p, ""
}

// tell sends the outcome from the board, not the founder, so it asks nothing. The proposer may wait on it, so its copy is told at once (a closed
// session is woken); the other agents named get a notice for their digest. A failed telling never undoes the decision.
func (e *Env) tell(p *Prop, text, note string) {
	if e.Say == nil {
		return
	}
	for _, who := range e.concerned(p) {
		body := text
		if who == p.str("requested_by") {
			body = withApprovalNote(body, note)
		}
		e.notify(p, who, body)
	}
}

func withApprovalNote(text, note string) string {
	if note != "" {
		return text + "\n\nOwner's note: " + note
	}
	return text
}

// concerned is the proposer and the registered agents the proposal or its items name, once each.
func (e *Env) concerned(p *Prop) []string {
	var out []string
	add := func(name string) {
		if name == "" || slices.Contains(out, name) {
			return
		}
		if slices.Contains(paths.ListAgents(e.Home), name) {
			out = append(out, name)
		}
	}
	add(p.str("requested_by"))
	for _, it := range append([]*Prop{p}, p.items()...) {
		add(it.str("agent"))
		add(it.str("to"))
	}
	return out
}

func (e *Env) notify(p *Prop, who, text string) {
	proposer := who == p.str("requested_by")
	var rid int64
	err := func() error {
		tx, err := e.DB.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if proposer {
			rid, err = e.Say.BoardSay(tx, who, text, "proposal outcome")
		} else {
			rid, err = e.Say.Notice(tx, who, text, "proposal outcome")
		}
		if err != nil {
			return err
		}
		// The notice names its proposal (chat's `proposal`), so an app that draws the decided proposal can leave this line out.
		if pid, ok := hexNum(p.id()); ok && isAlnum(p.id()) {
			owner, err := actor.Owner(tx)
			if err != nil {
				return err
			}
			if _, err := db.AddEventDeduped(tx, owner, "proposal_outcome", fmt.Sprintf("proposal_outcome:%d", rid), db.KV{K: "proposal", V: pid}, db.KV{K: "request", V: rid}); err != nil {
				return err
			}
		}
		return tx.Commit()
	}()
	if err != nil {
		e.logf("  telling %s about proposal %s failed: %v", who, p.id(), err)
	} else if proposer {
		e.Say.After(rid, who)
	}
}

// proposalNamed is the proposal a call's `proposal` number names: bad_request for a number that is none, not_found for one no proposal has.
func (e *Env) proposalNamed(c *rpc.Conn, params map[string]any) (*Prop, error) {
	pid, ok := rpc.AsInt(params["proposal"])
	if !ok || pid < 0 {
		return nil, rpc.BadRequestError("proposal is a proposal id", "proposal", rpc.InvalidParams)
	}
	for _, p := range e.listing() {
		if n, ok := hexNum(p.id()); ok && isAlnum(p.id()) && n == pid {
			if p.kind() == rulesfold.ReviewKind && (!actor.IsPerson(c.Caller.Key) || c.Caller.Key != p.str("agent")) {
				break
			}
			return p, nil
		}
	}
	err := rpc.NotFoundError(fmt.Sprintf("no proposal %d", pid))
	err.Data = map[string]any{"what": "proposal", "name": strconv.FormatInt(pid, 10)}
	return nil, err
}

// applyNowMethod is proposal.apply_now: it marks an applying proposal so the next sweeps interrupt the turns it waits on, close those
// sessions and apply it, instead of waiting for the turns to end.
func (e *Env) applyNowMethod(c *rpc.Conn, params map[string]any) (any, error) {
	prop, err := e.proposalNamed(c, params)
	if err != nil {
		return nil, err
	}
	got, stop := e.await(prop.id())
	defer stop()
	// The state is read and the mark saved under one write lock, as proposal.withdraw does, so a settle landing between them is not overwritten.
	ctx := context.Background()
	conn, err := e.DB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		conn.Close()
		return nil, err
	}
	finish := func(stmt sqltext.SQL) { _, _ = conn.ExecContext(ctx, string(stmt)); conn.Close() }
	if again, err := e.load(prop.id()); err != nil {
		finish("ROLLBACK")
		return nil, err
	} else if again != nil {
		prop = again
	}
	if st := prop.state(); st != stateWaitingTurn {
		finish("ROLLBACK")
		return nil, e.settledEnd(prop, string(st), "applied")
	}
	if prop.str("apply_now") == "" {
		prop.set("apply_now", time.Now().Unix())
		if err := e.save(prop); err != nil {
			finish("ROLLBACK")
			return nil, err
		}
	}
	finish("COMMIT")
	return e.heldOutcome(c, prop, got)
}

// heldOutcome waits for the held proposal prop to be applied and answers how it went: what was done, or why not. Given up past the limit
// (or when the caller hangs up), it is refused and nothing was changed.
func (e *Env) heldOutcome(c *rpc.Conn, prop *Prop, got <-chan outcome) (any, error) {
	o, ended := e.waitHeld(prop.id(), got, c.Done(), e.Wait)
	if !ended {
		busy := strings.Split(prop.str("waiting_on"), ",")
		for i, a := range busy {
			busy[i] = addr.Ref(a)
		}
		return nil, rpc.Refused(fmt.Sprintf("proposal %s was not applied: %s did not end the turn in time, so it was dropped and nothing was changed",
			prop.id(), strings.Join(busy, ", ")), "state", "")
	}
	if !o.ok {
		return nil, rpc.Refused(o.said, "state", "")
	}
	return c.Effect(func(*sql.Tx) (map[string]any, error) {
		return map[string]any{"accepted": true, "said": o.said}, nil
	})
}

// withdrawMethod is proposal.withdraw (proposal.withdraw): the proposal's own author, or the founder, takes it back before it is applied. The state is read
// and set under one write lock, so a decision landing at the same moment wins or loses cleanly.
func (e *Env) withdrawMethod(c *rpc.Conn, params map[string]any) (any, error) {
	prop, err := e.proposalNamed(c, params)
	if err != nil {
		return nil, err
	}
	if me := c.Caller.Actor(); c.Caller.Role != "owner" && me != prop.str("requested_by") {
		return nil, rpc.Refused(fmt.Sprintf("proposal %s is %s's to withdraw, not yours", prop.id(), addr.Ref(prop.str("requested_by"))), "role", "")
	}
	// heldMu first, as a carry takes it: a held change is withdrawn whole or applied whole, never both.
	heldMu.Lock()
	defer heldMu.Unlock()
	ctx := context.Background()
	conn, err := e.DB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		conn.Close()
		return nil, err
	}
	finish := func(stmt sqltext.SQL) { _, _ = conn.ExecContext(ctx, string(stmt)); conn.Close() }
	if again, err := e.load(prop.id()); err != nil {
		finish("ROLLBACK")
		return nil, err
	} else if again != nil {
		prop = again
	}
	st := prop.state()
	if err := prop.move(eventWithdraw); err != nil {
		finish("ROLLBACK")
		return nil, e.settledEnd(prop, string(st), "withdrawn")
	}
	if err := e.save(prop); err != nil {
		finish("ROLLBACK")
		return nil, err
	}
	finish("COMMIT")
	by := c.Caller.Actor()
	told := fmt.Sprintf("T%d is your turn again: %s withdrew your run proposal %s", runTask(prop), addr.Ref(by), prop.id())
	if by == prop.str("requested_by") {
		told = fmt.Sprintf("T%d is your turn again: you withdrew your run proposal %s", runTask(prop), prop.id())
	}
	e.endRunTurn(prop, by, db.TurnPass, "withdrew run proposal "+prop.id(), told)
	if st == stateWaitingTurn {
		const applied = false
		e.settled(prop.id(), applied, fmt.Sprintf("proposal %s was withdrawn, so nothing was changed", prop.id()))
	}
	return c.Effect(func(*sql.Tx) (map[string]any, error) {
		return map[string]any{"accepted": true, "said": fmt.Sprintf("proposal %s withdrawn", prop.id())}, nil
	})
}

// recipientOnly is why who may not decide prop, for a proposal only one person answers: a review of someone's preferences, or a person's
// own account placement.
func recipientOnly(prop *Prop, who rpc.Caller) string {
	switch {
	case prop.kind() == rulesfold.ReviewKind && prop.str("agent") != who.Actor():
		return "only the owner whose preferences are changing can decide"
	case prop.kind() == "settings" && prop.str("scope") == settingsreg.Person && prop.str("name") != who.Actor():
		return "a person's account_split is theirs alone: only they can answer it"
	}
	return ""
}

// decide is the founder's decision on a proposal: call is "approved" or "rejected", worktrees their answer per retire step (answered). An
// approve is applied now and the proposer told the outcome; a reject is recorded and told. The decision is recorded in the protected store,
// where no agent can write it, and apply acts on that record alone. An approve needs the card's digest the founder read, so an edit made
// after it was shown is never approved unseen.
func (e *Env) decide(pid, call string, who rpc.Caller, note, subject string, worktrees map[string]string, hangPlace map[string]any, grant string, tell bool) (bool, string, error) {
	if call != "approved" && call != "rejected" {
		return false, "decide `approved` or `rejected`", nil
	}
	if !owners.Is(e.Home, who.Actor()) {
		return false, fmt.Sprintf("proposal %s is an owner's to decide, not %s's", pid, addr.Ref(who.Actor())), nil
	}
	if call == "approved" && subject == "" {
		return false, "approve what was read: pass the card's `subject`", nil
	}
	note = textsafe.Lines(strings.TrimSpace(note))
	// heldMu for the decision and its apply, as a carry and a withdraw take it: a second Allow or a withdraw waits for this apply's end
	// and then finds it applied, or open again.
	heldMu.Lock()
	defer heldMu.Unlock()
	prop, why := e.open(pid)
	if why != "" {
		return false, why, nil
	}
	// One decision wins: the state is read, the answer recorded and the state set under one write lock, so a withdraw or a second answer finds this one already there.
	ctx := context.Background()
	conn, err := e.DB.Conn(ctx)
	if err != nil {
		return false, "", err
	}
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		conn.Close()
		return false, "", err
	}
	finish := func(stmt sqltext.SQL) { _, _ = conn.ExecContext(ctx, string(stmt)); conn.Close() }
	if again, err := e.load(pid); err != nil {
		finish("ROLLBACK")
		return false, "", err
	} else if again != nil {
		prop = again
	}
	if st := prop.state(); st != stateOpen {
		finish("ROLLBACK")
		return false, fmt.Sprintf("proposal %s is already %s", pid, st.word()), nil
	}
	if why := recipientOnly(prop, who); why != "" {
		finish("ROLLBACK")
		return false, why, nil
	}
	if call == "approved" && subject != prop.subject() {
		finish("ROLLBACK")
		return false, fmt.Sprintf("proposal %s changed after you read it - read it again before approving", pid), nil
	}
	if ran, err := e.started(prop); err != nil || ran {
		finish("ROLLBACK")
		if err != nil {
			return false, "", err
		}
		return false, fmt.Sprintf("the command of proposal %s was started already: it runs once; propose it again to run it again", pid), nil
	}
	if err := e.recordDecisionBy(pid, call, prop.subject(), who.Actor(), worktrees, hangPlace, grant); err != nil {
		finish("ROLLBACK")
		return false, err.Error(), nil
	}
	if call == "rejected" {
		prop.rememberRejectedInstructions(decisionReader{conn})
		e.keepProposalContext(prop, "rejected")
	}
	ev := eventAllow
	if call == "rejected" {
		ev = eventReject
	}
	if err := prop.move(ev); err != nil {
		finish("ROLLBACK")
		return false, "", err
	}
	verdict := note
	if verdict == "" {
		verdict = call
	}
	prop.set("verdict", verdict)
	if note == "" {
		prop.pop("note")
	} else {
		prop.set("note", note) // the founder's own words, apart from the verdict's call word or system text
	}
	prop.set("decided", time.Now().Unix())
	prop.set("decided_by", who.Actor())
	if grant != "" {
		prop.set("grant", grant) // how long a sandbox ask's entry was allowed, for the line its card keeps
	}
	if err := e.save(prop); err != nil {
		finish("ROLLBACK")
		return false, "", err
	}
	finish("COMMIT")
	if call == "rejected" {
		if e.endRunTurn(prop, who.Actor(), db.TurnSendBack, "", runAnswered(prop, runTask(prop), who.Actor(), call, note, "")) {
			tell = false // the task's return carries the answer
		}
		if tell {
			text := fmt.Sprintf("proposal %s was rejected", pid)
			if note != "" {
				text += ": " + note
			} else {
				text += "."
			}
			e.tell(prop, text, "")
		}
		return true, fmt.Sprintf("proposal %s rejected", pid), nil
	}
	return e.applyDecision(pid, prop, who, note, tell)
}

func (e *Env) applyDecision(pid string, prop *Prop, who rpc.Caller, note string, tell bool) (bool, string, error) {
	turn := e.runTurnOn(prop)
	ok, said, err := e.apply(pid, who, note, tell && !turn) // with its turn on, the task's return carries the answer
	switch {
	case err != nil || !turn:
	case !ok: // the turn stays, as the proposal waits for the owner again
		if tell {
			e.tell(prop, fmt.Sprintf("proposal %s was allowed but not applied, so it waits for the owner again: %s", pid, said), note)
		}
	case !e.endRunTurn(prop, who.Actor(), db.TurnPass, "", runAnswered(prop, runTask(prop), who.Actor(), "approved", note, said)) && tell:
		e.tell(prop, fmt.Sprintf("proposal %s applied: %s", pid, said), note)
	}
	return ok, said, err
}

// apply carries out a proposal the founder approved. It refuses anything else, and anything whose recorded approval is not for the draft as it is now.
// A change to an agent with a session running is held until its turn ends (SweepHeld applies it then). Any other is stored as Applying
// before its first effect, so a daemon that stops in the middle leaves it to be found out (settleInterrupted), not applied again.
func (e *Env) apply(pid string, founder rpc.Caller, note string, tell bool) (bool, string, error) {
	prop, why := e.open(pid)
	if why != "" {
		return false, why, nil
	}
	switch st := prop.state(); {
	case st == stateApplied:
		return false, fmt.Sprintf("proposal %s was already applied on %s", pid, stamp(prop.get("applied"))), nil
	case st != stateApproved:
		return false, fmt.Sprintf("proposal %s is %s, not approved - the owner decides it in the app's Proposals tab", pid, st.word()), nil
	}
	if busy := e.heldBy(prop); len(busy) > 0 && e.unapproved(prop) == "" {
		if err := e.hold(prop, busy); err != nil {
			return false, "", err
		}
		said := fmt.Sprintf("proposal %s approved: it is applied when %s ends the turn running now", pid, strings.Join(busy, ", "))
		if tell {
			e.tell(prop, said+".", note)
		}
		return true, said, nil
	}
	if err := e.begin(prop); err != nil {
		return false, "", err
	}
	return e.applyBegun(prop, founder, note, tell)
}

// begin stores the proposal as Applying: called before the first effect of its change.
func (e *Env) begin(prop *Prop) error {
	if err := prop.move(eventBegin); err != nil {
		return err
	}
	return e.save(prop)
}

// applyBegun carries out a proposal that is Applying and records how it went. An error ends the apply without an answer: the proposal is
// then Interrupted and found out as after a restart, and the error goes on.
func (e *Env) applyBegun(prop *Prop, founder rpc.Caller, note string, tell bool) (bool, string, error) {
	if why := e.unapproved(prop); why != "" {
		const applied = false
		return e.record(prop, applied, why, note, tell)
	}
	tell = tell && prop.kind() != rulesfold.ReviewKind // a preference review tells no agent
	ok, said, err := e.doKind(prop, founder)
	if err != nil {
		return e.cut(prop, err, tell)
	}
	return e.record(prop, ok, said, note, tell)
}

// doKind makes the change of prop by its kind.
func (e *Env) doKind(prop *Prop, founder rpc.Caller) (bool, string, error) {
	switch prop.kind() {
	case rulesfold.ReviewKind:
		return e.applyRuleReview(prop)
	case "run": // a command, not a roster change: nothing to hold for a running turn, nothing of the roster to put back
		return e.startRun(prop)
	case "secret": // its values were kept by the owner's answer (proposal.secret_save)
		return e.secretsSaved(prop)
	case "call": // the call an agent asked for, made as the owner
		return e.applyCall(prop, founder)
	case "settings": // each pair through setting.set, which keeps its own writes
		return e.applySettings(prop, founder)
	}
	return e.runApproved(prop)
}

// unapproved is why prop may not be applied: no approval from the founder on record, or one for another draft. "" when it may.
func (e *Env) unapproved(prop *Prop) string {
	pid := prop.id()
	got := e.decisionOf(pid)
	if got == nil || got["call"] != "approved" {
		return fmt.Sprintf("no approval from the owner is on record for proposal %s - it was not decided by the owner; raise it again", pid)
	}
	if got["subject"] != prop.subject() {
		return fmt.Sprintf("proposal %s was changed after the owner approved it - what they approved is not what is in the draft now, so it waits for them to read it again", pid)
	}
	return ""
}

// record keeps how an apply went and tells the proposer: applied, or, refused, open again for the founder with the refusal as its error,
// so they can answer it differently or reject it. A call waiting on it hears first: one that reads the proposal once it left applying then
// finds its outcome there. The proposal is Applying, or Interrupted when it is found out.
func (e *Env) record(prop *Prop, ok bool, said, note string, tell bool) (bool, string, error) {
	pid := prop.id()
	e.settled(pid, ok, said)
	cut := prop.state() == stateInterrupted
	if !ok {
		// The approval goes with the refusal: only the founder's next Allow applies it.
		if err := e.recordDecision(pid, "refused", prop.subject(), nil, nil, ""); err != nil {
			return false, "", err
		}
		ev := eventRefuse
		if cut {
			ev = eventReopen
		}
		if err := prop.move(ev); err != nil {
			return false, "", err
		}
		prop.set("error", said)
		if err := e.save(prop); err != nil {
			return false, "", err
		}
		if tell {
			e.tell(prop, fmt.Sprintf("proposal %s was allowed but not applied, so it waits for the owner again: %s", pid, said), note)
		}
		return false, said, nil
	}
	ev := eventDone
	if cut {
		ev = eventFound
	}
	if err := prop.move(ev); err != nil {
		return false, "", err
	}
	e.keepProposalContext(prop, "approved")
	if err := e.save(prop); err != nil {
		return false, "", err
	}
	if tell {
		e.tell(prop, fmt.Sprintf("proposal %s applied: %s", pid, said), note)
	}
	return true, said, nil
}

// stamp is a timestamp in local time, "an unknown date" for none.
func stamp(v any) string {
	n, _ := v.(int64)
	if n == 0 {
		return "an unknown date"
	}
	return time.Unix(n, 0).Format("2006-01-02 15:04")
}

// ---------------------------------------------------------------- the method

// hexNum is the wire's id of a store id (hex text).
func hexNum(pid string) (int64, bool) {
	n, err := strconv.ParseInt(pid, 16, 64)
	return n, err == nil
}

func isAlnum(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return false
		}
	}
	return true
}

// refusal is a refusal that carries the proposal as it is, for the card to be read again.
func (e *Env) refusal(gate, why string, p *Prop) *rpc.Error {
	err := rpc.Refused(why, gate, "")
	err.Data["proposal"] = e.ProposalView(p.id())
	return err
}

// settledEnd is the settled refusal of a call that asked for the end asked (approved, rejected, withdrawn, applied) of a proposal that
// stands at state: the proposal as it is rides along. A held or applied change is an approval that holds, so it is the end an approve asked.
func (e *Env) settledEnd(p *Prop, state, asked string) *rpc.Error {
	end := rpc.Settled{Outcome: outcomeWord(state), Same: state == asked || asked == "approved" && holdsApproval(state)}
	if at, err := strconv.ParseInt(p.str("decided"), 10, 64); err == nil {
		end.At = at
	}
	if kind, id, ok := actor.Parse(p.str("decided_by")); ok && kind == actor.Person {
		end.By, _, _ = team.Named(e.DB, id)
	}
	err := rpc.SettledRefusal(end)
	err.Data["proposal"] = e.ProposalView(p.id())
	return err
}

func (e *Env) decideMethod(c *rpc.Conn, params map[string]any) (any, error) {
	bad := func(message, field string) error { return rpc.BadRequestError(message, field, rpc.InvalidParams) }
	decision, _ := params["decision"].(string)
	if decision != "approve" && decision != "reject" {
		return nil, bad("decision is approve or reject", "decision")
	}
	note, hasNote := params["note"].(string)
	if params["note"] != nil && !hasNote {
		return nil, bad("note is text", "note")
	}
	subject, hasSubject := params["subject"].(string)
	if params["subject"] != nil && !hasSubject {
		return nil, bad("subject is the digest proposal.list showed", "subject")
	}
	prop, err := e.proposalNamed(c, params)
	if err != nil {
		return nil, err
	}
	if decision == "approve" && subject == "" {
		return nil, bad("an approve names the subject proposal.list showed", "subject")
	}
	state := ""
	if view := e.ProposalView(prop.id()); view != nil {
		state, _ = view["state"].(string)
	}
	if state != "open" { // decided, applied or taken back already: nothing to decide (checked before the digest)
		shown := state
		if shown == "" {
			shown = prop.str("state")
		}
		return nil, e.settledEnd(prop, shown, map[string]string{"approve": "approved", "reject": "rejected"}[decision])
	}
	if st := prop.state(); st != stateOpen { // allowed already and being carried on: a second Allow applies nothing
		shown := string(st)
		if st == stateApproved { // the apps' word for an approval not yet applied
			shown = string(stateWaitingTurn)
		}
		return nil, e.settledEnd(prop, shown, map[string]string{"approve": "approved", "reject": "rejected"}[decision])
	}
	if decision == "approve" && prop.kind() == "secret" {
		if len(prop.secretAsk().adds) == 0 { // only deletes and moves: no value to give, so an Allow answers it
			return e.secretSaveMethod(c, map[string]any{"proposal": params["proposal"], "subject": subject, "values": map[string]any{}})
		}
		return nil, rpc.Refused(fmt.Sprintf("proposal %s asks for secrets: answer it with their values (proposal.secret_save)", prop.id()), "state", "")
	}
	worktrees, err := worktreeAnswers(prop, params["worktrees"])
	if err != nil {
		return nil, err
	}
	if decision == "approve" && subject != prop.subject() {
		return nil, e.refusal("proposal_changed", fmt.Sprintf("proposal %s changed after you read it: read it again before approving", prop.id()), prop)
	}
	hangPlace, err := checkedHangPlace(params["hang_place"], decision, prop.kind())
	if err != nil {
		return nil, err
	}
	grant, err := checkedGrant(params["grant"], decision, prop)
	if err != nil {
		return nil, err
	}
	call := "rejected"
	if decision == "approve" {
		call = "approved"
	}
	if subject == "" {
		subject = prop.subject()
	}
	got, stop := e.await(prop.id())
	defer stop()
	const tellProposer = true
	done, said, err := e.decide(prop.id(), call, c.Caller, note, subject, worktrees, hangPlace, grant, tellProposer)
	if err != nil {
		return nil, err
	}
	if !done {
		if said == office.HangPlaceChanged {
			return nil, e.refusal("proposal_changed", said, prop)
		}
		return nil, rpc.Refused(strings.TrimSpace(said), "", "")
	}
	// Held until a turn ends: the answer is how it was applied. The tick may have applied it already, so an outcome that has arrived
	// counts as held too.
	if now, err := e.load(prop.id()); err != nil {
		return nil, err
	} else if now != nil && (now.state() == stateWaitingTurn || len(got) > 0) {
		return e.heldOutcome(c, now, got)
	}
	return c.Effect(func(*sql.Tx) (map[string]any, error) {
		return map[string]any{"accepted": true, "said": said}, nil
	})
}
