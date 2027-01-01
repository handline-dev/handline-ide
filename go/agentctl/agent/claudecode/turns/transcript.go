package turns

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// interrupted are the texts of the user entry Claude Code writes when Esc ends a turn: the second when a tool was running or asking.
var interrupted = map[string]bool{"[Request interrupted by user]": true, "[Request interrupted by user for tool use]": true}

func interruptEntry(line []byte) bool {
	var e struct {
		Type    string `json:"type"`
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &e) != nil || e.Type != "user" {
		return false
	}
	var text string
	if json.Unmarshal(e.Message.Content, &text) == nil {
		return interrupted[text]
	}
	var parts []struct{ Type, Text string }
	json.Unmarshal(e.Message.Content, &parts)
	for _, p := range parts {
		if p.Type == "text" && interrupted[p.Text] {
			return true
		}
	}
	return false
}

// tail hands on each whole line appended to a file since it was opened.
type tail struct {
	f       *os.File
	partial []byte
}

func newTail(path string) (*tail, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	// From the end: what is already there belongs to turns before this one. An Esc in the moment between the prompt's hook and
	// this open is not seen, and the turn then stays open until the next prompt.
	if _, err := f.Seek(0, io.SeekEnd); err != nil {
		f.Close()
		return nil, err
	}
	return &tail{f: f}, nil
}

func (t *tail) read(line func([]byte)) {
	t.readFrom(t.f, line)
}

func (t *tail) readThrough(end int64, line func([]byte)) {
	if offset, err := t.f.Seek(0, io.SeekCurrent); err == nil && offset < end {
		t.readFrom(io.LimitReader(t.f, end-offset), line)
	}
}

func (t *tail) readFrom(reader io.Reader, line func([]byte)) {
	buf := make([]byte, 64<<10)
	for {
		n, err := reader.Read(buf)
		t.partial = append(t.partial, buf[:n]...)
		for {
			i := bytes.IndexByte(t.partial, '\n')
			if i < 0 {
				break
			}
			line(t.partial[:i])
			t.partial = t.partial[i+1:]
		}
		if err != nil || n == 0 {
			return
		}
	}
}

// watchLines calls line for each line appended to path, woken by the file system.
// When finish is set, closing the watch also drains rows written before stop.
func watchLines(path string, line, finish func([]byte)) (stop func(), err error) {
	t, err := newTail(path)
	if err != nil {
		return nil, err
	}
	if finish == nil {
		stop, err = watchFile(path, func() { t.read(line) }, func() { t.f.Close() })
	} else {
		stop, err = t.watchThroughStop(path, line, finish)
	}
	if err != nil {
		t.f.Close()
	}
	return stop, err
}

func (t *tail) watchThroughStop(path string, line, finish func([]byte)) (func(), error) {
	var limit atomic.Int64 // one past the size at stop, or zero while still watching
	stop, err := watchFile(path, func() {
		info, err := t.f.Stat()
		if err != nil {
			return
		}
		end := info.Size()
		if closing := limit.Load(); closing != 0 {
			end = min(end, closing-1)
		}
		t.readThrough(end, line)
	}, func() {
		if closing := limit.Load(); closing != 0 {
			t.readThrough(closing-1, finish)
		}
		t.f.Close()
	})
	if err != nil {
		return nil, err
	}
	return func() {
		if info, err := t.f.Stat(); err == nil {
			limit.Store(info.Size() + 1)
		}
		stop()
	}, nil
}

// transcriptRetry and transcriptGiveUp are how often, and for how long, a transcript that does not exist yet is looked for: the hook can
// name the file a moment before the session creates it.
const transcriptRetry, transcriptGiveUp = 500 * time.Millisecond, time.Minute

// watchTranscript watches the session's transcript and, when SubLines is set, its subagents' own; the stop ends both.
func (t *Tracker) watchTranscript(agent, session, path string, epoch uint64) func() {
	main := t.watchMain(agent, session, path, epoch)
	if t.SubLines == nil {
		return main
	}
	subs := t.watchSubagents(agent, session, path)
	return func() {
		if main != nil {
			main()
		}
		subs()
	}
}

func (t *Tracker) watchMain(agent, session, path string, epoch uint64) func() {
	var told func([]byte)
	if t.Lines != nil {
		told = t.Lines(agent, session)
	}
	var finish func([]byte)
	if strings.HasPrefix(filepath.Base(path), "rollout-") {
		finish = told
	}
	watch := func() (func(), error) {
		return watchLines(path, func(line []byte) {
			if told != nil {
				told(line)
			}
			if interruptEntry(line) {
				t.interruptAt(agent, epoch)
			} else if d, call := toolCall(line); d != nil {
				t.calledAt(agent, d, call, epoch)
			}
		}, finish)
	}
	stop, err := watch()
	if err == nil {
		return stop
	}
	if !errors.Is(err, fs.ErrNotExist) {
		if t.Log != nil {
			t.Log("  turns: %s: cannot watch the transcript, an Esc will not be seen: %v", agent, err)
		}
		return nil
	}
	every := t.retryWait
	if every == 0 {
		every = transcriptRetry
	}
	quit := make(chan struct{})
	var once sync.Once
	var mu sync.Mutex
	var inner func()
	go func() {
		tick := time.NewTicker(every)
		defer tick.Stop()
		give := time.After(transcriptGiveUp)
		for {
			select {
			case <-quit:
				return
			case <-give:
				if t.Log != nil {
					t.Log("  turns: %s: the transcript did not appear, an Esc will not be seen: %v", agent, err)
				}
				return
			case <-tick.C:
				mu.Lock()
				select {
				case <-quit: // stopped while this attempt waited for the lock
					mu.Unlock()
					return
				default:
				}
				s, e := watch()
				if e == nil {
					inner = s
				}
				mu.Unlock()
				if e == nil || !errors.Is(e, fs.ErrNotExist) {
					return
				}
			}
		}
	}()
	return func() {
		once.Do(func() { close(quit) })
		mu.Lock()
		defer mu.Unlock()
		if inner != nil {
			inner()
			inner = nil
		}
	}
}
