package chatwrites

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/agentctl/delivery"
	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/supervisor"
)

// fakeSessions is the structured sessions as chat.send sees them: bob has one, alice is a terminal agent. busy makes a queue message wait, and
// echo confirms what is written.
type fakeSessions struct {
	mu      sync.Mutex
	r       *rig
	busy    bool
	busyFor map[string]bool // agents with a turn running, besides the one busy covers
	echo    bool
	sent    []string
	held    map[string]string // the text of a message that waits, by its operation
	written [][2]string       // the agent and the operation of each message not echoed yet
}

func (f *fakeSessions) Structured(a string) bool { return a != f.r.k("alice") }
func (f *fakeSessions) Live(a string) bool       { return a != f.r.k("alice") }

func (f *fakeSessions) Send(a, op, text string, d delivery.Delivery) (delivery.Receipt, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r := delivery.Receipt{Op: op, UUID: delivery.UUIDFor(op), State: delivery.Sent}
	if d == delivery.Queue && (f.busy || f.busyFor[a]) {
		if f.held == nil {
			f.held = map[string]string{}
		}
		f.held[op], r.State = text, delivery.Queued
		return r, nil
	}
	f.sent = append(f.sent, text)
	if f.echo {
		r.State = delivery.Confirmed
	} else {
		f.written = append(f.written, [2]string{a, op})
	}
	return r, nil
}

func (f *fakeSessions) Promote(a, op string) (delivery.Receipt, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r := delivery.Receipt{Op: op, UUID: delivery.UUIDFor(op), State: delivery.Queued}
	err := f.r.env.WriteHeld(a, op, func() error {
		f.sent, r.State = append(f.sent, f.held[op]), delivery.Sent
		f.written = append(f.written, [2]string{a, op})
		return nil
	})
	return r, err
}

// confirmAll is the CLI echoing every message written so far.
func (f *fakeSessions) confirmAll() {
	f.mu.Lock()
	written := f.written
	f.written = nil
	f.mu.Unlock()
	for _, w := range written {
		if err := f.r.env.SessionConfirmed(f.r.db, w[0], w[1]); err != nil {
			f.r.t.Error(err)
		}
	}
}

func sessionRig(t *testing.T) (*rig, *fakeSessions, *rpc.Server) {
	r := newRig(t)
	f := &fakeSessions{r: r}
	r.env.Agents = f
	return r, f, r.server("")
}

func send(body, rid, extra string) string {
	return fmt.Sprintf(`{"agent":"bob","body":%q,"request_id":%q%s}`, body, rid, extra)
}

// receiptOf is the receipt of a result, whose uuid is the one derived from the request's operation.
func receiptOf(t *testing.T, res map[string]any) map[string]any {
	t.Helper()
	rc, ok := res["receipt"].(map[string]any)
	if !ok {
		t.Fatalf("no receipt in %v", res)
	}
	if rc["uuid"] != delivery.UUIDFor(dbpkg.RequestOp(int64(res["request"].(float64)))) {
		t.Fatalf("receipt uuid %v is not the operation's", rc["uuid"])
	}
	return rc
}

func (r *rig) delivered(rid int64) (delivered, typed bool) {
	r.t.Helper()
	return r.count("SELECT COUNT(*) FROM requests WHERE id = ? AND delivered_at IS NOT NULL", rid) == 1,
		r.count("SELECT COUNT(*) FROM requests WHERE id = ? AND typed_at IS NOT NULL", rid) == 1
}

