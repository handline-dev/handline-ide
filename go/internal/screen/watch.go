package screen

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"time"
)

// ErrNotDriven is Watch's answer for an agent that is not controlling a window now.
var ErrNotDriven = errors.New("the agent is not controlling a window now")

// DefaultRetry is how long after a window's stream ended or did not start it is asked for again.
const DefaultRetry = 5 * time.Second

// windowOf is the window each agent controls now (until a Take over, a Stop or the end of its turn), and who watches it.
type windowOf struct {
	mu      sync.Mutex
	window  map[string]Window
	viewers map[string]map[*viewer]bool
}

// viewer is one watch of an agent's controlled window. moved is told when that window changes or its control ends.
type viewer struct {
	frame func(jpeg []byte, width, height int)
	ended func()
	stop  chan struct{}
	moved chan struct{}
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
	was, ok := e.window.window[agent]
	e.window.window[agent] = w
	if !ok || was.ID != w.ID {
		e.moved(agent)
	}
}

// moved wakes agent's watchers; e.window.mu is held.
func (e *Env) moved(agent string) {
	for v := range e.window.viewers[agent] {
		select {
		case v.moved <- struct{}{}:
		default:
		}
	}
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
	e.moved(agent)
	e.window.mu.Unlock()
}

// Watch sends frame the picture of the window agent controls, as JPEGs, each time it changes. The window is captured only while it is
// watched. ended is told once if the control ends with its turn. stop ends the watch.
func (e *Env) Watch(agent string, frame func(jpeg []byte, width, height int), ended func()) (stop func(), err error) {
	if _, ok := e.driven(agent); !ok {
		return nil, ErrNotDriven
	}
	v := &viewer{frame: frame, ended: ended, stop: make(chan struct{}), moved: make(chan struct{}, 1)}
	e.window.mu.Lock()
	if e.window.viewers == nil {
		e.window.viewers = map[string]map[*viewer]bool{}
	}
	if e.window.viewers[agent] == nil {
		e.window.viewers[agent] = map[*viewer]bool{}
	}
	e.window.viewers[agent][v] = true
	e.window.mu.Unlock()
	go e.follow(agent, v)
	return func() {
		v.close()
		e.window.mu.Lock()
		delete(e.window.viewers[agent], v)
		e.window.mu.Unlock()
	}, nil
}

// follow streams to v whichever window agent controls, until v is closed.
func (e *Env) follow(agent string, v *viewer) {
	for {
		w, ok := e.driven(agent)
		var pictures io.ReadCloser
		var over chan struct{} // closed when the stream ended by itself or by Close
		var retry <-chan time.Time
		if ok && e.Helper != nil {
			p, err := e.Helper.Stream("streamWindow", map[string]any{"windowId": w.ID})
			if err == nil {
				pictures, over = p, make(chan struct{})
				go func() {
					defer close(over)
					e.send(pictures, agent, w, v)
				}()
			} else {
				retry = time.After(cmp.Or(e.Retry, DefaultRetry))
			}
		}
		stopped := false
		select {
		case <-v.stop:
			stopped = true
		case <-v.moved:
		case <-retry:
		case <-over:
			select {
			case <-v.stop:
				stopped = true
			case <-v.moved:
			case <-time.After(cmp.Or(e.Retry, DefaultRetry)):
			}
		}
		if pictures != nil {
			_ = pictures.Close()
			<-over
		}
		if stopped {
			return
		}
	}
}

// send gives v each picture of w the helper streams, a JSON line each, while agent still controls w.
func (e *Env) send(pictures io.Reader, agent string, w Window, v *viewer) {
	lines := bufio.NewReader(pictures)
	for {
		line, err := lines.ReadBytes('\n')
		if err != nil {
			return
		}
		var p struct {
			Data          []byte `json:"data"`
			Width, Height int
		}
		if json.Unmarshal(line, &p) != nil || len(p.Data) == 0 {
			continue
		}
		if cur, ok := e.driven(agent); !ok || cur.ID != w.ID {
			return
		}
		select {
		case <-v.stop:
			return
		default:
		}
		v.frame(p.Data, p.Width, p.Height)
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
