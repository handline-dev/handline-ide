package supervisor

import (
	"bufio"
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

type founderAuth struct{}

func (founderAuth) AgentOf(int) string       { return "" }
func (founderAuth) FounderKeyOK(string) bool { return true }
func (founderAuth) SessionsReadable() error  { return nil }

// heldLife is a Lifecycle whose starts wait until release is closed.
type heldLife struct {
	fakeLife
	entered, release chan struct{}
}

func (l *heldLife) StartForWork(db.Q, string) string {
	l.entered <- struct{}{}
	<-l.release
	return "started"
}

// addsComment is the reply to the founder's comment on task 1, sent while the start its tell needs is held.
func (r *rig) addsComment(params string) map[string]any {
	r.t.Helper()
	RunInline = false
	r.t.Cleanup(func() { RunInline = true })
	life := &heldLife{entered: make(chan struct{}, 8), release: make(chan struct{})}
	r.Lifecycle = life
	s := rpc.NewServer(founderAuth{}, "x", store.LatestVersion(), "local", func(string, ...any) {})
	s.DB = r.DB
	taskwrites.Register(s, r.home, r.Env, nil, nil)
	cl, sv := net.Pipe()
	done := make(chan struct{})
	go func() { s.Serve(rpc.NewLineTransport(sv), 0); sv.Close(); close(done) }()
	r.t.Cleanup(func() { close(life.release); cl.Close(); <-done; r.Wait() })
	r.must(cl.SetDeadline(time.Now().Add(30 * time.Second)))
	rd := bufio.NewReader(cl)
	var m map[string]any
	for _, line := range []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"t","protocol":1,"key":"k"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"task.comment.add","params":` + params + `}`} {
		if _, err := cl.Write([]byte(line + "\n")); err != nil {
			r.t.Fatal(err)
		}
		b, err := rd.ReadBytes('\n')
		if err != nil {
			r.t.Fatalf("no answer while the start is held: %v", err)
		}
		m = nil
		r.must(json.Unmarshal(b, &m))
	}
	select {
	case <-life.entered:
	case <-time.After(30 * time.Second):
		r.t.Fatal("the comment's tell started no session")
	}
	return m
}

// A comment answers once it is kept, with its tell's row, while the session it wakes is still starting.
func TestACommentAnswersWhileTheSessionItWakesIsStillStarting(t *testing.T) {
	r := newRig(t)
	tid := r.newTask(r.k("bob"), r.k("alice"), "job")
	m := r.addsComment(`{"task":1,"text":"mind the cache","request_id":"c1"}`)
	if m["result"] == nil || tid != 1 {
		t.Fatalf("%v", m)
	}
	var n int
	r.must(r.DB.QueryRow(r.sql("SELECT COUNT(*) FROM requests WHERE target = 'bob' AND kind = 'say' AND state = 'queued' AND delivered_at IS NULL")).Scan(&n))
	if n != 1 {
		t.Fatalf("%d tells are kept, want 1", n)
	}
}

// So does the founder's comment that answers an agent's turn and gives the task back to it.
func TestACommentThatAnswersATurnDoesNotWaitForTheSessionItWakes(t *testing.T) {
	r := newRig(t)
	tid := r.newTask(r.k("bob"), r.k("alice"), "job")
	r.must(db.PushTurn(r.DB, tid, db.Turn{Agent: r.k("human"), By: r.k("bob"), Since: 1}))
	if m := r.addsComment(`{"task":1,"text":"the first","request_id":"c1"}`); m["result"] == nil {
		t.Fatalf("%v", m)
	}
	if acting, err := db.Acting(r.DB, tid); err != nil || acting != r.k("bob") {
		t.Fatalf("T1 is %s's: %v", acting, err)
	}
}
