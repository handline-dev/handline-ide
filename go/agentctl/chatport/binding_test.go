package chatport

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/agent/claudecode"
	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/agentctl/holder"
	"github.com/handline/handline/go/agentctl/holder/holdertest"
)

func waitFor(t *testing.T, what string, ready func() bool) {
	t.Helper()
	until := time.Now().Add(3 * time.Second)
	for time.Now().Before(until) {
		if ready() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(what)
}

func TestReaderReconnectKeepsUncertainAndHeldSends(t *testing.T) {
	p, events, _ := setup(t)
	retry := make(chan struct{})
	var once sync.Once
	defer once.Do(func() { close(retry) })
	var mu sync.Mutex
	calls := 0
	p.WriteTo = func(sock, instance string, line []byte) error {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		if n == 1 {
			return holder.ErrUnsettled
		}
		<-retry
		return holder.WriteTo(sock, instance, line)
	}
	if _, err := p.Send("a", "uncertain", "hello", delivery.Now); err != nil {
		t.Fatal(err)
	}
	if receipt, err := p.Send("a", "held", "later", delivery.Queue); err != nil || receipt.State != delivery.Queued {
		t.Fatal(receipt, err)
	}
	if _, ok, err := p.Withdraw("a", "uncertain"); ok || err != nil {
		t.Fatal("uncertain write was withdrawn", ok, err)
	}
	p.mu.Lock()
	old := p.state("a").reader
	ctx := p.ctx
	p.mu.Unlock()
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "reader did not disconnect", func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		return !p.state("a").reading && !p.state("a").dialing
	})
	p.Watch(ctx, "a")
	waitFor(t, "reader did not reattach", func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		s := p.state("a")
		return s.reading && s.reader != old && s.ops[delivery.UUIDFor("uncertain")] == "uncertain" && len(s.held) == 1
	})
	once.Do(func() { close(retry) })
	if !events.has(func() bool { return len(events.delivered) == 2 }) {
		t.Fatal("the reattached reader did not confirm both sends")
	}
	events.mu.Lock()
	defer events.mu.Unlock()
	if len(events.failed) != 0 {
		t.Fatal("a temporary read failure ended the session", events.failed)
	}
}

func TestRunnerAwayDoesNotSettleUntilItSaysTheHolderEnded(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var mu sync.Mutex
	ended := false
	var failed []string
	p := &Port{Chat: func(string) agent.Chat { return claudecode.Driver{} }, Socket: func(string) string { return filepath.Join(t.TempDir(), "missing") },
		Serves: func(_, node, instance string) (bool, error) {
			if node != "runner" || instance != "old" {
				t.Errorf("asked %s/%s", node, instance)
			}
			mu.Lock()
			defer mu.Unlock()
			if !ended {
				return false, errors.New("offline")
			}
			return false, nil
		},
		OnFailed: func(_, op, _ string, _ bool) { mu.Lock(); failed = append(failed, op); mu.Unlock() }}
	p.mu.Lock()
	s := p.state("a")
	s.loaded, s.bound, s.instance, s.node = true, true, "old", "runner"
	s.ops[delivery.UUIDFor("op")] = "op"
	p.mu.Unlock()
	for range 3 {
		p.Watch(ctx, "a")
		waitFor(t, "watch attempt did not finish", func() bool { p.mu.Lock(); defer p.mu.Unlock(); return !s.dialing })
	}
	mu.Lock()
	if len(failed) != 0 {
		t.Fatal("offline runner settled an operation", failed)
	}
	ended = true
	mu.Unlock()
	p.Watch(ctx, "a")
	waitFor(t, "ended holder was not settled", func() bool { mu.Lock(); defer mu.Unlock(); return len(failed) == 1 })
	p.mu.Lock()
	defer p.mu.Unlock()
	if s.bound {
		t.Fatal("ended binding was retained")
	}
}

