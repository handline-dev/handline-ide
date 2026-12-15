package prompts

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

// said is a row's answer_label and answered_at, as an answer wrote them.
func said(t *testing.T, e *Env, id int64) string {
	t.Helper()
	var s, at any
	if err := e.DB.QueryRow("SELECT answer_label, answered_at FROM prompt_blocks WHERE id = ?", id).Scan(&s, &at); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprint(s, " ", at)
}

func settledAs(t *testing.T, err error, label, by any) {
	t.Helper()
	re := refusal(t, err, "refused")
	p, _ := re.Data["prompt"].(map[string]any)
	if re.Data["gate"] != "prompt_settled" || p["answer_label"] != label || p["answer_by"] != by {
		t.Fatalf("want prompt_settled ending %v by %v: %v", label, by, re.Data)
	}
}

func TestAnAnswerToASettledPromptIsRefusedWithHowItEndedAndWritesNothing(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)
	call, b := ask(t, e, "go vet ./...")
	if _, err := answers(e, b.Fingerprint, "allow"); err != nil {
		t.Fatal(err)
	}
	reply(t, call)
	before := said(t, e, b.ID)
	settledAs(t, mustErr(answers(e, b.Fingerprint, "deny")), "Allowed", "casey")
	if after := said(t, e, b.ID); after != before {
		t.Fatalf("a refused answer wrote on the row: %s, was %s", after, before)
	}
	_ = refusal(t, mustErr(answers(e, "never-raised", "allow")), "not_found")

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		_, _, _ = e.AskPermission(ctx, backendKey(e), "key-1", "Bash", map[string]any{"command": "make"})
		close(done)
	}()
	w := waitOpen(t, e, "make")
	cancel()
	<-done
	settledAs(t, mustErr(answers(e, w.Fingerprint, "allow")), Withdrawn, nil)
}

// stoppedWith leaves backend's hook ask k open with no call waiting, as a daemon that stopped under it leaves it.
func stoppedWith(t *testing.T, e *Env, k, command string) *Block {
	t.Helper()
	stop := make(chan struct{})
	e.Stopping = stop
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		_, _, _ = e.AskPermission(ctx, backendKey(e), k, "Bash", map[string]any{"command": command})
		close(done)
	}()
	b := waitOpen(t, e, command)
	close(stop)
	cancel()
	<-done
	if _, open := labelOf(t, e, b.ID); !open {
		t.Fatal("the stopping daemon closed the row")
	}
	return b
}

func TestAnAnswerInTheGapAfterARestartIsDeliveredOnceTheCallTakesTheRowBack(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)
	b := stoppedWith(t, e, "k1", "make test")
	n := nextDaemon(e)
	n.TakeBack = hangWait
	answered := make(chan error, 1)
	go func() { _, err := answers(n, b.Fingerprint, "allow"); answered <- err }()
	time.Sleep(3 * takeBackPoll) // the answer waits: no call has the row yet
	select {
	case err := <-answered:
		t.Fatalf("answered with no call to take it: %v", err)
	default:
	}
	type result struct {
		d  Decision
		ok bool
	}
	asked := make(chan result, 1)
	go func() {
		d, ok, _ := n.AskPermission(context.Background(), backendKey(n), "k1", "Bash", map[string]any{"command": "make test"})
		asked <- result{d, ok}
	}()
	if err := <-answered; err != nil {
		t.Fatal(err)
	}
	if r := <-asked; !r.ok || !r.d.Allow {
		t.Fatalf("the call that took the row back got %+v", r)
	}
}

func TestARowNoCallTakesBackClosesAsWithdrawnAndTheAnswerIsSettled(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)
	b := stoppedWith(t, e, "k2", "make lint")
	n := nextDaemon(e)
	n.TakeBack = 3 * takeBackPoll
	settledAs(t, mustErr(answers(n, b.Fingerprint, "allow")), Withdrawn, nil)
	if label, open := labelOf(t, n, b.ID); open || label != Withdrawn {
		t.Fatalf("the row is %q, open %v", label, open)
	}
}

func TestTwoAnswersAtOnceDeliverOnceAndTheOtherIsSettled(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)
	call, b := ask(t, e, "rm -rf dist")
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, choice := range []string{"allow", "deny"} {
		wg.Add(1)
		go func() { defer wg.Done(); _, errs[i] = answers(e, b.Fingerprint, choice) }()
	}
	wg.Wait()
	r := reply(t, call)
	won := map[string]int{"allow": 0, "deny": 1}[fmt.Sprint(r["behavior"])]
	if errs[won] != nil {
		t.Fatalf("the delivered answer failed: %v", errs[won])
	}
	label := map[int]string{0: "Allowed", 1: "Denied"}[won]
	settledAs(t, errs[1-won], label, "casey")
	var ok int
	if err := e.DB.QueryRow("SELECT answer_ok FROM prompt_blocks WHERE id = ?", b.ID).Scan(&ok); err != nil || ok != 1 {
		t.Fatalf("the answer that sent nothing wrote over the delivered one: answer_ok %d %v", ok, err)
	}
}

type ownerAuth struct{}

func (ownerAuth) AgentOf(int) string         { return "" }
func (ownerAuth) SessionsReadable() error    { return nil }
func (ownerAuth) FounderKeyOK(k string) bool { return k == "founder" }

func TestAWaitingAnswerHoldsUpNoOtherCallOnItsConnection(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)
	b := stoppedWith(t, e, "k3", "make build")
	n := nextDaemon(e)
	n.TakeBack = 5 * time.Second // the other call's reply comes well before; held up, it comes after
	cl, sv := net.Pipe()
	srv := rpc.NewServer(ownerAuth{}, "abc1234", 7, "local", func(string, ...any) {})
	srv.DB = n.DB
	Register(srv, n)
	served := make(chan struct{})
	go func() { srv.Serve(rpc.NewLineTransport(sv), 0); sv.Close(); close(served) }()
	defer func() { cl.Close(); <-served }() // the waiting answer reads the board until its connection ends
	if err := cl.SetDeadline(time.Now().Add(hangWait)); err != nil {
		t.Fatal(err)
	}
	go func() {
		for _, line := range []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"t/1","protocol":1,"key":"founder"}}`,
			fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"prompt.answer","params":{"agent":%q,"prompt":%q,"choice":"allow","request_id":"a1"}}`,
				backendKey(n), b.Fingerprint),
			fmt.Sprintf(`{"jsonrpc":"2.0","id":3,"method":"prompt.answer","params":{"agent":%q,"prompt":"nope","choice":"allow","request_id":"a2"}}`,
				backendKey(n))} {
			if _, err := cl.Write([]byte(line + "\n")); err != nil {
				return
			}
		}
	}()
	r := bufio.NewReader(cl)
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(line, &m); err != nil {
			t.Fatal(err)
		}
		switch m["id"] {
		case float64(2):
			t.Fatalf("the waiting answer came back first: %s", line)
		case float64(3):
			return
		}
	}
}

// A row an older daemon marked answered when its answer reached no call is still open to an answer.
func TestAFailedAnswerAnOlderDaemonWroteLeavesTheRowOpen(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)
	call, b := ask(t, e, "make dist")
	if _, err := e.DB.Exec("UPDATE prompt_blocks SET answered_at = 1, answer_ok = 0 WHERE id = ?", b.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := answers(e, b.Fingerprint, "allow"); err != nil {
		t.Fatal(err)
	}
	if r := reply(t, call); r["behavior"] != "allow" {
		t.Fatalf("%v", r)
	}
}
