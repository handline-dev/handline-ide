package handoff

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
)

func TestTheRequestLineNamesTheDeliveredHeadOrSaysNone(t *testing.T) {
	w := newWorld(t)
	if got, _ := w.RequestLine("a"); got != "request: none in progress" {
		t.Errorf("no head: %q", got)
	}
	w.heads.heads["a"] = &db.Request{ID: 4, Requester: "b", Body: "x"} // told to nobody yet
	if got, _ := w.RequestLine("a"); got != "request: none in progress" {
		t.Errorf("an undelivered head: %q", got)
	}
	w.heads.heads["a"] = told(4, "b", "first line of it\nsecond\n"+strings.Repeat("x", 300))
	if got, _ := w.RequestLine("a"); got != "request: msg_0000004 from b - first line of it" {
		t.Errorf("got %q", got)
	}
	w.heads.heads["a"] = told(4, "b", strings.Repeat("é", 200))
	if got, _ := w.RequestLine("a"); got != "request: msg_0000004 from b - "+strings.Repeat("é", 120) {
		t.Errorf("a long line is cut at 120 characters: %q", got)
	}
}

func TestProgressIsReadFromTheRequestThenTheTaskThenTheAgent(t *testing.T) {
	w := newWorld(t)
	w.agent("a", "IDLE", "", "")
	w.exec("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(7, 't', 'a', 'b', 1)")
	for k, v := range map[string]string{progressKey(9): "on the request", taskProgressKey(7): "on the task", db.AgentProgressKey("a"): "on the agent"} {
		if err := db.SetMeta(w.DB, k, v); err != nil {
			t.Fatal(err)
		}
	}
	want := func(note string) {
		t.Helper()
		if got, err := w.GetProgress("a"); err != nil || got != note {
			t.Errorf("got %q %v, want %q", got, err, note)
		}
	}
	w.heads.heads["a"] = told(9, "b", "do it")
	want("on the request")
	delete(w.heads.heads, "a")
	want("on the agent")
	w.exec("UPDATE agent_state SET current_task = 7")
	want("on the task")
}

func TestATranscriptIsFoundByItsIdUnderTheAccountThenTheOthers(t *testing.T) {
	w := newWorld(t)
	other := w.transcript("beta", "-proj-b", "sess-1")
	mine := w.transcript("alpha", "-proj-a", "sess-1")
	if got := w.FindTranscript("sess-1", "alpha"); got != mine {
		t.Errorf("own account first: %q", got)
	}
	// With no account named, the newest copy: the older one is what a move left behind.
	old := time.Now().Add(-12 * time.Hour)
	if err := os.Chtimes(mine, old, old); err != nil {
		t.Fatal(err)
	}
	if got := w.FindTranscript("sess-1", ""); got != other {
		t.Errorf("the newest copy: %q", got)
	}
	if got := w.FindTranscript("sess-1", "gone"); got != other {
		t.Errorf("an account with no copy, the newest: %q", got)
	}
	if got := w.FindTranscript("sess-1", "alpha"); got != mine {
		t.Errorf("the named account's copy, older or not: %q", got)
	}
	if got := w.FindTranscript("sess-1", "beta"); got != other {
		t.Errorf("beta first: %q", got)
	}
	// A codex account's session is its rollout, found by the codex driver.
	dir := teamtest.AccountDir(w.t, w.Home, "gamma")
	rollout := filepath.Join(dir, ".codex", "sessions", "2026", "12", "14", "rollout-2026-12-14T09-00-00-sess-2.jsonl")
	if err := os.MkdirAll(filepath.Dir(rollout), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "vendor"), []byte("codex\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rollout, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := w.FindTranscript("sess-2", "gamma"); got != rollout {
		t.Errorf("a codex session: %q", got)
	}
	for _, bad := range []string{"", "../x", "-lead", "a b", "nope"} {
		if got := w.FindTranscript(bad, "alpha"); got != "" {
			t.Errorf("%q found %q", bad, got)
		}
	}
	os.WriteFile(filepath.Join(teamtest.AccountDir(t, w.Home, "alpha"), "vendor"), []byte("opencode"), 0o644)
	if got := w.FindTranscript("sess-1", "alpha"); got != other {
		t.Errorf("opencode has no transcript files: %q", got)
	}
	os.WriteFile(filepath.Join(teamtest.AccountDir(t, w.Home, "alpha"), "vendor"), []byte("nonesuch"), 0o644)
	if got := w.FindTranscript("sess-1", "alpha"); got != other {
		t.Errorf("an unknown vendor is skipped: %q", got)
	}
}

