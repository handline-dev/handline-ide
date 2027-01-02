package supervisor

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
)

// A request is delivered once the receiving session's transcript shows it, not once it was typed.
// One rule for a message on its way, repeated every tick: the transcript first - there, it has landed. Not there once its session ended or
// its time ran out, it is written again: once while its session stays up, and under a line that says so when there is no transcript to read.

const (
	// LandingWaitS is how long a written message may take to show in the transcript, counted from the end of the turn it was written into.
	LandingWaitS = 90
	// unreadWaitS is the same with no transcript to look in: past the longest a port waits for what shows it (codex, 10 minutes).
	unreadWaitS = 11 * 60
	// tailBytes is the end of a transcript where a landing is, seconds after the send.
	tailBytes = 4 << 20
)

// entryTexts is the text a transcript entry holds that a person or the daemon typed. Never a tool result: `hl inbox` prints the very header looked for.
func entryTexts(entry map[string]any) []string {
	var out []string
	add := func(v any) {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	kind, _ := entry["type"].(string)
	content := func(message any, text string) {
		msg, _ := message.(map[string]any)
		blocks, _ := msg["content"].([]any)
		for _, block := range blocks {
			if b, ok := block.(map[string]any); ok && b["type"] == text {
				add(b["text"])
			}
		}
		add(msg["content"])
	}
	switch {
	case kind == "queue-operation" && entry["operation"] == "enqueue":
		add(entry["content"])
	case kind == "attachment":
		if att, ok := entry["attachment"].(map[string]any); ok && att["type"] == "queued_command" {
			add(att["prompt"])
		}
	case kind == "user":
		content(entry["message"], "text")
	case kind == "response_item": // codex's record of a message; its own has output_text
		content(entry["payload"], "input_text")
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
// db.MsgMinPrefix up, since a prefix grows when a later ref comes to share it. A message told in a batch starts a line of its own.
func ShownIn(transcript, ref string, whole bool) bool {
	named := db.MsgPrefix + ref[:min(db.MsgMinPrefix, len(ref))]
	header := regexp.MustCompile(regexp.QuoteMeta(named) + `[0-9a-f]* from [^\n]*waiting for you:|(?m)^` + regexp.QuoteMeta(named) + `[0-9a-f]* from [^\n]*: `)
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

// LandingSweep settles every message on its way to agent that no port has settled: landed when the transcript of a session it may be in
// shows it, and written again when its session ended, or its time ran out, without that.
func (e *Env) LandingSweep(q db.Q, agent string) (err error) {
	defer Catch(&err)
	rows := must(db.OnTheWayTo(q, agent))
	if len(rows) == 0 {
		return nil
	}
	acct := e.accountOf(q, agent)
	if acct == "" {
		return nil // nothing says where to look, so nothing is claimed either way
	}
	now, live, state := e.now(), e.liveSession(q, agent), stateOf(q, agent)
	turnEnd, _ := ok2(db.LastEventTS(q, agent, "Stop"))
	launched := sync.OnceValue(func() string { return must(db.LaunchSession(q, agent)) })
	for _, r := range rows {
		if must(wakeReserves(q, agent, r.ID)) {
			continue
		}
		gone := r.TypedSess.Valid && (state.Closed() || live != "" && live != r.TypedSess.String) ||
			!r.TypedSess.Valid && state.Closed() && now-state.ClosedAt.Int64 >= LandingWaitS // a late start hook may still name it
		if r.Sending == db.SendHeld {
			if gone {
				check(db.MarkUnsent(q, r.SendOp.String))
			}
			continue
		}
		look := landing{row: r, gone: gone, paths: e.transcriptsOf(landingSessions(r, live, launched), acct)}
		wait := int64(LandingWaitS)
		if len(look.paths) == 0 && r.Sending == db.SendSent {
			wait = unreadWaitS
		}
		look.expired = gone || !e.midTurn(agent) && now-max(r.TypedAt.Int64, turnEnd) >= wait
		e.settle(q, agent, look)
	}
	return nil
}

// landing is one written message and what is known of the session it went to: the transcripts that may show it, none when none can be
// read, whether the session is gone, and whether the message has had its time.
type landing struct {
	row           *db.Request
	paths         []string
	gone, expired bool
}

func (e *Env) settle(q db.Q, agent string, look landing) {
	r, op := look.row, look.row.SendOp.String
	shown := r.ReadAt.Valid || slices.ContainsFunc(look.paths, func(p string) bool { return e.shownIn(q, r, p, look.expired) })
	unread := len(look.paths) == 0
	if unread && !shown {
		// The first prompt came with the launch, so a prompt the session took since is it. One written again with the line that says so
		// is not written a third time into the same session.
		shown = r.FirstPrompt() && must(db.PromptedSinceLaunch(q, agent)) ||
			look.expired && !look.gone && (r.FirstPrompt() || r.SendNote.String == db.SendMaybe)
	}
	if shown {
		e.landed(q, agent, r.ID)
		return
	}
	command := strings.HasPrefix(strings.TrimSpace(r.Body), "!") && e.typedRow(q, r) // it may have run, and the record does not show its words
	stays := command || !look.gone && r.SendNote.String == db.SendAgain
	if !look.expired || r.SendNote.String == db.SendStays && (command || !look.gone) {
		return
	}
	if stays {
		check(db.AtOnce(q, func(q db.Q) error {
			check(db.MarkUnsure(q, op, db.SendStays))
			must(db.AddEvent(q, agent, "delivery_unknown", db.KV{K: "request_id", V: r.ID}))
			if !actor.IsPerson(r.Requester) && r.Requester != db.NoticeRequester { // a person has the warning on their turn
				must(e.AskNotice(q, r.Requester, fmt.Sprintf("%s to %s was written twice and its session never showed it: it may not have been read. It goes again when that session ends; ask %s whether it saw it.",
					r.Name(q), addr.Ref(agent), addr.Ref(agent)), "delivery unknown"))
			}
			return nil
		}))
		e.log("  %s: request %d was never seen to arrive - not written again", agent, r.ID)
		return
	}
	note := ""
	switch {
	case unread:
		note = db.SendMaybe
	case !look.gone:
		note = db.SendAgain
	}
	check(db.MarkUnsure(q, op, ""))
	if must(db.MarkMissing(q, r.ID, op, note)) {
		must(db.AddEvent(q, agent, "retyped", db.KV{K: "request_id", V: r.ID}, db.KV{K: "gone", V: look.gone}))
		e.log("  %s: request %d was not seen to arrive - written again", agent, r.ID)
	}
}
