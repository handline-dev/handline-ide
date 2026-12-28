package prompts

import (
	"context"
	"database/sql"
	"io"
	"net"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/protocol/rpc"
)

func asBackend(e *Env) *rpc.Conn {
	return &rpc.Conn{Caller: rpc.Caller{Role: "agent", Kind: "agent", Key: backendKey(e), Info: map[string]any{"kind": "agent", "name": backendKey(e)}}}
}

type asked struct {
	reply map[string]any
	err   error
}

// ask calls permission.ask as backend's session in the background, and waits until its question is the open prompt.
func ask(t *testing.T, e *Env, command string) (<-chan asked, *Block) {
	t.Helper()
	out := make(chan asked, 1)
	go func() {
		r, err := e.permissionAsk(asBackend(e), map[string]any{"tool": "Bash", "input": map[string]any{"command": command, "description": "clean up"}, "ask": "key of " + command})
		m, _ := r.(map[string]any)
		out <- asked{m, err}
	}()
	return out, waitOpen(t, e, command)
}

// hangWait bounds a wait for what must come: only a hang reaches it, so a loaded machine's slow answer still passes.
const hangWait = 2 * time.Minute

func waitOpen(t *testing.T, e *Env, command string) *Block {
	t.Helper()
	for end := time.Now().Add(hangWait); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if b, _ := e.OpenBlockOf(backendKey(e)); b != nil && b.Detail["command"] == command {
			return b
		}
	}
	t.Fatalf("no open question for %q", command)
	return nil
}

func reply(t *testing.T, ch <-chan asked) map[string]any {
	t.Helper()
	select {
	case a := <-ch:
		if a.err != nil {
			t.Fatal(a.err)
		}
		return a.reply
	case <-time.After(hangWait):
		t.Fatal("the call did not return")
	}
	return nil
}

// The hook's question is a prompt answered allow or deny through its waiting call: nothing is typed, and
// a deny's note reaches the agent.
func TestAHookQuestionIsAnsweredThroughItsCall(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)
	call, b := ask(t, e, "rm -rf node_modules")
	if p := openPrompt(t, e, backendKey(e)); p["source"] != "hook" || p["command"] != "rm -rf node_modules" || p["reason"] != "clean up" {
		t.Fatalf("%v", p)
	}
	refusal(t, mustErr(answers(e, b.Fingerprint, "yes")), "bad_request")
	refusal(t, mustErr(e.answer(asRon(), map[string]any{"agent": backendKey(e), "prompt": b.Fingerprint, "choice": "allow", "note": "x"})), "bad_request")
	if _, err := e.answer(asRon(), map[string]any{"agent": backendKey(e), "prompt": b.Fingerprint, "choice": "deny", "note": " use the script "}); err != nil {
		t.Fatal(err)
	}
	if r := reply(t, call); r["behavior"] != "deny" || r["message"] != "Your person said no: use the script" {
		t.Fatalf("%v", r)
	}
	if left, _ := e.OpenOf(backendKey(e)); left != nil {
		t.Fatal("the answered question is still open")
	}

	call, b = ask(t, e, "make build")
	if _, err := answers(e, b.Fingerprint, "allow"); err != nil {
		t.Fatal(err)
	}
	if r := reply(t, call); r["behavior"] != "allow" || r["message"] != nil {
		t.Fatalf("%v", r)
	}
}

// One question per agent is open at a time: a second waits for the first. A call that ends unanswered closes its question.
func TestASecondQuestionWaitsAndAnEndedCallClosesItsOwn(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)
	first, b := ask(t, e, "one")
	ctx, cancel := context.WithCancel(context.Background())
	second := make(chan bool, 1)
	go func() {
		_, answered, _ := e.AskPermission(ctx, backendKey(e), "key-2", "Bash", map[string]any{"command": "two"})
		second <- answered
	}()
	time.Sleep(50 * time.Millisecond)
	if open, _ := e.OpenOf(backendKey(e)); open == nil || open.ID != b.ID {
		t.Fatal("the second question replaced the first")
	}
	if _, err := answers(e, b.Fingerprint, "allow"); err != nil {
		t.Fatal(err)
	}
	reply(t, first)
	waitOpen(t, e, "two")
	cancel()
	if answered := <-second; answered {
		t.Fatal("a cancelled call was answered")
	}
	if open, _ := e.OpenOf(backendKey(e)); open != nil {
		t.Fatal("the cancelled call left its question open")
	}
}