func TestThePreviousSessionComesFromTheSnapshotThenTheEventsThenTheName(t *testing.T) {
	w := newWorld(t)
	w.agent("a", "IDLE", "alpha", "")
	found := w.transcript("alpha", "-p", "from-events")
	w.event("a", "SessionStart", `{"session_id": "fresh", "transcript_path": "/fresh"}`) // never talked to
	w.event("a", "Stop", `{"session_id": "from-events"}`)

	w.status["a"] = [2]string{"snap", "/snap/path"}
	if s, p, _ := w.PreviousSession("a", "alpha", ""); s != "snap" || p != "/snap/path" {
		t.Errorf("snapshot: %q %q", s, p)
	}
	w.status["a"] = [2]string{}
	if s, p, _ := w.PreviousSession("a", "alpha", ""); s != "from-events" || p != found {
		t.Errorf("events then the name: %q %q", s, p)
	}
	w.event("a", "UserPromptSubmit", `{"session_id": "from-events", "transcript_path": "/event/path"}`)
	if _, p, _ := w.PreviousSession("a", "alpha", ""); p != "/event/path" {
		t.Errorf("the event's own path: %q", p)
	}
	w.status["a"] = [2]string{"snap", ""}
	if s, p, _ := w.PreviousSession("a", "alpha", ""); s != "snap" || p != "" {
		t.Errorf("a snapshot session is not given another session's path: %q %q", s, p)
	}
	if s, p, _ := w.PreviousSession("a", "alpha", "from-events"); s != "from-events" || p != found {
		t.Errorf("a closed session is looked up by name: %q %q", s, p)
	}
}

func TestTheWorktreeIsReadFromGit(t *testing.T) {
	repo := gitRepo(t)
	lines, gap := worktreeLines(repo)
	if gap != "" || len(lines) != 3 || lines[0] != "worktree: "+repo || lines[1][:len("branch: work @ ")] != "branch: work @ " || lines[2] != "git status: clean" {
		t.Fatalf("%q %q", lines, gap)
	}
	os.WriteFile(filepath.Join(repo, "new.txt"), []byte("x"), 0o644)
	lines, _ = worktreeLines(repo)
	if len(lines) != 4 || lines[2] != "git status:" || lines[3] != "  ?? new.txt" {
		t.Errorf("%q", lines)
	}
	for i := 0; i < 25; i++ {
		os.WriteFile(filepath.Join(repo, "f"+string(rune('a'+i))+".txt"), nil, 0o644)
	}
	lines, _ = worktreeLines(repo)
	if got := lines[len(lines)-1]; got != "  ... and 6 more" || len(lines) != 3+20+1 {
		t.Errorf("a long status is cut: %d lines, last %q", len(lines), got)
	}
	if lines, gap := worktreeLines(""); lines != nil || gap != "the worktree (none recorded, or gone)" {
		t.Errorf("%q %q", lines, gap)
	}
	if _, gap := worktreeLines(t.TempDir()); gap != "the worktree's branch, HEAD or git status" {
		t.Errorf("not a repository: %q", gap)
	}
}

func TestWorktreePathTakesTheDirectoryOutOfASelector(t *testing.T) {
	dir := t.TempDir()
	if WorktreePath(dir) != dir || WorktreePath("repo-id::"+dir) != dir {
		t.Error("a plain path or a selector")
	}
	if WorktreePath("") != "" || WorktreePath(filepath.Join(dir, "gone")) != "" || WorktreePath("a::b::"+dir) != "" {
		t.Error("none, gone, or split at the first ::")
	}
}

