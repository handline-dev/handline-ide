package hooks

import (
	"database/sql"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/fresheyes"
	"github.com/handline/handline/go/protocol/rpc"
)

// Recorder serves hook.record and the spool over one database and home.
type Recorder struct {
	DB   *sql.DB
	Home string
	Log  func(format string, args ...any)
	// Turns, when set, is told each recorded event (the -turns-from-hooks switch).
	Turns *turns.Tracker
	// Nudge is asked before a Stop is applied: the text that keeps the turn going, "" for none.
	Nudge func(agent string, raw map[string]any) string
	// Background is told each PostToolUse once it is applied.
	Background func(agent string, raw map[string]any)
	// Subagent is asked before an Agent call of agent's session: why it may not start, or "" once its start is recorded.
	Subagent func(agent, session string, call SubagentCall) (string, error)
	// FreshEyes is told the start of a fresh-eyes subagent's Agent call (its tool_use_id and the content hash of each picture its prompt
	// names) once the call may start; the answer of one that was started is kept from its PostToolUse.
	FreshEyes func(agent, session, toolUseID string, pictures []string) error
	// FailedTurns reads the turns a CLI ends on an error without a hook; nil reads none. On a runner the account it is asked about is
	// "": the transcript's path names it.
	FailedTurns TurnReader
	turnRead    read
	hosted      hosted
	heardMu     sync.Mutex
	ingestMu    sync.Mutex
	heardSpool  map[string]time.Time
	// TurnEnded is told each Stop, StopFailure and SessionEnd once it is applied.
	TurnEnded func(agent string, end db.TurnEnd)
	// Elsewhere is whether agent's session runs on a runner, whose own tracker watches it and tells this daemon its turn (node.turn):
	// Turns is not told its hooks. nil is none.
	Elsewhere func(agent string) (bool, error)
	// BeforeForward observes a new hook before it is forwarded or spooled on a runner.
	BeforeForward func(kind string, data map[string]any)
	// Forward, on a runner, takes each event in place of the board (DB): it sends it to the master and answers the master's nudge.
	// ErrUnreached is a master that cannot be reached now: the event goes to the spool and is sent again when it can be.
	Forward func(agent, kind string, data map[string]any, requestID string, at int64) (nudge string, err error)
}

// hearLocked hears a request once while the caller holds heardMu.
func (h *Recorder) hearLocked(agent, kind string, data map[string]any, requestID string, at int64) {
	key := agent + "\x00" + requestID
	if h.heardSpool == nil {
		h.heardSpool = make(map[string]time.Time)
	}
	if _, ok := h.heardSpool[key]; ok {
		return
	}
	if !spoolWaiting(h.Home) {
		for id, heard := range h.heardSpool {
			if time.Since(heard) >= time.Minute {
				delete(h.heardSpool, id)
			}
		}
	}
	h.heardSpool[key] = time.Now()
	if h.Turns != nil {
		h.Turns.Hook(agent, kind, data, at)
	}
	launch, _ := data["handline_launch"].(string)
	h.hosted.note(agent, kind, data, at, h.Turns == nil || h.Turns.Current(agent, launch))
}

// ErrUnreached is Forward's error while the master cannot be reached.
var ErrUnreached = errors.New("the main computer cannot be reached now")

// SpoolEvery is how often the spool is looked at while the daemon runs.
const SpoolEvery = 2 * time.Second

// Register adds hook.record and subagent.start to the server's table.
func (h *Recorder) Register(s *rpc.Server) {
	s.Register("hook.record", rpc.Method{Handler: h.record, OwnEvent: true})
	s.Register("subagent.start", rpc.Method{Handler: h.subagentStart, OwnEvent: true})
}

// SubagentCall is what the Agent call said of the subagent it starts, and whether its type has a definition file where the session runs.
type SubagentCall struct {
	Description, Type   string
	Background, Defined bool
}

