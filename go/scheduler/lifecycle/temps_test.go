package lifecycle

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/lessons"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/secrets"
	"github.com/handline/handline/go/kit/sqltext"
)

// A seat starts with what the agent it is of knows: its role and its lessons in the prompt, and its memory folder as the
// session's own, to read and write, which the hide list leaves open; and its record (handoff and the daemon's), under its own heading.
func TestATempKnowsWhatItsAgentKnows(t *testing.T) {
	r := newLaunchRig(t)
	teamtest.Set(t, r.l.Home, "bob", "vendor", "claude")
	ann := teamtest.Key(t, r.l.Home, "ann")
	if _, err := db.SetInstruction(r.l.Q, ann, db.PartRole, "# ann\n\nBuilds the settings screens.", "p1", "", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := lessons.AddCitedLesson(r.l.Q, ann, "show the screen in both themes", 0, ann, ""); err != nil {
		t.Fatal(err)
	}
	if err := db.SetHandoff(r.l.Q, ann, "ann was half way through the dark theme"); err != nil {
		t.Fatal(err)
	}
	temp, err := team.NewSeat(r.l.Q, ann, 0)
	if err != nil {
		t.Fatal(err)
	}
	text, err := r.l.ContextFor(temp)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "Builds the settings screens.") || !strings.Contains(text, "- show the screen in both themes") {
		t.Fatalf("the temp's prompt lacks ann's role or lessons:\n%s", text)
	}
	if _, record, ok := strings.Cut(text, "# Your agent's record\nYou are a temp of "); !ok || !strings.Contains(record, "half way through") {
		t.Fatalf("the temp's prompt lacks ann's record:\n%s", text)
	}
	mine := filepath.Join(paths.AgentDir(r.l.Home, ann), "memory")
	hidden, err := r.l.HiddenMemories(temp)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(hidden, mine) || len(hidden) != 1 {
		t.Fatalf("hidden from the temp: %v", hidden)
	}
	if dir, err := r.l.MemoryDir(temp); err != nil || dir != mine {
		t.Fatalf("the temp keeps its memory in %s %v, not %s", dir, err, mine)
	}
}

// A seat's session, a temp's or a person's, gets the variables and secrets a person kept for the agent it is of.
func TestASeatGetsItsAgentsVariablesAndSecrets(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	r := newLaunchRig(t)
	ann := teamtest.Key(t, r.l.Home, "ann")
	if err := team.SetEnv(r.l.Q, "agent", ann, "PORT", new("2")); err != nil {
		t.Fatal(err)
	}
	if err := secrets.New(r.l.Home).Set(secrets.Agent, ann, "API_TOKEN", "v1", secrets.ForSessions); err != nil {
		t.Fatal(err)
	}
	temp, err := team.NewSeat(r.l.Q, ann, 0)
	if err != nil {
		t.Fatal(err)
	}
	const force = true
	_, env, err := r.build(temp, nil, force, "main")
	if err != nil {
		t.Fatal(err)
	}
	if env["PORT"] != "2" || env["API_TOKEN"] != "v1" {
		t.Fatalf("the temp's env: PORT=%q API_TOKEN=%q", env["PORT"], env["API_TOKEN"])
	}
	// a person's seat of it, on that person's accounts, gets them too: the company's, not the person's
	for _, q := range []sqltext.SQL{"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)", "UPDATE accounts SET owner = 'p2'"} {
		if _, err := r.l.Q.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	kims, err := team.SeatFor(r.l.Q, ann, "p2", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, env, err = r.build(kims, nil, force, "main"); err != nil {
		t.Fatal(err)
	}
	if env["PORT"] != "2" || env["API_TOKEN"] != "v1" {
		t.Fatalf("Kim's seat's env: PORT=%q API_TOKEN=%q", env["PORT"], env["API_TOKEN"])
	}
}

// A person's seat reads its agent's role, but learns for its person alone: its own lessons and memory folder, empty at first, and the
// agent's (its owner's) are not in its prompt or open to it, nor is the agent's record.
func TestAPersonsSeatLearnsForItsPersonAlone(t *testing.T) {
	r := newLaunchRig(t)
	ann := teamtest.Key(t, r.l.Home, "ann")
	if _, err := db.SetInstruction(r.l.Q, ann, db.PartRole, "# ann\n\nBuilds the settings screens.", "p1", "", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := lessons.AddCitedLesson(r.l.Q, ann, "show the screen in both themes", 0, ann, ""); err != nil {
		t.Fatal(err)
	}
	if err := db.SetHandoff(r.l.Q, ann, "ann was half way through the dark theme"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.l.Q.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	kims, err := team.SeatFor(r.l.Q, ann, "p2", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lessons.AddCitedLesson(r.l.Q, kims, "name the file in each reply", 0, kims, ""); err != nil {
		t.Fatal(err)
	}
	text, err := r.l.ContextFor(kims)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "Builds the settings screens.") || !strings.Contains(text, "- name the file in each reply") {
		t.Fatalf("Kim's seat's prompt lacks ann's role or its own lessons:\n%s", text)
	}
	if strings.Contains(text, "both themes") || strings.Contains(text, "half way through") {
		t.Fatalf("Kim's seat's prompt has what ann learned from its owner:\n%s", text)
	}
	own, anns := filepath.Join(paths.AgentDir(r.l.Home, kims), "memory"), filepath.Join(paths.AgentDir(r.l.Home, ann), "memory")
	if dir, err := r.l.MemoryDir(kims); err != nil || dir != own {
		t.Fatalf("Kim's seat keeps its memory in %s %v, not %s", dir, err, own)
	}
	hidden, err := r.l.HiddenMemories(kims)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(hidden, anns) || slices.Contains(hidden, own) {
		t.Fatalf("hidden from Kim's seat: %v", hidden)
	}
	if dir, err := r.l.MemoryDir(ann); err != nil || dir != anns {
		t.Fatalf("ann keeps its memory in %s %v, not %s", dir, err, anns)
	}
}
