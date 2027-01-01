// Package sessionrpc is the methods that drive an agent's session: session.start, stop, restart and interrupt (Esc on the
// pane), and the input holder (typing.go) for a terminal agent. Each is validation, the verb's own state checks
// and the request_id effect over the lifecycle's Controls: a success is recorded the moment the action returns, so a retry replays it. A
// refusal names its gate: terminal_lock while the tick holds the agent's lock, state for any other reason. A method whose port is nil is
// not registered, so hello never lists what cannot be served.
package sessionrpc

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/chatcontinue"
	"github.com/handline/handline/go/internal/inputhold"
	"github.com/handline/handline/go/internal/jobadopt"
	"github.com/handline/handline/go/internal/outcome"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/internal/taskmove"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/protocol/sessiontoken"
)

// TypingElsewhere is the refusal's reason while whoever types at a terminal agent holds the lock the tick takes.
const TypingElsewhere = "someone else is typing at this agent"

// Call is who is acting, for the lifecycle.
type Call struct {
	Person bool
	By     string // the caller's actor name
}

// Controls is the agent lifecycle's start, wake, close and restart as the session methods use them (the S3 lifecycle). Each returns whether it did,
// and what it says; the words of a refusal are the verb's own.
type Controls interface {
	// Start gives an agent a worktree and starts it there. repo "" is the working directory; base is never "".
	Start(c Call, agent, repo, base string) (ok bool, said string, err error)
	// Wake wakes the agent; why is the lifecycle's own words, not yet prefixed with the agent.
	Wake(c Call, agent string) (ok bool, why string, err error)
	// Close closes the agent's session, fresh also dropping the session id.
	Close(c Call, agent string, fresh bool) (ok bool, said string, err error)
	// Restart ends the agent's session and starts it again, fresh in a new conversation; a working agent is refused unless force.
	Restart(c Call, agent string, fresh, force bool) (ok bool, said string, err error)
	// SessionPresent reports whether the stopped agent still has a session; unknown must not be taken for none.
	SessionPresent(agent string) (present, known bool)
	// RestartStopped restarts only the stopped session that was observed by the call.
	RestartStopped(c Call, agent string, expected *db.AgentState) (ok bool, said string, err error)
	// Compact asks for the handoff a full context runs: note, record, a fresh session. It answers before any of it.
	Compact(c Call, agent string) (ok bool, said string, err error)
}

