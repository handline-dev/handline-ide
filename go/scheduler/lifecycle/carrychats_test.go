package lifecycle

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/paths"
)

// carryRig is a launch rig for "ann" whose person has one Claude Code chat, with a subagent transcript, in their own config, and a carry
// naming it and a chat that is gone; main is the config of the account the launch runs on.
const (
	withTeam = true
	noTeam   = false
)

func carryRig(t *testing.T, teamAsked bool) (r *launchRig, own, main string) {
	t.Helper()
	r = newLaunchRig(t)
	userHome := t.TempDir()
	t.Setenv("HANDLINE_TEST_ROOT", userHome)
	own = filepath.Join(userHome, ".claude", "projects", "-code-app")
	if err := os.MkdirAll(filepath.Join(own, "c1", "subagents"), 0o755); err != nil {
		t.Fatal(err)
	}
	for p, body := range map[string]string{"c1.jsonl": "{\"turn\":1}\n", "c1/subagents/a.jsonl": "sub\n"} {
		if err := os.WriteFile(filepath.Join(own, p), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	main, err := team.AccountConfigDir(r.l.Home, teamtest.Account(t, r.l.Home, "main"))
	if err != nil {
		t.Fatal(err)
	}
	var ws int64
	if err := r.l.Q.QueryRow("SELECT workspace FROM agents LIMIT 1").Scan(&ws); err != nil {
		t.Fatal(err)
	}
	carry := db.Carry{Workspace: ws, Agent: paths.AgentKey(r.l.Home, "ann"), Team: teamAsked, Chats: []string{"c1", "gone"}}
	if err := db.SetCarry(r.l.Q, carry, 1); err != nil {
		t.Fatal(err)
	}
	return r, own, main
}

// A lead's fresh launch copies each chat it carries on from into its account's config at the same place, subagent transcripts with it,
// leaves the originals as they were, and is handed them as previous sessions with the turn the person asked for.
func TestAFreshLaunchCopiesTheCarriedChatsAndNamesThemInTheHandoff(t *testing.T) {
	r, own, main := carryRig(t, withTeam)
	before, _ := os.Stat(filepath.Join(own, "c1.jsonl"))
	var warns []string
	site := r.site()
	site.Warn = func(s string) { warns = append(warns, s) }
	if _, _, err := r.l.Build(site, "ann", nil, noForce, "main"); err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(main, "projects", "-code-app", "c1.jsonl")
	if b, _ := os.ReadFile(copied); string(b) != "{\"turn\":1}\n" {
		t.Fatalf("the chat is not copied to the account: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(main, "projects", "-code-app", "c1", "subagents", "a.jsonl")); string(b) != "sub\n" {
		t.Fatalf("the subagent transcript is not copied: %q", b)
	}
	if after, _ := os.Stat(filepath.Join(own, "c1.jsonl")); after.Size() != before.Size() || !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("the original was changed")
	}
	handoff, _ := db.GetHandoff(r.l.Q, "ann")
	for _, want := range []string{"previous session: c1, recorded at " + copied, "Grep them for what you need", "hl propose add ", "/<name> --why", "the same --why"} {
		if !strings.Contains(handoff, want) {
			t.Errorf("the handoff lacks %q:\n%s", want, handoff)
		}
	}
	if strings.Contains(handoff, "gone") || len(warns) != 1 || !strings.Contains(warns[0], "gone") {
		t.Errorf("a chat that is gone is named in the handoff or not told: %q %q", handoff, warns)
	}
}

// With no team asked for, the first turn says what it picked up and asks, proposing no member.
func TestACarryWithoutATeamAsksWhetherToCarryOn(t *testing.T) {
	r, _, _ := carryRig(t, noTeam)
	if _, _, err := r.build("ann", nil, noForce, "main"); err != nil {
		t.Fatal(err)
	}
	handoff, _ := db.GetHandoff(r.l.Q, "ann")
	if !strings.Contains(handoff, "ask whether to carry on") || strings.Contains(handoff, "hl propose add") {
		t.Fatalf("%s", handoff)
	}
}

// A resume holds what its conversation read, and a carry whose first turn ended is done: neither copies or writes a handoff.
func TestAResumeOrAFinishedCarryCopiesNothing(t *testing.T) {
	r, _, main := carryRig(t, withTeam)
	if _, _, err := r.build("ann", []string{"--resume", "s1"}, noForce, "main"); err != nil {
		t.Fatal(err)
	}
	if h, _ := db.GetHandoff(r.l.Q, "ann"); h != "" {
		t.Fatalf("a resume was handed the carry: %s", h)
	}
	if err := db.EndCarry(r.l.Q, paths.AgentKey(r.l.Home, "ann"), time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.build("ann", nil, noForce, "main"); err != nil {
		t.Fatal(err)
	}
	if h, _ := db.GetHandoff(r.l.Q, "ann"); h != "" {
		t.Fatalf("a finished carry was handed again: %s", h)
	}
	if _, err := os.Stat(filepath.Join(main, "projects", "-code-app", "c1.jsonl")); err == nil {
		t.Fatal("a finished carry copied its chat")
	}
}
