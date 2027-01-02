package supervisor

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"regexp"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
)

// A request is delivered once the receiving session's transcript shows it, not once it was typed.
// One rule for a queued line, repeated every tick: the transcript first - there, it is landed - and not there, typed unless this daemon
// typed it less than LandingWaitS ago (kept in memory only, so a restart at worst types it once more). A line that never lands stays
// queued, on the stuck list: there is no count and no giving up.

const (
	LandingWaitS      = 90
	transcriptShows   = true
	transcriptMissing = false
	sessionGone       = true
	// tailBytes is the end of a transcript where a landing is, seconds after the send.
	tailBytes = 4 << 20
)

// NoteTyped records that this daemon typed request rid now.
func (e *Env) NoteTyped(rid int64) {
	e.init()
	e.mu.Lock()
	e.typedAt[rid] = e.now()
	e.mu.Unlock()
}

func (e *Env) typedRecently(rid, now int64) bool {
	e.mu.Lock()
	at, ok := e.typedAt[rid]
	e.mu.Unlock()
	if !ok {
		at = -LandingWaitS
	}
	return now-at < LandingWaitS
}

// entryTexts is the text a transcript entry holds that a person or the daemon typed. Never a tool result: `hl inbox` prints the very header looked for.
func entryTexts(entry map[string]any) []string {
	var out []string
	add := func(v any) {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	kind, _ := entry["type"].(string)
	switch {
	case kind == "queue-operation" && entry["operation"] == "enqueue":
		add(entry["content"])
	case kind == "attachment":
		if att, ok := entry["attachment"].(map[string]any); ok && att["type"] == "queued_command" {
			add(att["prompt"])
		}
	case kind == "user":
		if msg, ok := entry["message"].(map[string]any); ok {
			switch c := msg["content"].(type) {
			case string:
				add(c)
			case []any:
				for _, b := range c {
					if blk, ok := b.(map[string]any); ok && blk["type"] == "text" {
						add(blk["text"])
					}
				}
			}
		}
	}
	return out
}

func holds(line []byte, named string, header *regexp.Regexp) bool {
	if !bytes.Contains(line, []byte(named)) {
		return false
	}
	var entry map[string]any
	if json.Unmarshal(line, &entry) != nil {
		return false
	}
	for _, t := range entryTexts(entry) {
		if header.MatchString(t) {
			return true
		}
	}
	return false
}

// ShownIn is whether the transcript holds the line that tells an agent about the request with this ref: its last tailBytes, where a landing
// is; whole reads it all, for the one look that decides a line was never shown. The name typed may be any prefix of the ref from
// db.MsgMinPrefix up, since a prefix grows when a later ref comes to share it.
func ShownIn(transcript, ref string, whole bool) bool {
	named := db.MsgPrefix + ref[:min(db.MsgMinPrefix, len(ref))]
	header := regexp.MustCompile(regexp.QuoteMeta(named) + `[0-9a-f]* from [^\n]*waiting for you:`)
	f, err := os.Open(transcript)
	if err != nil {
		return false
	}
	defer f.Close()
	var r io.Reader = f
	if !whole {
		size, err := f.Seek(0, io.SeekEnd)
		if err != nil {
			return false
		}
		start := size - tailBytes
		if start < 0 {
			start = 0
		}
		if _, err := f.Seek(start, io.SeekStart); err != nil {
			return false
		}
	} else if _, err := f.Seek(0, io.SeekStart); err != nil {
		return false
	}
	sc := bufio.NewReaderSize(r, 1<<20)
	for {
		line, err := sc.ReadBytes('\n')
		if len(line) > 0 && holds(line, named, header) {
			return true
		}
		if err != nil {
			return false
		}
	}
}

// shownIn is ShownIn for row, or for a founder's message that was typed (typedRow), whether the transcript shows its words as typed.
func (e *Env) shownIn(q db.Q, row *db.Request, transcript string, whole bool) bool {
	if !e.typedRow(q, row) {
		return ShownIn(transcript, row.Ref, whole)
	}
	text := forReader(q, row.Target, founderText(q, row, e.imageLines(q, row), e.carried(q, row)))
	if e.ShowsTyped == nil {
		return false
	}
	f, err := os.Open(transcript)
	if err != nil {
		return false
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	for {
		line, err := r.ReadString('\n')
		if e.ShowsTyped(line, text) {
			return true
		}
		if err != nil {
			return false
		}
	}
}

// WakeShown checks only the session that took an unsettled wake, even if a newer session is open.
func (e *Env) WakeShown(q db.Q, request int64, session, account string) (shown bool, err error) {
	defer Catch(&err)
	if request == 0 || session == "" || account == "" {
		return false, nil
	}
	row := must(db.GetRequest(q, request))
	if row == nil {
		return false, nil
	}
	path := e.Sessions.FindTranscript(session, account)
	if path == "" {
		return false, nil
	}
	return e.shownIn(q, row, path, wholeTranscript), nil
}

// wholeTranscript has shownIn read a transcript from its start.
const wholeTranscript = true

func (e *Env) transcriptsOf(sessions []string, acct string) []string {
	var out []string
	for _, s := range sessions {
		if p := e.Sessions.FindTranscript(s, acct); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func distinct(xs ...string) []string {
	var out []string
	seen := map[string]bool{}
	for _, x := range xs {
		if x != "" && !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func (e *Env) oweAgain(q db.Q, agent string, rid int64) {
	check(db.OweAgain(q, rid))
	if must(db.Cursor(q, "notify:"+agent)) == rid {
		check(db.ForgetTold(q, agent)) // a task head is told again only when the cursor is void
	}
}

// finishLanding commits only the typing that was inspected; a concurrent echo or retype belongs to the next sweep.
func (e *Env) finishLanding(agent string, observed *db.Request, shown, gone bool, now int64) (bool, error) {
	tx, err := e.DB.BeginTx(context.Background(), nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := db.GetRequest(tx, observed.ID)
	if err != nil {
		return false, err
	}
	if current == nil || current.State != "queued" || current.LandedAt.Valid || current.TypedAt != observed.TypedAt || current.TypedSess != observed.TypedSess {
		return false, nil
	}
	if reserved, err := wakeReserves(tx, agent, observed.ID); err != nil || reserved {
		return false, err
	}
	if shown {
		if err := db.MarkSeenLanded(tx, observed.ID); err != nil {
			return false, err
		}
		_, err = db.AddEvent(tx, agent, "landed", db.KV{K: "request_id", V: observed.ID}, db.KV{K: "after_s", V: now - observed.TypedAt.Int64})
	} else {
		e.oweAgain(tx, agent, observed.ID)
		_, err = db.AddEvent(tx, agent, "retyped", db.KV{K: "request_id", V: observed.ID}, db.KV{K: "gone", V: gone})
	}
	if err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}

func (e *Env) accountOf(q db.Q, agent string) string { return must(team.CurrentAccount(q, agent)) }

// landingSessions are the sessions whose transcripts may show row: the one it was typed into and the live one; when neither is known
// (a fresh start's wake prompt is typed before its session has an id on record), the latest launch's session as its hooks report it
// (launched, read once by the caller).
func landingSessions(row *db.Request, live string, launched func() string) []string {
	if out := distinct(row.TypedSess.String, live); len(out) > 0 {
		return out
	}
	return distinct(launched())
}

// wakeReserves is whether rid is the prompt of a wake not yet settled: it is marked typed before the agent reads as open, and settling
// the wake says what became of it.
func wakeReserves(q db.Q, agent string, rid int64) (bool, error) {
	launch, err := db.WakeLaunchOf(q, agent)
	return launch != nil && launch.Request == rid, err
}

// LandingSweep confirms or owes again every request typed at the agent and not yet shown in its transcript: shown, it is landed; not shown
// and not typed within LandingWaitS by this daemon (or its session gone), it is typed again, without end.
func (e *Env) LandingSweep(q db.Q, agent string) (err error) {
	defer Catch(&err)
	rows := must(db.AwaitingLanding(q, agent))
	if len(rows) == 0 {
		return nil
	}
	now := e.now()
	acct := e.accountOf(q, agent)
	if acct == "" {
		return nil // nothing says where to look, so nothing is claimed either way
	}
	if !e.Sessions.KeepsTranscripts(acct) {
		for _, r := range rows {
			check(db.MarkLanded(q, r.ID))
		}
		return nil
	}
	live := e.liveSession(q, agent)
	state := stateOf(q, agent)
	var launch *string
	launched := func() string {
		if launch == nil {
			launch = new(must(db.LaunchSession(q, agent)))
		}
		return *launch
	}
	for _, r := range rows {
		if must(wakeReserves(q, agent, r.ID)) {
			continue
		}
		sessions := landingSessions(r, live, launched)
		if len(sessions) == 0 {
			// No session id is known yet: a missing line cannot be told from a missing id. One whose launch ended without ever naming
			// itself never will be, so after a wait for a late start hook it is owed again.
			if !r.TypedSess.Valid && state != nil && state.Closed() && now-state.ClosedAt.Int64 >= LandingWaitS &&
				must(e.finishLanding(agent, r, transcriptMissing, sessionGone, now)) {
				e.log("  %s: request %d went to a session that ended without a name - typed again", agent, r.ID)
			}
			continue
		}
		// Typed into a session that is gone is not worth waiting out: nothing will read it.
		gone := r.TypedSess.String != "" && (state.Closed() || (live != "" && live != r.TypedSess.String))
		expired := gone || !e.typedRecently(r.ID, now)
		shown := false
		for _, p := range e.transcriptsOf(sessions, acct) {
			if e.shownIn(q, r, p, expired) {
				shown = true
				break
			}
		}
		if shown {
			if must(e.finishLanding(agent, r, transcriptShows, gone, now)) {
				e.log("  %s: request %d is in its transcript", agent, r.ID)
			}
			continue
		}
		if !expired {
			continue
		}
		if !must(e.finishLanding(agent, r, transcriptMissing, gone, now)) {
			continue
		}
		ended := ""
		if gone {
			ended = " (its session ended)"
		}
		e.log("  %s: request %d never reached its transcript%s - typed again", agent, r.ID, ended)
	}
	return nil
}
