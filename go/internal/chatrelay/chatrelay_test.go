package chatrelay

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/holder"
	"github.com/handline/handline/go/kit/paths"
)

// fakeRunners is one runner, n1, with bob's session and his holder: each stream it opens is given the records past its from, as a
// holder that kept them gives them; write and close are kept.
type fakeRunners struct {
	mu      sync.Mutex
	linked  bool
	live    bool
	gone    bool  // bob's session left the runner
	pid     int64 // the holder's process
	recs    []holder.Record
	froms   []int64
	acks    []int64
	writes  []string
	closed  int
	streams map[string]func(map[string]any)
	ended   map[string]func()
	n       int
	prepare func(string) (string, error)
	lose    int // the next writes whose reply is lost after the runner took them
}

func (f *fakeRunners) ChatLineForRunner(_ string, line string) (string, error) {
	f.mu.Lock()
	prepare := f.prepare
	f.mu.Unlock()
	if prepare != nil {
		return prepare(line)
	}
	return line, nil
}

func TestWriteWaitsForAttachmentTransfer(t *testing.T) {
	f, _, sock := relayed(t)
	f.mu.Lock()
	f.prepare = func(string) (string, error) { return "", errors.New("transfer failed") }
	f.mu.Unlock()
	line := `{"answer":"see /master/attachments/image.png"}`
	if err := holder.Write(sock, []byte(line)); err == nil {
		t.Fatal("write succeeded after transfer failed")
	}
	f.mu.Lock()
	if len(f.writes) != 0 {
		t.Fatal("answer reached the runner without its attachment")
	}
	f.mu.Unlock()
	f.mu.Lock()
	f.prepare = func(string) (string, error) { return `{"answer":"see /runner/attachments/image.png"}`, nil }
	f.mu.Unlock()
	if err := holder.Write(sock, []byte(line)); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.Equal(f.writes, []string{`{"answer":"see /runner/attachments/image.png"}`}) {
		t.Fatal(f.writes)
	}
}