func TestCodexChatControlsUseTheStoredStateAfterRestart(t *testing.T) {
	r := newRig(t)
	server := r.server("")
	var typed []string
	refuseWrite := false
	config := t.TempDir()
	env := agent.DeliverEnv{
		Where:    func(string) (agent.Place, error) { return agent.Place{Config: config, Cwd: config}, nil },
		TurnIdle: func(string) bool { return false },
		TypeIn: func(_, text string) error {
			if refuseWrite {
				return delivery.BeforeWrite(errors.New("terminal is temporarily unavailable"))
			}
			typed = append(typed, text)
			return nil
		},
		WriteHeld: r.env.WriteHeld,
	}
	r.env.Agents = codex.Driver{}.Deliver(env)
	queue := func(text, key string) int64 {
		result := r.result(r.one(server, "chat.send", send(text, key, "")))
		if receiptOf(t, result)["state"] != "queued" {
			t.Fatalf("expected queued: %v", result)
		}
		return int64(result["request"].(float64))
	}
	cancel := queue("take this back", "cancel")
	promote := queue("send this now", "promote")
	// The old port's memory is gone. ResumeSends runs against the same DB and a new port.
	r.env.Agents = codex.Driver{}.Deliver(env)
	if err := r.env.ResumeSends(r.db, r.k("bob"), nil); err != nil {
		t.Fatal(err)
	}
	if len(typed) != 0 {
		t.Fatalf("restart typed into a running turn: %v", typed)
	}
	r.result(r.one(server, "chat.cancel", fmt.Sprintf(`{"request":%d,"request_id":"cancel-now"}`, cancel)))
	refuseWrite = true
	if result := r.one(server, "chat.send_now", fmt.Sprintf(`{"request":%d,"request_id":"failed-send-now"}`, promote)); result["error"] == nil {
		t.Fatalf("refused typing succeeded: %v", result)
	}
	refuseWrite = false
	result := r.result(r.one(server, "chat.send_now", fmt.Sprintf(`{"request":%d,"request_id":"send-now"}`, promote)))
	if receipt, _ := result["receipt"].(map[string]any); receipt["state"] != "sent" {
		t.Fatalf("send now: %v", result)
	}
	if len(typed) != 1 || !strings.Contains(typed[0], "send this now") {
		t.Fatalf("typed %v", typed)
	}
	if delivered, markedTyped := r.delivered(promote); !delivered || !markedTyped {
		t.Fatalf("sent message recorded as delivered=%v typed=%v", delivered, markedTyped)
	}
}

func TestAMessageToAnIdleStructuredAgentIsWrittenAtOnceAndAnswersItsReceipt(t *testing.T) {
	t.Parallel()
	r, f, s := sessionRig(t)
	res := r.result(r.one(s, "chat.send", send("idle hello", "d1", "")))
	if rc := receiptOf(t, res); rc["state"] != "sent" {
		t.Fatalf("written: %v", rc)
	}
	rid := int64(res["request"].(float64))
	if d, ty := r.delivered(rid); !d || !ty || len(f.sent) != 1 {
		t.Fatalf("delivered and typed once: %v %v %v", d, ty, f.sent)
	}
	f.echo = true
	if rc := receiptOf(t, r.result(r.one(s, "chat.send", send("again", "d2", `,"delivery":"now"`)))); rc["state"] != "confirmed" {
		t.Fatalf("an echo that came with the write: %v", rc)
	}
}

func TestAWorkingAgentQueuesByDefaultAndNowJoinsTheTurn(t *testing.T) {
	t.Parallel()
	r, f, s := sessionRig(t)
	f.busy = true
	res := r.result(r.one(s, "chat.send", send("later", "d1", "")))
	if rc := receiptOf(t, res); rc["state"] != "queued" {
		t.Fatalf("held: %v", rc)
	}
	rid := int64(res["request"].(float64))
	if d, ty := r.delivered(rid); d || ty || len(f.sent) != 0 {
		t.Fatalf("a held message is not delivered: %v %v %v", d, ty, f.sent)
	}
	if rc := receiptOf(t, r.result(r.one(s, "chat.send", send("by word", "d2", `,"delivery":"queue"`)))); rc["state"] != "queued" {
		t.Fatal(rc)
	}
	if rc := receiptOf(t, r.result(r.one(s, "chat.send", send("now", "d3", `,"delivery":"now"`)))); rc["state"] != "sent" {
		t.Fatalf("now is written at once: %v", rc)
	}
	e := r.one(s, "chat.send", send("x", "d4", `,"delivery":"later"`))["error"].(map[string]any)
	if data := e["data"].(map[string]any); data["code"] != "bad_request" || data["field"] != "delivery" {
		t.Fatalf("another word: %v", e)
	}
}