func TestReplacementSettlesOldSendsAndBindsTheNewHolder(t *testing.T) {
	_, _, socket := setup(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var mu sync.Mutex
	var saved string
	failed := make(map[string]bool)
	p := &Port{Chat: func(string) agent.Chat { return claudecode.Driver{} }, Socket: func(string) string { return socket },
		Self:        "local",
		Serves:      func(string, string, string) (bool, error) { return true, nil },
		SaveBinding: func(_, instance string) error { mu.Lock(); saved = instance; mu.Unlock(); return nil },
		OnFailed:    func(_, op, _ string, written bool) { mu.Lock(); failed[op] = written; mu.Unlock() }}
	p.mu.Lock()
	s := p.state("a")
	s.loaded, s.bound, s.instance, s.node = true, true, "old-instance", "runner"
	s.ops[delivery.UUIDFor("sent")] = "sent"
	s.held = []held{{op: "held", text: "waiting"}}
	p.mu.Unlock()
	p.Watch(ctx, "a")
	waitFor(t, "replacement was not bound", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return saved != "" && len(failed) == 2
	})
	mu.Lock()
	if !failed["sent"] || failed["held"] {
		t.Fatal("wrong settlement of old sends", failed)
	}
	mu.Unlock()
	p.mu.Lock()
	if s.instance == "old-instance" || len(s.ops) != 0 || len(s.held) != 0 {
		t.Fatal("old operations survived replacement")
	}
	p.mu.Unlock()
}

func TestLegacyHolderUsesPlainWriteWithoutRetry(t *testing.T) {
	dir, err := os.MkdirTemp("", "legacy-chat")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "holder.sock")
	holdertest.Start(t, socket, holdertest.Old)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	p := &Port{Chat: func(string) agent.Chat { return claudecode.Driver{} }, Socket: func(string) string { return socket },
		Write:   func(string, []byte) error { calls++; return holder.ErrUnsettled },
		WriteTo: func(string, string, []byte) error { t.Error("bound write to an old holder"); return nil }}
	p.Watch(ctx, "a")
	waitFor(t, "legacy holder did not bind", func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.state("a").legacy && p.state("a").reading
	})
	if _, err := p.Send("a", "op", "hello", delivery.Now); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if calls != 1 {
		t.Fatal("the legacy write was retried", calls)
	}
}

func TestReplacementDuringFirstWriteSettlesOnlyAnUncertainAttempt(t *testing.T) {
	for _, uncertain := range []bool{false, true} {
		t.Run(map[bool]string{false: "replaced", true: "uncertain"}[uncertain], func(t *testing.T) {
			entered, release := make(chan struct{}), make(chan struct{})
			failed := make(chan string, 1)
			p := &Port{Chat: func(string) agent.Chat { return claudecode.Driver{} }, Socket: func(string) string { return "unused" },
				WriteTo: func(string, string, []byte) error {
					close(entered)
					<-release
					if uncertain {
						return holder.ErrUnsettled
					}
					return holder.ErrReplaced
				}, OnFailed: func(_, op, _ string, written bool) {
					if written {
						failed <- op
					}
				}}
			p.mu.Lock()
			s := p.state("a")
			s.bound, s.loaded, s.proven, s.instance = true, true, true, "old"
			p.mu.Unlock()
			result := make(chan error, 1)
			go func() { _, err := p.Send("a", "op", "hello", delivery.Now); result <- err }()
			<-entered
			settled := make(chan error, 1)
			go func() { settled <- p.settle(context.Background(), "a") }()
			waitFor(t, "settle did not close the binding", func() bool { p.mu.Lock(); defer p.mu.Unlock(); return !s.bound })
			close(release)
			err := <-result
			if err := <-settled; err != nil {
				t.Fatal(err)
			}
			if uncertain {
				if err != nil {
					t.Fatal(err)
				}
				select {
				case <-failed:
				case <-time.After(time.Second):
					t.Fatal("uncertain write was not reported unknown")
				}
			} else if !errors.Is(err, holder.ErrReplaced) {
				t.Fatal("replacement did not return a definite refusal", err)
			}
		})
	}
}