// Env is what the methods run on.
type Env struct {
	// RefreshView, when set, stores agent's view now (its needs_you card), not at the next tick.
	RefreshView func(agent string)
	DB          *sql.DB
	Home        string
	Controls    Controls
	// RestartExcludedTasks are tasks represented by an offline-device decision; ReturnStoppedTurns leaves those turns alone.
	RestartExcludedTasks func(person string) (map[int64]bool, error)
	ReturnStoppedTurns   func(agent, person string, excluded map[int64]bool) error
	// InterruptTerminal interrupts a terminal agent's turn (Env.PressEsc of the typing Env); nil serves no session.interrupt.
	InterruptTerminal func(c *rpc.Conn, agent string) error
	// Turns closes a turn an Esc ended on screen (turns.Tracker); nil leaves it to the transcript.
	Turns TurnEnder
	// Running is the background work the agent's last Stop listed (turns.Tracker.Running); nil lists none.
	Running func(agent string) []RunningJob
	// Transcript is the path of the transcript of the agent's session, "" when there is none; nil finds none.
	Transcript func(agent string) string
	// Marker tells whoever watches the agent's terminal that a control call happened (termchan.Env.Marker); nil tells no one.
	Marker func(agent, kind string, actor map[string]any, text string)
	Now    func() time.Time
	// Typing at a terminal: who holds each terminal's input, the host to type at, and why the usage wall stands in the way ("" for none).
	// Without Holds neither input.take nor input.release is served.
	Holds *inputhold.Store
	Term  *term.Term
	Wall  func(agent string) string
	// Roster registers the agent of agent.create, and Emit tells the operations topic its progress; with Controls they serve agent.create.
	Roster *team.Roster
	// LeadLogins supplies login locations when workspace.create chooses its lead's tool.
	LeadLogins team.Logins
	// Machine is another machine of the cluster as a workspace is made there, or why it cannot be reached; nil reaches none.
	Machine func(node string) (projectdir.Remote, error)
	// StartMove begins a move and answers its action at once, end waiting for its end; a refusal kept on an action has both. nil: no workspace.move.
	StartMove     func(ws, machine, requestID string) (action map[string]any, end func() (said string, err error), err error)
	StartTaskMove StartTaskMove
	TaskPlaces    func(task int64, person string) (taskmove.Places, error)
	AgentPlaces   func(agent, person string) (taskmove.AgentPlaces, error)
	// MoveTaskNow tells the device move of a task (or of an agent, when task is 0) that waits for a turn to stop it, ending the turn
	// through interrupt, or refuses; CancelTaskMove ends one that still waits. nil serves neither.
	MoveTaskNow func(q db.Q, task int64, agent, person string, owner bool, interrupt func(agent string) error) error
	// CancelMoveRow ends the move action row (action.cancel) while it waits, for its person or an owner.
	CancelMoveRow  func(q db.Q, row actions.Row, person string, owner bool) error
	CancelTaskMove func(q db.Q, task int64, agent, person string, owner bool) error
	// DismissAction hides a finished action; nil serves no action.dismiss.
	DismissAction func(id int64) error
	// CancelWorkspaceMove ends a workspace's move (its key or name) still waiting for its agents, or refuses; nil cancels no move.
	CancelWorkspaceMove func(ws string) error
	// MoveWorkspaceNow tells a workspace's move (its key or name) waiting for its agents' turns to stop them instead, ending each turn
	// through interrupt, or refuses; nil serves no workspace.move.now.
	MoveWorkspaceNow func(ws string, interrupt func(agent string) error) error
	Emit             func(topic, typ string, data any, agent string)
	// Move moves the agent's session to another account now, a closed agent's next wake there, one mid-turn's when the turn
	// ends; model ("" none) is the model it runs there, which another tool's account needs. nil serves no agent.move.
	Move func(call Call, agent, account, model string) (ok bool, said string, err error)
	// MoveRefusal is why Move would refuse the agent's move to account (with model, as Move's), "" when it would not; an agent's ask for
	// a move is refused for it before it is kept for the owner. nil refuses nothing.
	MoveRefusal func(agent, account, model string) (string, error)
	// MoveNow starts the agent's move, to account (with model, as Move's) or with "" the one it keeps, once its note is in; stop ends a
	// turn under way. CancelMove drops the move it keeps. nil serves no agent.move_now, no agent.move_cancel.
	MoveNow    func(call Call, agent, account, model string, stop func() error) (ok bool, said string, err error)
	CancelMove func(call Call, agent string) (ok bool, said string, err error)
	// ContinueChat has the agent take over a person's own chat (id, on machine "" for this daemon's) from a handoff note made from it, and
	// restarts it fresh from that; nil serves no chats.continue.
	ContinueChat func(call Call, agent, chat, machine string) (ok bool, said string, err error)
	// ReadChat is a page of a person's chat, on this machine or another (chats.read); ContinueChat reads through it.
	ReadChat func(machine, id string, page int) (chatcontinue.Page, error)
	// ChatsRefusal is why the caller may not read the chats kept on machine, as chats.read refuses them, nil when it may; unset, no
	// caller is refused.
	ChatsRefusal func(c *rpc.Conn, machine string) error
	// SwitchNow moves an agent waiting at its wall to the account a person chose past the room test, "" for the closest; nil serves no agent.switch_now.
	SwitchNow func(call Call, agent, account string) (ok bool, said string, err error)
	// ForceStart lets an agent's work the machine's load holds go past the limits once; nil serves no agent.force_start.
	ForceStart func(agent string) (ok bool, said string, err error)
	// Unpass takes back what ForceStart let past, when its start did not come in time; nil takes nothing back.
	Unpass func(agent string)
	// StartOwed is whether the daemon owes the agent a session (a start or a wake), which agent.unstall then waits on; nil owes none.
	StartOwed func(agent string) bool
	// StartFailed is why the tick could not start or wake the agent, noted since since (unix seconds); "" for none. nil notes none.
	StartFailed func(agent string, since int64) string
	// Launch is the launch hl launch execs, built and recorded here; nil serves no session.launch_prepare. A launch that must not go ahead
	// is a *LaunchRefusal.
	Launch func(LaunchRequest) (LaunchResult, error)
	// InOwnPane is whether process pid runs in the terminal the daemon opened for agent (lifecycle.Launcher.InOwnPane); nil: only the
	// owner is served session.launch_prepare.
	InOwnPane func(agent, handle string, pid int) bool
	// Jobs records the detached jobs an agent's session hands its proof to; nil serves no session.adopt.
	Jobs *sessiontoken.Tokens
	// StopServer ends agent's listed server on port, on the machine its session is on, and gives how many processes it ended:
	// procload.ErrNoServer for none listed, ErrServerMachineOffline for a machine out of reach; nil serves no agent.server.stop.
	StopServer func(agent string, port int) (int, error)
	// Wait is how long a call that answers only with its outcome (agent.create, agent.force_start, agent.unstall) waits for it; 0 is outcome.Limit.
	Wait time.Duration
}

