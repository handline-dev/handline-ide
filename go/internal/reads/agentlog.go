package reads

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/heal"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
)

const (
	logLines = 40  // the lines agent.log answers with no span
	logCap   = 500 // and with one
	logBatch = 200
	// logScan is the most events one answer reads: lines that repeat are one line, so a line limit alone could read them all.
	logScan = 10000
	// logLate is how far behind an event with a lower id an event's time may be: a late hook keeps its own time.
	logLate = 3600
)

// logEvent is one event as a line of agent.log reads it: a builder reads only the payload fields it names, through word, num and
// flag, as a payload also holds prompts, commands and comment texts.
type logEvent struct {
	payload map[string]any
	work    func(request int64) string
	account func(name string) string
}

// word is the payload's field as one line, cut short: its first paragraph, without the terminal screen a failed start quotes (a
// screen can show a login code).
func (v logEvent) word(field string) string {
	s, _ := v.payload[field].(string)
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n\n")
	s, _, _ = strings.Cut(s, "(screen:")
	return textsafe.Clip(strings.TrimRight(strings.Join(strings.Fields(oneline(s)), " "), " ;:,-"), 200)
}

func (v logEvent) num(field string) int64 { return num(v.payload[field]) }

func (v logEvent) flag(field string) bool { return v.payload[field] == true }

// message is the work the event's request_id names.
func (v logEvent) message() string { return v.work(v.num("request_id")) }

func (v logEvent) task() string { return fmt.Sprintf("T%d", v.num("task_id")) }

// because is head with the payload's field after a colon, head alone when the field is empty.
func (v logEvent) because(head, field string) string {
	if why := v.word(field); why != "" {
		return head + ": " + why
	}
	return head
}

// around is head with the payload's field in brackets, head alone when the field is empty.
func (v logEvent) around(head, field string) string {
	if w := v.word(field); w != "" {
		return head + " (" + w + ")"
	}
	return head
}

// logKinds are the events agent.log shows, each as its line, "" for one that says nothing. A kind not here is not read.
var logKinds = map[string]func(logEvent) string{
	"SessionStart": func(v logEvent) string {
		line := v.around("session started", "source")
		if m := v.word("model"); m != "" {
			line += " on " + m
		}
		return line
	},
	"SessionEnd":  func(v logEvent) string { return v.around("session ended", "reason") },
	"PostCompact": func(v logEvent) string { return v.around("compacted its context", "trigger") },
	"close": func(v logEvent) string {
		if pct := v.num("ctx_pct"); pct != 0 {
			return fmt.Sprintf("the daemon closed its session at %d%% context", pct)
		}
		return "the daemon closed its session"
	},
	"fresh_close": func(logEvent) string { return "closed to start a new session" },
	"park":        func(v logEvent) string { return v.around("parked", "kind") },
	"handoff": func(v logEvent) string {
		if v.flag("degraded") {
			return v.because("handed off without a note", "why")
		}
		return "handed off to a new session"
	},
	"handoff_asked": func(v logEvent) string { return v.around("asked for a handoff note", "kind") },
	"restart_owed":  func(v logEvent) string { return v.around("a restart is owed", "cause") },
	"moved_account": func(v logEvent) string {
		return v.because("moved to account "+v.account(v.word("to")), "reason")
	},
	db.MoveFailedKind: func(v logEvent) string {
		return v.because("the move to account "+v.account(v.word("to"))+" failed", "reason")
	},
	team.ToolMovedKind: func(v logEvent) string { return "moved to " + team.ToolTitle(v.word("to")) },

	"landed": func(v logEvent) string { return "delivered " + v.message() + ": typed in" },
	"retyped": func(v logEvent) string {
		line := v.message() + " was typed in and never reached its session"
		if v.flag("gone") {
			line += ", which ended"
		}
		return line + ": typing it again"
	},
	"nudged": func(v logEvent) string {
		return fmt.Sprintf("reminded of %s after %dm idle", v.message(), v.num("idle_s")/60)
	},
	"task_start":         func(v logEvent) string { return "started " + v.task() },
	"task_resume_notice": func(v logEvent) string { return "told to carry on with " + v.task() },
	"delivery_missed": func(v logEvent) string {
		return v.because(v.task()+" not typed in yet", "why")
	},
	"delivery_unknown": func(logEvent) string { return "a message was written to its session and never seen there" },
	"task_deliver_refused": func(v logEvent) string {
		return v.because(v.task()+" not delivered", "why")
	},

	"wake_dropped":   func(v logEvent) string { return v.because("not started", "why") },
	"hold_dropped":   func(v logEvent) string { return v.because("a start was dropped", "why") },
	"launch_refused": func(v logEvent) string { return v.because("launch refused", "why") },
	db.NoWorktree:    func(v logEvent) string { return v.because("no worktree to start in", "why") },
	"PermissionRequest": func(v logEvent) string {
		return v.because("asked for permission", "tool_name")
	},
	"PermissionDenied": func(v logEvent) string { return v.because("permission denied", "tool_name") },

	"wake_failed": func(v logEvent) string { return v.because("start failed", "why") },
	"StopFailure": func(v logEvent) string { return v.because("turn failed", "error") },
	// A stop is written on every failed try; only the one that asks for a person is news beside the failure's own line.
	"stop": func(v logEvent) string {
		if !v.flag("needed") {
			return ""
		}
		head := "stuck, needs a person"
		if title := verdict.ParseStuckKind(v.word("kind")).Title(); title != "" {
			head += ": " + title
		}
		return v.because(head, "why")
	},
	"close_failed": func(v logEvent) string { return v.because("its session did not close", "why") },
	"terminal_gone": func(v logEvent) string {
		return v.because("its terminal is gone", "why")
	},
	"session_gone": func(logEvent) string { return "its session process is gone" },
	"needs_you":    func(v logEvent) string { return v.because("needs a person", "reason") },
	"account_mismatch": func(v logEvent) string {
		return "running on account " + v.account(v.word("running")) + ", recorded on " + v.account(v.word("recorded"))
	},
	"background_abandoned": func(v logEvent) string { return v.because("gave up on its background work", "why") },
	"task_timeout_exceeded": func(v logEvent) string {
		return v.task() + " passed its time limit"
	},
	"heal_step": func(v logEvent) string {
		head := "the daemon tried to fix it"
		if step := heal.StepName(v.num("step")); step != "" {
			head += " (" + step + ")"
		}
		if v.flag("ok") {
			return head + ": worked"
		}
		return head + ": did not work"
	},
	states.CompactAskedKind: func(logEvent) string { return "asked to compact" },
}