func TestRewatchRestoresTheSavedBindingWithoutARelaySocket(t *testing.T) {
	p := &Port{Chat: func(string) agent.Chat { return nil },
		LoadBinding: func(string) (string, error) { return `{"instance":"holder-before-restart","node":"runner"}`, nil }}
	if !p.Rewatch("a", "op", time.Now()) || !p.HasBinding("a") {
		t.Fatal("saved binding was lost while its runner was away")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.state("a")
	if s.instance != "holder-before-restart" || s.node != "runner" || s.ops[delivery.UUIDFor("op")] != "op" {
		t.Fatal("wrong restored state", s.instance, s.node, s.ops)
	}
}

func TestRewatchRequiresAConnectionBeforeChoosingWriteMode(t *testing.T) {
	p := &Port{Chat: func(string) agent.Chat { return nil },
		LoadBinding: func(string) (string, error) { return `{"instance":"old-holder","node":"runner"}`, nil }}
	if !p.Rewatch("a", "op", time.Now()) {
		t.Fatal("legacy binding was not restored")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.state("a")
	if s.proven || s.instance != "old-holder" {
		t.Fatal("saved state claimed a connection mode", s.proven, s.instance)
	}
}

func TestSavedLegacyBindingUsesPlainWriteOnlyAfterProof(t *testing.T) {
	dir, err := os.MkdirTemp("", "legacy-chat")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "holder.sock")
	holdertest.Start(t, socket, holdertest.Old)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	plain := 0
	p := &Port{Chat: func(string) agent.Chat { return claudecode.Driver{} }, Socket: func(string) string { return socket },
		Self: "local", LoadBinding: func(string) (string, error) { return `{"instance":"old-holder","node":"local"}`, nil },
		Write:   func(string, []byte) error { plain++; return nil },
		WriteTo: func(string, string, []byte) error { t.Error("bound write to a proven legacy holder"); return nil }}
	if _, err := p.restore("a"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Send("a", "before", "hello", delivery.Now); err == nil {
		t.Fatal("saved binding allowed a write before proof")
	}
	p.Watch(ctx, "a")
	waitFor(t, "legacy connection not proven", func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		s := p.state("a")
		return s.reading && s.legacy && s.proven
	})
	if _, err := p.Send("a", "after", "hello", delivery.Now); err != nil || plain != 1 {
		t.Fatal("legacy write", plain, err)
	}
}

func TestLegacyWriteWaitsForAReaderAfterLosingIt(t *testing.T) {
	writes := 0
	p := &Port{Chat: func(string) agent.Chat { return claudecode.Driver{} }, Socket: func(string) string { return "socket" },
		Write: func(string, []byte) error { writes++; return nil }}
	p.mu.Lock()
	s := p.state("a")
	s.bound, s.proven, s.legacy, s.reading = true, true, true, true
	p.mu.Unlock()
	s.writeMu.Lock()
	result := make(chan error, 1)
	go func() { _, err := p.Send("a", "op", "hello", delivery.Now); result <- err }()
	waitFor(t, "write did not begin", func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		return len(s.inflight) == 1
	})
	p.mu.Lock()
	s.reading = false
	p.mu.Unlock()
	s.writeMu.Unlock()
	if err := <-result; err == nil || writes != 0 {
		t.Fatal("wrote after losing the legacy reader", writes, err)
	}
}

func TestLegacyWriteSettlesUnknownWhenAReplacementAppears(t *testing.T) {
	written := 0
	var lost []string
	p := &Port{Chat: func(string) agent.Chat { return claudecode.Driver{} }, Socket: func(string) string { return "socket" },
		Write: func(string, []byte) error { written++; return nil },
		OnFailed: func(_, op, _ string, wasWritten bool) {
			if !wasWritten {
				t.Error("legacy write claimed not delivered")
			}
			lost = append(lost, op)
		}}
	p.mu.Lock()
	s := p.state("a")
	s.bound, s.loaded, s.proven, s.legacy, s.reading = true, true, true, true, true
	p.mu.Unlock()
	if _, err := p.Send("a", "op", "hello", delivery.Now); err != nil {
		t.Fatal(err)
	}
	if err := p.settle(context.Background(), "a"); err != nil {
		t.Fatal(err)
	}
	if err := p.settle(context.Background(), "a"); err != nil || written != 1 || len(lost) != 1 || lost[0] != "op" {
		t.Fatal("wrong settlement", written, lost, err)
	}
}

