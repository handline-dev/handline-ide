package filerw

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/fileon/fileontest"
)

// away moves the rig's worktree onto another machine (fileontest), held in the same folder here: the agent's worktree is recorded
// under its path there, so each read and write goes there.
func (r *rig) away(t *testing.T, at string) *fileontest.Away {
	t.Helper()
	a := fileontest.Place(t, r.wt)
	r.folders = append(r.folders, at)
	if _, err := r.env.DB.Exec("UPDATE agent_state SET worktree = ? WHERE agent = 'alice'", "repo::"+at); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestAFileOfAWorktreeOnAnotherMachineIsReadAndWrittenThere(t *testing.T) {
	r := newRig(t)
	a := r.away(t, fileontest.Root)
	r.put("docs/a.md", "# hi\n")
	res := result(t, r.call("file.read", map[string]any{"agent": "alice", "path": "docs/a.md"}))
	if res["text"] != "# hi\n" || res["size"] != float64(5) || res["etag"] == "" || a.Files.Load() == 0 {
		t.Fatalf("%v", res)
	}
	long := strings.Repeat("a\n", MaxBytes*5/16) // past one piece a call carries, under one call's line
	res = result(t, r.write("docs/a.md", long, res["etag"].(string)))
	if r.file("docs/a.md") != long || res["size"] != float64(len(long)) {
		t.Fatalf("written there: %d bytes, %v", len(r.file("docs/a.md")), res)
	}
	if m := r.write("docs/a.md", "x", "stale"); refusal(m) != "stale" {
		t.Fatalf("a stale etag: %v", m)
	}
	r.put("big.md", strings.Repeat("b", MaxBytes+10))
	res = result(t, r.call("file.read", map[string]any{"agent": "alice", "path": "big.md"}))
	if res["truncated"] != true || len(res["text"].(string)) != MaxBytes {
		t.Fatalf("a long file is cut at the cap there too: %v", res["truncated"])
	}
	if m := r.call("file.read", map[string]any{"agent": "alice", "path": "../x.md"}); refusal(m) != "bad:path" {
		t.Fatalf("a path out of the worktree: %v", m)
	}
}

func TestTheFilesOfAWorktreeOnAnotherMachineAreListedThere(t *testing.T) {
	r := gitRig(t)
	a := r.away(t, fileontest.Root)
	res := result(t, r.call("files.list", map[string]any{"agent": "alice", "query": "main", "limit": 2}))
	if got := paths(t, res); !slices.Equal(got, []string{"lib/main.go", "docs/domain.md"}) || res["more"] != true || a.Files.Load() == 0 {
		t.Fatalf("limit 2: %q more %v", got, res["more"])
	}
	res = result(t, r.call("files.list", map[string]any{"agent": "alice"}))
	if got := paths(t, res); len(got) != 9 || slices.Contains(got, "link.md") || slices.Contains(got, "gone.md") {
		t.Fatalf("every regular file: %q", got)
	}
}

func TestADocOfAWorktreeOnAnotherMachineIsWatchedAndWrittenThere(t *testing.T) {
	r := watching(t)
	a := r.away(t, fileontest.Root)
	r.put("a.md", "one\n")
	e := r.client()
	id, _, _ := e.open("a.md")
	looks := a.Files.Load()
	r.put("a.md", "one\ntwo\n")
	waitFor(t, "the change there taken in", func() bool { return len(e.told("doc_changed")) == 1 })
	result(t, e.push("a.md", id, 1, cs(8, []any{0, "three", ""})))
	e.close("a.md")
	waitFor(t, "the write there at the last close", func() bool { return r.file("a.md") == "one\ntwo\nthree\n" })
	if looks == 0 || a.Files.Load() <= looks {
		t.Fatal("not looked at there")
	}
}

// A machine that does not answer for a while neither closes a doc as gone nor loses its edits: they are written once it answers.
func TestADocOnAMachineThatDoesNotAnswerKeepsItsEdits(t *testing.T) {
	r := watching(t)
	r.env.RetryDelay = 20 * time.Millisecond
	a := r.away(t, fileontest.Root)
	r.put("a.md", "one\n")
	e := r.client()
	id, _, _ := e.open("a.md")
	a.Silent.Store(true)
	result(t, e.push("a.md", id, 0, cs(4, []any{0, "two", ""})))
	if m := r.call("file.read", map[string]any{"agent": "alice", "path": "a.md"}); refusal(m) != "machine" {
		t.Fatalf("a read with no answer: %v", m)
	}
	e.close("a.md")
	time.Sleep(200 * time.Millisecond) // many looks and tries
	if len(e.told("doc_closed")) != 0 || r.file("a.md") != "one\n" {
		t.Fatalf("closed %v, file %q", e.told("doc_closed"), r.file("a.md"))
	}
	a.Silent.Store(false)
	waitFor(t, "the write once it answers", func() bool { return r.file("a.md") == "one\ntwo\n" })
}

func TestAWorktreeOnAMachineOfflineSaysSo(t *testing.T) {
	r := newRig(t)
	r.away(t, fileontest.Off+"/wt")
	for _, m := range []map[string]any{
		r.call("file.read", map[string]any{"agent": "alice", "path": "a.md"}),
		r.write("a.md", "x", ""),
		r.call("files.list", map[string]any{"agent": "alice"}),
	} {
		e, _ := m["error"].(map[string]any)
		if msg, _ := e["message"].(string); msg != fileontest.Offline {
			t.Fatalf("offline: %v", m)
		}
	}
}
