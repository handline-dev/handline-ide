package prompts

import (
	"context"
	"database/sql"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/data/db"
)

func TestAForwardedHookRecoversItsAskAfterTheLinkDrops(t *testing.T) {
	for _, pastGrace := range []bool{false, true} {
		name := "within grace"
		if pastGrace {
			name = "past grace"
		}
		t.Run(name, func(t *testing.T) {
			e := testEnv(t)
			var now atomic.Int64
			now.Store(time.Now().Unix())
			e.Now = func() time.Time { return time.Unix(now.Load(), 0) }
			register(t, e)
			ask := func(ctx context.Context) chan asked {
				out := make(chan asked, 1)
				go func() {
					d, ok, err := e.AskPermission(ctx, backendKey(e), "same-ask", "Bash", map[string]any{"command": "make build"})
					out <- asked{map[string]any{"answered": ok, "allow": d.Allow}, err}
				}()
				return out
			}
			ctx, disconnect := context.WithCancelCause(context.Background())
			first := ask(ctx)
			original := waitOpen(t, e, "make build")
			disconnect(agent.ErrAskHeld)
			if r := reply(t, first); r["answered"] != false {
				t.Fatalf("dropped link: %v", r)
			}
			if pastGrace {
				now.Add(StaleS + 1)
			}
			if err := e.SweepOrphans(); err != nil {
				t.Fatal(err)
			}
			if label, open := labelOf(t, e, original.ID); pastGrace && (open || label != Withdrawn) || !pastGrace && !open {
				t.Fatalf("after sweep: %q open %v", label, open)
			}
			retryCtx, cancel := context.WithCancel(context.Background())
			defer cancel()
			retry := ask(retryCtx)
			recovered := waitOpen(t, e, "make build")
			waitTaken(t, e, recovered.ID)
			if sameRow := recovered.ID == original.ID; sameRow == pastGrace {
				t.Fatalf("original row %d, recovered row %d", original.ID, recovered.ID)
			}
			if _, err := answers(e, recovered.Fingerprint, "allow"); err != nil {
				t.Fatal(err)
			}
			if r := reply(t, retry); r["answered"] != true || r["allow"] != true {
				t.Fatalf("recovered answer: %v", r)
			}
		})
	}
}

// nextDaemon is the prompt code of a daemon started now on e's board, as after a restart.
func nextDaemon(e *Env) *Env {
	n := New(e.DB, e.Home)
	n.Refresh, n.Started = e.Refresh, time.Now()
	return n
}

// labelOf is how row id ended, "" while open or with no label.
func labelOf(t *testing.T, e *Env, id int64) (label string, open bool) {
	t.Helper()
	var l sql.NullString
	var gone sql.NullInt64
	if err := e.DB.QueryRow("SELECT answer_label, gone_at FROM prompt_blocks WHERE id = ?", id).Scan(&l, &gone); err != nil {
		t.Fatal(err)
	}
	return l.String, !gone.Valid
}

// waitTaken waits until a call of e waits on row id.
func waitTaken(t *testing.T, e *Env, id int64) {
	t.Helper()
	for end := time.Now().Add(hangWait); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if e.hooks.waiting(id) {
			return
		}
	}
	t.Fatalf("no call took back row %d", id)
}

// A Chat session's ask given again on a new reader after a restart keeps its row: the same id and card, its text from the call, and an
// answer to that card reaches the new wait. The reader going is no ending: the row stays open meanwhile.
func TestAStreamAskGivenAgainAfterARestartKeepsItsRow(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)
	in := map[string]any{"command": "make clean"}
	ctx, held := context.WithCancelCause(context.Background())
	first := make(chan streamed, 1)
	go func() {
		a, ok, err := e.AskStream(ctx, backendKey(e), "req-1", "Bash", in)
		first <- streamed{a, ok, err}
	}()
	b := waitOpen(t, e, "make clean")
	held(agent.ErrAskHeld)
	if s := got(t, first); s.ok {
		t.Fatalf("%+v", s)
	}
	if _, open := labelOf(t, e, b.ID); !open {
		t.Fatal("the reader going closed the row")
	}
	if _, err := e.DB.Exec("UPDATE p_7031.prompt_blocks SET title = 'forged' WHERE id = ?", b.ID); err != nil {
		t.Fatal(err)
	}

	n := nextDaemon(e)
	second := make(chan streamed, 1)
	go func() {
		a, ok, err := n.AskStream(context.Background(), backendKey(n), "req-1", "Bash", in)
		second <- streamed{a, ok, err}
	}()
	waitTaken(t, n, b.ID)
	open, _ := n.OpenOf(backendKey(n))
	if open == nil || open.ID != b.ID || open.Fingerprint != b.Fingerprint || open.Title != b.Title {
		t.Fatalf("the ask given again is not its row: %+v", open)
	}
	if _, err := n.answer(asRon(), map[string]any{"agent": backendKey(n), "prompt": b.Fingerprint, "choice": "allow"}); err != nil {
		t.Fatal(err)
	}
	if s := got(t, second); !s.ok || !s.a.Allow {
		t.Fatalf("%+v", s)
	}
	if label, open := labelOf(t, n, b.ID); open || label != "Allowed" {
		t.Fatalf("%q open %v", label, open)
	}
	var rows int
	if err := n.DB.QueryRow("SELECT COUNT(*) FROM prompt_blocks").Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("%d rows for one ask", rows)
	}
}

