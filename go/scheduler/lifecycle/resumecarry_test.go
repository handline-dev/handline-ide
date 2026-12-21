package lifecycle

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/testfiles"
)

func claudeFile(config, sid string) string {
	m, _ := filepath.Glob(filepath.Join(config, "projects", "*", sid+".jsonl"))
	if len(m) == 0 {
		return ""
	}
	return m[0]
}

// A resume on an account that does not hold the session gets the conversation copied over from the one that does, its subagent
// transcripts with it; one already there, or saved nowhere, is left alone.
func TestAResumeOnAnotherAccountCarriesTheSessionOver(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HANDLINE_TEST_ROOT", "")
	for _, a := range []string{"gamma", "beta"} {
		os.MkdirAll(teamtest.AccountDir(t, home, a), 0o755)
	}
	gamma, _ := team.AccountConfigDir(home, teamtest.Account(t, home, "gamma"))
	beta, _ := team.AccountConfigDir(home, teamtest.Account(t, home, "beta"))
	project := filepath.Join(gamma, "projects", "-wt-x")
	os.MkdirAll(filepath.Join(project, "s1", "subagents"), 0o755)
	os.WriteFile(filepath.Join(project, "s1.jsonl"), []byte("{\"turn\":1}\n"), 0o600)
	os.WriteFile(filepath.Join(project, "s1", "subagents", "a.jsonl"), []byte("sub\n"), 0o600)

	for _, extra := range [][]string{{"--resume", "s1"}, {"--resume=s1"}, {"-r", "s1"}} {
		if got := resumeID(extra); got != "s1" {
			t.Fatalf("%v: %q", extra, got)
		}
	}
	if err := carrySession(home, "beta", "s1", claudeFile); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(beta, "projects", "-wt-x", "s1.jsonl")); string(b) != "{\"turn\":1}\n" {
		t.Fatalf("the transcript is not carried: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(beta, "projects", "-wt-x", "s1", "subagents", "a.jsonl")); string(b) != "sub\n" {
		t.Fatalf("its subagents are not carried: %q", b)
	}
	// It grows on beta; moved back to gamma, the resume takes beta's newer copy, not the one gamma kept.
	later := time.Now().Add(time.Minute)
	onBeta := filepath.Join(beta, "projects", "-wt-x", "s1.jsonl")
	os.WriteFile(onBeta, []byte("{\"turn\":1}\n{\"turn\":2}\n"), 0o600)
	os.Chtimes(onBeta, later, later)
	if err := carrySession(home, "gamma", "s1", claudeFile); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(project, "s1.jsonl")); string(b) != "{\"turn\":1}\n{\"turn\":2}\n" {
		t.Fatalf("back on gamma, the turns said on beta are lost: %q", b)
	}
	if err := carrySession(home, "beta", "nowhere", claudeFile); err != nil || claudeFile(beta, "nowhere") != "" {
		t.Fatalf("a session saved nowhere is left to the CLI: %v", err)
	}
	os.MkdirAll(teamtest.AccountDir(t, home, "delta"), 0o755)
	delta, _ := team.AccountConfigDir(home, teamtest.Account(t, home, "delta"))
	if err := carrySession(home, "delta", "s*", claudeFile); err != nil || isDir(filepath.Join(delta, "projects")) {
		t.Fatalf("an id that is a pattern is not looked for: %v", err)
	}
}

// A codex rollout is carried to the same dated place under the other account; codex finds it there by its id (probed on codex 0.177:
// a rollout copied alone into a fresh CODEX_HOME resumes, its first turn in the next request).
func TestACodexResumeOnAnotherAccountCarriesTheRollout(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HANDLINE_TEST_ROOT", "")
	for _, a := range []string{"gamma", "beta"} {
		testfiles.Write(t, teamtest.AccountDir(t, home, a), map[string]string{"vendor": "codex"})
	}
	gamma, _ := team.AccountConfigDir(home, teamtest.Account(t, home, "gamma"))
	beta, _ := team.AccountConfigDir(home, teamtest.Account(t, home, "beta"))
	rollout := filepath.Join("sessions", "2026", "12", "14", "rollout-2026-12-14T09-43-32-0a-1b.jsonl")
	testfiles.Write(t, gamma, map[string]string{rollout: "{\"type\":\"session_meta\"}\n"})
	previous := filepath.Join("sessions", "2026", "12", "13", "rollout-2026-12-13T09-43-32-0a-1b.jsonl")
	testfiles.Write(t, beta, map[string]string{previous: "{}\n"})
	earlier := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(beta, previous), earlier, earlier); err != nil {
		t.Fatal(err)
	}
	codexFile := (codex.Driver{}).ResumeFile
	if got := codexFile(beta, "0a-1b"); got != filepath.Join(beta, previous) {
		t.Fatalf("resume before the carry: %q", got)
	}
	if err := carrySession(home, "beta", "0a-1b", codexFile); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(beta, rollout)); string(b) != "{\"type\":\"session_meta\"}\n" {
		t.Fatalf("the rollout is not carried: %q", b)
	}
	if got := codexFile(beta, "0a-1b"); got != filepath.Join(beta, rollout) {
		t.Fatalf("resume after the carry: %q", got)
	}
}

// The resume a launch is asked for goes on the line the vendor's way, ahead of the caller's other arguments.
func TestTheResumeIsSpelledTheVendorsWay(t *testing.T) {
	codex := fakeDriver{vendor: "codex", resume: "resume"}
	for _, extra := range [][]string{{"--resume", "s1"}, {"--resume=s1"}, {"-r", "s1"}} {
		if got := vendorResume(codex, append(extra, "--x")); !slices.Equal(got, []string{"resume", "s1", "--x"}) {
			t.Fatalf("%v: %q", extra, got)
		}
	}
	if got := vendorResume(codex, []string{"--x"}); !slices.Equal(got, []string{"--x"}) {
		t.Fatalf("no resume: %q", got)
	}
}