// A question closed under its call (the watch found it stale after the machine slept) ends the call with no answer at its next refresh,
// so the agent's own dialog shows rather than nothing for an hour.
func TestAQuestionClosedUnderItsCallEndsTheCallUnanswered(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)
	call, b := ask(t, e, "rm -rf build")
	if err := e.closeRow(b.ID, time.Now().Unix(), Withdrawn); err != nil {
		t.Fatal(err)
	}
	select {
	case a := <-call:
		if a.err != nil || a.reply["behavior"] != nil {
			t.Fatalf("%v %v", a.reply, a.err)
		}
	case <-time.After(2 * StaleS * time.Second):
		t.Fatal("the call still waits on a question nobody sees")
	}
}

// An agent that stops or takes a new prompt while its question waits has moved on (answered at its own dialog, or ended): the call ends
// unanswered at its next refresh and closes the question, instead of showing a dialog for an hour. Other events do not end it.
func TestAQuestionTheAgentMovedOnFromIsClosed(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		kind string
		ends bool
	}{{"Stop", true}, {"UserPromptSubmit", true}, {"Notification", false}, {"PostToolUse", false}} {
		e := testEnv(t)
		register(t, e)
		call, b := ask(t, e, "cd /x && make")
		wait := hangWait
		if !c.ends {
			wait = 4 * refreshInTests // two refreshes
		}
		if _, err := db.AddEvent(e.DB, backendKey(e), c.kind); err != nil {
			t.Fatal(err)
		}
		select {
		case a := <-call:
			if !c.ends || a.err != nil || a.reply["behavior"] != nil {
				t.Fatalf("%s: returned %v %v", c.kind, a.reply, a.err)
			}
			if open, _ := e.OpenOf(backendKey(e)); open != nil {
				t.Fatalf("%s: the question stays open", c.kind)
			}
		case <-time.After(wait):
			if c.ends {
				t.Fatalf("%s: the call still waits on a question nobody sees", c.kind)
			}
			if open, _ := e.OpenOf(backendKey(e)); open == nil || open.ID != b.ID {
				t.Fatalf("%s: the question was closed", c.kind)
			}
			if _, err := answers(e, b.Fingerprint, "allow"); err != nil {
				t.Fatal(err)
			}
			reply(t, call)
		}
	}
}

type sessionOf struct{ agent string }

func (s sessionOf) AgentOf(int) string       { return s.agent }
func (s sessionOf) SessionsReadable() error  { return nil }
func (s sessionOf) FounderKeyOK(string) bool { return false }