func TestCaptureIsTheFactsAndNamesWhatItCouldNotRead(t *testing.T) {
	w := newWorld(t)
	repo := gitRepo(t)
	w.agent("a", "IDLE", "alpha", "repo-id::"+repo)
	w.heads.heads["a"] = told(4, "b", "do the thing")
	if err := db.SetMeta(w.DB, progressKey(4), "done: x\nleft: y"); err != nil {
		t.Fatal(err)
	}
	w.status["a"] = [2]string{"s1", "/t/s1.jsonl"}

	text, missing, err := w.Capture("a", "")
	if err != nil || len(missing) != 0 {
		t.Fatalf("%v %q", err, missing)
	}
	lines := strings.Split(text, "\n")
	want := []string{"# handoff · a", "captured: ", "request: msg_0000004 from b - do the thing", "progress (written by the agent):", "  done: x", "  left: y",
		"previous session: s1, recorded at /t/s1.jsonl", "Grep it for what you need - do not read it whole, it is a JSONL transcript with every tool result in it.",
		"worktree: " + repo}
	for i, wl := range want {
		if i == 1 {
			if !strings.HasPrefix(lines[1], "captured: 20") {
				t.Errorf("line 1: %q", lines[1])
			}
			continue
		}
		if lines[i] != wl {
			t.Errorf("line %d: %q, want %q", i, lines[i], wl)
		}
	}
	if last := lines[len(lines)-1]; last != "git status: clean" {
		t.Errorf("last line %q", last)
	}

	w.status["a"] = [2]string{}
	w.exec("UPDATE agent_state SET worktree = NULL")
	text, missing, _ = w.Capture("a", "")
	if len(missing) != 2 || missing[0] != "the session's transcript path" || missing[1] != "the worktree (none recorded, or gone)" ||
		!strings.Contains(text, "(could not read the session's transcript path)\n(could not read the worktree (none recorded, or gone))") {
		t.Errorf("%q\n%s", missing, text)
	}
}

