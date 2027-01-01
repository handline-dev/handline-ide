package hooks

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/kit/jsontext"
)

// The hook spool: where a hook leaves an event when the daemon is down. The daemon reads
// the file and removes it; each line is applied once, by its request id.
const (
	spoolName    = "hook-spool.jsonl"
	rejectedName = "hook-spool-rejected.jsonl"
)

func spoolPath(home string) string { return filepath.Join(home, spoolName) }

func ingesting(home string) string { return filepath.Join(home, "hook-spool.ingesting") }

// spoolWaiting is whether events wait in the spool, or in an ingest that has not finished.
func spoolWaiting(home string) bool {
	_, err := os.Stat(spoolPath(home))
	return err == nil || spoolPending(home)
}

// spoolPending is whether a file left by an ingest that did not finish waits: events must keep the ids it may replay.
func spoolPending(home string) bool {
	_, err := os.Stat(ingesting(home))
	return err == nil
}

type spoolLine struct {
	agent, kind, requestID string
	data                   map[string]any
	at                     int64
}

// parse reads one spool line: the four keys and a request id, whatever its type, as text.
func parse(raw string) (spoolLine, error) {
	d := json.NewDecoder(strings.NewReader(raw))
	d.UseNumber()
	var m map[string]any
	if err := d.Decode(&m); err != nil {
		return spoolLine{}, fmt.Errorf("not JSON: %w", err)
	}
	if d.More() {
		return spoolLine{}, fmt.Errorf("extra data after the first JSON value")
	}
	var l spoolLine
	var ok bool
	if l.agent, ok = m["agent"].(string); !ok || l.agent == "" {
		return l, fmt.Errorf("agent is a name")
	}
	if l.kind, ok = m["kind"].(string); !ok || l.kind == "" {
		return l, fmt.Errorf("kind is a hook event name")
	}
	if l.data, ok = m["data"].(map[string]any); !ok {
		return l, fmt.Errorf("data is the hook's own object")
	}
	switch id := m["request_id"].(type) {
	case nil:
		return l, fmt.Errorf("no request_id")
	case string:
		l.requestID = id
	default:
		l.requestID = fmt.Sprint(id)
	}
	switch at := m["at"].(type) {
	case json.Number:
		if n, err := at.Int64(); err == nil {
			l.at = n
		} else if f, err := at.Float64(); err == nil {
			l.at = int64(f)
		} else {
			return l, fmt.Errorf("at is not a number")
		}
	default:
		return l, fmt.Errorf("at is when the hook ran, in epoch seconds")
	}
	if !safeName(l.agent) {
		return l, fmt.Errorf("agent is not a name this daemon keeps files for")
	}
	return l, nil
}

func safeName(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.ContainsAny(s, "/\\\x00")
}

// ReplayTurns gives the local tracker the complete spooled hooks without consuming or forwarding them.
func (h *Recorder) ReplayTurns() error {
	h.heardMu.Lock()
	defer h.heardMu.Unlock()
	return h.hearWaitingLocked()
}

