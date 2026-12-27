package chats

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func jsonLine(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b) + "\n"
}

func write(t *testing.T, path string, lines ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "")), 0o644); err != nil {
		t.Fatal(err)
	}
}

type m = map[string]any

// claudeChat writes a Claude Code transcript in dir/projects/p/<id>.jsonl for folder.
func claudeChat(t *testing.T, dir, id, folder, entrypoint string, extra ...string) string {
	t.Helper()
	base := func(typ string, message m) m {
		return m{"type": typ, "sessionId": id, "cwd": folder, "gitBranch": "feature", "entrypoint": entrypoint, "message": message}
	}
	lines := []string{
		jsonLine(t, m{"type": "queue-operation", "content": "ignored"}),
		jsonLine(t, base("user", m{"role": "user", "content": "<system-reminder>secret setup</system-reminder>fix the login bug\nplease"})),
		jsonLine(t, base("assistant", m{"role": "assistant", "content": []m{
			{"type": "thinking", "thinking": "private thoughts"},
			{"type": "text", "text": "Looking at it."},
			{"type": "tool_use", "name": "Bash", "input": m{"command": "go test ./...\necho done", "env": "TOKEN=abc"}},
			{"type": "tool_use", "name": "Edit", "input": m{"file_path": "/repo/login.go", "old_string": "a", "new_string": "b"}},
			{"type": "tool_use", "name": "Grep", "input": m{"pattern": "x"}},
		}})),
		jsonLine(t, base("user", m{"role": "user", "content": []m{{"type": "tool_result", "content": "TOKEN=abc huge output"}}})),
		jsonLine(t, m{"type": "user", "isMeta": true, "message": m{"role": "user", "content": "meta text"}}),
		jsonLine(t, m{"type": "user", "isSidechain": true, "message": m{"role": "user", "content": "subagent text"}}),
		jsonLine(t, m{"type": "user", "origin": m{"kind": "task-notification"}, "message": m{"role": "user", "content": "notice text"}}),
		jsonLine(t, base("user", m{"role": "user", "content": "<command-name>/clear</command-name>"})),
		jsonLine(t, base("assistant", m{"role": "assistant", "content": []m{{"type": "text", "text": "Fixed it."}}})),
	}
	lines = append(lines, extra...)
	path := filepath.Join(dir, "projects", "p", id+".jsonl")
	write(t, path, lines...)
	return path
}

const codexID = "01a29d6e-4d53-75f0-ae79-fa0c12b1cb97"

func codexChat(t *testing.T, dir, folder, source string) {
	t.Helper()
	item := func(it m) string {
		return jsonLine(t, m{"type": "event_msg", "payload": m{"type": "item_completed", "item": it}})
	}
	write(t, filepath.Join(dir, "sessions", "2026", "12", "22", "rollout-2026-12-22T20-06-21-"+codexID+".jsonl"),
		jsonLine(t, m{"type": "session_meta", "payload": m{"id": codexID, "cwd": folder, "source": source, "thread_source": "user", "base_instructions": "SECRET"}}),
		jsonLine(t, m{"type": "response_item", "payload": m{"type": "message", "role": "developer", "content": []m{{"type": "input_text", "text": "dev text"}}}}),
		item(m{"type": "UserMessage", "content": []m{{"type": "text", "text": "set up my gpu"}}}),
		item(m{"type": "Reasoning", "summary_text": []string{"secret reasoning"}}),
		item(m{"type": "AgentMessage", "content": []m{{"type": "Text", "text": "Checking memory."}}}),
		item(m{"type": "CommandExecution", "command": []string{"/bin/zsh", "-lc", "vm_stat"}, "aggregated_output": "OUTPUT"}),
		item(m{"type": "FileChange", "changes": m{"/repo/b.txt": m{"type": "add"}, "/repo/a.txt": m{"type": "update"}}}),
		item(m{"type": "Extension", "kind": "web.search", "query": "mlx models"}),
	)
}

func rootsIn(t *testing.T) (Roots, string) {
	t.Helper()
	dir := t.TempDir()
	return Roots{Claude: filepath.Join(dir, "claude", "projects"), Codex: filepath.Join(dir, "codex", "sessions")}, dir
}

