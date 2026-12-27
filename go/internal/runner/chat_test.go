package runner

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/holder"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// A line the master writes again, its first answer lost with the link, reaches the CLI once; a name outside the chat folder is refused.
func TestAChatLineWrittenTwiceReachesTheCLIOnce(t *testing.T) {
	home, err := os.MkdirTemp("", "rc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	sock := paths.ChatSocket(home, "bob")
	os.MkdirAll(filepath.Dir(sock), 0o700)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go holder.Run(ctx, holder.Config{Argv: []string{"/bin/cat"}, Socket: sock, Linger: time.Second}) // what it is given comes back
	for end := time.Now().Add(5 * time.Second); !holder.Alive(sock); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no holder")
		}
	}
	r := &Runner{cfg: Config{Home: home}}
	name := filepath.Base(sock)
	if got, err := r.chatList(); err != nil || len(got.(map[string]any)["holders"].([]string)) != 1 {
		t.Fatalf("listed %v %v", got, err)
	}
	for _, line := range []string{`{"n":1}`, `{"n":1}`, `{"n":2}`} {
		if _, err := r.chatWrite(map[string]any{"holder": name, "line": line}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.chatWrite(map[string]any{"holder": "../daemon.sock", "line": `{"n":3}`}); err == nil {
		t.Fatal("a socket outside the chat folder was written")
	}
	rd, err := holder.Open(ctx, sock, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer rd.Close()
	for _, want := range []string{`{"n":1}`, `{"n":2}`} {
		rec, err := rd.Next()
		if err != nil || string(rec.Line) != want {
			t.Fatalf("read %s %v, want %s", rec.Line, err, want)
		}
	}
}

// A holder record more than a message of the link holds goes up as a gap with its seq, not as a message the master ends the link on.
func TestAChatRecordPastTheLinkMessageGoesUpAsAGap(t *testing.T) {
	home, err := os.MkdirTemp("", "rc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	sock := paths.ChatSocket(home, "bob")
	if err := os.MkdirAll(filepath.Dir(sock), 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { _, _ = holder.Run(ctx, holder.Config{Argv: []string{"/bin/cat"}, Socket: sock, Linger: time.Second}) }()
	for end := time.Now().Add(5 * time.Second); !holder.Alive(sock); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no holder")
		}
	}
	r := &Runner{cfg: Config{Home: home, Log: func(string, ...any) {}}}
	name := filepath.Base(sock)
	big := `{"n":"` + strings.Repeat("x", 2<<20) + `"}`
	for _, line := range []string{`{"n":1}`, big, `{"n":3}`} {
		if _, err := r.chatWrite(map[string]any{"holder": name, "line": line}); err != nil {
			t.Fatal(err)
		}
	}
	got := make(chan map[string]any, 8)
	if _, err := r.chatRead(map[string]any{"stream": "s1", "holder": name, "from": 0}, func(_ string, p map[string]any) bool {
		got <- p
		return true
	}); err != nil {
		t.Fatal(err)
	}
	var recs []holder.Record
	for len(recs) < 3 {
		select {
		case p := <-got:
			if p["method"] != "record" {
				continue
			}
			if !rpc.FitsMessage(p) {
				t.Fatalf("a notice of %d bytes would end the link", len(p["record"].(string)))
			}
			var rec holder.Record
			if err := json.Unmarshal([]byte(p["record"].(string)), &rec); err != nil {
				t.Fatal(err)
			}
			recs = append(recs, rec)
		case <-time.After(5 * time.Second):
			t.Fatalf("got %d records", len(recs))
		}
	}
	if recs[1].Holder != "gap" || recs[1].Seq != 2 || string(recs[2].Line) != `{"n":3}` {
		t.Fatalf("records %+v", recs)
	}
}