// logLine is one line of agent.log: text said times times in a row from first to at, id its newest event.
type logLine struct {
	at, first, id int64
	times         int
	text          string
}

func (e *Env) agentLog(c *rpc.Conn, params map[string]any) (any, error) {
	name, err := e.named(params)
	if err != nil {
		return nil, err
	}
	since, err := optInt(params, "since")
	if err != nil || since != nil && *since < 1 {
		return nil, rpc.BadParam("since is a number of seconds, 1 or more", "since")
	}
	ids, err := Idents(e.DB)
	if err != nil {
		return nil, err
	}
	limit, from := logLines, int64(0)
	if since != nil {
		limit, from = logCap, time.Now().Unix()-*since
	}
	lines, more, err := e.logOf(seatShown(ids, name, viewer(c)), from, limit)
	if err != nil {
		return nil, err
	}
	if len(lines) > limit {
		lines, more = lines[len(lines)-limit:], true
	}
	out := make([]map[string]any, len(lines))
	for i, l := range lines {
		out[i] = map[string]any{"at": ts(l.at), "text": l.text}
		if l.times > 1 {
			out[i]["times"], out[i]["first"] = l.times, ts(l.first)
		}
	}
	return map[string]any{"lines": out, "more": more}, nil
}

// logOf is agent's lines since from, oldest first: more than limit of them when older ones were left, cut when it stopped reading
// at logScan events. Events are read newest id first, then put in order of their time.
func (e *Env) logOf(agent string, from int64, limit int) (lines []logLine, cut bool, err error) {
	kinds := slices.Sorted(maps.Keys(logKinds))
	// +kind keeps the read on the agent's index, newest first, so it stops as soon as it has enough.
	read := "SELECT id, ts, kind, payload FROM events WHERE agent = ? AND id < ? AND +kind IN (" + sqltext.Marks(len(kinds)) +
		") ORDER BY id DESC LIMIT ?"
	var found []logLine
	changes, last, before := 0, "", int64(math.MaxInt64)
	for scanned := 0; changes <= limit+logLines; scanned += logBatch {
		if cut = scanned >= logScan; cut {
			break
		}
		args := []any{agent, before}
		for _, k := range kinds {
			args = append(args, k)
		}
		rows, err := query(e.DB, read, append(args, logBatch)...)
		if err != nil {
			return nil, false, err
		}
		work, err := e.workNames(rows)
		if err != nil {
			return nil, false, err
		}
		account := func(name string) string { return team.AccountLabel(e.DB, name) }
		for _, r := range rows {
			before = r.i("id")
			if r.i("ts") < from {
				continue
			}
			text := logKinds[r.str("kind")](logEvent{payload: decodeObject(r.str("payload")), work: work, account: account})
			if text == "" {
				continue
			}
			if text != last {
				changes, last = changes+1, text
			}
			found = append(found, logLine{at: r.i("ts"), first: r.i("ts"), id: r.i("id"), times: 1, text: text})
		}
		if len(rows) < logBatch || rows[len(rows)-1].i("ts") < from-logLate {
			break
		}
	}
	slices.SortFunc(found, func(a, b logLine) int { return cmp.Or(cmp.Compare(a.at, b.at), cmp.Compare(a.id, b.id)) })
	var out []logLine
	for _, l := range found {
		if n := len(out); n > 0 && out[n-1].text == l.text {
			out[n-1].at, out[n-1].times = l.at, out[n-1].times+1
			continue
		}
		out = append(out, l)
	}
	return out, cut, nil
}

// workNames names the requests the events of rows carry: a task's request as its task, any other as its message.
func (e *Env) workNames(rows []row) (func(int64) string, error) {
	var args []any
	for _, r := range rows {
		if id := num(decodeObject(r.str("payload"))["request_id"]); id != 0 {
			args = append(args, id)
		}
	}
	names := map[int64]string{}
	if len(args) > 0 {
		found, err := query(e.DB, "SELECT r.id, r.ref, r.kind, t.task_id FROM requests r LEFT JOIN task_requests t ON t.request_id = r.id "+
			"WHERE r.id IN ("+sqltext.Marks(len(args))+")", args...)
		if err != nil {
			return nil, err
		}
		var refs []string
		for _, r := range found {
			refs = append(refs, r.str("ref"))
		}
		messages := db.MsgNamesOf(e.DB, refs)
		for _, r := range found {
			names[r.i("id")] = messages[strings.ToLower(r.str("ref"))]
			if r.str("kind") == "task" && r.set("task_id") {
				names[r.i("id")] = fmt.Sprintf("T%d", r.i("task_id"))
			}
		}
	}
	return func(id int64) string { return cmp.Or(names[id], "a message") }, nil
}
