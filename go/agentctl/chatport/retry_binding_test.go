package chatport

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/agent/claudecode"
	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/agentctl/holder"
)

func TestUncertainRetryStopsAtReplacementOrTheDeduplicationWindow(t *testing.T) {
	for _, window := range []bool{false, true} {
		t.Run(map[bool]string{false: "replaced", true: "window"}[window], func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var mu sync.Mutex
			calls := 0
			lines := make([]string, 0, 2)
			p := &Port{Chat: func(string) agent.Chat { return claudecode.Driver{} }, Socket: func(string) string { return "socket" },
				WriteTo: func(_, instance string, line []byte) error {
					mu.Lock()
					defer mu.Unlock()
					if instance != "holder" {
						t.Errorf("wrong instance %s", instance)
					}
					calls++
					lines = append(lines, string(line))
					if calls == 1 {
						return holder.ErrUnsettled
					}
					return holder.ErrReplaced
				}}
			p.runContext(ctx)
			p.mu.Lock()
			s := p.state("a")
			s.bound, s.loaded, s.proven, s.instance = true, true, true, "holder"
			p.mu.Unlock()
			if _, err := p.Send("a", "op", "hello", delivery.Now); err != nil {
				t.Fatal(err)
			}
			if window {
				p.mu.Lock()
				s.writes += 128
				p.mu.Unlock()
			}
			time.Sleep(350 * time.Millisecond)
			cancel()
			p.stopReaders()
			mu.Lock()
			defer mu.Unlock()
			want := 2
			if window {
				want = 1
			}
			if calls != want || calls == 2 && lines[0] != lines[1] {
				t.Fatal("unsafe retry", calls, lines)
			}
		})
	}
}

func TestRunWaitsForItsReaderAndAskWithoutSettlingOnStop(t *testing.T) {
	_, _, socket := setup(t)
	ctx, cancel := context.WithCancel(context.Background())
	asked := make(chan struct{})
	var mu sync.Mutex
	failed := 0
	p := &Port{Chat: func(string) agent.Chat { return claudecode.Driver{} }, Socket: func(string) string { return socket },
		Ask: func(ctx context.Context, _ string, _ agent.Event) (agent.AskAnswer, bool) {
			close(asked)
			<-ctx.Done()
			return agent.AskAnswer{}, false
		}, OnFailed: func(string, string, string, bool) { mu.Lock(); failed++; mu.Unlock() }}
	done := make(chan struct{})
	go func() { p.Run(ctx, func() []string { return []string{"a"} }, 10*time.Millisecond); close(done) }()
	waitFor(t, "watch did not bind", func() bool { return p.Live("a") })
	if _, err := p.Send("a", "ask", "ask", delivery.Now); err != nil {
		cancel()
		t.Fatal(err)
	}
	select {
	case <-asked:
	case <-time.After(3 * time.Second):
		cancel()
		t.Fatal("the fake did not ask")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Run returned before its reads ended or did not stop")
	}
	mu.Lock()
	defer mu.Unlock()
	if failed != 0 {
		t.Fatal("stopping settled the session", failed)
	}
}

func TestBindingIsKeptUntilEveryOldSendIsDurablySettled(t *testing.T) {
	var mu sync.Mutex
	saved := "old"
	allow := false
	settled := false
	p := &Port{SaveBinding: func(_, instance string) error {
		mu.Lock()
		defer mu.Unlock()
		if instance == "" && !settled {
			t.Error("binding was cleared before the send was settled")
		}
		saved = instance
		return nil
	}, SettleFailed: func(_, _, _ string, _ bool) error {
		mu.Lock()
		defer mu.Unlock()
		if !allow {
			return errors.New("board unavailable")
		}
		settled = true
		return nil
	}}
	p.mu.Lock()
	s := p.state("a")
	s.loaded, s.bound, s.instance = true, true, "old"
	s.ops[delivery.UUIDFor("op")] = "op"
	p.mu.Unlock()
	if err := p.settle(context.Background(), "a"); err == nil {
		t.Fatal("a failed settlement was ignored")
	}
	p.mu.Lock()
	stillBound := s.bound && s.instance == "old" && s.ops[delivery.UUIDFor("op")] == "op"
	p.mu.Unlock()
	mu.Lock()
	if !stillBound || saved != "old" {
		t.Fatal("failed settlement lost the binding", saved)
	}
	allow = true
	mu.Unlock()
	if err := p.settle(context.Background(), "a"); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if saved != "" || !settled {
		t.Fatal("settlement did not complete", saved, settled)
	}
}

