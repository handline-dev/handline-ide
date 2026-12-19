package sessiontoken

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"testing"

	"github.com/handline/handline/go/kit/peer"
	"github.com/handline/handline/go/kit/protected"
)

func P(ppid int, start string) peer.Proc { return peer.Proc{PPid: ppid, Start: start} }

// procs: 300 is a session (started "5.000001"), 400 a child of it, 500 an orphan, 600 a process that took 300's pid later.
func tokens(t *testing.T, procs map[int]peer.Proc) *Tokens {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	return &Tokens{Store: protected.New(filepath.Join(t.TempDir(), "home")),
		Lookup: func(pid int) (peer.Proc, bool) { p, ok := procs[pid]; return p, ok },
		Exe:    func(int) string { return "" }} // no made-up pid names a real program
}

func TestRecordThenVerifyByDescent(t *testing.T) {
	tk := tokens(t, map[int]peer.Proc{300: P(2, "5.000001"), 400: P(300, "9.0"), 500: P(1, "9.0")})
	if !tk.Record("a", 300) {
		t.Fatal("not recorded")
	}
	for pid, want := range map[int]bool{300: true, 400: true, 500: false, 999: false, 0: false} {
		if tk.Verify("a", pid) != want {
			t.Errorf("pid %d: want %v", pid, want)
		}
	}
	if tk.AgentOf(400) != "a" || tk.AgentOf(500) != "" {
		t.Fatal("AgentOf")
	}
	tk.Lookup = func(pid int) (peer.Proc, bool) { return map[int]peer.Proc{300: P(2, "7.0")}[pid], pid == 300 }
	if tk.Verify("a", 300) {
		t.Fatal("a reused pid has another start time")
	}
}

// An agent started twice at once on a moved account. The second launch records after the first and dies; the first, still
// running, keeps its proof. A dead or reused record is dropped at the next launch.
func TestARacingLaunchThatDiesLeavesTheLiveOne(t *testing.T) {
	procs := map[int]peer.Proc{300: P(2, "5.0"), 301: P(300, "6.0"), 310: P(2, "5.1")}
	tk := tokens(t, procs)
	if !tk.Record("a", 300) || !tk.Record("a", 310) {
		t.Fatal("not recorded")
	}
	delete(procs, 310)
	if !tk.Verify("a", 301) || tk.Verify("a", 310) {
		t.Fatal("the live session lost its proof to the dead one")
	}
	procs[300] = P(2, "8.0")
	procs[320] = P(2, "9.0")
	if !tk.Record("a", 320) {
		t.Fatal("not recorded")
	}
	if kept, _ := tk.Store.Get(NS, "a"); kept != "320 9.0" {
		t.Fatalf("kept %q: a session no longer running stays recorded", kept)
	}
	if tk.Verify("a", 300) || tk.Verify("b", 320) {
		t.Fatal("a reused pid, or another agent's session, passed")
	}
}

// Launches recording and ended sessions forgetting at once, as the daemon and hl launch do: every live session keeps its proof.
func TestRecordsAndForgetsAtOnceLoseNoLiveSession(t *testing.T) {
	procs := map[int]peer.Proc{}
	for pid := 300; pid < 340; pid++ {
		procs[pid] = P(2, "5.0")
	}
	tk := tokens(t, procs)
	for pid := 300; pid < 320; pid++ {
		tk.Record("a", pid)
	}
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(2)
		go func() { defer wg.Done(); tk.Forget("a", 300+i) }() // an ended session, still in procs: Record keeps it unless forgotten
		go func() { defer wg.Done(); tk.Record("a", 320+i) }()
	}
	wg.Wait()
	for pid := 300; pid < 340; pid++ {
		if got, want := tk.Verify("a", pid), pid >= 320; got != want {
			t.Fatalf("pid %d recorded %v, want %v", pid, got, want)
		}
	}
}

func TestAnAgentSessionRecordsNothing(t *testing.T) {
	tk := tokens(t, map[int]peer.Proc{300: P(2, "5.0")})
	t.Setenv("HANDLINE_AGENT", "worker")
	if tk.Record("a", 300) || tk.EnsureFounderKey() {
		t.Fatal("a session wrote to the founder's store")
	}
}

