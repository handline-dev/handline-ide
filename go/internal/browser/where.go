package browser

import (
	"encoding/json"
	"os"
	"sync"
	"time"

	"github.com/handline/handline/go/internal/screenpipe"
)

// whereWithin is how long the browser has to list its pages when a view asks where it is.
const whereWithin = time.Second

// Where is the address and title of the page the agent works in, in the browser in dir; ok is false when none runs or it has no page.
func Where(dir string) (url, title string, ok bool) {
	data, err := os.ReadFile(stateFile(dir)) // no process check: a view asks often, and a browser gone does not answer
	if err != nil {
		return "", "", false
	}
	b := &Browser{Dir: dir}
	if json.Unmarshal(data, b) != nil || b.Port == 0 {
		return "", "", false
	}
	list, err := b.pagesWithin(whereWithin)
	if err != nil || len(list) == 0 {
		return "", "", false
	}
	pick := list[0]
	for _, t := range list {
		if t.ID == b.PageID {
			pick = t
			break
		}
	}
	return pick.URL, pick.Title, true
}

// Follow tells changed each time a page of the browser in dir opens, closes, moves or retitles, until stop or the browser ends, when
// it tells ended. changed runs on the reader: it must not wait. screenpipe.ErrNotOpen when none runs.
func Follow(dir string, changed, ended func()) (stop func(), err error) {
	b := kept(dir)
	if b == nil {
		return nil, screenpipe.ErrNotOpen
	}
	c, err := b.dialBrowser()
	if err != nil {
		return nil, err
	}
	c.within = answerWithin // a busy browser is slow, not gone
	if _, err := c.call("Target.setDiscoverTargets", map[string]any{"discover": true}); err != nil {
		c.close()
		return nil, err
	}
	stopped := make(chan struct{})
	go func() {
		for {
			_ = c.ws.SetReadDeadline(time.Time{})
			var m message
			if err := c.ws.ReadJSON(&m); err != nil {
				break
			}
			switch m.Method {
			case "Target.targetDestroyed": // names no type: a page may have gone
				changed()
			case "Target.targetCreated", "Target.targetInfoChanged":
				var e struct {
					TargetInfo struct{ Type string } `json:"targetInfo"`
				}
				if json.Unmarshal(m.Params, &e) == nil && e.TargetInfo.Type == "page" {
					changed()
				}
			}
		}
		select {
		case <-stopped:
		default:
			ended()
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(stopped)
			c.close()
		})
	}, nil
}