// Register adds the methods the Env has the ports for. One that starts, wakes or closes a session, or waits behind one that does, Waits;
// session.interrupt does not, so a message sent right after a Stop is handled after it.
func Register(s *rpc.Server, e *Env) {
	if e.Controls != nil {
		s.Register("session.start", rpc.Method{Session: true, Waits: true, Handler: e.start})
		s.Register("session.restart", rpc.Method{Session: true, Waits: true, Handler: e.restart})
		s.Register("session.compact", rpc.Method{Session: true, Waits: true, Handler: e.compact})
		s.Register("session.stop", rpc.Method{Session: true, Waits: true, Handler: e.stop})
	}
	if e.Controls != nil && e.Roster != nil {
		s.Register("agent.create", rpc.Method{Waits: true, Handler: e.create, Refresh: func(_ *rpc.Conn, reply map[string]any) error {
			return e.createOutcome(reply)
		}})
		s.Register("workspace.create", rpc.Method{Waits: true, Handler: e.workspaceCreate, Refresh: func(_ *rpc.Conn, reply map[string]any) error {
			return e.createOutcome(reply)
		}})
	}
	e.registerMoves(s)
	if e.Move != nil {
		s.Register("agent.move", rpc.Method{Waits: true, Handler: e.move})
		s.CheckAsk("agent.move", e.askMove)
	}
	if e.MoveNow != nil {
		s.Register("agent.move_now", rpc.Method{Waits: true, Handler: e.moveNow})
	}
	if e.CancelMove != nil {
		s.Register("agent.move_cancel", rpc.Method{Waits: true, Handler: e.moveCancel})
	}
	if e.ContinueChat != nil {
		s.Register("chats.continue", rpc.Method{Waits: true, Handler: e.continueChat})
	}
	if e.SwitchNow != nil {
		s.Register("agent.switch_now", rpc.Method{Waits: true, Handler: e.switchNow})
	}
	if e.DB != nil {
		s.Register("agent.unstall", rpc.Method{Waits: true, Handler: e.unstall})
	}
	if e.ForceStart != nil {
		s.Register("agent.force_start", rpc.Method{Waits: true, Handler: e.forceStart})
	}
	if e.Launch != nil {
		s.Register("session.launch_prepare", rpc.Method{Verbatim: true, Handler: e.launchPrepare})
	}
	if e.Jobs != nil {
		s.Register("session.adopt", rpc.Method{Handler: jobadopt.Handler(e.Jobs)})
	}
	registerServers(s, e)
	if e.InterruptTerminal != nil {
		s.Register("session.interrupt", rpc.Method{Session: true, Handler: e.interrupt})
	}
}