func (h *Recorder) hearWaitingLocked() error {
	if h.Turns == nil && h.Forward == nil {
		return nil
	}
	for _, path := range []string{ingesting(h.Home), spoolPath(h.Home)} {
		file, err := os.Open(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if err := syscall.Flock(int(file.Fd()), syscall.LOCK_SH); err != nil {
			_ = file.Close()
			return err
		}
		data, err := io.ReadAll(file)
		_ = file.Close()
		if err != nil {
			return err
		}
		for raw := range strings.SplitSeq(string(data), "\n") {
			if raw == "" {
				continue
			}
			line, err := parse(raw)
			if err == nil {
				h.hearLocked(line.agent, line.kind, line.data, line.requestID, line.at)
			}
		}
	}
	return nil
}

// ViewOf hears all waiting events before returning a complete turn view.
func (h *Recorder) ViewOf(agent string) (turns.View, error) {
	h.heardMu.Lock()
	defer h.heardMu.Unlock()
	if err := h.hearWaitingLocked(); err != nil {
		return turns.View{}, err
	}
	return h.Turns.ViewOf(agent), nil
}

// Ingest applies every spooled line, then removes the file; the number applied. The file is renamed first, so a
// hook writing meanwhile starts a new one. A line that cannot be parsed is set aside; on a failure of the database
// the lines not yet applied stay in the file for the next try, and the ones already applied are safe to see again.
func (h *Recorder) Ingest() (int, error) {
	h.ingestMu.Lock()
	defer h.ingestMu.Unlock()
	h.heardMu.Lock()
	work := ingesting(h.Home)
	if _, err := os.Stat(work); os.IsNotExist(err) {
		if err := h.renameSpool(work); err != nil {
			h.heardMu.Unlock()
			return 0, err
		}
	}
	b, err := os.ReadFile(work)
	if os.IsNotExist(err) {
		h.heardMu.Unlock()
		return 0, nil
	}
	if err != nil {
		h.heardMu.Unlock()
		return 0, err
	}
	if h.Forward != nil {
		if err := h.hearWaitingLocked(); err != nil {
			h.heardMu.Unlock()
			return 0, err
		}
	}
	h.heardMu.Unlock()
	text := strings.ReplaceAll(strings.ToValidUTF8(string(b), "�"), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	n, rejected := 0, 0
	for i, raw := range lines {
		l, perr := parse(raw)
		if perr != nil {
			if !h.reject(raw, "ValueError", perr.Error()) {
				h.heardMu.Lock()
				err := keep(work, lines[i:])
				h.heardMu.Unlock()
				return n, err
			}
			rejected++
			continue
		}
		if err := h.apply(l.agent, l.kind, l.data, l.requestID, l.at); err != nil {
			h.Log("  spool: stopped at a line the database could not take (%v); %d line(s) left for the next try", err, len(lines)-i)
			h.heardMu.Lock()
			kerr := keep(work, lines[i:])
			h.heardMu.Unlock()
			if kerr != nil {
				return n, kerr
			}
			return n, err
		}
		n++
	}
	if rejected > 0 {
		h.Log("  spool: %d line(s) set aside in %s", rejected, filepath.Join(h.Home, rejectedName))
	}
	h.heardMu.Lock()
	err = os.Remove(work)
	if err == nil {
		for _, raw := range lines {
			if line, parseErr := parse(raw); parseErr == nil {
				delete(h.heardSpool, line.agent+"\x00"+line.requestID)
			}
		}
	}
	h.heardMu.Unlock()
	return n, err
}

func (h *Recorder) renameSpool(work string) error {
	file, err := os.Open(spoolPath(h.Home))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer file.Close()
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	err = os.Rename(spoolPath(h.Home), work)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// reject sets a line that cannot be applied aside, whole, with what went wrong and when. False when even that cannot
// be written, and the line then stays in the spool.
func (h *Recorder) reject(raw, kind, message string) bool {
	if len(message) > 300 {
		message = string([]rune(message)[:300])
	}
	rec, _ := json.Marshal(map[string]any{"rejected_at": time.Now().Unix(), "error": kind, "message": message, "line": raw})
	f, err := os.OpenFile(filepath.Join(h.Home, rejectedName), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err == nil {
		defer f.Close()
		if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err == nil {
			_, err = f.Write(append(rec, '\n'))
		}
	}
	if err != nil {
		h.Log("  spool: a line that cannot be applied could not be set aside either (%v); it stays in the spool", err)
		return false
	}
	h.Log("  spool: set aside a line (%s: %s)", kind, message)
	return true
}

// keep leaves only rest in the file being ingested: written whole beside it and swapped in.
func keep(work string, rest []string) error {
	tmp := strings.TrimSuffix(work, ".ingesting") + ".keeping"
	if err := os.WriteFile(tmp, []byte(strings.Join(rest, "\n")+"\n"), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, work)
}

// AppendSpool leaves one event in the spool for the daemon: one line, written whole under an exclusive
// lock, so lines from hooks running at once never mix.
func AppendSpool(home, agent, kind string, data map[string]any, requestID string, at int64) error {
	line := fmt.Sprintf(`{"agent": %s, "kind": %s, "at": %d, "data": %s, "request_id": %s}`+"\n",
		jsontext.Spaced(agent, false, true), jsontext.Spaced(kind, false, true), at, jsontext.Spaced(data, false, true), jsontext.Spaced(requestID, false, true))
	return appendSpoolLine(home, line, nil)
}

func appendSpoolLine(home, line string, openedFile *os.File) error {
	for {
		f := openedFile
		openedFile = nil
		if f == nil {
			var err error
			f, err = os.OpenFile(spoolPath(home), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
			if err != nil {
				return err
			}
		}
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
			f.Close()
			return err
		}
		opened, openErr := f.Stat()
		current, statErr := os.Stat(spoolPath(home))
		if openErr != nil || statErr != nil && !os.IsNotExist(statErr) {
			f.Close()
			if openErr != nil {
				return openErr
			}
			return statErr
		}
		if statErr != nil || !os.SameFile(opened, current) {
			f.Close()
			continue
		}
		_, err := f.WriteString(line)
		f.Close()
		return err
	}
}