// A holder names a line by its bytes, and the line is made anew at each try: after a lost reply
// the line is sent again as it was sent, and a new line after a settled one is made anew.
func TestAnUnsettledWriteIsSentAgainAsItWas(t *testing.T) {
	for name, write := range map[string]func(sock, line string) error{
		"unbound": func(sock, line string) error { return holder.Write(sock, []byte(line)) },
		"bound": func(sock, line string) error {
			return holder.WriteTo(sock, "i1", []byte(line))
		},
	} {
		t.Run(name, func(t *testing.T) {
			f, _, sock := relayed(t)
			n := 0
			f.mu.Lock()
			f.lose = 1
			f.prepare = func(line string) (string, error) { n++; return fmt.Sprintf("%s#%d", line, n), nil }
			f.mu.Unlock()
			if err := write(sock, `{"a":1}`); !errors.Is(err, holder.ErrUnsettled) {
				t.Fatal("first write:", err)
			}
			if err := write(sock, `{"a":1}`); err != nil {
				t.Fatal(err)
			}
			if err := write(sock, `{"a":1}`); err != nil { // settled before: a new write of the same bytes
				t.Fatal(err)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if !slices.Equal(f.writes, []string{`{"a":1}#1`, `{"a":1}#1`, `{"a":1}#1`}) {
				t.Fatal(f.writes)
			}
		})
	}
}

func TestUnsettledWriteSurvivesAnOfflineRetry(t *testing.T) {
	f, _, sock := relayed(t)
	n := 0
	f.mu.Lock()
	f.lose = 1
	f.prepare = func(line string) (string, error) { n++; return fmt.Sprintf("%s#%d", line, n), nil }
	f.mu.Unlock()
	line := []byte(`{"a":1}`)
	if err := holder.Write(sock, line); !errors.Is(err, holder.ErrUnsettled) {
		t.Fatal("first write:", err)
	}
	f.mu.Lock()
	f.linked = false
	f.mu.Unlock()
	if err := holder.Write(sock, line); err == nil {
		t.Fatal("offline write succeeded")
	}
	f.mu.Lock()
	f.linked = true
	f.mu.Unlock()
	if err := holder.Write(sock, line); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.Equal(f.writes, []string{`{"a":1}#1`, `{"a":1}#1`}) {
		t.Fatal("lost unsettled bytes:", f.writes)
	}
}

func TestConcurrentUnsettledWritesKeepTheFirstBytes(t *testing.T) {
	f, _, sock := relayed(t)
	started := make(chan struct{})
	release := make(chan struct{})
	var lock sync.Mutex
	n := 0
	f.mu.Lock()
	f.lose = 1
	f.prepare = func(line string) (string, error) {
		lock.Lock()
		n++
		attempt := n
		lock.Unlock()
		if attempt == 1 {
			close(started)
			<-release
		}
		return fmt.Sprintf("%s#%d", line, attempt), nil
	}
	f.mu.Unlock()
	results := make(chan error, 2)
	go func() { results <- holder.Write(sock, []byte(`{"a":1}`)) }()
	<-started
	go func() { results <- holder.Write(sock, []byte(`{"a":1}`)) }()
	time.Sleep(50 * time.Millisecond)
	close(release)
	first, second := <-results, <-results
	if (first != nil || !errors.Is(second, holder.ErrUnsettled)) && (second != nil || !errors.Is(first, holder.ErrUnsettled)) {
		t.Fatal("writes:", first, second)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.Equal(f.writes, []string{`{"a":1}#1`, `{"a":1}#1`}) {
		t.Fatal("concurrent writes used different bytes:", f.writes)
	}
}

func TestUnsettledLinesAreNotEvictedByOtherUnsettledWrites(t *testing.T) {
	r := &relay{}
	for i := 0; i < 257; i++ {
		key := fmt.Sprint(i)
		r.keepUnsettled(key, "line "+key, holder.Reply{Err: "lost", Unsettled: true})
	}
	if line, ok := r.unsettledLine("0"); !ok || line != "line 0" {
		t.Fatal("an unrelated uncertain write evicted the first:", line, ok)
	}
}

func TestSettledLinesAreBoundedWithoutEvictingUnsettledOnes(t *testing.T) {
	r := &relay{}
	r.keepUnsettled("i\x00uncertain", "uncertain", holder.Reply{Err: "lost", Unsettled: true})
	for i := 0; i < 257; i++ {
		key := fmt.Sprintf("i\x00%d", i)
		r.keepUnsettled(key, key, holder.Reply{})
	}
	if _, ok := r.unsettledLine("i\x000"); ok {
		t.Fatal("oldest settled line was not evicted")
	}
	if _, ok := r.unsettledLine("i\x00uncertain"); !ok {
		t.Fatal("an unsettled line was evicted")
	}
}

func TestLostRelayReplyRetainsPreparedBytes(t *testing.T) {
	f := &fakeRunners{}
	n := 0
	f.prepare = func(line string) (string, error) { n++; return fmt.Sprintf("%s#%d", line, n), nil }
	r := &relay{m: &Relays{Runners: f}, node: "n1"}
	server, client := net.Pipe()
	accepted, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		r.prepareWrite(server, bufio.NewReader(server), "line", "i\x00op", func(string) holder.Reply {
			close(accepted)
			<-release
			return holder.Reply{}
		})
	}()
	<-accepted
	client.Close()
	close(release)
	<-done
	if line, ok := r.unsettledLine("i\x00op"); !ok || line != "line#1" {
		t.Fatal("lost the successful line when its reply was lost:", line, ok)
	}
	server, client = net.Pipe()
	done = make(chan struct{})
	resent := make(chan string, 1)
	go func() {
		defer close(done)
		r.prepareWrite(server, bufio.NewReader(server), "line", "i\x00op", func(line string) holder.Reply {
			resent <- line
			return holder.Reply{}
		})
	}()
	if _, err := bufio.NewReader(client).ReadBytes('\n'); err != nil {
		t.Fatal(err)
	}
	client.Close()
	<-done
	if line := <-resent; line != "line#1" {
		t.Fatal("retry used changed prepared bytes:", line)
	}
}

func (f *fakeRunners) Linked() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.linked {
		return nil
	}
	return []string{"n1"}
}