// done's ok: the call was accepted, or refused with said as its reason.
const (
	acceptedCall = true
	refusedCall  = false
)

func done(ok bool, said string, err error) (map[string]any, error) {
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, refusal(said)
	}
	return map[string]any{"accepted": true, "said": said}, nil
}

func callOf(c *rpc.Conn) Call { return Call{Person: c.Caller.Allows("member"), By: c.Caller.Actor()} }

// endsOnly are the methods that only end a session or a turn: served while the workspace is being deleted, which may be waiting on that turn.
var endsOnly = map[string]bool{"session.stop": true, "session.interrupt": true}

// run runs fn(agent) and records its result as the effect of this request_id; fn takes whatever lock it needs itself.
func (e *Env) run(c *rpc.Conn, name string, params map[string]any, fn func(call Call, agent string) (map[string]any, error)) (any, error) {
	agent, err := rpc.AgentNamed(e.Home, params)
	if err != nil {
		return nil, err
	}
	if !endsOnly[name] {
		release, err := e.useWorkspace(agent)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	result, err := fn(callOf(c), agent)
	if err != nil {
		return nil, err
	}
	if result, err = c.Effect(func(*sql.Tx) (map[string]any, error) { return result, nil }); err != nil {
		return nil, err
	}
	if e.Marker != nil {
		e.Marker(agent, "control", c.Caller.ActorInfo(), name)
	}
	return result, nil
}

func (e *Env) start(c *rpc.Conn, params map[string]any) (any, error) {
	if params["account"] != nil {
		return nil, rpc.BadParam("account is not served yet: a session starts on the account the daemon picks", "account")
	}
	var repo, base string
	for _, k := range []string{"repo", "base"} {
		v := params[k]
		if v == nil {
			continue
		}
		s, ok := v.(string)
		if !ok {
			return nil, rpc.BadParam(k+" is a string", k)
		}
		if k == "repo" {
			repo = s
		} else {
			base = s
		}
	}
	return e.run(c, "session.start", params, func(call Call, agent string) (map[string]any, error) {
		return done(e.Controls.Start(call, agent, repo, base))
	})
}

// Unstall clears a stall, the one state the daemon will not leave alone. cleared is false when the agent was not STALLED.
func (e *Env) Unstall(agent string) (cleared bool, said string, err error) {
	row, err := db.GetAgentState(e.DB, agent)
	if err != nil {
		return false, "", err
	}
	if row == nil || row.State != states.Stalled {
		state := "no state"
		if row != nil {
			state = row.State
		}
		return false, fmt.Sprintf("%s: not STALLED (%s)", addr.Ref(agent), state), nil
	}
	changed, err := sessionstate.RetryIf(e.DB, row, "cleared by a human", nil)
	if err != nil {
		return false, "", err
	}
	if !changed {
		current, err := db.GetAgentState(e.DB, agent)
		if err != nil {
			return false, "", err
		}
		state := "no state"
		if current != nil {
			state = current.State
		}
		return false, fmt.Sprintf("%s: not STALLED (%s)", addr.Ref(agent), state), nil
	}
	if e.RefreshView != nil { // the retry shows now, not at the next tick's view
		e.RefreshView(agent)
	}
	return true, addr.Ref(agent) + ": STALLED -> QUEUED", nil
}

func (e *Env) restart(c *rpc.Conn, params map[string]any) (any, error) {
	fresh, err := rpc.OptBool(params, "fresh")
	if err != nil {
		return nil, err
	}
	force, err := rpc.OptBool(params, "force")
	if err != nil {
		return nil, err
	}
	return e.run(c, "session.restart", params, func(call Call, agent string) (map[string]any, error) {
		var excluded map[int64]bool
		var returnTurns bool
		if call.Person && e.ReturnStoppedTurns != nil {
			ids, err := db.StoppedTurnTasks(e.DB, agent)
			if err != nil {
				return nil, err
			}
			returnTurns = len(ids) > 0
		}
		if returnTurns && e.RestartExcludedTasks != nil {
			excluded, err = e.RestartExcludedTasks(call.By)
			if err != nil {
				return nil, err
			}
		}
		ok, said, err := e.Controls.Restart(call, agent, fresh, force)
		if err != nil || !ok || !returnTurns {
			return done(ok, said, err)
		}
		if err := e.ReturnStoppedTurns(agent, call.By, excluded); err != nil {
			return done(ok, said+"; Restart succeeded, but the stopped work could not be returned: "+err.Error(), nil)
		}
		return done(ok, said, nil)
	})
}

// move is agent.move. A forced move ends a session, which is the founder's call (a person's, from a terminal or the screen): an
// agent's call of it is kept as a proposal for the owner (x-asks), judged first by askMove.
func (e *Env) move(c *rpc.Conn, params map[string]any) (any, error) {
	account, _ := params["account"].(string)
	if account == "" {
		return nil, rpc.BadParam("account is the account to move the agent to", "account")
	}
	model, err := moveModel(params, account)
	if err != nil {
		return nil, err
	}
	return e.run(c, "agent.move", params, func(call Call, agent string) (map[string]any, error) {
		return done(e.Move(call, agent, account, model))
	})
}

// continueChat is chats.continue.
func (e *Env) continueChat(c *rpc.Conn, params map[string]any) (any, error) {
	chat, _ := params["chat"].(string)
	if chat == "" {
		return nil, rpc.BadParam("chat is the id of a chat from hl chats list", "chat")
	}
	machine, _ := params["machine"].(string)
	if err := e.chatsRefused(c, machine); err != nil { // the note is made from the chat, so taking it over is reading it
		return nil, err
	}
	return e.run(c, "chats.continue", params, func(call Call, agent string) (map[string]any, error) {
		began := e.beginAction(actions.KindContinueChat, agent, "note")
		defer e.endAction(began, actions.Failed, "Taking over the chat stopped before it ended.") // a panic leaves it no longer running
		ok, said, err := e.ContinueChat(call, agent, chat, machine)
		switch {
		case err != nil:
			e.endAction(began, actions.Failed, "Taking over the chat failed: "+err.Error())
		case !ok:
			e.endAction(began, actions.Failed, said)
		default:
			e.endAction(began, actions.Done, said)
		}
		return done(ok, said, err)
	})
}

// compact is session.compact.
func (e *Env) compact(c *rpc.Conn, params map[string]any) (any, error) {
	return e.run(c, "session.compact", params, func(call Call, agent string) (map[string]any, error) {
		return done(e.Controls.Compact(call, agent))
	})
}

// switchNow is agent.switch_now. It ends a session, so it is the founder's (x-role).
func (e *Env) switchNow(c *rpc.Conn, params map[string]any) (any, error) {
	account, _ := params["account"].(string)
	return e.run(c, "agent.switch_now", params, func(call Call, agent string) (map[string]any, error) {
		return done(e.SwitchNow(call, agent, account))
	})
}

// forceStart is agent.force_start: refused with the action's own words unless the load is what holds the agent.
// The call answers once the start it let past has begun (a launch or a wake), or failed; past the limit the pass is taken back and the
// call is refused, so no start comes later that the caller did not hear of.
func (e *Env) forceStart(c *rpc.Conn, params map[string]any) (any, error) {
	return e.run(c, "agent.force_start", params, func(_ Call, agent string) (map[string]any, error) {
		before, err := e.lastEventID()
		if err != nil {
			return nil, err
		}
		ok, said, err := e.ForceStart(agent)
		if err != nil || !ok {
			return done(ok, said, err)
		}
		started, why, err := e.startOutcome(c, agent, before, nil)
		switch {
		case err != nil:
			return nil, err
		case started:
			return done(acceptedCall, strings.Replace(said, "Starting "+addr.Ref(agent)+" now", addr.Ref(agent)+" has started", 1), nil)
		}
		if e.Unpass != nil {
			e.Unpass(agent)
		}
		if why == "" {
			return done(refusedCall, addr.Ref(agent)+" did not start in time, so what let it past is taken back and nothing was started", nil)
		}
		return done(refusedCall, addr.Ref(agent)+": not started - "+why, nil)
	})
}

func (e *Env) lastEventID() (id int64, err error) {
	err = e.DB.QueryRow("SELECT COALESCE(MAX(id), 0) FROM events").Scan(&id)
	return id, err
}

// startOutcome waits, up to e.Wait, for the agent's start after the event before: begun (a launching or wake event), or not, with why
// (a wake_failed or wake_dropped event, or what failed says, when not nil). Neither in time, or the caller hung up, is (false, "").
func (e *Env) startOutcome(c *rpc.Conn, agent string, before int64, failed func() string) (started bool, why string, err error) {
	_, err = outcome.Wait(e.Wait, c.Done(), func() (bool, error) {
		noted := ""
		if failed != nil {
			noted = failed() // read before the events, so a launch the tick writes before its note wins
		}
		var kind string
		err := e.DB.QueryRow("SELECT kind, COALESCE(json_extract(payload, '$.why'), '') FROM events WHERE agent = ? AND id > ? AND "+
			"kind IN ('launching', 'wake', 'wake_failed', 'wake_dropped') ORDER BY id LIMIT 1", agent, before).Scan(&kind, &why)
		switch {
		case err == nil:
			started = kind == "launching" || kind == "wake"
			return true, nil
		case err != sql.ErrNoRows:
			return false, err
		}
		why = noted
		return why != "", nil
	})
	return started, why, err
}

// verb is a session method that takes only the agent and answers with act's words.
// stop: close and exit both end the session by closing the CLI's stdin (the CLI exits when its input ends, so nothing is typed);
// kill ends the process group at once, and is for a member or above.
func (e *Env) stop(c *rpc.Conn, params map[string]any) (any, error) {
	mode, _ := params["mode"].(string)
	fresh, err := rpc.OptBool(params, "fresh")
	if err != nil {
		return nil, err
	}
	if mode != "exit" && mode != "close" && mode != "kill" {
		return nil, rpc.BadParam("mode is exit, close or kill", "mode")
	}
	if fresh && mode != "close" {
		return nil, rpc.BadParam("fresh is for close only", "fresh")
	}
	if mode == "kill" {
		if !c.Caller.Allows("member") {
			return nil, rpc.Refused(fmt.Sprintf("session.stop kill is for a member or above; this caller is %s", c.Caller.Role), "role", "")
		}
		return e.run(c, "session.stop", params, func(_ Call, agent string) (map[string]any, error) {
			return nil, rpc.Refused(addr.Ref(agent)+" has no structured session to kill", "state", "")
		})
	}
	return e.run(c, "session.stop", params, func(call Call, agent string) (map[string]any, error) {
		return done(e.Controls.Close(call, agent, fresh))
	})
}

// TurnEnder is the turns tracker's side of an interrupt: a mark of the turn before the Esc, and closing that turn.
type TurnEnder interface {
	TurnMark(agent string) turns.Mark
	InterruptTurn(agent string, mark turns.Mark)
}

// interrupt stops the running turn by Esc on the agent's pane.
func (e *Env) interrupt(c *rpc.Conn, params map[string]any) (any, error) {
	return e.run(c, "session.interrupt", params, func(_ Call, agent string) (map[string]any, error) {
		if err := e.InterruptTerminal(c, agent); err != nil {
			return nil, err
		}
		return done(acceptedCall, addr.Ref(agent)+": interrupted", nil)
	})
}