func TestReadClaudeIsCondensed(t *testing.T) {
	roots, dir := rootsIn(t)
	folder := t.TempDir()
	claudeChat(t, filepath.Join(dir, "claude"), "aaaaaaaa-1111", folder, "cli")
	got, err := roots.Read("aaaaaaaa", 1)
	if err != nil {
		t.Fatal(err)
	}
	want := "you: fix the login bug\nplease\n" +
		"agent: Looking at it.\n" +
		"ran: go test ./...\n" +
		"edited: /repo/login.go\n" +
		"used: Grep\n" +
		"agent: Fixed it.\n"
	if got.Text != want || got.Pages != 1 || got.ID != "aaaaaaaa-1111" || got.Folder != folder || got.Title != "fix the login bug" {
		t.Fatalf("read = %+v\nwant text %q", got, want)
	}
	for _, leak := range []string{"TOKEN", "secret", "private", "meta text", "subagent", "notice", "command-name"} {
		if strings.Contains(got.Text, leak) {
			t.Errorf("the page holds %q", leak)
		}
	}
}

func TestReadCodexIsCondensed(t *testing.T) {
	roots, dir := rootsIn(t)
	folder := t.TempDir()
	codexChat(t, filepath.Join(dir, "codex"), folder, "vscode")
	got, err := roots.Read(codexID, 1)
	if err != nil {
		t.Fatal(err)
	}
	want := "you: set up my gpu\nagent: Checking memory.\nran: vm_stat\nedited: /repo/a.txt\nedited: /repo/b.txt\nused: web.search mlx models\n"
	if got.Text != want || got.Tool != Codex || got.Folder != folder {
		t.Fatalf("read = %+v\nwant text %q", got, want)
	}
	if strings.Contains(got.Text, "SECRET") || strings.Contains(got.Text, "OUTPUT") {
		t.Errorf("the page holds what is not allowed: %q", got.Text)
	}
}

func TestListSkipsSDKRunsGoneFoldersAndAccountFolders(t *testing.T) {
	roots, dir := rootsIn(t)
	folder := t.TempDir()
	claude := filepath.Join(dir, "claude")
	claudeChat(t, claude, "bbbbbbbb-person", folder, "cli")
	claudeChat(t, claude, "cccccccc-sdk", folder, "sdk-cli")
	claudeChat(t, claude, "dddddddd-gone", filepath.Join(dir, "removed"), "cli")
	codexChat(t, filepath.Join(dir, "codex"), folder, "exec")

	got := roots.List("", time.Now().Add(-time.Hour), time.Time{}, "")
	if len(got) != 1 || got[0].ID != "bbbbbbbb-person" || got[0].Messages != 3 || got[0].Branch != "feature" || got[0].Title != "fix the login bug" {
		t.Fatalf("list = %+v", got)
	}
	if other := roots.List(filepath.Join(dir, "else"), time.Now().Add(-time.Hour), time.Time{}, ""); len(other) != 0 {
		t.Errorf("another folder lists %+v", other)
	}
	if in := roots.List(folder, time.Now().Add(-time.Hour), time.Time{}, ""); len(in) != 1 {
		t.Errorf("the folder lists %+v", in)
	}
}