func TestARepeatAnswersTheReceiptAsItIsNowAndOtherParamsAreRefused(t *testing.T) {
	t.Parallel()
	r, f, s := sessionRig(t)
	first := r.result(r.one(s, "chat.send", send("repeat", "d1", "")))
	if receiptOf(t, first)["state"] != "sent" {
		t.Fatal(first)
	}
	f.confirmAll()
	again := r.result(r.one(s, "chat.send", send("repeat", "d1", "")))
	if again["replayed"] != true || again["request"] != first["request"] || receiptOf(t, again)["state"] != "confirmed" || len(f.sent) != 1 {
		t.Fatalf("the receipt now, nothing written again: %v %v", again, f.sent)
	}
	e := r.one(s, "chat.send", send("other", "d1", ""))["error"].(map[string]any)
	if data := e["data"].(map[string]any); data["code"] != "bad_request" || data["field"] != "request_id" {
		t.Fatalf("same id, other params: %v", e)
	}
}

func TestAMessageNotWrittenAgainIsUnknownAndANewIdIsANewOperation(t *testing.T) {
	t.Parallel()
	r, f, s := sessionRig(t)
	first := r.result(r.one(s, "chat.send", send("in flight", "crash-1", "")))
	rid := int64(first["request"].(float64))
	if err := dbpkg.MarkUnsure(r.db, dbpkg.RequestOp(rid), dbpkg.SendStays); err != nil {
		t.Fatal(err)
	}
	again := r.result(r.one(s, "chat.send", send("in flight", "crash-1", "")))
	if again["replayed"] != true || receiptOf(t, again)["state"] != "unknown" || len(f.sent) != 1 {
		t.Fatalf("unknown, and not written again: %v", again)
	}
	fresh := r.result(r.one(s, "chat.send", send("in flight", "crash-2", "")))
	if fresh["request"] == first["request"] || receiptOf(t, fresh)["state"] != "sent" || len(f.sent) != 2 {
		t.Fatalf("a new operation: %v", fresh)
	}
}

func TestCancelWithdrawsAQueuedMessageWithoutConfirmAndARetryOfItIsRefused(t *testing.T) {
	t.Parallel()
	r, f, s := sessionRig(t)
	f.busy = true
	res := r.result(r.one(s, "chat.send", send("take me back", "d1", "")))
	rid := int64(res["request"].(float64))
	r.result(r.one(s, "chat.cancel", fmt.Sprintf(`{"request":%d,"request_id":"c1"}`, rid)))
	var state string
	r.db.QueryRow("SELECT state FROM requests WHERE id = ?", rid).Scan(&state)
	if _, err := f.Promote(r.k("bob"), dbpkg.RequestOp(rid)); state != "withdrawn" || err != nil || len(f.sent) != 0 {
		t.Fatalf("withdrawn, and its session drops it: %s %v %v", state, err, f.sent)
	}
	r.refusedWith(r.one(s, "chat.send", send("take me back", "d1", "")), "state")
}

func TestAnotherPersonsHeldMessageIsNotTheCallersToCancelOrSendNow(t *testing.T) {
	t.Parallel()
	r, f, s := sessionRig(t)
	f.busy = true
	res := r.result(r.one(s, "chat.send", send("p2 wrote this", "d1", "")))
	rid := int64(res["request"].(float64))
	_, _ = store.ExecRequests(r.db, "UPDATE @requests SET requester = 'p2' WHERE id = ?", rid)
	if e, _ := r.one(s, "chat.cancel", fmt.Sprintf(`{"request":%d,"request_id":"c1"}`, rid))["error"].(map[string]any); e == nil ||
		!strings.Contains(fmt.Sprint(e["message"]), "no message") { // another person's chat with an agent is theirs to read
		t.Fatalf("cancel of another person's message: %v", e)
	}
	r.one(s, "chat.send_now", fmt.Sprintf(`{"request":%d,"request_id":"n1"}`, rid))
	if row, _ := dbpkg.GetRequest(r.db, rid); row.SendState() != dbpkg.SendHeld || len(f.sent) != 0 {
		t.Fatalf("still held, neither withdrawn nor written: %+v %v", row, f.sent)
	}
}

