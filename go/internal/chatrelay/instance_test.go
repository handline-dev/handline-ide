package chatrelay

import (
	"context"
	"errors"
	"maps"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/agentctl/holder"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// bound is a runner that answers the instance requests: what it says of a write is result or err, and its reads are of instance.
type bound struct {
	*fakeRunners
	instance string
	result   map[string]any
	err      error
}

func TestOlderRunnerListCanProveAHolderAbsentButNotIdentifyOne(t *testing.T) {
	f := &fakeRunners{linked: true, live: true}
	b := &bound{fakeRunners: f, err: rpc.BadRequestError("no such method", "method", rpc.NoSuchMethod)}
	name := filepath.Base(paths.ChatSocket("", "bob"))
	if _, err := Serves(b, "n1", "instance", name); err == nil {
		t.Fatal("a listed holder does not prove which instance serves")
	}
	f.mu.Lock()
	f.live = false
	f.mu.Unlock()
	if serves, err := Serves(b, "n1", "instance", name); err != nil || serves {
		t.Fatal("an absent holder was not proven ended", serves, err)
	}
}

func (b *bound) Call(node, method string, p map[string]any) (map[string]any, error) {
	b.mu.Lock()
	linked := b.linked
	b.mu.Unlock()
	if !linked {
		return nil, errors.New("not linked")
	}
	switch method {
	case "runner.chat.identify":
		return map[string]any{"instance": b.instance}, nil
	case "runner.chat.write_bound":
		return b.result, b.err
	case "runner.chat.serves":
		return map[string]any{"serves": p["instance"] == b.instance}, b.err
	}
	return b.fakeRunners.Call(node, method, p)
}

func (b *bound) Quick(node, method string, p map[string]any) (map[string]any, error) {
	return b.Call(node, method, p)
}

func (b *bound) Stream(node, method string, p map[string]any, on func(map[string]any), ended func()) (map[string]any, string, func(), error) {
	reply, id, stop, err := b.fakeRunners.Stream(node, method, p, on, ended)
	if reply != nil {
		reply["instance"] = b.instance
	}
	return reply, id, stop, err
}

// Over the relay a bound write says written, replaced or not known as its runner does; only a runner that is linked and answers
// proves a holder gone; and an attached reader is told the instance before any record.
func TestInstanceRequestsOverTheRelay(t *testing.T) {
	f, m, sock := relayed(t)
	b := &bound{fakeRunners: f, instance: "one", result: map[string]any{"accepted": true}}
	m.mu.Lock()
	m.Runners = b
	m.mu.Unlock()
	if got, err := holder.Identify(sock); got != "one" || err != nil {
		t.Fatalf("identified %q %v", got, err)
	}
	rd, err := holder.Attach(context.Background(), sock, 0)
	if err != nil || rd.Instance() != "one" {
		t.Fatalf("attached %v %v", rd, err)
	}
	if rec, err := rd.Next(); err != nil || rec.Seq != 1 {
		t.Fatalf("read %+v %v", rec, err)
	}
	rd.Close()

	write := func() error { return holder.WriteTo(sock, "one", []byte(`{}`)) }
	if err := write(); err != nil {
		t.Fatal(err)
	}
	b.result = map[string]any{"accepted": false, "replaced": true, "error": "replaced"}
	if err := write(); !errors.Is(err, holder.ErrReplaced) {
		t.Fatalf("replaced: %v", err)
	}
	b.err = errors.New("runner.chat.write_bound: no answer in 30s")
	if err := write(); !errors.Is(err, holder.ErrUnsettled) {
		t.Fatalf("a lost answer: %v", err)
	}
	b.err = rpc.BadRequestError("no such method", "method", rpc.NoSuchMethod)
	if err := write(); err == nil || errors.Is(err, holder.ErrUnsettled) {
		t.Fatalf("an old runner: %v", err)
	}
	b.err = nil

	if serves, err := Serves(b, "n1", "one", ""); !serves || err != nil {
		t.Fatalf("serves %v %v", serves, err)
	}
	if serves, err := Serves(b, "n1", "two", ""); serves || err != nil {
		t.Fatalf("serves another %v %v", serves, err)
	}
	f.drop()
	if _, err := Serves(b, "n1", "one", ""); err == nil {
		t.Fatal("a disconnected runner said something of its holder")
	}
	if err := write(); err == nil || errors.Is(err, holder.ErrUnsettled) {
		t.Fatalf("a write never sent: %v", err)
	}
	if _, err := holder.Attach(context.Background(), sock, 0); err == nil {
		t.Fatal("attached with the runner away")
	}
}

// A reader that comes back to a runner whose holder is another instance ends, and is given none of the new one's records.
func TestAnotherInstanceEndsTheReader(t *testing.T) {
	f, _, sock := relayed(t)
	f.mu.Lock()
	f.recs = []holder.Record{{Seq: 1, ID: "one", Line: []byte(`{}`)}}
	f.mu.Unlock()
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
	f.recs, f.linked = []holder.Record{{Seq: 2, ID: "two", Line: []byte(`{}`)}}, true
	f.mu.Unlock()
	if rec, err := rd.Next(); err == nil {
		t.Fatalf("given %+v of another instance", rec)
	}
}

// shaped is a runner whose stream reply is reply.
type shaped struct {
	*fakeRunners
	reply map[string]any
}

func (s *shaped) Stream(node, method string, p map[string]any, on func(map[string]any), ended func()) (map[string]any, string, func(), error) {
	reply, id, stop, err := s.fakeRunners.Stream(node, method, p, on, ended)
	if reply != nil {
		maps.Copy(reply, s.reply)
	}
	return reply, id, stop, err
}

// The relay calls its runner's holder one from before Attach only on the runner's word, or from a runner that says no instance at
// all, and names the runner either way it is attached to.
func TestOnlyTheRunnersWordMakesARelayedHolderLegacy(t *testing.T) {
	for name, c := range map[string]struct {
		reply          map[string]any
		ok, legacy     bool
		instance, away string
	}{
		"a runner from before instances": {reply: map[string]any{}, ok: true, legacy: true},
		"proven by its runner":           {reply: map[string]any{"instance": "", "legacy": true}, ok: true, legacy: true},
		"current":                        {reply: map[string]any{"instance": "one", "legacy": false}, ok: true, instance: "one"},
		"an empty instance alone":        {reply: map[string]any{"instance": ""}},
		"not legacy and no instance":     {reply: map[string]any{"instance": "", "legacy": false}},
		"the runner away":                {reply: map[string]any{}, away: "away"},
	} {
		t.Run(name, func(t *testing.T) {
			f, m, sock := relayed(t)
			m.mu.Lock()
			m.Runners = &shaped{fakeRunners: f, reply: c.reply}
			m.mu.Unlock()
			if c.away != "" {
				f.drop()
			}
			rd, legacy, err := holder.Connect(context.Background(), sock, 0)
			if !c.ok {
				if err == nil || legacy || rd != nil {
					t.Fatalf("connected %+v legacy %v: %v", rd, legacy, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer rd.Close()
			if legacy != c.legacy || rd.Instance() != c.instance || rd.Node() != "n1" {
				t.Fatalf("legacy %v, instance %q, node %q", legacy, rd.Instance(), rd.Node())
			}
			if rec, err := rd.Next(); err != nil || rec.Seq != 1 {
				t.Fatalf("read %+v %v", rec, err)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if len(f.froms) != 1 { // what was proven is of the connection read, not of a second one
				t.Fatalf("%d streams", len(f.froms))
			}
		})
	}
}