func TestListIsNewestFirstAndCapped(t *testing.T) {
	roots, dir := rootsIn(t)
	folder := t.TempDir()
	for i := range MaxList + 5 {
		path := claudeChat(t, filepath.Join(dir, "claude"), "chat"+strings.Repeat("0", 4)+string(rune('a'+i%26))+string(rune('a'+i/26)), folder, "cli")
		_ = os.Chtimes(path, time.Now(), time.Now().Add(-time.Duration(i)*time.Minute))
	}
	got := roots.List("", time.Now().Add(-48*time.Hour), time.Time{}, "")
	if len(got) != MaxList || !got[0].Last.After(got[len(got)-1].Last) {
		t.Fatalf("list has %d, first %v last %v", len(got), got[0].Last, got[len(got)-1].Last)
	}
	if old := roots.List("", time.Now().Add(time.Hour), time.Time{}, ""); len(old) != 0 {
		t.Errorf("nothing is newer than the future, got %d", len(old))
	}
	// The next page starts after the last chat of this one and shares none with it.
	next := roots.List("", time.Now().Add(-48*time.Hour), got[len(got)-1].Last, got[len(got)-1].ID)
	if len(next) != 5 || !next[0].Last.Before(got[len(got)-1].Last) {
		t.Fatalf("the next page has %d chats, first %v", len(next), next[0].Last)
	}
	for _, c := range next {
		for _, seen := range got {
			if c.ID == seen.ID {
				t.Errorf("chat %s is on both pages", c.ID)
			}
		}
	}
}

func TestListPagesThroughChatsSharingATime(t *testing.T) {
	roots, dir := rootsIn(t)
	folder := t.TempDir()
	same := time.Now().Add(-time.Hour)
	for i := 0; i < MaxList+7; i++ {
		path := claudeChat(t, filepath.Join(dir, "claude"), "tie"+strings.Repeat("0", 4)+string(rune(65+i%26))+string(rune(97+i/26)), folder, "cli")
		_ = os.Chtimes(path, same, same)
	}
	since := time.Now().Add(-48 * time.Hour)
	first := roots.List("", since, time.Time{}, "")
	last := first[len(first)-1]
	rest := roots.List("", since, last.Last, last.ID)
	if len(first) != MaxList || len(rest) != 7 {
		t.Fatalf("pages have %d and %d chats", len(first), len(rest))
	}
	seen := map[string]bool{}
	for _, c := range append(first, rest...) {
		if seen[c.ID] {
			t.Errorf("chat %s is listed twice", c.ID)
		}
		seen[c.ID] = true
	}
}

func TestReadPagesAndSearchNamesThePage(t *testing.T) {
	roots, dir := rootsIn(t)
	folder := t.TempDir()
	var extra []string
	for i := range 10 {
		extra = append(extra, jsonLine(t, m{"type": "assistant", "sessionId": "x", "message": m{"role": "assistant",
			"content": []m{{"type": "text", "text": strings.Repeat("word ", 500) + "marker" + string(rune('A'+i))}}}}))
	}
	claudeChat(t, filepath.Join(dir, "claude"), "eeeeeeee-paged", folder, "cli", extra...)
	first, err := roots.Read("eeeeeeee", 1)
	if err != nil {
		t.Fatal(err)
	}
	if first.Pages < 2 || len(first.Text) > PageChars+3100 {
		t.Fatalf("pages %d, first page %d bytes", first.Pages, len(first.Text))
	}
	last, err := roots.Read("eeeeeeee", first.Pages)
	if err != nil || !strings.Contains(last.Text, "markerJ") {
		t.Fatalf("last page = %+v, %v", last, err)
	}
	if _, err := roots.Read("eeeeeeee", first.Pages+1); err == nil {
		t.Error("a page past the end is read")
	}
	hits := roots.Search([]string{"MARKERJ", "word"}, "", time.Now().Add(-time.Hour))
	if len(hits) != 1 || hits[0].Page != first.Pages || hits[0].ID != "eeeeeeee-paged" || !strings.Contains(hits[0].Line, "markerJ") {
		t.Fatalf("hits = %+v", hits)
	}
	if none := roots.Search([]string{"absent"}, "", time.Now().Add(-time.Hour)); len(none) != 0 {
		t.Errorf("hits for a word not said: %+v", none)
	}
}