func TestTheFounderKey(t *testing.T) {
	tk := tokens(t, nil)
	if tk.FounderKeyOK("x") {
		t.Fatal("no key kept is no proof")
	}
	if !tk.EnsureFounderKey() {
		t.Fatal("not minted")
	}
	f := tk.FounderKeyHeld()
	if len(f) < 40 {
		t.Fatalf("%q", f)
	}
	if !tk.FounderKeyOK(f) || tk.FounderKeyOK(f[:len(f)-1]) {
		t.Fatal("the key is compared whole")
	}
	if !tk.EnsureFounderKey() || tk.FounderKeyHeld() != f {
		t.Fatal("an existing founder key is kept")
	}
}

// A session is kept from every folder that holds a key, a device token or a dropped file, and each is there to hide before a launch
// names it.
func TestTheHiddenFoldersHoldEveryKeyAndToken(t *testing.T) {
	tk := tokens(t, nil)
	tk.EnsureKeyFolders()
	for i, ns := range []string{FounderNS, "secrets", RelayNS, "master", "drops"} {
		dir := filepath.Join(tk.Store.Root, ns)
		if got := tk.HiddenFolders(); i >= len(got) || got[i] != dir {
			t.Fatalf("%s is not hidden: %v", ns, got)
		}
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			t.Errorf("%s was not made: %v", dir, err)
		}
	}
}

func TestIsClaude(t *testing.T) {
	for p, want := range map[string]bool{"/usr/local/bin/claude": true, "/opt/tools/share/claude/versions/2.1/claude-bin": true,
		"/usr/bin/node": false, "": false, "/x/@anthropic-ai/claude-code/cli.js": true} {
		if IsClaude(p) != want {
			t.Errorf("%q", p)
		}
	}
}

func TestChainAndNesting(t *testing.T) {
	tk := tokens(t, map[int]peer.Proc{10: P(20, "1"), 20: P(30, "1"), 30: P(1, "1")})
	tk.Lookup = func(pid int) (peer.Proc, bool) {
		return map[int]peer.Proc{10: P(20, "1"), 20: P(30, "1"), 30: P(1, "1")}[pid], pid == 10 || pid == 20 || pid == 30
	}
	if got := tk.Chain(10); len(got) != 2 || got[0].PID != 20 || got[1].PID != 30 {
		t.Fatalf("%v", got)
	}
	if tk.Nested(10) {
		t.Fatal("nothing is claude here")
	}
}

func TestSessionsReadableIsAnErrorOnlyWhenTheDirectoryExistsAndCannotBeRead(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads any directory")
	}
	tk := tokens(t, nil)
	if err := tk.SessionsReadable(); err != nil {
		t.Fatalf("no directory: %v", err)
	}
	dir := filepath.Join(tk.Store.Root, NS)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := tk.SessionsReadable(); err != nil {
		t.Fatalf("readable: %v", err)
	}
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o700) })
	if tk.SessionsReadable() == nil {
		t.Fatal("an unreadable directory was read as fine")
	}
}

// A process under two recorded sessions is the nearer one's.
func TestAgentOfIsTheNearestSession(t *testing.T) {
	tk := tokens(t, map[int]peer.Proc{300: P(2, "1.0"), 400: P(300, "2.0"), 500: P(400, "3.0")})
	if !tk.Record("a", 300) || !tk.Record("b", 400) {
		t.Fatal("not recorded")
	}
	if got := tk.AgentOf(500); got != "b" {
		t.Fatalf("%q, want b", got)
	}
	if got := tk.AgentOf(300); got != "a" {
		t.Fatalf("%q, want a", got)
	}
}

// A git hook in session 300 (git 310) runs hl detach (410), which starts a job (420) in a session of its own and exits: the job is
// reparented to 1, and it and what it starts (430) are still a's, while an orphan nobody adopted (500) is nobody's.
func TestADetachedJobStaysItsAgentsAfterItsParentExits(t *testing.T) {
	procs := map[int]peer.Proc{300: P(2, "5.0"), 310: P(300, "6.0"), 410: P(310, "7.0"), 420: P(410, "8.0"), 500: P(1, "9.0")}
	tk := tokens(t, procs)
	if !tk.Record("a", 300) {
		t.Fatal("not recorded")
	}
	if err := tk.Adopt("a", 420, 410); err != nil {
		t.Fatal(err)
	}
	delete(procs, 410)
	delete(procs, 310)
	procs[420], procs[430] = P(1, "8.0"), P(420, "9.5")
	for pid, want := range map[int]string{420: "a", 430: "a", 500: ""} {
		if got := tk.AgentOf(pid); got != want {
			t.Errorf("AgentOf(%d) = %q, want %q", pid, got, want)
		}
	}
	if !tk.Verify("a", 430) || tk.Verify("b", 430) || tk.Verify("a", 500) {
		t.Fatal("Verify")
	}
	if kept, _ := tk.Store.Get(NS, "a"); kept != "300 5.0" {
		t.Fatalf("sessions %q: a job reads as a session", kept)
	}
	tk.Record("a", 300)
	tk.Forget("a", 300)
	if tk.AgentOf(430) != "a" {
		t.Fatal("a session's record and forget took the job with it")
	}
}