// The hook's client going away (its process killed by the agent) ends the waiting call within a refresh and closes its question.
func TestAQuestionWhoseHookClientIsGoneIsClosed(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)
	cl, sv := net.Pipe()
	srv := rpc.NewServer(sessionOf{backendKey(e)}, "abc1234", 7, "local", func(string, ...any) {})
	Register(srv, e)
	served := make(chan struct{})
	go func() { srv.Serve(rpc.NewLineTransport(sv), 0); sv.Close(); close(served) }()
	cl.SetDeadline(time.Now().Add(hangWait))
	go io.Copy(io.Discard, cl) // a pipe holds nothing: the replies are read as they come
	for _, line := range []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"t/1","protocol":1}}`,
		`{"jsonrpc":"2.0","id":2,"method":"permission.ask","params":{"tool":"Bash","input":{"command":"cd /x"},"ask":"key-1"}}`} {
		if _, err := cl.Write([]byte(line + "\n")); err != nil {
			t.Fatal(err)
		}
	}
	waitOpen(t, e, "cd /x")
	cl.Close()
	select {
	case <-served:
	case <-time.After(hangWait):
		t.Fatal("the connection was not served out")
	}
	for end := time.Now().Add(hangWait); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if open, _ := e.OpenOf(backendKey(e)); open == nil {
			return
		}
	}
	t.Fatal("the question stays open after its client went")
}

// A turn event replayed from the spool after the question opened, but from before it, is not the agent moving on.
func TestALateReplayedEventFromBeforeTheQuestionLeavesItOpen(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)
	call, b := ask(t, e, "cd /x && make")
	if _, err := db.AddEventAt(e.DB, time.Now().Unix()-3600, backendKey(e), "Stop"); err != nil {
		t.Fatal(err)
	}
	select {
	case a := <-call:
		t.Fatalf("a replayed old Stop ended the call: %v %v", a.reply, a.err)
	case <-time.After(4 * refreshInTests): // two refreshes
	}
	if open, _ := e.OpenOf(backendKey(e)); open == nil || open.ID != b.ID {
		t.Fatal("the question was closed")
	}
	if _, err := answers(e, b.Fingerprint, "allow"); err != nil {
		t.Fatal(err)
	}
	reply(t, call)
}

// A hook question left open by a daemon that stopped without closing it (no call keeps it fresh) does not hold the next one: asked again
// after a restart, the question takes its place at once. One still kept fresh is waited out as before.
func TestAStaleHookQuestionFromAStoppedDaemonGivesWay(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)
	old := e.now().Unix() - StaleS - 1
	if _, err := e.DB.Exec("INSERT INTO p_7031.prompt_blocks(agent, kind, fingerprint, title, panel, detail, answerable, first_seen, last_seen) "+
		"VALUES(?, 'permission', 'left', 't', '[]', '{\"source\": \"hook\", \"command\": \"left\"}', 1, ?, ?)", backendKey(e), old, old); err != nil {
		t.Fatal(err)
	}
	call, b := ask(t, e, "asked again")
	var gone int64
	if err := e.DB.QueryRow("SELECT COALESCE(gone_at, 0) FROM prompt_blocks WHERE fingerprint = 'left'").Scan(&gone); err != nil || gone == 0 {
		t.Fatalf("the stale question is still open: %d %v", gone, err)
	}
	if _, err := answers(e, b.Fingerprint, "allow"); err != nil {
		t.Fatal(err)
	}
	if r := reply(t, call); r["behavior"] != "allow" {
		t.Fatalf("%v", r)
	}
}

// Only a question no call of this daemon waits on is an orphan: one whose call is alive stays open though its refresh is late (the machine
// slept), and so does a question the hook did not raise.
func TestALiveQuestionIsNoOrphanThoughItsRefreshIsLate(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)
	call, b := ask(t, e, "still waited on")
	now := e.now().Unix()
	if _, err := e.DB.Exec("UPDATE p_7031.prompt_blocks SET last_seen = ? WHERE id = ?", now-StaleS-60, b.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.closeOrphans(backendKey(e), "", now); err != nil {
		t.Fatal(err)
	}
	if open, _ := e.OpenOf(backendKey(e)); open == nil || open.ID != b.ID {
		t.Fatal("a question its call still waits on was closed")
	}
	if _, err := e.DB.Exec("UPDATE p_7031.prompt_blocks SET last_seen = ? WHERE id = ?", now, b.ID); err != nil { // its call refreshes it
		t.Fatal(err)
	}
	if _, err := answers(e, b.Fingerprint, "allow"); err != nil {
		t.Fatal(err)
	}
	reply(t, call)
	if _, err := e.DB.Exec("INSERT INTO p_7031.prompt_blocks(agent, kind, fingerprint, title, panel, detail, answerable, first_seen, last_seen) "+
		"VALUES(?, 'permission', 'screen', 't', '[]', '{}', 1, ?, ?)", backendKey(e), now-StaleS-60, now-StaleS-60); err != nil {
		t.Fatal(err)
	}
	if err := e.closeOrphans(backendKey(e), "", now); err != nil {
		t.Fatal(err)
	}
	var gone sql.NullInt64
	if e.DB.QueryRow("SELECT gone_at FROM prompt_blocks WHERE fingerprint = 'screen'").Scan(&gone); gone.Valid {
		t.Fatal("a question the hook did not raise was closed")
	}
}
