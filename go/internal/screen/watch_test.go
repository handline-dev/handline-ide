package screen

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

type frames struct {
	mu   sync.Mutex
	got  [][2]int
	ends int
}

func (f *frames) frame(_ []byte, w, h int) {
	f.mu.Lock()
	f.got = append(f.got, [2]int{w, h})
	f.mu.Unlock()
}
func (f *frames) count() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.got) }

// An act tells what it pointed at: the element's box, else its point as a box one pixel across, and nothing for typing.
func TestAnActTellsWhatItPointedAt(t *testing.T) {
	e, _, h := driving(t)
	type told struct {
		act string
		box map[string]any
	}
	var got []told
	e.Acted = func(agent, act string, box map[string]any) { got = append(got, told{act, box}) }
	if _, err := e.see(&rpc.Conn{}, map[string]any{"agent": "a1", "app": "Finder", "why": "look", "ask": "s"}); err != nil {
		t.Fatal(err)
	}
	h.frame = map[string]any{"x": 5, "y": 6, "width": 70, "height": 20}
	if _, err := control(e, map[string]any{"action": "click", "element": json.Number("2")}); err != nil {
		t.Fatal(err)
	}
	h.frame = nil
	if _, err := control(e, map[string]any{"action": "click", "x": json.Number("100"), "y": json.Number("60")}); err != nil {
		t.Fatal(err)
	}
	if _, err := control(e, map[string]any{"action": "type", "text": "hi"}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].box["width"] != 70.0 || got[1].box["x"] != 100.0 || got[1].box["height"] != 1.0 || got[2].act != "type" || got[2].box != nil {
		t.Fatalf("told %+v", got)
	}
}

// A window is watched only while its agent controls it, over a stream that lasts as long: a Take over closes it, the agent's next act
// opens one again, and one that ends by itself is asked for again.
func TestAControlledWindowIsStreamedWhileWatched(t *testing.T) {
	e, _, h := driving(t)
	h.streams = make(chan *io.PipeWriter, 4)
	e.Retry = time.Millisecond
	asks := allowing(e, Answer{Allow: true})
	var f frames
	if _, err := e.Watch("a1", f.frame, func() { f.ends++ }); !errors.Is(err, ErrNotDriven) {
		t.Fatalf("watch before control: %v", err)
	}
	if _, err := control(e, map[string]any{"action": "type", "text": "hi"}); err != nil {
		t.Fatal(err)
	}
	if len(h.streams) != 0 {
		t.Fatal("a window nobody watches is streamed")
	}
	stop, err := e.Watch("a1", f.frame, func() { f.ends++ })
	if err != nil {
		t.Fatal(err)
	}
	send := func(w *io.PipeWriter) error {
		_, err := io.WriteString(w, `{"width":40,"height":30,"data":"anBn"}`+"\n")
		return err
	}
	first := <-h.streams
	if err := send(first); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return f.count() == 1 })
	_ = first.Close()
	second := <-h.streams
	if err := send(second); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return f.count() == 2 })
	if f.got[1] != [2]int{40, 30} {
		t.Fatalf("frames %v", f.got)
	}

	e.Revoke("a1")
	waitFor(t, func() bool { return send(second) != nil }) // the stream is closed
	if _, err := e.Watch("a1", f.frame, nil); !errors.Is(err, ErrNotDriven) {
		t.Fatalf("watch after the take over: %v", err)
	}
	held := "Ann"
	e.Held = func(string) string { return held }
	if _, err := control(e, map[string]any{"action": "type", "text": "x"}); err == nil || !strings.Contains(err.Error(), "Ann has the window") {
		t.Fatalf("while held: %v", err)
	}
	held = ""
	if _, err := control(e, map[string]any{"action": "type", "text": "x"}); err != nil || len(*asks) != 2 {
		t.Fatalf("after the give back: %v, asks %d", err, len(*asks))
	}
	third := <-h.streams
	stop()
	waitFor(t, func() bool { return send(third) != nil })
	e.EndControl("a1")
	if f.ends != 0 {
		t.Fatalf("a stopped watch was told %d times", f.ends)
	}
	if _, err := e.Watch("a1", f.frame, nil); !errors.Is(err, ErrNotDriven) {
		t.Fatalf("watch after the turn: %v", err)
	}
	if err := e.AllowControl(context.Background(), "a1", "z", "x", finder); err != nil || len(*asks) != 3 {
		t.Fatalf("after the turn: %v, asks %d", err, len(*asks))
	}
}

// The turn's end tells a watcher.
func TestTheTurnsEndTellsAWatcher(t *testing.T) {
	e, _, h := driving(t)
	h.streams = make(chan *io.PipeWriter, 1)
	allowing(e, Answer{Allow: true})
	if _, err := control(e, map[string]any{"action": "type", "text": "hi"}); err != nil {
		t.Fatal(err)
	}
	var f frames
	stop, err := e.Watch("a1", f.frame, func() { f.ends++ })
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	<-h.streams
	e.EndControl("a1")
	if f.ends != 1 {
		t.Fatalf("the turn's end told %d watchers", f.ends)
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for range 200 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out")
}