// Only a running child of the asker is adopted.
func TestOnlyTheAskersRunningChildIsAdopted(t *testing.T) {
	tk := tokens(t, map[int]peer.Proc{410: P(310, "7.0"), 420: P(410, "8.0"), 500: P(1, "9.0")})
	for _, c := range []struct {
		agent       string
		pid, parent int
	}{{"a", 500, 410}, {"a", 999, 410}, {"a", 420, 411}, {"", 420, 410}, {"a", 420, 1}, {"a", 1, 0}} {
		if err := tk.Adopt(c.agent, c.pid, c.parent); !errors.Is(err, ErrNotChild) {
			t.Errorf("%+v: %v", c, err)
		}
	}
	if tk.AgentOf(420) != "" || tk.AgentOf(500) != "" {
		t.Fatal("a refused adoption was recorded")
	}
}

// A job's record ends when it exits (a reused pid has another start time), is dropped at the next adoption, and goes with its agent.
func TestAJobsRecordEndsWithItsProcessAndItsAgent(t *testing.T) {
	procs := map[int]peer.Proc{410: P(310, "7.0"), 420: P(410, "8.0"), 421: P(410, "8.1")}
	tk := tokens(t, procs)
	if tk.Adopt("a", 420, 410) != nil || tk.Adopt("b", 421, 410) != nil {
		t.Fatal("not adopted")
	}
	procs[420] = P(1, "10.0")
	if tk.AgentOf(420) != "" || tk.Verify("a", 420) {
		t.Fatal("a reused pid passed as the job")
	}
	procs[422] = P(410, "8.2")
	if tk.Adopt("a", 422, 410) != nil {
		t.Fatal("not adopted")
	}
	if kept, _ := tk.Store.Get(JobsNS, "a"); kept != "422 8.2" {
		t.Fatalf("kept %q: a job no longer running stays recorded", kept)
	}
	if !tk.ForgetJobs("a") {
		t.Fatal("not forgotten")
	}
	if tk.AgentOf(422) != "" || tk.AgentOf(421) != "b" {
		t.Fatal("ForgetJobs")
	}
}

// The kernel's answer for a real child started in a session of its own: it is adopted, and once it has exited it is nobody's.
func TestARealDetachedChildIsAdoptedUntilItExits(t *testing.T) {
	tk := tokens(t, nil)
	tk.Lookup, tk.Exe = peer.Lookup, nil
	cmd := exec.Command("sleep", "30")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	if err := tk.Adopt("a", pid, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	if tk.AgentOf(pid) != "a" {
		t.Fatal("the adopted child is not a's")
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait() // killed: its error is the signal
	if tk.AgentOf(pid) != "" {
		t.Fatal("an exited job is still a's")
	}
}

// A job adopted under the agent's Claude Code (300) keeps that Claude counted above it once its parent is gone: a Claude Code the job
// runs (440) is a nested one, and what runs under it (450) is not the agent; the job itself (420) is not nested.
func TestAClaudeADetachedJobRunsIsStillNested(t *testing.T) {
	procs := map[int]peer.Proc{300: P(2, "5.0"), 410: P(300, "7.0"), 420: P(410, "8.0")}
	tk := tokens(t, procs)
	tk.Exe = func(pid int) string { return map[int]string{300: "/bin/claude", 440: "/bin/claude"}[pid] }
	if err := tk.Adopt("a", 420, 410); err != nil {
		t.Fatal(err)
	}
	if kept, _ := tk.Store.Get(JobsNS, "a"); kept != "420 8.0 1" {
		t.Fatalf("kept %q", kept)
	}
	delete(procs, 410)
	procs[420], procs[440], procs[450] = P(1, "8.0"), P(420, "9.0"), P(440, "9.5")
	if tk.Nested(420) || tk.ClaudeAncestors(420) != 1 || !tk.Nested(450) {
		t.Fatalf("job %d, under its Claude %d", tk.ClaudeAncestors(420), tk.ClaudeAncestors(450))
	}
}
