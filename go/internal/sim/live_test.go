package sim

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/screenpipe"
)

// TestLiveDragShowsAsItMoves times a person's drag on a booted iOS Simulator: from the press to the first frame that differs from the
// one before it. It needs a device booted with `hl sim boot` under HANDLINE_SIM_HOME (a scratch home), and HANDLINE_SIM_IDB naming the
// folder of the idb tools, or empty to time the driver's own path. Opt in with HANDLINE_LIVE=1.
func TestLiveDragShowsAsItMoves(t *testing.T) {
	home := os.Getenv("HANDLINE_SIM_HOME")
	if os.Getenv("HANDLINE_LIVE") == "" || home == "" {
		t.Skip("a live check: set HANDLINE_LIVE=1 and HANDLINE_SIM_HOME")
	}
	e := &Env{Home: home}
	if os.Getenv("HANDLINE_SIM_IDB") == "" {
		t.Setenv("HANDLINE_SIM_IDB", t.TempDir()) // no tools there: the driver's path
	}
	var b *Booted
	for _, d := range e.All() {
		if d.Platform == "ios" {
			b = d
		}
	}
	if b == nil {
		t.Fatal("no iOS device is booted under the home")
	}
	if err := e.Launch(b, "com.apple.Preferences"); err != nil {
		t.Fatal(err)
	}
	c, err := e.OpenCast(b.Agent)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var last []byte
	var lastAt time.Time
	if err := c.Start(func(f screenpipe.Frame) { mu.Lock(); last, lastAt = f.JPEG, time.Now(); mu.Unlock() }, func() {}); err != nil {
		t.Fatal(err)
	}
	defer c.Stop()
	latest := func() ([]byte, time.Time) { mu.Lock(); defer mu.Unlock(); return last, lastAt }
	time.Sleep(8 * time.Second) // the first frame, and the companion up
	c.tmu.Lock()
	t.Logf("streaming: %v", c.live != nil)
	c.tmu.Unlock()
	var took []time.Duration
	y0, y1 := 650.0, 250.0
	for trial := range 2 {
		base, _ := latest()
		start := time.Now()
		in := func(action string, y float64) {
			if err := c.Input(screenpipe.Input{Kind: "mouse", Action: action, Button: "left", X: 200, Y: y}); err != nil {
				t.Fatal(err)
			}
		}
		in("down", y0)
		from, to := y0, y1
		go func() { // the web client sends a move every 50 ms
			for i := 1; i <= 12; i++ {
				time.Sleep(50 * time.Millisecond)
				in("move", from+(to-from)*float64(i)/12)
			}
			in("up", to)
		}()
		moved := time.Duration(0)
		for time.Since(start) < 10*time.Second {
			if f, at := latest(); at.After(start) && differs(base, f) {
				moved = at.Sub(start)
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Logf("trial %d: the first frame that moved came %v after the press", trial, moved)
		took = append(took, moved)
		time.Sleep(6 * time.Second) // it all settles; the next drag goes back
		y0, y1 = y1, y0
	}
	sort.Slice(took, func(i, j int) bool { return took[i] < took[j] })
	t.Logf("median %v, least %v, most %v", took[len(took)/2], took[0], took[len(took)-1])
}

// differs is whether two frames of one size are far enough apart to be a picture that moved, not a clock that ticked.
func differs(a, b []byte) bool {
	ia, err := jpeg.Decode(bytes.NewReader(a))
	if err != nil {
		return false
	}
	ib, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil || ia.Bounds() != ib.Bounds() {
		return true
	}
	var sum, n int
	r := ia.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y += 3 {
		for x := r.Min.X; x < r.Max.X; x += 3 {
			sum += diff(ia, ib, x, y)
			n++
		}
	}
	return float64(sum)/float64(n) > 3
}

func diff(a, b image.Image, x, y int) int {
	ar, ag, ab, _ := a.At(x, y).RGBA()
	br, bg, bb, _ := b.At(x, y).RGBA()
	d := func(p, q uint32) int {
		if p > q {
			return int(p-q) >> 8
		}
		return int(q-p) >> 8
	}
	return d(ar, br) + d(ag, bg) + d(ab, bb)
}