func (f *fakeRunners) SessionsOn(node string) (map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.gone {
		return map[string]string{}, nil
	}
	return map[string]string{"bob": "a7"}, nil
}

func (f *fakeRunners) Quick(node, method string, p map[string]any) (map[string]any, error) {
	return f.Call(node, method, p)
}

func (f *fakeRunners) Stream(node, method string, p map[string]any, on func(map[string]any), ended func()) (map[string]any, string, func(), error) {
	f.mu.Lock()
	if !f.linked {
		f.mu.Unlock()
		return nil, "", nil, errors.New("not linked")
	}
	f.n++
	id := "s" + string(rune('0'+f.n))
	from, _ := p["from"].(int64)
	f.froms = append(f.froms, from)
	f.streams[id], f.ended[id] = on, ended
	pid := f.pid
	var out []holder.Record
	for _, r := range f.recs {
		if r.Seq > from-1 { // one record more than asked: a holder whose ack did not come gives it again
			out = append(out, r)
		}
	}
	f.mu.Unlock()
	for _, r := range out {
		b, _ := json.Marshal(r)
		on(map[string]any{"stream": id, "method": "record", "record": string(b)})
	}
	return map[string]any{"pid": pid}, id, func() {}, nil
}

// drop ends the link: each stream's ended runs.
func (f *fakeRunners) drop() {
	f.mu.Lock()
	f.linked = false
	ends := f.ended
	f.ended = map[string]func(){}
	f.mu.Unlock()
	for _, e := range ends {
		e()
	}
}

func (f *fakeRunners) Call(node, method string, p map[string]any) (map[string]any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.linked {
		return nil, errors.New("not linked")
	}
	switch method {
	case "runner.chat.list":
		if !f.live {
			return map[string]any{"holders": []any{}}, nil
		}
		return map[string]any{"holders": []any{filepath.Base(paths.ChatSocket("", "bob"))}}, nil
	case "runner.chat.ack":
		n, _ := p["seq"].(int64)
		f.acks = append(f.acks, n)
	case "runner.chat.write":
		f.writes = append(f.writes, p["line"].(string))
		if f.lose > 0 {
			f.lose--
			return nil, errors.New("reply lost")
		}
	case "runner.chat.write_bound":
		f.writes = append(f.writes, p["line"].(string))
		if f.lose > 0 {
			f.lose--
			return nil, errors.New("reply lost")
		}
		return map[string]any{"accepted": true}, nil
	case "runner.chat.close":
		f.closed++
	}
	return map[string]any{}, nil
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal(what)
		}
	}
}

