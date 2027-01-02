package chatwrites

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/supervisor"
)

// typedRig is a rig whose delivery types at once (typesNow), so a person's message to a terminal agent is held until typed.
func typedRig(t *testing.T) *rig {
	was := typesNow
	typesNow = func(*supervisor.Env) bool { return true }
	t.Cleanup(func() { typesNow = was })
	return newRig(t)
}

// typeSoon marks the newest message to agent typed shortly after it was written, as the delivery would.
func (r *rig) typeSoon(agent string) { r.typeAfter(agent, 0) }

// typeAfter is typeSoon for the first message newer than after.
func (r *rig) typeAfter(agent string, after int64) {
	go func() {
		for i := 0; i < 200; i++ {
			var rid int64
			if r.db.QueryRow("SELECT id FROM requests WHERE target = ? AND id > ? ORDER BY id DESC LIMIT 1", agent, after).Scan(&rid) == nil {
				time.Sleep(50 * time.Millisecond)
				_, _ = db.MarkSent(r.db, db.RequestOp(rid), "", nil)
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
}

// The founder's message to a terminal agent answers once it is typed; past the limit an untyped one is taken back and the call is refused.
func TestAPersonsMessageToATerminalAgentAnswersOnceTypedAndIsTakenBackAtTheLimit(t *testing.T) {
	r := typedRig(t)
	srv := r.server("")
	r.typeSoon(r.k("alice"))
	if res := r.result(r.one(srv, "chat.send", `{"agent":"alice","body":"hi","request_id":"ty1"}`)); res["request"] == nil {
		t.Fatalf("answered with the request: %v", res)
	}
	var delivered bool
	r.db.QueryRow("SELECT delivered_at IS NOT NULL FROM requests WHERE target = ? ORDER BY id DESC LIMIT 1", r.k("alice")).Scan(&delivered)
	if !delivered {
		t.Fatal("answered before it was typed")
	}

	typeWait = 50 * time.Millisecond
	defer func() { typeWait = 0 }()
	m := r.one(srv, "chat.send", `{"agent":"bob","body":"anyone?","request_id":"ty2"}`)
	r.refusedWith(m, "state")
	if msg := m["error"].(map[string]any)["message"].(string); !strings.Contains(msg, "was not typed into "+addr.Ref(r.k("bob"))+"'s session in time, so it was taken back") {
		t.Fatalf("%q", msg)
	}
	var state string
	r.db.QueryRow("SELECT state FROM requests WHERE target = ? ORDER BY id DESC LIMIT 1", r.k("bob")).Scan(&state)
	if state != "withdrawn" {
		t.Fatalf("taken back, not left to be typed later: %s", state)
	}
	typeWait = 0
	r.typeAfter(r.k("bob"), r.newest(r.k("bob")))
	if again := r.result(r.one(srv, "chat.send", `{"agent":"bob","body":"anyone?","request_id":"ty2"}`)); again["replayed"] != nil {
		t.Fatalf("a retry sends it anew: %v", again)
	}
}

// A message taken back because its sender's connection dropped goes with the first retry of that call, once only, with the command output it
// carried; one the person took back does not.
func TestARetryAfterALostConnectionSendsTheMessage(t *testing.T) {
	r := typedRig(t)
	typeWait = time.Minute
	defer func() { typeWait = 0 }()
	srv := r.server("")
	bob := r.k("bob")
	command, err := db.AddRequest(r.db, db.NewRequest{Requester: actor.OwnerKey, Target: bob, Body: "!make", Kind: "say", State: "done"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cmdruns.StartWith(r.db, cmdruns.BangBlock(command), "%1", bob, "make", 1000, nil); err != nil {
		t.Fatal(err)
	}
	noWindow := func() (map[string]term.PaneRun, func(string) bool) { return map[string]term.PaneRun{}, nil }
	if err := cmdruns.Settle(r.db, noWindow, cmdruns.Now(), cmdruns.Telling(nil)); err != nil {
		t.Fatal(err)
	}
	const params = `{"agent":"bob","body":"still there?","request_id":"lost1"}`
	cl, sv := net.Pipe()
	done := make(chan struct{})
	go func() { srv.Serve(rpc.NewLineTransport(sv), 0); sv.Close(); close(done) }()
	if err := cl.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprintln(cl, `{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"t","protocol":1,"key":"founder"}}`); err != nil {
		t.Fatal(err)
	}
	if _, err := bufio.NewReader(cl).ReadBytes('\n'); err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprintf(cl, `{"jsonrpc":"2.0","id":2,"method":"chat.send","params":%s}`+"\n", params); err != nil {
		t.Fatal(err)
	}
	for i := 0; r.newest(bob) == command; i++ {
		if i == 500 {
			t.Fatal("the message was never written")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cl.Close()
	<-done

	first := r.newest(bob)
	for i := 0; r.state(first) != "withdrawn"; i++ {
		if i == 500 {
			t.Fatalf("not taken back when its sender hung up: %s", r.state(first))
		}
		time.Sleep(10 * time.Millisecond)
	}
	r.typeAfter(bob, first)
	sent := r.result(r.one(srv, "chat.send", params))
	if int64(sent["request"].(float64)) == first || sent["replayed"] != nil {
		t.Fatalf("the retry did not send the message anew: %v", sent)
	}
	if with, err := cmdruns.Carried(r.db, int64(sent["request"].(float64))); err != nil || !strings.Contains(with, "`make`, stopped") {
		t.Fatalf("the retry left out the command run before it: %q %v", with, err)
	}
	if again := r.result(r.one(srv, "chat.send", params)); again["request"] != sent["request"] || again["replayed"] != true {
		t.Fatalf("a second retry sent it once more: %v", again)
	}
	if _, err := db.CloseIfQueued(r.db, int64(sent["request"].(float64)), "withdrawn", ""); err != nil {
		t.Fatal(err)
	}
	m := r.one(srv, "chat.send", params)
	r.refusedWith(m, "state")
	if msg := m["error"].(map[string]any)["message"]; msg != "this message was taken back before it was sent; send it again if you still want it to go" {
		t.Fatalf("%q", msg)
	}
}

// newest is the id of the newest message to agent.
func (r *rig) newest(agent string) int64 {
	return int64(r.count("SELECT COALESCE(MAX(id), 0) FROM requests WHERE target = ?", agent))
}

// An agent's message (hl reply) is not held: it stays queued until the target takes it.
func TestAnAgentsMessageIsNotHeldUntilTyped(t *testing.T) {
	r := typedRig(t)
	typeWait = time.Hour
	defer func() { typeWait = 0 }()
	rid, err := db.AddRequest(r.db, db.NewRequest{Requester: r.k("alice"), Target: r.k("bob"), Body: "hello", Kind: "say"})
	if err != nil {
		t.Fatal(err)
	}
	w := &writes{e: r.env}
	start := time.Now()
	got, err := w.awaitTyped(&rpc.Conn{Caller: rpc.Caller{Role: "agent", Kind: "agent"}}, map[string]any{"request": rid}, nil)
	if err != nil || got.(map[string]any)["request"] != rid || time.Since(start) > time.Second {
		t.Fatalf("answered at once: %v %v", got, err)
	}
}
