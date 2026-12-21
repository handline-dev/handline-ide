package turns

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestASubagentsTranscriptIsReadFromItsStartUnderItsToolCall(t *testing.T) {
	dir := t.TempDir()
	main := filepath.Join(dir, "s1.jsonl")
	sub := filepath.Join(dir, "s1", "subagents")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var got []string
	tr := &Tracker{retryWait: 10 * time.Millisecond, SubLines: func(agent, session, parent string) func([]byte) {
		return func(line []byte) {
			mu.Lock()
			got = append(got, agent+"|"+session+"|"+parent+"|"+string(line))
			mu.Unlock()
		}
	}}
	stop := tr.watchSubagents("bob", "s1", main)
	defer stop()
	os.WriteFile(filepath.Join(sub, "agent-x.jsonl"), []byte("one\ntwo\n"), 0o644)
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	early := len(got)
	mu.Unlock()
	if early != 0 {
		t.Fatal("read before its meta named its call")
	}
	os.WriteFile(filepath.Join(sub, "agent-x.meta.json"), []byte(`{"toolUseId":"tu7"}`), 0o644)
	f, _ := os.OpenFile(filepath.Join(sub, "agent-x.jsonl"), os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("three\n")
	f.Close()
	for i := 0; i < 200; i++ {
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n == 3 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 3 || got[0] != "bob|s1|tu7|one" || got[2] != "bob|s1|tu7|three" {
		t.Fatal(got)
	}
}

func TestASecondTurnTellsOnlyWhatIsNewInASubagentsTranscript(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "s1", "subagents")
	os.MkdirAll(sub, 0o755)
	os.WriteFile(filepath.Join(sub, "agent-x.meta.json"), []byte(`{"toolUseId":"tu7"}`), 0o644)
	os.WriteFile(filepath.Join(sub, "agent-x.jsonl"), []byte("one\n"), 0o644)
	var mu sync.Mutex
	var got []string
	tr := &Tracker{retryWait: 10 * time.Millisecond, SubLines: func(_, _, _ string) func([]byte) {
		return func(line []byte) { mu.Lock(); got = append(got, string(line)); mu.Unlock() }
	}}
	count := func() int { mu.Lock(); defer mu.Unlock(); return len(got) }
	stop := tr.watchSubagents("bob", "s1", filepath.Join(dir, "s1.jsonl"))
	for i := 0; i < 100 && count() < 1; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	stop()
	f, _ := os.OpenFile(filepath.Join(sub, "agent-x.jsonl"), os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("two\n") // written between turns
	f.Close()
	stop = tr.watchSubagents("bob", "s1", filepath.Join(dir, "s1.jsonl"))
	for i := 0; i < 100 && count() < 2; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	stop()
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(got, ",") != "one,two" {
		t.Fatal(got)
	}
}

func TestCodexSubagentStopReadsTheChildRolloutUnderItsThread(t *testing.T) {
	sessions := filepath.Join(t.TempDir(), "sessions")
	main := filepath.Join(sessions, "2026", "01", "01", "rollout-parent.jsonl")
	path := filepath.Join(sessions, "2026", "01", "02", "rollout-child.jsonl")
	for _, dir := range []string{filepath.Dir(main), filepath.Dir(path)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(main, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	header := `{"type":"session_meta","payload":{"id":"child","source":{"subagent":{"thread_spawn":{"parent_thread_id":"parent"}}}}}`
	if err := os.WriteFile(path, []byte(header+"\nfirst\npartial"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 3)
	tracker := &Tracker{SubLines: func(agent, session, parent string) func([]byte) {
		return func(line []byte) {
			got <- agent + "|" + session + "|" + parent + "|" + string(line)
		}
	}}
	want := func(line string) {
		t.Helper()
		select {
		case actual := <-got:
			if actual != "worker|parent|child|"+line {
				t.Fatalf("got %q, want child line %q", actual, line)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("no child line %q", line)
		}
	}
	tracker.Hook("worker", "UserPromptSubmit", map[string]any{"session_id": "parent", "transcript_path": main}, 1)
	defer tracker.Hook("worker", "Stop", nil, 4)
	raw := map[string]any{
		"session_id": "other", "transcript_path": main, "agent_transcript_path": path,
	}
	tracker.Hook("worker", "SubagentStop", raw, 1)
	raw["session_id"] = "parent"
	tracker.Hook("worker", "SubagentStop", raw, 2)
	tracker.Hook("worker", "SubagentStop", raw, 2)
	want("first")
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString(" line\n"); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	tracker.Hook("worker", "SubagentStop", raw, 3)
	want("partial line")
}

func TestCodexStopKeepsTheFinalRolloutLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rollout-turn.jsonl")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 1)
	tracker := &Tracker{Lines: func(_, _ string) func([]byte) {
		return func(line []byte) { got <- string(line) }
	}}
	tracker.Hook("worker", "UserPromptSubmit", map[string]any{"session_id": "turn", "transcript_path": path}, 1)
	if err := os.WriteFile(path, []byte("last reply\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tracker.Hook("worker", "Stop", nil, 2)
	select {
	case line := <-got:
		if line != "last reply" {
			t.Fatalf("got %q", line)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the last rollout line was lost at Stop")
	}
}