func TestCancelOfAWrittenMessageNeedsTheConfirm(t *testing.T) {
	t.Parallel()
	r, f, s := sessionRig(t)
	res := r.result(r.one(s, "chat.send", send("too late", "d1", "")))
	rid := int64(res["request"].(float64))
	r.refusedWith(r.one(s, "chat.cancel", fmt.Sprintf(`{"request":%d,"request_id":"c1"}`, rid)), "confirm")
	// a message the session wrote while the person was deciding is written too: the cancel asks for the confirm
	f.busy = true
	held := int64(r.result(r.one(s, "chat.send", send("race", "d2", "")))["request"].(float64))
	if _, err := f.Promote(r.k("bob"), dbpkg.RequestOp(held)); err != nil {
		t.Fatal(err)
	}
	r.refusedWith(r.one(s, "chat.cancel", fmt.Sprintf(`{"request":%d,"request_id":"c2"}`, held)), "confirm")
	if d, ty := r.delivered(held); !d || !ty {
		t.Fatalf("marked as written: %v %v", d, ty)
	}
}

func TestCancelOfAMessageNotYetSeenToArriveTellsTheAgentToStop(t *testing.T) {
	t.Parallel()
	r, f, s := sessionRig(t)
	rid := int64(r.result(r.one(s, "chat.send", send("stop me", "d1", "")))["request"].(float64))
	r.result(r.one(s, "chat.cancel", fmt.Sprintf(`{"request":%d,"confirm":true,"request_id":"c2"}`, rid)))
	if r.count("SELECT COUNT(*) FROM events WHERE kind = 'request_reason' AND json_extract(payload, '$.request_id') = ? AND json_extract(payload, '$.reason') = ?", rid, supervisor.CancelVerdict) != 1 {
		t.Fatal("closed as rejected with the cancel verdict")
	}
	row, _ := dbpkg.GetRequest(r.db, rid)
	if typed, why, err := r.env.NotifyCancelled(r.db, row, supervisor.CancelVerdict); !typed || err != nil || len(f.sent) != 2 || !strings.Contains(f.sent[1], "cancel") {
		t.Fatalf("the agent is told to stop (the telling itself waits for a wired daemon): %v %q %v %q", typed, why, err, f.sent)
	}
	r.settledAs(r.one(s, "chat.cancel", fmt.Sprintf(`{"request":%d,"confirm":true,"request_id":"c3"}`, rid)), "cancelled", settledSame)
}

func TestCancelOfAMessageTheSessionHasIsAnsweredAsSent(t *testing.T) {
	t.Parallel()
	r, f, s := sessionRig(t)
	rid := int64(r.result(r.one(s, "chat.send", send("stop me", "d1", "")))["request"].(float64))
	f.confirmAll()
	r.settledAs(r.one(s, "chat.cancel", fmt.Sprintf(`{"request":%d,"confirm":true,"request_id":"c1"}`, rid)), "sent", settledOther)
}

func TestSendNowWritesAQueuedMessageAndRefusesAnyOther(t *testing.T) {
	t.Parallel()
	r, f, s := sessionRig(t)
	f.busy = true
	rid := int64(r.result(r.one(s, "chat.send", send("go now", "d1", "")))["request"].(float64))
	res := r.result(r.one(s, "chat.send_now", fmt.Sprintf(`{"request":%d,"request_id":"n1"}`, rid)))
	if res["receipt"].(map[string]any)["state"] != "sent" || len(f.sent) != 1 {
		t.Fatalf("written now: %v %v", res, f.sent)
	}
	if d, ty := r.delivered(rid); !d || !ty {
		t.Fatalf("delivered and typed: %v %v", d, ty)
	}
	r.refusedWith(r.one(s, "chat.send_now", fmt.Sprintf(`{"request":%d,"request_id":"n2"}`, rid)), "state")
}

func TestATerminalAgentAcceptsDeliveryAndHasNoReceipt(t *testing.T) {
	t.Parallel()
	r, _, s := sessionRig(t)
	res := r.result(r.one(s, "chat.send", `{"agent":"alice","body":"to a terminal","request_id":"d1","delivery":"now"}`))
	if _, has := res["receipt"]; has || res["accepted"] != true {
		t.Fatalf("no receipt: %v", res)
	}
	if again := r.result(r.one(s, "chat.send", `{"agent":"alice","body":"to a terminal","request_id":"d1","delivery":"now"}`)); again["receipt"] != nil {
		t.Fatalf("nor on a repeat: %v", again)
	}
}