func TestHeldMessagesAreRecordedBeforeReleaseOrPromotion(t *testing.T) {
	for _, promote := range []bool{false, true} {
		for _, unsettled := range []bool{false, true} {
			name := fmt.Sprintf("promote=%t/unsettled=%t", promote, unsettled)
			t.Run(name, func(t *testing.T) {
				recorded, writes := false, 0
				p := &Port{Chat: func(string) agent.Chat { return claudecode.Driver{} }, Socket: func(string) string { return "socket" },
					WriteHeld: func(_, _ string, write func() error) error { recorded = true; return write() },
					Write: func(string, []byte) error {
						if !recorded {
							t.Error("write happened before the ledger was recorded")
						}
						writes++
						if unsettled {
							return holder.ErrUnsettled
						}
						return nil
					}}
				p.mu.Lock()
				s := p.state("a")
				s.bound, s.proven, s.legacy, s.reading = true, true, true, true
				s.active["previous"] = true
				p.mu.Unlock()
				if receipt, err := p.Send("a", "held", "hello", delivery.Queue); err != nil || receipt.State != delivery.Queued {
					t.Fatal(receipt, err)
				}
				p.mu.Lock()
				delete(s.active, "previous")
				p.mu.Unlock()
				if promote {
					if _, err := p.Promote("a", "held"); err != nil {
						t.Fatal(err)
					}
				} else {
					p.release("a")
				}
				if !recorded || writes != 1 {
					t.Fatal("held write", recorded, writes)
				}
			})
		}
	}
}

func TestPromoteCannotRemoveAHeldMessageDuringSettlement(t *testing.T) {
	entered, resume := make(chan struct{}), make(chan struct{})
	heldSettled := false
	p := &Port{Chat: func(string) agent.Chat { return nil }, SettleFailed: func(_, op, _ string, written bool) error {
		if op == "sent" {
			close(entered)
			<-resume
		}
		if op == "held" {
			heldSettled = !written
		}
		return nil
	}}
	p.mu.Lock()
	s := p.state("a")
	s.bound, s.loaded = true, true
	s.ops[delivery.UUIDFor("sent")] = "sent"
	s.held = []held{{op: "held", text: "hello"}}
	p.mu.Unlock()
	done := make(chan error, 1)
	go func() { done <- p.settle(context.Background(), "a") }()
	<-entered
	if !p.Live("a") || !p.Structured("a") {
		close(resume)
		t.Fatal("settling without a socket did not route through the port")
	}
	if _, withdrawn, err := p.Withdraw("a", "held"); withdrawn || !errors.Is(err, agent.ErrWriting) {
		close(resume)
		t.Fatal("withdrawal succeeded while settlement held the message", withdrawn, err)
	}
	if _, err := p.Promote("a", "held"); err == nil {
		close(resume)
		t.Fatal("promoted a message after settlement started")
	}
	close(resume)
	if err := <-done; err != nil || !heldSettled {
		t.Fatal("held message was not owed again", heldSettled, err)
	}
}

func TestSavedHolderNodeIsUsedWhenSessionLocationChanges(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	asked := make(chan string, 1)
	p := &Port{Chat: func(string) agent.Chat { return nil }, Socket: func(string) string { return filepath.Join(t.TempDir(), "absent") },
		Self: "new-main", LoadBinding: func(string) (string, error) { return `{"instance":"holder","node":"old-runner"}`, nil },
		Serves: func(_, node, _ string) (bool, error) { asked <- node; return false, errors.New("offline") }}
	if !p.Rewatch("a", "op", time.Now()) {
		t.Fatal("saved holder not watched")
	}
	p.Watch(ctx, "a")
	select {
	case node := <-asked:
		if node != "old-runner" {
			t.Fatal("asked the wrong device", node)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the original device was not asked")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.state("a").bound || p.state("a").ops[delivery.UUIDFor("op")] != "op" {
		t.Fatal("an offline holder was settled")
	}
}

func TestBindingSavesTheNodeFromTheConnection(t *testing.T) {
	dir, err := os.MkdirTemp("", "chat-node")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "holder.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		reader := bufio.NewReader(conn)
		if _, err := reader.ReadBytes('\n'); err != nil {
			return
		}
		_, _ = conn.Write(holder.Hello("holder", "physical-runner"))
		_, _ = reader.ReadBytes('\n')
	}()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	saved := make(chan binding, 1)
	p := &Port{Chat: func(string) agent.Chat { return claudecode.Driver{} }, Socket: func(string) string { return socket }, Self: "local",
		SaveBinding: func(_, raw string) error {
			var got binding
			if err := json.Unmarshal([]byte(raw), &got); err != nil {
				return err
			}
			saved <- got
			return nil
		}}
	p.Watch(ctx, "a")
	select {
	case got := <-saved:
		if got.Instance != "holder" || got.Node != "physical-runner" {
			t.Fatal("wrong binding", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("binding was not saved")
	}
}
