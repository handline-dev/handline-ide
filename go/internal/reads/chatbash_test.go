package reads

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/transcript"
)

const bashSession = "11111111-2222-3333-4444-555555555555"

// bashRig is a session transcript under an account in the env's home; write appends the lines a ! line leaves.
type bashRig struct {
	t    *testing.T
	e    *Env
	path string
}

func newBashRig(t *testing.T) *bashRig {
	t.Helper()
	e := testEnv(t)
	e.Home = t.TempDir()
	dir := filepath.Join(teamtest.AccountDir(t, e.Home, "alpha"), ".claude", "projects", "p")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return &bashRig{t, e, filepath.Join(dir, bashSession+".jsonl")}
}

func (r *bashRig) line(uuid, parent string, at int64, content string) {
	r.t.Helper()
	b, _ := json.Marshal(map[string]any{"type": "user", "uuid": uuid, "parentUuid": parent, "timestamp": time.Unix(at, 0).UTC().Format(time.RFC3339Nano),
		"message": map[string]any{"role": "user", "content": content}})
	f, err := os.OpenFile(r.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		r.t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.Write(append(b, '\n')); err != nil {
		r.t.Fatal(err)
	}
}

func (r *bashRig) ran(uuid string, at int64, command, stdout string) {
	r.t.Helper()
	r.line(uuid, "", at, "<bash-input>"+command+"</bash-input>")
	r.line(uuid+"-out", uuid, at, "<bash-stdout>"+stdout+"</bash-stdout><bash-stderr></bash-stderr>")
}

// sent is a founder's ! line; landed 0 never landed.
func (r *bashRig) sent(id, typed, landed int64) {
	r.t.Helper()
	l := "NULL"
	if landed != 0 {
		l = fmt.Sprint(landed)
	}
	run(r.t, r.e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, ref, typed_at, typed_session, landed_at, edge_ok) VALUES(?, ?, 'p1', 'bob', '!x', 'landed', 'say', 'r' || ? || '', ?, ?, ?, 1)", id, typed, id, typed, bashSession, l)
}

func (r *bashRig) items() []map[string]any {
	r.t.Helper()
	ran, err := r.e.bashByLine("bob", 0, math.MaxInt64)
	if err != nil {
		r.t.Fatal(err)
	}
	var out []map[string]any
	for _, b := range ran {
		out = append(out, bashItemOf(b.ran, b.line.i("id")))
	}
	return out
}

// A line takes the command recorded between its typing and landing; each command goes to one line; a command outside any is its own row.
func TestABashItemNamesTheMessageThatRanIt(t *testing.T) {
	r := newBashRig(t)
	r.ran("term", 100, "typed at the terminal", "t")
	r.sent(1, 200, 201)
	r.ran("a", 200, "first", "one")
	r.sent(2, 300, 310) // queued behind the turn with the next: both land late, and they run in order
	r.sent(3, 301, 310)
	r.ran("b", 305, "second", "two")
	r.ran("c", 306, "third", "three")
	r.sent(4, 400, 0) // never landed
	r.ran("d", 400, "unconfirmed", "four")
	got := r.items()
	want := []struct {
		command string
		request any
	}{{"typed at the terminal", nil}, {"first", int64(1)}, {"second", int64(2)}, {"third", int64(3)}, {"unconfirmed", nil}}
	if len(got) != len(want) {
		t.Fatalf("%d items: %v", len(got), got)
	}
	for i, w := range want {
		if got[i]["command"] != w.command || got[i]["request"] != w.request || got[i]["kind"] != "bash" {
			t.Fatalf("item %d, want %v: %v", i, w, got[i])
		}
	}
}

// Its session comes from the typing, else from the start the agent had by then.
func TestABashLineWithNoTypedSessionIsFoundByTheSessionItWasIn(t *testing.T) {
	r := newBashRig(t)
	run(t, r.e, "INSERT INTO p_7031.session_starts(id, agent, ts, session_id, cause, resumed, text, prompt) VALUES(1, 'bob', 50, '"+bashSession+"', 'start', 0, '', ''), "+
		"(2, 'bob', 900, '99999999-2222-3333-4444-555555555555', 'start', 0, '', '')")
	run(t, r.e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, ref, typed_at, landed_at, edge_ok) VALUES(1, 200, 'p1', 'bob', '! x', 'landed', 'say', 'r1', 200, 201, 1)")
	r.ran("a", 200, "x", "out")
	if got := r.items(); len(got) != 1 || got[0]["stdout"] != "out" || got[0]["request"] != int64(1) {
		t.Fatalf("%v", got)
	}
}

func TestABashLineWaitingForItsOutputIsOpen(t *testing.T) {
	r := newBashRig(t)
	r.sent(1, 200, 201)
	r.line("a", "", 200, "<bash-input>sleep 100</bash-input>")
	items := r.items()
	if len(items) != 1 || items[0]["done"] != false {
		t.Fatalf("%v", items)
	}
	if _, has := items[0]["stdout"]; has {
		t.Fatalf("output before it is done: %v", items[0])
	}
	r.line("b", "a", 201, "<bash-stdout>woke</bash-stdout><bash-stderr>e</bash-stderr>")
	if items = r.items(); items[0]["done"] != true || items[0]["stdout"] != "woke" || items[0]["stderr"] != "e" {
		t.Fatalf("%v", items)
	}
}

func TestLongBashOutputSaysWhatWasDropped(t *testing.T) {
	long := ""
	for len(long) <= transcript.ResultMax {
		long += "a line\n"
	}
	r := newBashRig(t)
	r.sent(1, 200, 201)
	r.ran("a", 200, "yes", long)
	if got := r.items(); got[0]["dropped_lines"] == nil || len(got[0]["stdout"].(string)) > transcript.ResultMax {
		t.Fatalf("%v", got[0]["dropped_lines"])
	}
}

// A command run after a line landed is not that line's, though nothing else claims it.
func TestACommandAfterALineLandedIsNotItsPair(t *testing.T) {
	r := newBashRig(t)
	r.sent(1, 200, 201)
	r.ran("later", 250, "typed at the terminal", "x")
	if got := r.items(); len(got) != 1 || got[0]["request"] != nil {
		t.Fatalf("%v", got)
	}
}