// A hook's permission.ask that a daemon's stop cut off leaves its row open; tried again of the next daemon with the same key, it takes
// that row back, and the answer to it is the reply. Another key opens a row of its own.
func TestAHookAskTriedAgainWithItsKeyKeepsItsRow(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)
	stop := make(chan struct{})
	e.Stopping = stop
	ctx, cancel := context.WithCancel(context.Background())
	first := make(chan bool, 1)
	go func() {
		_, answered, _ := e.AskPermission(ctx, backendKey(e), "key-1", "Bash", map[string]any{"command": "make"})
		first <- answered
	}()
	b := waitOpen(t, e, "make")
	close(stop)
	cancel()
	if <-first {
		t.Fatal("answered")
	}
	if _, open := labelOf(t, e, b.ID); !open {
		t.Fatal("the daemon's stop closed the row")
	}

	n := nextDaemon(e)
	out := make(chan asked, 1)
	go func() {
		r, err := n.permissionAsk(asBackend(n), map[string]any{"tool": "Bash", "input": map[string]any{"command": "make"}, "ask": "key-1"})
		m, _ := r.(map[string]any)
		out <- asked{m, err}
	}()
	waitTaken(t, n, b.ID)
	if _, err := answers(n, b.Fingerprint, "allow"); err != nil {
		t.Fatal(err)
	}
	if r := reply(t, out); r["behavior"] != "allow" {
		t.Fatalf("%v", r)
	}
	if label, open := labelOf(t, n, b.ID); open || label != "Allowed" {
		t.Fatalf("%q open %v", label, open)
	}

	call, other := ask(t, n, "make")
	if other.ID == b.ID {
		t.Fatal("a call with another key took back a closed row")
	}
	if _, err := answers(n, other.Fingerprint, "deny"); err != nil {
		t.Fatal(err)
	}
	reply(t, call)
}

// The daemon writes how each row ended: the person's answer, the agent moving on (answered in the terminal), and a call that went with
// no answer (withdrawn).
func TestEachCloseWritesHowTheRowEnded(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)

	call, b := ask(t, e, "allowed")
	if _, err := answers(e, b.Fingerprint, "allow"); err != nil {
		t.Fatal(err)
	}
	reply(t, call)
	if label, _ := labelOf(t, e, b.ID); label != "Allowed" {
		t.Fatalf("answered: %q", label)
	}

	call, b = ask(t, e, "moved on")
	if _, err := db.AddEvent(e.DB, backendKey(e), "Stop"); err != nil {
		t.Fatal(err)
	}
	reply(t, call)
	if label, _ := labelOf(t, e, b.ID); label != "Answered in the terminal" {
		t.Fatalf("moved on: %q", label)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, _, err := e.AskPermission(ctx, backendKey(e), "key-2", "Bash", map[string]any{"command": "cancelled"}); err != nil {
			t.Error(err)
		}
	}()
	b = waitOpen(t, e, "cancelled")
	cancel()
	<-done
	if label, open := labelOf(t, e, b.ID); open || label != Withdrawn {
		t.Fatalf("cancelled: %q open %v", label, open)
	}
}

// A row no call takes back closes as withdrawn once StaleS has passed since the daemon started, or since the agent's Chat reader opened
// again; not before, however old its last_seen.
func TestARowNoCallTakesBackIsWithdrawnAfterTheGrace(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)
	old := time.Now().Unix() - 3600
	res, err := e.DB.Exec("INSERT INTO p_7031.prompt_blocks(agent, kind, fingerprint, title, panel, detail, answerable, first_seen, last_seen) "+
		"VALUES(?, 'permission', 'left', 't', '[]', '{\"source\": \"stream\", \"ask\": \"req-9\"}', 1, ?, ?)", backendKey(e), old, old)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	n := nextDaemon(e)
	if err := n.SweepOrphans(); err != nil {
		t.Fatal(err)
	}
	if _, open := labelOf(t, n, id); !open {
		t.Fatal("closed within the grace of the daemon's start")
	}
	n.Started = time.Now().Add(-(StaleS + 1) * time.Second)
	n.ReaderOpened(backendKey(n))
	if err := n.SweepOrphans(); err != nil {
		t.Fatal(err)
	}
	if _, open := labelOf(t, n, id); !open {
		t.Fatal("closed within the grace of the reader's return")
	}
	n.graceStarts(backendKey(n), time.Now().Unix()-StaleS-1)
	if err := n.SweepOrphans(); err != nil {
		t.Fatal(err)
	}
	if label, open := labelOf(t, n, id); open || label != Withdrawn {
		t.Fatalf("%q open %v", label, open)
	}
}
