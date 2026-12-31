package termchan

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/protocol/rpc"
)

func deadModesLine(dead int) string {
	return strings.Join([]string{"0", "0", "2", "1", "20", "3", "0", "0", "0", "0", "0", "0", itoa(dead)}, " ")
}

func TestADeadWindowsSnapshotLeavesOutTheLineTmuxDrawsAtItsEnd(t *testing.T) {
	for _, c := range []struct {
		dead int
		foot string
		kept bool
	}{
		{1, "\x1b[0mFailed (exit 3).", false},
		{1, "Pane is dead (status 3, Sun Dec 20 11:38:36 2026)", false},
		{1, "Done.", false},
		{0, "Done.", true}, // a live command printed it: its own output
		{1, "make: Done.", true},
	} {
		p := newPipeProc()
		l := linkOn(p)
		l.Start()
		got := make(chan *Snapshot, 1)
		Capture(l, "%1", 0, func(s *Snapshot) { got <- s }, nil)
		p.line(t)
		p.reply(deadModesLine(c.dead))
		p.reply("out", "", c.foot)
		s := <-got
		if s == nil || strings.Contains(string(s.Data), c.foot) != c.kept || !strings.Contains(string(s.Data), "out") {
			t.Fatalf("dead %d, foot %q: kept %v, data %q", c.dead, c.foot, c.kept, s.Data)
		}
	}
}

func TestEachAttachOfAWindowThatClosedIsToldOnce(t *testing.T) {
	p := newPipeProc()
	l := linkOn(p)
	l.Start()
	hub := NewBytesHub()
	ch := hub.Channel("%1", l)
	in := &inbox{}
	c := NewBytesClient(in.send, func() {})
	snapC := make(chan *Snapshot, 1)
	go func() { snapC <- ch.Attach(c, 0) }()
	p.line(t)
	p.reply(modesLine(0, 10, 1, 0))
	p.reply("$")
	if <-snapC == nil {
		t.Fatal("no snapshot")
	}
	ch.Begin(c)
	say := func(s string) { _, _ = io.WriteString(p.say, s+"\n") }
	say("%window-close @4") // another window: %1 is still listed
	if cmd := p.line(t); cmd != "list-panes -a -F '#{pane_id}'" {
		t.Fatalf("command %q", cmd)
	}
	p.reply("%0", "%1")
	say("%unlinked-window-close @2")
	p.line(t)
	p.reply("%0")
	say("%window-close @5")
	p.line(t)
	p.reply("%0")
	p.output("%0", "x") // the stream goes on past the second answer
	in.wait(t, 1)
	time.Sleep(100 * time.Millisecond) // a second notice would be out by now
	in.mu.Lock()
	msgs := append([]map[string]any{}, in.msgs...)
	in.mu.Unlock()
	if len(msgs) != 1 || msgs[0]["method"] != "closed" {
		t.Fatalf("one closed notice: %v", msgs)
	}
	if prm := msgs[0]["params"].(map[string]any); prm["seq"] != 1 || prm["terminal"] != "%1" || prm["format"] != "bytes" {
		t.Fatalf("%v", prm)
	}
}

func TestABytesAttachIsGivenTheRunOfItsWindowAndToldWhenItEnds(t *testing.T) {
	r, h, _ := shellRig(t)
	got, err := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann, "command": "make", "block": "12:1"})
	if err != nil {
		t.Fatal(err)
	}
	handle := got.(map[string]any)["terminal"].(string)
	h.ended = map[string]term.PaneRun{handle: {Tag: h.tags[handle]}}
	run, err := r.e.runOf(handle)
	if err != nil || run["state"] != "running" || run["block"] != "12:1" || run["proposal"] != nil || run["exit"] != nil ||
		run["ended_at"] != nil || run["started_at"] == nil {
		t.Fatalf("%v %v", run, err)
	}
	if run, _ := r.e.runOf("%1"); run != nil {
		t.Fatalf("the agent's own terminal runs no command: %v", run)
	}

	in := &inbox{}
	c := NewBytesClient(in.send, func() {})
	ch := r.e.Bytes.Channel(handle, nil)
	ch.clients, c.live = append(ch.clients, c), true
	ch.Begin(c)
	h.ended[handle] = term.PaneRun{Tag: h.tags[handle], Dead: true, Status: 3, DeadTime: 1_000_050}
	if err := cmdruns.Settle(r.e.DB, r.e.RunsAnswered, 1_000_060, nil); err != nil {
		t.Fatal(err)
	}
	r.e.RunChanged(handle)
	r.e.RunChanged("%1") // no run: nothing told
	m := in.wait(t, 1)[0]
	prm := m["params"].(map[string]any)
	ended := prm["run"].(map[string]any)
	if m["method"] != "run" || prm["seq"] != 1 || prm["format"] != "bytes" || ended["state"] != "failed" || ended["exit"] != 3 ||
		ended["ended_at"] != "1970-01-12T13:47:30Z" {
		t.Fatalf("%v", m)
	}

	// The window's handle taken by a later window (tmux started its pane ids over): that window has no run.
	h.ended[handle] = term.PaneRun{Tag: "12:1@1"}
	if run, _ := r.e.runOf(handle); run != nil {
		t.Fatalf("another window's run: %v", run)
	}
	// A host that cannot say keeps the run the window was given.
	h.ended = nil
	if run, _ := r.e.runOf(handle); run == nil {
		t.Fatal("a host that cannot say hides the run")
	}
}

