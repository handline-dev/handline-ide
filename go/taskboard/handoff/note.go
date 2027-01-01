package handoff

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
)

// The agent's own part of its handoff: a note file it is asked to write while its prompt cache is warm, carried into a fresh session.
// It is asked once per stretch, just before a close or a move, or at 90% of an idle session's cache life (none for a five-minute
// cache). The ask is never waited on past AskWaitS. One cursor remembers the ask (the newest event id and the time); the next UserPromptSubmit answers it, and a second
// one, a SessionStart or a record carrying the note ends the stretch. Each ask has its own file.
const (
	// AskAt is the share of its cache's life an open idle session is asked at, and AskMarginS how close to the end the ask is still
	// worth making (the turn has to reach its first request before the cache is gone).
	AskAt      = 0.9
	AskMarginS = 60
	// AskWaitS is how long a typed ask may go without its turn starting before the close goes on.
	AskWaitS = 300
	// NoteMax is what the record carries of the note; the ask names it so the agent keeps to it.
	NoteMax = 3000

	// PromptCacheS is the life of the prompt cache, and ResumeWarmS how long after its last activity a resume still finds it warm.
	PromptCacheS = 3600
	ResumeWarmS  = PromptCacheS - 300
)

// NoteItems is what a handoff note holds, in order: the agent's own ask (askTemplate) and the note Handline writes from a transcript
// when the agent cannot be asked both list exactly these, so the two never drift.
var NoteItems = []string{
	"the owner's words typed to you in the terminal this session that are on no task or message: verbatim, each with its time",
	"the exact state of the work in hand: the files you changed and what is half done in them, what is not committed, and the branch",
	"what you were deciding and why",
	"the next step, only when it follows from the most recent request; otherwise write 'next: none'. Do not invent work",
	"promises or doubts not yet on any task",
	"who you wait on, as T<n>/#<n> numbers only",
	"what slowed you down: one line each, starting with '" + SlowedPrefix + "', naming the command, tool, rule or T number and " +
		"what it cost (retries, a wait, a refusal), or '" + SlowedPrefix + " none' if nothing did",
}

// NumberedItems is items as one line: "(1) ...; (2) ...".
func NumberedItems(items []string) string {
	parts := make([]string, len(items))
	for i, item := range items {
		parts[i] = "(" + strconv.Itoa(i+1) + ") " + item
	}
	return strings.Join(parts, "; ")
}

// askTemplate is the ask: {path} is the note's file and {max} its limit in characters.
var askTemplate = "Write your handoff to {path} now, while your prompt cache is warm, with one Write " +
	"(replace what is there), then stop and run nothing else. The next session of you, if " +
	"it starts fresh, reads it first: copy yourself into it. At most {max} characters, about " +
	"30 lines, only what `hl` and your memory cannot tell it: " + NumberedItems(NoteItems) + ". " +
	"Do not restate what a task or message holds; cite its T or # number instead. " +
	"A lasting lesson goes to `hl lesson add`, not here. " +
	"If there is nothing, write the single word: nothing."

// AskText is the ask typed for a note at path.
func AskText(path string) string {
	return strings.NewReplacer("{path}", path, "{max}", strconv.Itoa(NoteMax)).Replace(askTemplate)
}

// Telling is what the ask needs of the delivery layer (*supervisor.Env).
type Telling interface {
	HasBackgroundWork(q db.Q, agent string) (bool, error)
	// TypeNotice types one line at the agent's open session if it may be typed at now.
	TypeNotice(q db.Q, agent, text string) (bool, error)
}

// NoteEnv is what the note asks and reads; it sits on the record's Env.
type NoteEnv struct {
	Telling
	Log func(format string, a ...any)
}

func (e *Env) log(format string, a ...any) {
	if e.Note.Log != nil {
		e.Note.Log(format, a...)
	}
}

// NotePath is the one file an agent writes for its handoff note.
func (e *Env) NotePath(agent string) string {
	ask, _ := db.Cursor(e.DB, noteKey(agent))
	return paths.HandoffNoteFile(e.Home, agent, ask)
}

func noteKey(agent string) string     { return "handoff_ask:" + agent }
func noteKindKey(agent string) string { return "handoff_ask_kind:" + agent }

func (e *Env) promptsSince(agent string, eventID int64) (n int, err error) {
	err = e.DB.QueryRow("SELECT COUNT(*) FROM events WHERE agent = ? AND kind = 'UserPromptSubmit' AND id > ?", agent, eventID).Scan(&n)
	return n, err
}

// Asked is (when, prompts typed since) for this stretch's ask; ok is false when there is none: never asked, someone else typed
// after the ask's own turn, or a new session began.
func (e *Env) Asked(agent string) (when int64, prompts int, ok bool, err error) {
	_, when, prompts, ok, err = e.asked(agent)
	return
}