// subagentStart is the PreToolUse guard's question before an Agent call: {"deny": why} when the usage policy holds it, else the start is
// recorded (usage.Env.StartSubagent) and {} lets it through.
func (h *Recorder) subagentStart(c *rpc.Conn, params map[string]any) (any, error) {
	agent, ok := params["agent"].(string)
	if !ok || agent == "" {
		return nil, rpc.BadRequestError("agent is a name", "agent", rpc.InvalidParams)
	}
	session, _ := params["session_id"].(string)
	var m SubagentCall
	m.Description, _ = params["description"].(string)
	m.Type, _ = params["subagent_type"].(string)
	m.Background, _ = params["run_in_background"].(bool)
	m.Defined, _ = params["defined"].(bool)
	if err := c.RequireSelf(agent); err != nil {
		return nil, err
	}
	if h.Subagent == nil {
		return map[string]any{}, nil
	}
	why, err := h.Subagent(agent, session, m)
	if err != nil {
		return nil, err
	}
	if why == "" {
		if id, _ := params["tool_use_id"].(string); id != "" && m.Type == fresheyes.Type && h.FreshEyes != nil {
			var sums []string
			list, _ := params["pictures"].([]any)
			for _, p := range list {
				if sum, _ := p.(string); sum != "" {
					sums = append(sums, sum)
				}
			}
			if err := h.FreshEyes(agent, session, id, sums); err != nil && h.Log != nil { // the call goes on: it has no record
				h.Log("%s: the fresh-eyes run was not kept: %v", agent, err)
			}
		}
		return map[string]any{}, nil
	}
	if h.Log != nil {
		h.Log("%s: subagent refused: %s", agent, why)
	}
	return map[string]any{"deny": why}, nil
}

// Record is hook.record: a runner, which serves no write itself, calls it for the hook.record its agents send.
func (h *Recorder) Record(c *rpc.Conn, params map[string]any) (any, error) {
	return h.record(c, params)
}

func (h *Recorder) record(c *rpc.Conn, params map[string]any) (any, error) {
	agent, ok := params["agent"].(string)
	if !ok || agent == "" {
		return nil, rpc.BadRequestError("agent is a name", "agent", rpc.InvalidParams)
	}
	kind, ok := params["kind"].(string)
	if !ok || kind == "" {
		return nil, rpc.BadRequestError("kind is a hook event name", "kind", rpc.InvalidParams)
	}
	data, ok := params["data"].(map[string]any)
	if !ok {
		return nil, rpc.BadRequestError("data is the hook's own object", "data", rpc.InvalidParams)
	}
	at, ok := rpc.AsInt(params["at"])
	if !ok {
		return nil, rpc.BadRequestError("at is when the hook ran, in epoch seconds", "at", rpc.InvalidParams)
	}
	if err := c.RequireSelf(agent); err != nil {
		return nil, err
	}
	if !safeName(agent) {
		return nil, rpc.BadRequestError("agent is not a name this daemon keeps files for", "agent", rpc.InvalidParams)
	}
	nudge := ""
	if kind == "Stop" && data["hook_event_name"] != "Interrupt" && h.Nudge != nil { // an interrupt cannot resume the turn
		nudge = h.Nudge(agent, data)
	}
	rid, _ := params["request_id"].(string)
	if rid == "" { // the server checks it for a write it serves; a runner's comes through its fallback
		return nil, rpc.BadRequestError("request_id is a string", "request_id", rpc.InvalidParams)
	}
	if h.Forward != nil {
		if h.BeforeForward != nil {
			h.BeforeForward(kind, data)
		}
		h.heardMu.Lock()
		if spoolWaiting(h.Home) { // after what waits there, in order
			err := AppendSpool(h.Home, agent, kind, data, rid, at)
			if err == nil {
				err = h.hearWaitingLocked()
			}
			h.heardMu.Unlock()
			return map[string]any{}, err
		}
		h.hearLocked(agent, kind, data, rid, at)
		h.heardMu.Unlock()
		var err error
		if nudge, err = h.Forward(agent, kind, data, rid, at); errors.Is(err, ErrUnreached) {
			h.heardMu.Lock()
			err := AppendSpool(h.Home, agent, kind, data, rid, at)
			h.heardMu.Unlock()
			return map[string]any{}, err
		} else if err != nil {
			return nil, err
		}
	} else if err := h.apply(agent, kind, data, rid, at); err != nil {
		return nil, err
	}
	if kind == "PostToolUse" && h.Background != nil {
		h.Background(agent, data)
	}
	if kind == "PostToolUse" && h.Forward == nil && h.DB != nil {
		h.keepFreshEyesAnswer(agent, data)
	}
	if kind == "SubagentStop" && h.Forward == nil && h.DB != nil && data["agent_type"] == fresheyes.Type {
		report, _ := data["last_assistant_message"].(string)
		session, _ := data["session_id"].(string)
		if err := fresheyes.RecordReport(h.DB, agent, session, report); err != nil && h.Log != nil {
			h.Log("%s: the fresh-eyes report was not kept: %v", agent, err)
		}
	}
	if nudge != "" {
		return map[string]any{"nudge": nudge}, nil
	}
	return map[string]any{}, nil
}

