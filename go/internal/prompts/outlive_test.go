package prompts

import (
	"context"
	"testing"
	"time"
)

// outlived is an open question of command whose call's hour ran out, its agent waiting at its dialog while *atDialog.
func outlived(t *testing.T, e *Env, command string, atDialog *bool) *Block {
	t.Helper()
	register(t, e)
	e.AtDialog = func(string) bool { return *atDialog }
	q, err := e.permissionQuestion(backendKey(e), HookSource, "Bash", map[string]any{"command": command})
	if err != nil {
		t.Fatal(err)
	}
	q.setAsk("key of "+command, -1)
	ctx, cancel := context.WithTimeout(context.Background(), 4*refreshInTests)
	defer cancel()
	const untilTheAgentMovesOn = true
	if _, answered, err := e.raise(ctx, q, untilTheAgentMovesOn); err != nil || answered {
		t.Fatalf("answered %v, %v", answered, err)
	}
	b := waitOpen(t, e, command)
	if b.Answerable {
		t.Fatal("a question no call waits on is answerable")
	}
	return b
}

// sweepPastGrace sweeps as if StaleS had passed since the question's call ended and e started.
func sweepPastGrace(t *testing.T, e *Env) {
	t.Helper()
	e.Started = time.Now().Add(-(StaleS + 1) * time.Second)
	e.graceStarts(backendKey(e), time.Now().Unix()-StaleS-1)
	if err := e.SweepOrphans(); err != nil {
		t.Fatal(err)
	}
}

// A question whose call's hour ran out stands, answerable in the terminal only, as long as its agent waits at its own dialog, also under
// the daemon that starts next, and ends with that wait.
func TestAQuestionPastItsHourStandsWhileTheAgentWaits(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	atDialog := true
	b := outlived(t, e, "make", &atDialog)
	_ = refusal(t, mustErr(answers(e, b.Fingerprint, "allow")), "refused")
	sweepPastGrace(t, e)
	n := nextDaemon(e)
	n.AtDialog = e.AtDialog
	sweepPastGrace(t, n)
	if _, open := labelOf(t, n, b.ID); !open {
		t.Fatal("it left while the agent waits")
	}
	atDialog = false
	sweepPastGrace(t, n)
	if label, open := labelOf(t, n, b.ID); open || label != "Answered in the terminal" {
		t.Fatalf("%q open %v", label, open)
	}
}

// A question taken over by the daemon that came back ends with the hook's own hour, which closes the connection: it stands too.
func TestAQuestionWhoseHookGaveUpAfterAnHourStands(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if _, _, err := e.AskPermission(ctx, backendKey(e), "key-1", "Bash", map[string]any{"command": "make"}); err != nil {
			t.Error(err)
		}
	}()
	b := waitOpen(t, e, "make")
	if _, err := e.DB.Exec("UPDATE p_7031.prompt_blocks SET first_seen = first_seen - ? WHERE id = ?", HookWaitS, b.ID); err != nil {
		t.Fatal(err)
	}
	cancel()
	<-done
	if _, open := labelOf(t, e, b.ID); !open {
		t.Fatal("it left with its hook, though its hour was over")
	}
}

// The agent's next question does not wait behind one that can only be answered in the terminal: it takes its place.
func TestANewQuestionTakesThePlaceOfOnePastItsHour(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	atDialog := true
	old := outlived(t, e, "make", &atDialog)
	call, b := ask(t, e, "go vet ./...")
	if _, open := labelOf(t, e, old.ID); open || !b.Answerable {
		t.Fatalf("the old one is open %v, the new one answerable %v", open, b.Answerable)
	}
	if _, err := answers(e, b.Fingerprint, "allow"); err != nil {
		t.Fatal(err)
	}
	reply(t, call)
}

// A daemon that was down when the hour ended finds the row as it left it: the question stands all the same while the agent waits.
func TestAQuestionWhoseHourEndedWithNoDaemonStands(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	atDialog := true
	b := outlived(t, e, "make", &atDialog)
	if _, err := e.DB.Exec("UPDATE p_7031.prompt_blocks SET answerable = 1 WHERE id = ?", b.ID); err != nil {
		t.Fatal(err)
	}
	n := nextDaemon(e)
	n.AtDialog = e.AtDialog
	sweepPastGrace(t, n)
	if _, open := labelOf(t, n, b.ID); !open || waitOpen(t, n, "make").Answerable {
		t.Fatalf("open %v, or still answerable here", open)
	}
}