func (e *Env) asked(agent string) (eventID, when int64, prompts int, ok bool, err error) {
	eventID, when, err = db.CursorWithTime(e.DB, noteKey(agent))
	if err != nil || eventID == 0 {
		return eventID, 0, 0, false, err
	}
	var one int
	switch err := e.DB.QueryRow("SELECT 1 FROM events WHERE agent = ? AND kind = 'SessionStart' AND id > ? "+
		"AND COALESCE(json_extract(payload, '$.source'), '') != 'compact' LIMIT 1", agent, eventID).Scan(&one); {
	case err == nil:
		return eventID, 0, 0, false, nil
	case !isNoRows(err):
		return eventID, 0, 0, false, err
	}
	n, err := e.promptsSince(agent, eventID)
	if err != nil || n > 1 {
		return eventID, 0, 0, false, err
	}
	return eventID, when, n, true, nil
}

// AnsweredTurn is whether the turn answering a close-time ask has come and gone. Idle is the caller's to know. An ask made because
// the cache was about to expire is not a reason to close: the session stays open.
func (e *Env) AnsweredTurn(agent string) (bool, error) {
	_, prompts, ok, err := e.Asked(agent)
	if err != nil || !ok || prompts != 1 {
		return false, err
	}
	kind, _, err := db.Meta(e.DB, noteKindKey(agent))
	return kind != "cache", err
}

// NoteText is what the agent wrote for this stretch, cleaned and cut to NoteMax, "" for none.
func (e *Env) NoteText(agent string) (string, error) {
	ask, _, _, valid, err := e.asked(agent)
	if err != nil {
		return "", err
	}
	if !valid {
		return "", nil
	}
	return e.noteTextAt(agent, ask)
}

// noteTextAt reads the note under the ask captured before the file is read, even if a later ask is made concurrently.
func (e *Env) noteTextAt(agent string, eventID int64) (string, error) {
	if eventID == 0 {
		return "", nil
	}
	var one int
	err := e.DB.QueryRow("SELECT 1 FROM events WHERE agent = ? AND kind = 'SessionStart' AND id > ? AND COALESCE(json_extract(payload, '$.source'), '') != 'compact' LIMIT 1", agent, eventID).Scan(&one)
	if err == nil {
		return "", nil
	}
	if !isNoRows(err) {
		return "", err
	}
	prompts, err := e.promptsSince(agent, eventID)
	if err != nil || prompts > 1 {
		return "", err
	}
	return e.readNote(agent, eventID)
}

func (e *Env) readNote(agent string, ask int64) (string, error) {
	var raw []byte
	var err error
	if e.ReadNote != nil {
		raw, err = e.ReadNote(agent, ask)
	}
	if e.ReadNote == nil || err != nil {
		raw, err = os.ReadFile(paths.HandoffNoteFile(e.Home, agent, ask))
	}
	if err != nil {
		return "", nil
	}
	body := textsafe.Strip(textsafe.Text(strings.ToValidUTF8(string(raw), "�")))
	if body == "" {
		return "", nil
	}
	if r := []rune(body); len(r) > NoteMax {
		return strings.TrimRightFunc(string(r[:NoteMax]), textsafe.IsSpace) + fmt.Sprintf("\n(cut at %d characters)", NoteMax), nil
	}
	return body, nil
}

// ClearNote: the note is in the record; drop it and the ask.
func (e *Env) ClearNote(agent string) error {
	if err := paths.RemoveHandoffNotes(e.Home, agent); err != nil {
		return err
	}
	if err := db.ClearCursor(e.DB, noteKey(agent)); err != nil {
		return err
	}
	return db.SetMeta(e.DB, noteKindKey(agent), "")
}

// CacheClock is the prompt-cache clock of this agent's session (session, if it is a closed one's id), read from its transcript; nil
// when there is no transcript to read.
func (e *Env) CacheClock(agent, session string) (*Clock, error) {
	account, err := e.accountOf(agent)
	if err != nil {
		return nil, err
	}
	_, path, err := e.PreviousSession(agent, account, session)
	if err != nil {
		return nil, err
	}
	return ReadClock(path), nil
}

// CacheLeft is the seconds until this agent's cache lapses, negative once it has; ok is false with nothing to go by: the real TTL
// off its last response when the transcript says, else an hour from its last activity.
func (e *Env) CacheLeft(agent string, now float64) (left float64, ok bool, err error) {
	clock, err := e.CacheClock(agent, "")
	if err != nil {
		return 0, false, err
	}
	if clock != nil && clock.TTL != 0 {
		left, ok = clock.Left(now)
		return left, ok, nil
	}
	last, has, err := db.LastActivity(e.DB, agent)
	if err != nil || !has {
		return 0, false, err
	}
	return float64(last) + PromptCacheS - now, true, nil
}