func TestSavedBindingWaitsForAProvenConnection(t *testing.T) {
	_, _, socket := setup(t)
	instance, err := holder.Identify(socket)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	written := make(chan string, 1)
	p := &Port{Chat: func(string) agent.Chat { return claudecode.Driver{} }, Socket: func(string) string { return socket },
		LoadBinding: func(string) (string, error) {
			b, _ := json.Marshal(binding{Instance: instance, Node: "local"})
			return string(b), nil
		},
		Self:  "local",
		Write: func(string, []byte) error { t.Error("a known holder was written without binding"); return nil },
		WriteTo: func(_, got string, _ []byte) error {
			written <- got
			return nil
		}}
	if _, err := p.restore("a"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Send("a", "before", "hello", delivery.Now); err == nil {
		t.Fatal("sent before connecting")
	}
	p.Watch(ctx, "a")
	waitFor(t, "fallback did not open", func() bool { p.mu.Lock(); defer p.mu.Unlock(); return p.state("a").reading })
	if _, err := p.Send("a", "op", "hello", delivery.Now); err != nil {
		t.Fatal(err)
	}
	if got := <-written; got != instance {
		t.Fatal("write used the wrong instance", got)
	}
}

func TestRetryCannotBeOvertakenByOtherBoundWrites(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	retrying, release, other := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var mu sync.Mutex
	calls := 0
	p := &Port{Chat: func(string) agent.Chat { return claudecode.Driver{} }, Socket: func(string) string { return "socket" },
		WriteTo: func(string, string, []byte) error {
			mu.Lock()
			calls++
			call := calls
			mu.Unlock()
			switch call {
			case 1:
				return holder.ErrUnsettled
			case 2:
				close(retrying)
				<-release
			case 3:
				close(other)
			}
			return nil
		}}
	p.runContext(ctx)
	p.mu.Lock()
	s := p.state("a")
	s.bound, s.loaded, s.proven, s.instance = true, true, true, "holder"
	p.mu.Unlock()
	if _, err := p.Send("a", "first", "one", delivery.Now); err != nil {
		t.Fatal(err)
	}
	<-retrying
	finished := make(chan error, 1)
	go func() { _, err := p.Send("a", "second", "two", delivery.Now); finished <- err }()
	select {
	case <-other:
		close(release)
		t.Fatal("a later write overtook the retry")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if err := <-finished; err != nil {
		t.Fatal(err)
	}
	cancel()
	p.stopReaders()
}

func TestPermissionAnswersCountTowardTheRetryWindow(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var mu sync.Mutex
	calls := 0
	p := &Port{Chat: func(string) agent.Chat { return claudecode.Driver{} }, Socket: func(string) string { return "socket" },
		WriteTo: func(string, string, []byte) error {
			mu.Lock()
			defer mu.Unlock()
			calls++
			if calls == 1 {
				return holder.ErrUnsettled
			}
			return nil
		}}
	p.runContext(ctx)
	p.mu.Lock()
	s := p.state("a")
	s.bound, s.loaded, s.proven, s.instance = true, true, true, "holder"
	p.mu.Unlock()
	if _, err := p.Send("a", "first", "one", delivery.Now); err != nil {
		t.Fatal(err)
	}
	for range 128 {
		if err := p.writeAsk("a", "holder", []byte(`{"answer":true}`)); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(250 * time.Millisecond)
	cancel()
	p.stopReaders()
	mu.Lock()
	defer mu.Unlock()
	if calls != 129 {
		t.Fatal("a message was retried after 128 other bound lines", calls)
	}
}

func TestPlainRelayWritesCountTowardTheRetryWindow(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var mu sync.Mutex
	boundCalls := 0
	p := &Port{Chat: func(string) agent.Chat { return claudecode.Driver{} }, Socket: func(string) string { return "socket" },
		Write: func(string, []byte) error { return nil },
		WriteTo: func(string, string, []byte) error {
			mu.Lock()
			defer mu.Unlock()
			boundCalls++
			return holder.ErrUnsettled
		}}
	p.runContext(ctx)
	p.mu.Lock()
	s := p.state("a")
	s.bound, s.loaded, s.proven, s.instance = true, true, true, "holder"
	p.mu.Unlock()
	if _, err := p.Send("a", "first", "one", delivery.Now); err != nil {
		t.Fatal(err)
	}
	for range 128 {
		if err := p.plainWrite("a", []byte(`{"plain":true}`)); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(250 * time.Millisecond)
	cancel()
	p.stopReaders()
	mu.Lock()
	defer mu.Unlock()
	if boundCalls != 1 {
		t.Fatal("a bound message was retried after 128 plain lines", boundCalls)
	}
}
