package screen

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png" // the helper's pictures
	"sync"
	"time"
)

// ErrNotDriven is Watch's answer for an agent that is not controlling a window now.
var ErrNotDriven = errors.New("the agent is not controlling a window now")

// DefaultRefresh is how often a watched window is pictured again while its agent does nothing in it.
const DefaultRefresh = 5 * time.Second

// jpegQuality is the quality of the pictures a watcher is sent.
const jpegQuality = 70

// windowOf is the window each agent controls now (until a Take over, a Stop or the end of its turn), and who watches it.
type windowOf struct {
	mu      sync.Mutex
	window  map[string]Window
	viewers map[string]map[*viewer]bool
	pushed  map[string]time.Time
}

// viewer is one watch of an agent's controlled window.
type viewer struct {
	frame func(jpeg []byte, width, height int)
	ended func()
	stop  chan struct{}
	once  sync.Once
}

func (v *viewer) close() { v.once.Do(func() { close(v.stop) }) }

// drive notes w as the window agent controls now.
func (e *Env) drive(agent string, w Window) {
	e.window.mu.Lock()
	defer e.window.mu.Unlock()
	if e.window.window == nil {
		e.window.window = map[string]Window{}
	}
	e.window.window[agent] = w
}

func (e *Env) driven(agent string) (Window, bool) {
	e.window.mu.Lock()
	defer e.window.mu.Unlock()
	w, ok := e.window.window[agent]
	return w, ok
}

// Revoke ends agent's control of its window at once: its one-off grants and the window it drives, so the next act asks again. Its
// watchers stop getting pictures but are not told it ended: a person who took over still holds the window.
func (e *Env) Revoke(agent string) {
	e.grants.mu.Lock()
	delete(e.grants.held, agent)
	e.grants.mu.Unlock()
	e.window.mu.Lock()
	delete(e.window.window, agent)
	e.window.mu.Unlock()
}

// Watch sends frame the picture of the window agent controls, as JPEGs: each time an act or a read pictures it, and while it sits idle
// every Refresh. ended is told once if the control ends with its turn. stop ends the watch.
func (e *Env) Watch(agent string, frame func(jpeg []byte, width, height int), ended func()) (stop func(), err error) {
	if _, ok := e.driven(agent); !ok {
		return nil, ErrNotDriven
	}
	v := &viewer{frame: frame, ended: ended, stop: make(chan struct{})}
	e.window.mu.Lock()
	if e.window.viewers == nil {
		e.window.viewers = map[string]map[*viewer]bool{}
	}
	if e.window.viewers[agent] == nil {
		e.window.viewers[agent] = map[*viewer]bool{}
	}
	e.window.viewers[agent][v] = true
	e.window.mu.Unlock()
	go e.refreshLoop(agent, v)
	return func() {
		v.close()
		e.window.mu.Lock()
		delete(e.window.viewers[agent], v)
		e.window.mu.Unlock()
	}, nil
}

func (e *Env) refreshLoop(agent string, v *viewer) {
	every := cmp.Or(e.Refresh, DefaultRefresh)
	for first := true; ; first = false {
		if !first {
			select {
			case <-v.stop:
				return
			case <-time.After(every):
			}
		}
		w, ok := e.driven(agent)
		if !ok { // taken over: it is pictured again when the agent controls the window once more
			continue
		}
		e.window.mu.Lock()
		fresh := e.now().Sub(e.window.pushed[agent]) < every
		e.window.mu.Unlock()
		if first || !fresh {
			e.snap(agent, w)
		}
	}
}

// snap pictures w for its watchers, keeping nothing: the element numbers an agent holds come from its own reads.
func (e *Env) snap(agent string, w Window) {
	var s state
	if err := e.call("getAppState", map[string]any{"app": appOf(w.PID), "windowId": w.ID, "screenshotScale": 1}, &s); err != nil {
		return
	}
	if s.Screenshot == nil || s.Status.State != "captured" {
		return
	}
	if data, err := base64.StdEncoding.DecodeString(s.Screenshot.Data); err == nil {
		e.pushPicture(agent, w, data)
	}
}

// pushPicture gives the watchers of agent's controlled window w its picture, a PNG or a JPEG from the helper.
func (e *Env) pushPicture(agent string, w Window, data []byte) {
	e.window.mu.Lock()
	cur, ok := e.window.window[agent]
	var to []*viewer
	for v := range e.window.viewers[agent] {
		to = append(to, v)
	}
	if ok && cur.ID == w.ID && len(to) > 0 {
		if e.window.pushed == nil {
			e.window.pushed = map[string]time.Time{}
		}
		e.window.pushed[agent] = e.now()
	}
	e.window.mu.Unlock()
	if !ok || cur.ID != w.ID || len(to) == 0 {
		return
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return
	}
	b := img.Bounds()
	for _, v := range to {
		v.frame(out.Bytes(), b.Dx(), b.Dy())
	}
}

// endWatches tells the watchers of agent's window that its control ended, and drops them.
func (e *Env) endWatches(agent string) {
	e.window.mu.Lock()
	to := e.window.viewers[agent]
	delete(e.window.viewers, agent)
	e.window.mu.Unlock()
	for v := range to {
		v.close()
		if v.ended != nil {
			v.ended()
		}
	}
}
