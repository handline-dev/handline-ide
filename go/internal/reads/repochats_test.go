package reads

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/protocol/rpc"

	"github.com/handline/handline/go/data/db"
)

// chatFile writes a Claude Code chat of project that ran in cwd: its lines as the CLI writes them, then body; stamped at.
func chatFile(t *testing.T, home, project, id, cwd, body string, at time.Time) {
	t.Helper()
	dir := filepath.Join(home, ".claude", "projects", project)
	noErr(t, os.MkdirAll(dir, 0o755))
	p := filepath.Join(dir, id+".jsonl")
	text := fmt.Sprintf(`{"type":"user","cwd":%q,"gitBranch":"first","message":{"content":"SECRET"}}`, cwd) + "\n" + body
	noErr(t, os.WriteFile(p, []byte(text), 0o644))
	noErr(t, os.Chtimes(p, at, at))
}

// A folder's chats are listed newest first with only an id, a title (the latest custom title, else the latest agent name), a branch and a
// time; a linked worktree's chats count for its repo, another folder's and a gone folder's do not, and one past the window is listed, not
// carriable.
func TestRepoChatsListsTheFoldersChatsByWhatLeavesTheFile(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	now := time.Now()
	a, other := filepath.Join(home, "code", "a"), filepath.Join(home, "code", "other")
	fakeRepo(t, a, now, now)
	fakeRepo(t, other, now, now)
	linkedWorktree(t, a, filepath.Join(home, "wt-a"))
	titled := `{"type":"custom-title","customTitle":"old name"}` + "\n" + `{"type":"agent-name","agentName":"agent"}` + "\n" +
		`{"type":"custom-title","customTitle":"Fix the login"}` + "\n" + `{"type":"assistant","gitBranch":"feature/login"}` + "\n"
	chatFile(t, home, "-code-a", "titled", a, titled, now.Add(-time.Hour))
	chatFile(t, home, "-code-a", "named", a, `{"type":"agent-name","agentName":"reviewer"}`+"\n", now.Add(-2*time.Hour))
	chatFile(t, home, "-code-a", "plain", a, "", now.Add(-3*time.Hour))
	chatFile(t, home, "-code-a", "old", a, "", now.Add(-40*24*time.Hour))
	chatFile(t, home, "-wt-a", "inwt", filepath.Join(home, "wt-a", "sub"), "", now.Add(-4*time.Hour))
	chatFile(t, home, "-code-other", "elsewhere", other, "", now)
	chatFile(t, home, "-gone", "lost", filepath.Join(home, "gone"), "", now)

	got := claudeChats(home, a, now)
	var ids []string
	for _, c := range got {
		ids = append(ids, c.id)
	}
	if strings.Join(ids, ",") != "titled,named,plain,inwt,old" {
		t.Fatalf("chats %v", ids)
	}
	if c := got[0]; c.title != "Fix the login" || c.branch != "feature/login" || !c.carry {
		t.Errorf("titled: %+v", c)
	}
	if c := got[1]; c.title != "reviewer" || c.branch != "first" {
		t.Errorf("named: %+v", c)
	}
	if c := got[2]; c.title != "" {
		t.Errorf("plain: %+v", c)
	}
	if c := got[4]; c.carry {
		t.Errorf("a chat past the window can be carried: %+v", c)
	}
}

// The title and branch are read from the end of a big file, and no line's other text leaves it.
func TestRepoChatsReadTheTitleFromTheEndOfABigFile(t *testing.T) {
	home, _ := filepath.EvalSymlinks(t.TempDir())
	t.Setenv("HANDLINE_TEST_ROOT", home)
	now := time.Now()
	a := filepath.Join(home, "a")
	fakeRepo(t, a, now, now)
	big := `{"type":"custom-title","customTitle":"too early"}` + "\n" + strings.Repeat(`{"type":"assistant","message":"`+strings.Repeat("x", 1000)+`"}`+"\n", 2000) +
		`{"type":"custom-title","customTitle":"Late title"}` + "\n"
	chatFile(t, home, "-a", "big", a, big, now)
	got := claudeChats(home, a, now)
	if len(got) != 1 || got[0].title != "Late title" {
		t.Fatalf("%+v", got)
	}
	v, err := (&Env{}).reposChats(nil, map[string]any{"path": a})
	if err != nil {
		t.Fatal(err)
	}
	if s := fmt.Sprint(v); strings.Contains(s, "SECRET") || !strings.Contains(s, "Late title") {
		t.Fatalf("a chat's text left its file: %s", s)
	}
	if _, err := (&Env{}).reposChats(nil, map[string]any{"path": "relative"}); err == nil {
		t.Fatal("a relative path was taken")
	}
}

// A workspace whose lead is on the first turn of a carry says so until the turn ends.
func TestAWorkspaceIsBringingInUntilItsLeadsFirstTurnEnds(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(5, 'shop', '', 0), (6, 'lab', '', 0)")
	if err := db.SetCarry(e.DB, db.Carry{Workspace: 5, Agent: "a7", Chats: []string{"c1"}}, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	bringing := func() []any {
		v, err := e.workspacesList(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		var out []any
		for _, w := range v.(map[string]any)["workspaces"].([]any) {
			out = append(out, w.(map[string]any)["bringing_in"])
		}
		return out
	}
	if got := fmt.Sprint(bringing()); got != "[true <nil>]" {
		t.Fatalf("bringing_in %s", got)
	}
	if err := db.EndCarry(e.DB, "a7", 2); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(bringing()); got != "[<nil> <nil>]" {
		t.Fatalf("after the first turn: %s", got)
	}
	if err := db.SetCarry(e.DB, db.Carry{Workspace: 5, Agent: "a7", Chats: []string{"c1"}}, time.Now().Add(-2*bringingInMax).Unix()); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(bringing()); got != "[<nil> <nil>]" {
		t.Fatalf("a lead that never started: %s", got)
	}
}

// Only the owner lists the chats: they are the machine's own person's files.
func TestAMemberListsNoChats(t *testing.T) {
	t.Parallel()
	member := &rpc.Conn{Caller: rpc.Caller{Role: "member", Kind: "device", Key: "p2", Person: "p2"}}
	if _, err := (&Env{}).reposChats(member, map[string]any{"path": t.TempDir()}); err == nil {
		t.Fatal("a member listed the owner's chats")
	}
}