// eligible is whether a close or move of this kind may ask now: nothing runs behind its prompt, and a turn
// would still be cheap: its cache has a life over five minutes and it is not nearly over. An early move asks with background work
// running: that work does not end with the turn, and the move starts the agent fresh anyway.
func (e *Env) eligible(agent, kind string, now int64) (bool, error) {
	if idle, err := e.skipIdle(agent); err != nil || idle {
		return false, err
	}
	if kind != states.EarlyUsageTrigger {
		if busy, err := e.Note.HasBackgroundWork(e.DB, agent); err != nil || busy {
			return false, err
		}
	}
	clock, err := e.CacheClock(agent, "")
	if err != nil {
		return false, err
	}
	if clock != nil && clock.TTL != 0 {
		return clock.TTL >= LongTTLS && float64(now)-clock.At < float64(clock.TTL-Margin(clock.TTL)), nil
	}
	last, has, err := db.LastActivity(e.DB, agent)
	return has && now-last < ResumeWarmS, err
}

// Ask records a unique event and types the corresponding note path.
func (e *Env) Ask(agent, kind string) (bool, error) {
	ask, err := e.newAsk(agent, kind)
	if err != nil {
		return false, err
	}
	path := paths.HandoffNoteFile(e.Home, agent, ask)
	typed, err := e.Note.TypeNotice(e.DB, agent, AskText(path))
	if err != nil {
		if clearErr := e.clearFailedAsk(agent, ask); clearErr != nil {
			return false, clearErr
		}
		return false, err
	}
	if typed {
		note := ""
		if kind == "cache" {
			note = " before its cache expires"
		}
		e.log("  %s: asked to write its handoff note%s", agent, note)
		return true, nil
	}
	// nothing was typed: no ask was made
	return false, e.clearFailedAsk(agent, ask)
}

// StartsFresh is whether a cold wake of a session holding used tokens of context starts fresh with the handoff instead of resuming it. An
// unread size is not too big: a resume of a transcript that is not there fails, and the fresh start after it has the handoff. The wake and the
// ask at the cache's edge both decide by this, so a note is asked for only where a fresh start will read it.
func StartsFresh(used int64, ok bool) bool { return ok && used >= states.ResumeMaxContext }

// AtCacheEdge: an open, idle session whose hour-long cache is nearly spent (the last tenth of its life, which a working session never
// reaches) is asked for its note, once per stretch, but only if its next cold wake starts fresh (StartsFresh): below that it resumes and
// never reads a note. A session that cannot be typed to now is asked on a later tick; closed, busy and walled ones are not asked.
// transcriptPath is the one the agent's status snapshot names.
func (e *Env) AtCacheEdge(agent string, now int64, transcriptPath string) (bool, error) {
	row, err := db.GetAgentState(e.DB, agent)
	if err != nil || row == nil || row.Closed() || row.State != "IDLE" {
		return false, err
	}
	if limit, err := AtLimit(e.DB, agent); err != nil || limit != nil {
		return false, err // not an open, idle session that can take a turn
	}
	if _, _, asked, err := e.Asked(agent); err != nil || asked {
		return false, err
	}
	if busy, err := e.Note.HasBackgroundWork(e.DB, agent); err != nil || busy {
		return false, err
	}
	clock := ReadClock(transcriptPath)
	if clock == nil || clock.TTL < LongTTLS {
		return false, nil
	}
	elapsed := float64(now) - clock.At
	if !(AskAt*float64(clock.TTL) <= elapsed && elapsed < float64(clock.TTL-AskMarginS)) {
		return false, nil
	}
	if e.ContextUsed == nil {
		return false, nil
	}
	if used, ok := e.ContextUsed(transcriptPath); !StartsFresh(used, ok) {
		return false, nil
	}
	if idle, err := e.skipIdle(agent); err != nil || idle {
		return false, err
	}
	return e.Ask(agent, "cache")
}

// skipIdle is didNoWork, said in the log once per session when it keeps the ask from being made (the ask is looked at every tick).
func (e *Env) skipIdle(agent string) (bool, error) {
	idle, err := e.didNoWork(agent)
	if err != nil || !idle {
		return false, err
	}
	var start int64
	if err := e.DB.QueryRow("SELECT COALESCE(MAX(id), 0) FROM events WHERE agent = ? AND kind = 'SessionStart'", agent).Scan(&start); err != nil {
		return false, err
	}
	if said, err := db.Cursor(e.DB, idleLoggedKey(agent)); err != nil || said == start {
		return true, err
	}
	e.log("  %s: did nothing since its session began; not asked for a handoff note, the one before is carried", agent)
	return true, db.SetCursor(e.DB, idleLoggedKey(agent), start)
}

func idleLoggedKey(agent string) string { return "handoff_idle_logged:" + agent }

// Hold is whether the close or move of kind this agent is due should wait for its note. It asks once per stretch and holds while the ask's
// turn has not begun, for at most AskWaitS. False means go on, with the note if it was written and without it otherwise: never a
// block.
func (e *Env) Hold(agent, kind string, now int64) (bool, error) {
	when, prompts, asked, err := e.Asked(agent)
	if err != nil {
		return false, err
	}
	if !asked {
		ok, err := e.eligible(agent, kind, now)
		if err != nil || !ok {
			return false, err
		}
		return e.Ask(agent, "close")
	}
	return prompts == 0 && now-when < AskWaitS, nil
}