func (h *Recorder) apply(agent, kind string, data map[string]any, requestID string, at int64) error {
	if h.Forward != nil { // a spooled line; one hl spooled itself the tracker has not heard (a heard one moves nothing again)
		_, err := h.Forward(agent, kind, data, requestID, at)
		if err != nil && !errors.Is(err, ErrUnreached) { // the master refused it: sending it again changes nothing
			h.Log("  spool: the main computer refused %s's %s: %v", agent, kind, err)
			return nil
		}
		return err
	}
	_, noted := Notified(h.Home, agent)
	if kind == "StopFailure" && data["inferred_turn"] == true && h.Turns != nil {
		data["turn_proof_mark"] = h.Turns.TurnMark(agent)
		session, _ := data["session_id"].(string)
		turnID, _ := data["turn_id"].(string)
		proved, err := db.MatchingFailedTurnPrompt(h.DB, agent, session, turnID, at)
		if err != nil {
			return err
		}
		data["turn_proven"] = proved
	}
	if err := Apply(h.DB, h.Home, agent, kind, data, requestID, at); err != nil {
		return err
	}
	if h.Turns != nil && h.here(agent) {
		h.Turns.Hook(agent, kind, data, at)
		// A Notification raises the needs-you card and the call run after a person answered takes it away, neither moving the turn.
		if _, still := Notified(h.Home, agent); still != noted {
			h.Turns.Refresh(agent)
		}
	}
	if h.TurnEnded != nil && (kind == "Stop" || kind == "StopFailure" || kind == "SessionEnd") {
		end := db.TurnEnd{Kind: kind, At: at}
		end.Launch, _ = data["handline_launch"].(string)
		end.Session, _ = data["session_id"].(string)
		end.TurnID, _ = data["turn_id"].(string)
		end.HookUS, _ = rpc.AsInt(data["hook_us"])
		end.Inferred, _ = data["inferred_turn"].(bool)
		h.TurnEnded(agent, end)
	}
	return nil
}

// here is whether agent's turn is tracked by this daemon: not when its session runs on a runner, nor when that is not known.
func (h *Recorder) here(agent string) bool {
	if h.Elsewhere == nil {
		return true
	}
	elsewhere, err := h.Elsewhere(agent)
	if err != nil && h.Log != nil {
		h.Log("  hook: where %s runs is not known: %v", agent, err)
	}
	return err == nil && !elsewhere
}

// keepFreshEyesAnswer keeps the text a fresh-eyes subagent's Agent call answered, by its tool_use_id, on the run its start recorded; any
// other tool call moves nothing. Only the text of the answer is kept, by allowlist: never the rest of the tool's response.
func (h *Recorder) keepFreshEyesAnswer(agent string, raw map[string]any) {
	if tool, _ := raw["tool_name"].(string); tool != "Agent" && tool != "Task" {
		return
	}
	id, _ := raw["tool_use_id"].(string)
	if id == "" {
		return
	}
	// A background call's PostToolUse says only that it launched, and a failed one says why: neither is an answer.
	if in, _ := raw["tool_input"].(map[string]any); in["run_in_background"] == true {
		return
	}
	if resp, _ := raw["tool_response"].(map[string]any); resp["is_error"] == true {
		return
	}
	if err := fresheyes.RecordAnswer(h.DB, agent, id, answerText(raw["tool_response"])); err != nil && h.Log != nil {
		h.Log("%s: the fresh-eyes answer was not kept: %v", agent, err)
	}
}

// answerText is the text of a subagent's answer as its tool_response carries it: a string, or an object whose content is text blocks
// (or a string), or whose result or text is a string.
func answerText(resp any) string {
	switch t := resp.(type) {
	case string:
		return t
	case []any:
		var parts []string
		for _, b := range t {
			if s := answerText(b); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, "\n")
	case map[string]any:
		if typ, _ := t["type"].(string); typ != "" && typ != "text" {
			return ""
		}
		for _, k := range []string{"content", "result", "text"} {
			if s := answerText(t[k]); s != "" {
				return s
			}
		}
	}
	return ""
}
