package rpc

import (
	"bufio"
	"errors"
	"net"
	"testing"
	"time"
)

func TestTallyCountsByMethodAndClientLongestFirst(t *testing.T) {
	var tl Tally
	tl.add("agents.list", "app", 2*time.Second, errors.New("database is locked (5)"))
	tl.add("agents.list", "app", time.Second, errors.New("not found"))
	tl.add("agents.list", "hl", time.Second, nil)
	tl.add("tasks.list", "", 500*time.Millisecond, nil)
	got := tl.Take()
	if len(got) != 3 || got[0] != (TallyLine{Method: "agents.list", Client: "app", N: 2, Took: 3 * time.Second, Max: 2 * time.Second, Locked: 1}) || got[2].Client != "?" {
		t.Fatalf("%+v", got)
	}
	if l := Line(got, 2); l != "4 calls 4.5s: agents.list app 2 3.0s, agents.list hl 1 1.0s" {
		t.Fatal(l)
	}
	if again := tl.Take(); len(again) != 0 {
		t.Fatalf("a take starts again: %+v", again)
	}
	var none *Tally
	none.add("x", "y", time.Second, nil) // a server with no tally counts nothing
}

func TestAServerTalliesTheCallsItAnswers(t *testing.T) {
	cl, sv := net.Pipe()
	srv := NewServer(fakeAuth{}, "abc1234", 7, "local", func(string, ...any) {})
	srv.Tally = &Tally{}
	done := make(chan struct{})
	go func() { srv.Serve(NewLineTransport(sv), 0); sv.Close(); close(done) }()
	defer func() { cl.Close(); <-done }()
	c := &client{cl, bufio.NewReader(cl)}
	c.raw(t, helloLine)
	got := srv.Tally.Take()
	if len(got) != 1 || got[0].Method != "hello" || got[0].N != 1 {
		t.Fatalf("%+v", got)
	}
}