func TestARunProposalsRunNamesItsProposal(t *testing.T) {
	r := newRig(t)
	if _, err := cmdruns.StartWith(r.e.DB, cmdruns.ProposalBlock(77), "%9", "", "deploy", 100, nil); err != nil {
		t.Fatal(err)
	}
	if run, err := r.e.runOf("%9"); err != nil || run["proposal"] != int64(77) || run["block"] != "p77:0" {
		t.Fatalf("%v %v", run, err)
	}
}

func TestATabIsToldItsRunStoppedWhenItsWindowWent(t *testing.T) {
	r, h, _ := shellRig(t)
	got, err := r.e.shellOpen(person("casey"), map[string]any{"agent": r.ann, "command": "make", "block": "12:1"})
	if err != nil {
		t.Fatal(err)
	}
	handle := got.(map[string]any)["terminal"].(string)
	in := &inbox{}
	c := NewBytesClient(in.send, func() {})
	ch := r.e.Bytes.Channel(handle, nil)
	ch.clients, c.live = append(ch.clients, c), true
	ch.Begin(c)
	h.ended = map[string]term.PaneRun{}
	if err := cmdruns.Settle(r.e.DB, r.e.RunsAnswered, 1_000_060, nil); err != nil {
		t.Fatal(err)
	}
	r.e.RunChanged(handle)
	if run := in.wait(t, 1)[0]["params"].(map[string]any)["run"].(map[string]any); run["state"] != "stopped" || run["exit"] != nil {
		t.Fatalf("%v", run)
	}
}

func TestARunEndedByItsDevicesRemovalIsToldToItsTabAndNotFoundOnAttach(t *testing.T) {
	r := newRig(t)
	if _, err := r.e.DB.Exec("INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_mini', 'p1', 'Mac mini', 'h', 1)"); err != nil {
		t.Fatal(err)
	}
	const handle = "n1:%5"
	if _, err := cmdruns.StartOn(r.e.DB, cmdruns.Block{Message: 12, N: 1}, handle, "", "make", 100, nil, "dev_mini"); err != nil {
		t.Fatal(err)
	}
	in := &inbox{}
	c := NewBytesClient(in.send, func() {})
	ch := r.e.Bytes.Channel(handle, nil)
	ch.clients, c.live = append(ch.clients, c), true
	ch.Begin(c)
	if _, err := r.e.DB.Exec("DELETE FROM devices WHERE id = 'dev_mini'"); err != nil {
		t.Fatal(err)
	}
	r.e.RunnerTerminals = func(string) ([]string, error) { return nil, errors.New("no link") }
	if err := cmdruns.Settle(r.e.DB, r.e.RunsAnswered, 200, nil); err != nil {
		t.Fatal(err)
	}
	r.e.RunChanged(handle)
	run := in.wait(t, 1)[0]["params"].(map[string]any)["run"].(map[string]any)
	if run["state"] != "stopped" || run["removed_device"] != "Mac mini" {
		t.Fatalf("%v", run)
	}
	err := r.e.checkAttachHandle(handle)
	var rpcErr *rpc.Error
	if !errors.As(err, &rpcErr) || rpcErr.Code != rpc.NotFoundError("").Code || rpcErr.Data["what"] != "terminal" {
		t.Fatalf("attach: %v", err)
	}
}