func TestReadStreamsAHugeFile(t *testing.T) {
	roots, dir := rootsIn(t)
	folder := t.TempDir()
	huge := jsonLine(t, m{"type": "user", "sessionId": "x", "message": m{"role": "user", "content": []m{{"type": "tool_result", "content": strings.Repeat("o", 3<<20)}}}})
	tooLong := jsonLine(t, m{"type": "assistant", "sessionId": "x", "message": m{"role": "assistant", "content": []m{{"type": "text", "text": strings.Repeat("L", maxLine+10)}}}})
	var extra []string
	for range 8 {
		extra = append(extra, huge)
	}
	extra = append(extra, tooLong, jsonLine(t, m{"type": "assistant", "sessionId": "x", "message": m{"role": "assistant", "content": []m{{"type": "text", "text": "after the huge ones"}}}}))
	claudeChat(t, filepath.Join(dir, "claude"), "ffffffff-huge", folder, "cli", extra...)
	got, err := roots.Read("ffffffff", 1)
	if err != nil || !strings.HasSuffix(got.Text, "agent: after the huge ones\n") || strings.Contains(got.Text, "LLLL") {
		t.Fatalf("read = %v, %v", got.Text, err)
	}
}

func TestFindRefusesShortAndAmbiguousIDs(t *testing.T) {
	roots, dir := rootsIn(t)
	folder := t.TempDir()
	claudeChat(t, filepath.Join(dir, "claude"), "gggggggg-one", folder, "cli")
	claudeChat(t, filepath.Join(dir, "claude"), "gggggggg-two", folder, "cli")
	for _, id := range []string{"ggg", "gggggggg", "zzzzzzzz", "../x"} {
		if _, err := roots.Read(id, 1); err == nil {
			t.Errorf("id %q is read", id)
		}
	}
	if _, err := roots.Read("gggggggg-one", 1); err != nil {
		t.Errorf("the whole id: %v", err)
	}
}

func TestRootsOfTestHomeIgnoresVendorOverrides(t *testing.T) {
	env := map[string]string{"HANDLINE_TEST_ROOT": "/scratch", "CLAUDE_CONFIG_DIR": "/outside/claude", "CODEX_HOME": "/outside/codex"}
	got := RootsOf("/scratch", "/scratch/.handline", func(key string) string { return env[key] })
	want := (Roots{Claude: "/scratch/.claude/projects", Codex: "/scratch/.codex/sessions"})
	if got != want {
		t.Fatalf("roots = %#v, want %#v", got, want)
	}
}

func TestRootsOfLeavesAccountFoldersOut(t *testing.T) {
	env := map[string]string{"CLAUDE_CONFIG_DIR": "/srv/u/.handline/accounts/c1/.claude"}
	got := RootsOf("/srv/u", "/srv/u/.handline", func(k string) string { return env[k] })
	if got.Claude != "" || got.Codex != "/srv/u/.codex/sessions" {
		t.Errorf("roots = %+v", got)
	}
	env["CLAUDE_CONFIG_DIR"] = "/srv/u/work/claude"
	if got := RootsOf("/srv/u", "/srv/u/.handline", func(k string) string { return env[k] }); got.Claude != "/srv/u/work/claude/projects" {
		t.Errorf("roots = %+v", got)
	}
}

func TestAChatKeptInTwoFoldersIsListedAndReadOnce(t *testing.T) {
	roots, dir := rootsIn(t)
	folder := t.TempDir()
	older := claudeChat(t, filepath.Join(dir, "claude"), "iiiiiiii-copy", folder, "cli")
	_ = os.Chtimes(older, time.Now(), time.Now().Add(-time.Hour))
	newer := filepath.Join(dir, "claude", "projects", "q", "iiiiiiii-copy.jsonl")
	data, _ := os.ReadFile(older)
	write(t, newer, string(data), jsonLine(t, m{"type": "assistant", "sessionId": "x", "message": m{"role": "assistant", "content": []m{{"type": "text", "text": "only in the newer"}}}}))
	if got := roots.List("", time.Now().Add(-48*time.Hour), time.Time{}, ""); len(got) != 1 || got[0].Messages != 4 {
		t.Fatalf("list = %+v", got)
	}
	if hits := roots.Search([]string{"Fixed it"}, "", time.Now().Add(-48*time.Hour)); len(hits) != 1 {
		t.Fatalf("search = %+v", hits)
	}
	if got, err := roots.Read("iiiiiiii", 1); err != nil || !strings.Contains(got.Text, "only in the newer") {
		t.Fatalf("read = %+v, %v", got, err)
	}
}