func TestRecordKeepsTheRecordWithTheNoteAndClearsTheAsk(t *testing.T) {
	w := newWorld(t)
	w.agent("a", "IDLE", "alpha", "")
	w.telling.accept = true
	w.event("a", "Stop", "")
	if asked, err := w.Ask("a", "close"); !asked || err != nil {
		t.Fatalf("ask: %v %v", asked, err)
	}
	notePath := w.NotePath("a")
	if err := os.MkdirAll(filepath.Dir(notePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(notePath, []byte("deciding: X\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	missing, err := w.Record("a", "")
	if err != nil || len(missing) != 2 {
		t.Fatalf("%v %q", err, missing)
	}
	got, _ := db.GetHandoff(w.DB, "a")
	if !strings.Contains(got, "written by the agent just before the close:\n  deciding: X") {
		t.Errorf("the note is not in the record:\n%s", got)
	}
	if _, err := os.Stat(notePath); err != nil {
		t.Error("the note file was removed before the session ended")
	}
	if _, _, asked, _ := w.Asked("a"); asked {
		t.Error("the ask stayed")
	}
	if note, err := w.NoteText("a"); err != nil || note != "" {
		t.Fatalf("note without an ask = %q: %v", note, err)
	}
}

func TestKeepLeavesANewerAskAndNote(t *testing.T) {
	w := newWorld(t)
	w.agent("a", "IDLE", "alpha", "")
	w.telling.accept = true
	w.event("a", "Stop", "")
	if asked, err := w.Ask("a", "close"); err != nil || !asked {
		t.Fatalf("first ask: %v %v", asked, err)
	}
	w.writeNote("a", "old note")
	text, _, ask, err := w.CaptureForEnd("a", "")
	if err != nil || ask == 0 {
		t.Fatalf("capture ask=%d: %v", ask, err)
	}
	if err := w.clearAskForTest("a", ask); err != nil {
		t.Fatal(err)
	}
	if asked, err := w.Ask("a", "cache"); err != nil || !asked {
		t.Fatalf("new ask: %v %v", asked, err)
	}
	w.writeNote("a", "new note")
	if err := w.keepRecord("a", text, ask); err != nil {
		t.Fatal(err)
	}
	newAsk, err := db.Cursor(w.DB, noteKey("a"))
	if err != nil || newAsk == 0 || newAsk == ask {
		t.Fatalf("new ask=%d old=%d: %v", newAsk, ask, err)
	}
	if note, err := w.NoteText("a"); err != nil || note != "new note" {
		t.Fatalf("new note=%q: %v", note, err)
	}
	if kind, _, err := db.Meta(w.DB, noteKindKey("a")); err != nil || kind != "cache" {
		t.Fatalf("new ask kind=%q: %v", kind, err)
	}
}

func TestCaptureReadsOnlyTheAskItStartedWith(t *testing.T) {
	w := newWorld(t)
	w.agent("a", "IDLE", "alpha", "")
	w.telling.accept = true
	w.event("a", "Stop", "")
	if asked, err := w.Ask("a", "close"); err != nil || !asked {
		t.Fatalf("first ask: %v %v", asked, err)
	}
	old, err := db.Cursor(w.DB, noteKey("a"))
	if err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan int64, 1), make(chan struct{})
	w.ReadNote = func(_ string, ask int64) ([]byte, error) {
		entered <- ask
		<-release
		return []byte("old note"), nil
	}
	type captured struct {
		text string
		ask  int64
		err  error
	}
	done := make(chan captured, 1)
	go func() {
		text, _, ask, err := w.CaptureForEnd("a", "")
		done <- captured{text, ask, err}
	}()
	if got := <-entered; got != old {
		t.Fatalf("read ask=%d, want %d", got, old)
	}
	if err := w.clearAskForTest("a", old); err != nil {
		t.Fatal(err)
	}
	if asked, err := w.Ask("a", "cache"); err != nil || !asked {
		t.Fatalf("new ask: %v %v", asked, err)
	}
	w.writeNote("a", "new note")
	close(release)
	got := <-done
	if got.err != nil || got.ask != old || NoteOf(got.text) != "old note" {
		t.Fatalf("captured=%+v", got)
	}
	if err := w.keepRecord("a", got.text, got.ask); err != nil {
		t.Fatal(err)
	}
	w.ReadNote = nil
	if note, err := w.NoteText("a"); err != nil || note != "new note" {
		t.Fatalf("new note=%q: %v", note, err)
	}
}

func TestNoteOfIsTheAgentsOwnNoteOutOfARecord(t *testing.T) {
	rec := "# handoff · a\nrequest: none\n" + agentNoteHeading + "\n  done: x\n    nested\n  next: none\nafter: y"
	if got := NoteOf(rec); got != "done: x\n  nested\nnext: none" {
		t.Errorf("%q", got)
	}
	if got := NoteOf("# handoff · a\nrequest: none"); got != "" {
		t.Errorf("a record with no note: %q", got)
	}
}

// An agent of a workspace with several folders has a desk in each: the record shows each of them.
func TestCaptureShowsTheAgentsDeskInEachOtherFolder(t *testing.T) {
	w := newWorld(t)
	teamtest.Seed(t, w.Home, "ann")
	repo, server, desk := gitRepo(t), gitRepo(t), gitRepo(t)
	w.exec("UPDATE workspaces SET folder = ?, added_folders = ? WHERE name = 'ann'", repo, `["`+server+`"]`)
	realServer, _ := filepath.EvalSymlinks(server) // the pool keeps a repo by its real path
	w.exec("INSERT INTO worktree_folders(path, repo, holder) VALUES(?,?,?)", desk, realServer, "ann")
	w.agent("ann", "IDLE", "alpha", repo)
	text, _, err := w.Capture("ann", "")
	if err != nil || !strings.Contains(text, "worktree: "+repo+"\n") || !strings.Contains(text, "worktree: "+desk+"\n") {
		t.Fatalf("%v\n%s", err, text)
	}
}
