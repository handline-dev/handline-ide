package reads

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/paths"
)

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	noErr(t, os.MkdirAll(filepath.Dir(path), 0o755))
	noErr(t, os.WriteFile(path, []byte(body), 0o644))
}

// howYouWorkHome is a user home with a subagent, a skill and commands of each tool, and a repo with its own subagent, two Claude Code
// sessions there (one opening with a command's wrapper and a meta line) and one Codex session.
func howYouWorkHome(t *testing.T) (user, repo, other string) {
	user, _ = filepath.EvalSymlinks(t.TempDir())
	now := time.Now()
	repo, other = filepath.Join(user, "code", "shop"), filepath.Join(user, "code", "quiet")
	fakeRepo(t, repo, now, now)
	fakeRepo(t, other, now, now)
	writeFile(t, filepath.Join(user, ".claude", "agents", "reviewer.md"), "---\nname: reviewer\ndescription: \"Reviews each change\"\n---\nbody")
	writeFile(t, filepath.Join(repo, ".claude", "agents", "web.md"), "no front matter")
	writeFile(t, filepath.Join(user, ".claude", "skills", "deploy", "SKILL.md"), "x")
	writeFile(t, filepath.Join(user, ".claude", "commands", "fix.md"), "x")
	writeFile(t, filepath.Join(user, ".codex", "prompts", "ship.md"), "x")
	dir := filepath.Join(user, ".claude", "projects", "-code-shop")
	lines := []string{
		fmt.Sprintf(`{"type":"user","cwd":%q,"message":{"content":"<command-name>/clear</command-name>"}}`, repo),
		`{"type":"user","isMeta":true,"message":{"content":"meta"}}`,
		`{"type":"user","message":{"content":[{"type":"text","text":"Fix the checkout total\nsecond line"}]}}`,
	}
	writeFile(t, filepath.Join(dir, "a.jsonl"), strings.Join(lines, "\n")+"\n")
	writeFile(t, filepath.Join(dir, "b.jsonl"), fmt.Sprintf(`{"type":"user","cwd":%q,"message":{"content":"Review my last change"}}`, repo)+"\n")
	codex := filepath.Join(user, ".codex", "sessions", "2026", "12", "01", "rollout-1.jsonl")
	writeFile(t, codex, fmt.Sprintf(`{"type":"session_meta","payload":{"cwd":%q}}`, repo)+"\n"+
		`{"type":"event_msg","payload":{"type":"user_message","message":"Add a coupon field"}}`+"\n")
	return user, repo, other
}

func TestHowYouWorkListsToolsSubagentsSkillsCommandsAndSessionsAndTheAsksOnlyWithConsent(t *testing.T) {
	user, repo, other := howYouWorkHome(t)
	got := HowYouWork(user, []string{"claude: 1 account(s)"}, []string{repo, other}, WithAsks, time.Now())
	for _, want := range []string{"- claude: 1 account(s)", "- reviewer: Reviews each change", "- web\n", "- deploy\n", "- /fix\n", "- /ship\n",
		"- " + repo + ": 3 sessions", "- " + other + ": 0 sessions", "  - Fix the checkout total\n", "  - Review my last change", "  - Add a coupon field"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	for _, not := range []string{"second line", "/clear", "meta"} {
		if strings.Contains(got, not) {
			t.Errorf("%q is not the person's first ask:\n%s", not, got)
		}
	}
	without := HowYouWork(user, nil, []string{repo}, WithoutAsks, time.Now())
	if !strings.Contains(without, repo+": 3 sessions") || strings.Contains(without, "checkout") || strings.Contains(without, "Tools signed in") {
		t.Errorf("without consent, counts and no words:\n%s", without)
	}
}

func TestLeadFirstTaskNotesNameTheSectionOnlyOnALeadsFirstTask(t *testing.T) {
	e := testEnv(t)
	teamtest.Seed(t, e.Home, "acme", "acme/web")
	lead, web := teamtest.Key(t, e.Home, "acme"), teamtest.Key(t, e.Home, "acme/web")
	folder := t.TempDir()
	_, err := e.DB.Exec("UPDATE workspaces SET folder = ? WHERE name = 'acme'", folder)
	noErr(t, err)
	notes := LeadFirstTaskNotes(e.Home, t.Logf)
	deliver := func(agent string) int64 {
		tid, err := db.NewTask(e.DB, "t", agent, "p1", 0, 2, "", 0, "")
		noErr(t, err)
		rid, err := db.AddRequest(e.DB, db.NewRequest{Requester: "p1", Target: agent, Body: "do it", Kind: "task"})
		noErr(t, err)
		noErr(t, db.LinkRequest(e.DB, tid, rid))
		_, err = db.MarkSent(e.DB, db.RequestOp(rid), "", nil)
		noErr(t, err)
		return tid
	}
	first := deliver(lead)
	got, err := notes(e.DB, lead, first)
	noErr(t, err)
	path := filepath.Join(paths.AgentDir(e.Home, lead), fmt.Sprintf("how-you-work-%d.md", first))
	if !strings.HasSuffix(got, path) {
		t.Fatalf("the lead's first task names the section: %q", got)
	}
	if b, err := os.ReadFile(path); err != nil || !strings.HasPrefix(string(b), "# How the person already works") || !strings.Contains(string(b), "- "+folder+": 0 sessions") {
		t.Fatalf("section %q %v", b, err)
	}
	if again, _ := notes(e.DB, lead, first); again != got {
		t.Errorf("the same task told again names it again: %q", again)
	}
	if w, _ := notes(e.DB, web, deliver(web)); w != "" {
		t.Errorf("an agent that is no lead gets none: %q", w)
	}
	if later, _ := notes(e.DB, lead, deliver(lead)); later != "" {
		t.Errorf("a lead's later task gets none: %q", later)
	}
}
