package screen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

// pngOf is a small real PNG: the helper's pictures are decoded before they are sent on.
func pngOf() []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 40, 30)))
	return b.Bytes()
}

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

// A window is watched only while its agent controls it; each act sends its picture, and a Take over ends the control so the next act
// asks again, or is refused while the person holds the window.
func TestAControlledWindowSendsPicturesAndATakeOverEndsTheControl(t *testing.T) {
	e, _, h := driving(t)
	h.picture = func(any) []byte { return pngOf() }
	e.Refresh = time.Hour
	asks := allowing(e, Answer{Allow: true})
	var f frames
	if _, err := e.Watch("a1", f.frame, func() { f.ends++ }); !errors.Is(err, ErrNotDriven) {
		t.Fatalf("watch before control: %v", err)
	}
	if _, err := control(e, map[string]any{"action": "type", "text": "hi"}); err != nil {
		t.Fatal(err)
	}
	stop, err := e.Watch("a1", f.frame, func() { f.ends++ })
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	waitFor(t, func() bool { return f.count() == 1 }) // the first picture
	if _, err := control(e, map[string]any{"action": "type", "text": "more"}); err != nil {
		t.Fatal(err)
	}
	if f.count() != 2 || f.got[1] != [2]int{40, 30} {
		t.Fatalf("frames %v", f.got)
	}
	if len(*asks) != 1 {
		t.Fatalf("asks %d", len(*asks))
	}

	e.Revoke("a1")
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
	e.EndControl("a1")
	if f.ends != 1 {
		t.Fatalf("the turn's end told %d watchers", f.ends)
	}
	if err := e.AllowControl(context.Background(), "a1", "z", "x", finder); err != nil || len(*asks) != 3 {
		t.Fatalf("after the turn: %v, asks %d", err, len(*asks))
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