// A runner's holder is served at the agent's own socket while the runner lists it: what the CLI wrote is read there in order, acks,
// writes and the end of input go to the runner, a link that ends leaves the holder up and its reader waiting, and once the link is back
// the reader goes on from the last record it was given, with none given twice. A holder the runner no longer lists goes.
func TestARunnersHolderIsServedHereAndReadOnAcrossALinkThatEnds(t *testing.T) {
	home, err := os.MkdirTemp("", "cr")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	f := &fakeRunners{linked: true, live: true, streams: map[string]func(map[string]any){}, ended: map[string]func(){}}
	for i := int64(1); i <= 3; i++ {
		f.recs = append(f.recs, holder.Record{Seq: i, ID: "instance", Line: json.RawMessage(`{"n":` + string(rune('0'+i)) + `}`)})
	}
	m := &Relays{Home: home, Runners: f, Log: t.Logf, Retry: 20 * time.Millisecond}
	m.Sync()
	sock := paths.ChatSocket(home, "a7")
	if !holder.Alive(sock) {
		t.Fatal("bob's holder is not served here")
	}
	rd, err := holder.Open(context.Background(), sock, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer rd.Close()
	var got []int64
	next := func() {
		t.Helper()
		r, err := rd.Next()
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, r.Seq)
	}
	for range 3 {
		next()
	}
	if rd.Instance() != "instance" {
		t.Fatalf("holder identity was lost: %q", rd.Instance())
	}
	if err := rd.Ack(3); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the ack did not reach the runner", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return slices.Contains(f.acks, 3) })
	if err := holder.Write(sock, []byte(`{"type":"user"}`)); err != nil {
		t.Fatal(err)
	}
	if err := holder.CloseInput(sock); err != nil {
		t.Fatal(err)
	}

	f.drop()
	if holder.Write(sock, []byte(`{"x":1}`)) == nil {
		t.Fatal("a write was taken while the link was down")
	}
	m.Sync()
	if !holder.Alive(sock) {
		t.Fatal("the holder went with the link")
	}
	f.mu.Lock()
	f.recs = append(f.recs, holder.Record{Seq: 4, Line: json.RawMessage(`{"n":4}`)})
	f.linked = true
	f.mu.Unlock()
	next()
	if !slices.Equal(got, []int64{1, 2, 3, 4}) {
		t.Fatalf("records read %v", got)
	}
	f.mu.Lock()
	froms, writes, closed := slices.Clone(f.froms), slices.Clone(f.writes), f.closed
	f.mu.Unlock()
	if len(froms) < 2 || froms[0] != 0 || froms[len(froms)-1] != 3 || !slices.Equal(writes, []string{`{"type":"user"}`}) || closed != 1 {
		t.Fatalf("streams from %v, writes %v, closed %d", froms, writes, closed)
	}

	f.mu.Lock()
	f.live = false
	f.mu.Unlock()
	m.Sync()
	if holder.Alive(sock) {
		t.Fatal("a holder the runner no longer lists is still served")
	}
	if _, err := rd.Next(); err == nil {
		t.Fatal("the reader of a holder that went reads on")
	}
}

func relayed(t *testing.T) (*fakeRunners, *Relays, string) {
	t.Helper()
	home, err := os.MkdirTemp("", "cr")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	f := &fakeRunners{linked: true, live: true, pid: 1, streams: map[string]func(map[string]any){}, ended: map[string]func(){},
		recs: []holder.Record{{Seq: 1, Line: json.RawMessage(`{"n":1}`)}, {Seq: 2, Holder: "exit"}}}
	m := &Relays{Home: home, Runners: f, Log: t.Logf, Retry: 20 * time.Millisecond}
	m.Sync()
	sock := paths.ChatSocket(home, "a7")
	if !holder.Alive(sock) {
		t.Fatal("bob's holder is not served here")
	}
	return f, m, sock
}

// The reader's last ack, the one for its holder's exit, reaches the runner though the reader goes at once: the holder there can end.
func TestTheAckOfAnExitReachesTheRunner(t *testing.T) {
	f, _, sock := relayed(t)
	rd, err := holder.Open(context.Background(), sock, 0)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if _, err := rd.Next(); err != nil {
			t.Fatal(err)
		}
	}
	rd.Ack(2)
	rd.Close()
	eventually(t, "the exit's ack did not reach the runner", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return slices.Contains(f.acks, 2) })
}

// A relay goes once its agent's session has left its runner, though that runner is not linked; and a new holder at the same name,
// whose records start over, ends the reader of the old one.
func TestARelayGoesWithItsSessionAndAHolderStartedAgainEndsItsReader(t *testing.T) {
	f, m, sock := relayed(t)
	rd, err := holder.Open(context.Background(), sock, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer rd.Close()
	if _, err := rd.Next(); err != nil {
		t.Fatal(err)
	}
	f.drop()
	f.mu.Lock()
	f.pid, f.linked = 2, true
	f.mu.Unlock()
	if _, err := rd.Next(); err != nil { // the exit, still queued
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := rd.Next(); done <- err }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("the old holder's reader read the new one's records")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the old holder's reader was not ended")
	}

	f.drop()
	f.mu.Lock()
	f.gone = true
	f.mu.Unlock()
	m.Sync()
	if holder.Alive(sock) {
		t.Fatal("the relay of a session that left its runner is kept while the runner is away")
	}
}
