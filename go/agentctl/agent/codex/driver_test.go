package codex

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/agent"
)

// The launch line is S1's: no shared app-server, the worktree trusted inline, the rules as developer_instructions in a TOML string.
func TestLaunchArgv(t *testing.T) {
	stubVersions(t, nil)
	got := Driver{}.LaunchArgv("/bin/codex", agent.LaunchArgs{Cwd: "/w/a \"b\"", Model: "gpt-5.6-luna", Effort: "max",
		Preamble: "rules:\n\t\"be brief\" \\ done\x01", AllowWrite: []string{"/w/y"}, CacheDir: "/c", AddDirs: []string{"/w/api"}})
	want := []string{"/bin/codex", "--no-daemon", "-c", `project_doc_fallback_filenames=["CLAUDE.md"]`, "-C", "/w/a \"b\"", "-m", "gpt-5.6-luna", "-c", `model_reasoning_effort="max"`,
		"-a", "on-request", "-c", "check_for_update_on_startup=false", "--dangerously-bypass-hook-trust",
		"-c", `default_permissions="handline"`, "-c", `permissions.handline.extends=":workspace"`,
		"-c", "permissions.handline.network.enabled=true", "--add-dir", "/w/y", "--add-dir", "/w/api", "--add-dir", "/c",
		"-c", `projects={"/w/a \"b\""={trust_level="trusted"}}`,
		"-c", `developer_instructions="rules:\n\t\"be brief\" \\ done\u0001"`}
	if !slices.Equal(got, want) {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
	// No model: codex's own default. Sandbox off: full access, and no cache folder to allow.
	got = Driver{}.LaunchArgv("codex", agent.LaunchArgs{Effort: "low", SandboxOff: true, CacheDir: "/c"})
	want = []string{"codex", "--no-daemon", "-c", `project_doc_fallback_filenames=["CLAUDE.md"]`, "-c", `model_reasoning_effort="low"`, "-s", "danger-full-access", "-a", "on-request",
		"-c", "check_for_update_on_startup=false", "--dangerously-bypass-hook-trust"}
	if !slices.Equal(got, want) {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
}

func TestLaunchProfilesLeaveAnExplicitProfileAlone(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "codex")
	if err := os.WriteFile(exe, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	stubVersions(t, map[string][3]int{exe: {0, 179, 0}})
	for _, args := range [][]string{{"-p", "existing"}, {"-pexisting"}, {"--profile=existing"}, {"--profile", "existing"}} {
		if HasLaunchProfiles(append([]string{exe}, args...)) {
			t.Errorf("would add a profile to %q", args)
		}
	}
	if !HasLaunchProfiles([]string{exe, "--", "-prompt starts with a dash"}) {
		t.Fatal("prompt was treated as a CLI option")
	}
}

// A codex with permission profiles gets one in place of -s: the daemon's socket and the allowed domains, nothing else of the network.
// WeakerNetwork keeps direct network access while applying the filesystem rules.
func TestLaunchArgvHoldsTheNetworkToTheSocketAndDomains(t *testing.T) {
	dir := t.TempDir()
	newExe, oldExe := filepath.Join(dir, "new"), filepath.Join(dir, "old")
	for _, f := range []string{newExe, oldExe} {
		if err := os.WriteFile(f, nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	stubVersions(t, map[string][3]int{newExe: {0, 167, 2}, oldExe: {0, 157, 1}})
	d := Driver{Host: agent.Host{Socket: "/h/daemon.sock"}}
	got := d.LaunchArgv(newExe, agent.LaunchArgs{AllowDomains: []string{"github.com", "*.npmjs.org"}})
	want := []string{newExe, "--no-daemon", "-c", `project_doc_fallback_filenames=["CLAUDE.md"]`, "-a", "on-request", "-c", "check_for_update_on_startup=false", "--dangerously-bypass-hook-trust",
		"-c", `default_permissions="handline"`, "-c", `permissions.handline.extends=":workspace"`,
		"-c", "permissions.handline.network.enabled=true", "-c", "features.network_proxy=true", "-c", `permissions.handline.network.domains={"github.com"="allow","*.npmjs.org"="allow"}`,
		"-c", `permissions.handline.network.unix_sockets={"/h/daemon.sock"="allow"}`}
	if !slices.Equal(got, want) {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
	options := agent.LaunchArgs{
		WeakerNetwork: true, Hide: []string{"/state/hidden", "/state/both"},
		DenyWrite: []string{"/state/both", "/state/read only"}, NoWrite: []string{"/repo/.git/refs/heads/main"},
		AllowWrite: []string{"/state", "/state/read only", "/state/read only/child"},
	}
	got = d.LaunchArgv(newExe, options)
	files := `permissions.handline.filesystem={"/repo/.git/refs/heads/main"="read","/state/both"="deny","/state/hidden"="deny","/state/read only"="read"}`
	if !slices.Contains(got, files) || !slices.Contains(got, "permissions.handline.network.enabled=true") || slices.Contains(got, "features.network_proxy=true") ||
		!slices.Contains(got, "/state") || slices.Contains(got, "/state/read only") || slices.Contains(got, "/state/read only/child") {
		t.Fatalf("direct network: %q", got)
	}
	got = (Driver{}).LaunchArgv(newExe, options)
	if !slices.Contains(got, files) || slices.Contains(got, "features.network_proxy=true") {
		t.Fatalf("no daemon socket: %q", got)
	}
	newVersion, oldVersion, noVersion := "0.167.0", "0.157.1", ""
	for _, check := range []struct {
		name, exe string
		reported  *string
		refused   bool
	}{
		{name: "new here", exe: newExe},
		{name: "old here", exe: oldExe, refused: true},
		{name: "new reported", exe: oldExe, reported: &newVersion},
		{name: "old reported", exe: newExe, reported: &oldVersion, refused: true},
		{name: "none reported", exe: newExe, reported: &noVersion, refused: true},
	} {
		if why := d.SandboxRefusal(check.exe, check.reported); (why != "") != check.refused {
			t.Errorf("%s: %q", check.name, why)
		}
	}
	options.SandboxOff = true
	got = d.LaunchArgv(newExe, options)
	if !slices.Contains(got, "danger-full-access") || slices.Contains(got, files) {
		t.Fatalf("sandbox off: %q", got)
	}
}

// NoWriteDirs' folders are read-only in the profile as NoWrite's files are, a hidden one still denied, and a folder under one is not
// added as a root the session may write.
func TestLaunchArgvKeepsNoWriteDirsReadOnly(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "codex")
	if err := os.WriteFile(exe, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	stubVersions(t, map[string][3]int{exe: {0, 167, 2}})
	got := (Driver{}).LaunchArgv(exe, agent.LaunchArgs{
		NoWrite: []string{"/repo/.git/config"}, NoWriteDirs: []string{"/repo/.git/hooks", "/h/network"}, Hide: []string{"/h/network"},
		AllowWrite: []string{"/repo/.git", "/repo/.git/hooks/sub"},
	})
	files := `permissions.handline.filesystem={"/h/network"="deny","/repo/.git/config"="read","/repo/.git/hooks"="read"}`
	if !slices.Contains(got, files) || !slices.Contains(got, "/repo/.git") || slices.Contains(got, "/repo/.git/hooks/sub") {
		t.Fatalf("%q", got)
	}
}

// stubVersions answers versionOf from vs for the test, with nothing kept from before it.
func stubVersions(t *testing.T, vs map[string][3]int) {
	was := versionOf
	t.Cleanup(func() { versionOf = was; versions.Clear() })
	versions.Clear()
	versionOf = func(exe string) ([3]int, bool) { v, ok := vs[exe]; return v, ok }
}

func TestReadsTheCodexVersion(t *testing.T) {
	if got, ok := parseVersion("codex-cli 0.167.2 (abc1234)\n"); got != [3]int{0, 167, 2} || !ok {
		t.Fatalf("%v %v", got, ok)
	}
	if _, ok := parseVersion("codex-cli dev\n"); ok {
		t.Fatal("no version read as one")
	}
	if _, ok := versionOf(filepath.Join(t.TempDir(), "none")); ok {
		t.Fatal("no binary read as a version")
	}
}

// The version is read again once the binary changes in place, and a failed read is not kept.
func TestTheVersionFollowsTheBinary(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "codex")
	os.WriteFile(exe, []byte("v1"), 0o755)
	vs := map[string][3]int{}
	stubVersions(t, vs)
	if (Driver{}).SandboxRefusal(exe, nil) == "" {
		t.Fatal("unreadable version counted as new")
	}
	vs[exe] = [3]int{0, 157, 1}
	if (Driver{}).SandboxRefusal(exe, nil) == "" {
		t.Fatal("0.157")
	}
	vs[exe] = [3]int{0, 167, 0}
	if (Driver{}).SandboxRefusal(exe, nil) == "" {
		t.Fatal("same binary: the kept version holds")
	}
	os.WriteFile(exe, []byte("v2, upgraded"), 0o755)
	if (Driver{}).SandboxRefusal(exe, nil) != "" {
		t.Fatal("an upgraded binary was not read again")
	}
}

func TestRegistersALaunchableAgent(t *testing.T) {
	ag, ok := agent.New(Vendor, agent.Host{})
	if !ok || ag.Name() != Vendor || ag.ConfigDirEnv() != "CODEX_HOME" || ag.Screen().Name() != Vendor {
		t.Fatalf("%v %v", ag, ok)
	}
	if ag.Hooks() == nil {
		t.Fatal("hooks")
	}
	if !slices.Equal(ag.PromptArgv("-x"), []string{"--", "-x"}) || ag.IsResume([]string{"--resume", "s"}) || !ag.IsResume([]string{"resume", "s"}) {
		t.Fatal("prompt or resume")
	}
	if !ag.IsResume(ag.ResumeArgv("s")) {
		t.Fatal("its own resume is not read as one")
	}
}

// A resume finds the session's rollout in its dated folder, by the id at the end of its name.
func TestResumeFileIsTheSessionsRollout(t *testing.T) {
	home := t.TempDir()
	day := filepath.Join(home, "sessions", "2026", "12", "14")
	if err := os.MkdirAll(day, 0o755); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(day, "rollout-2026-12-14T09-43-32-01a2-38.jsonl")
	for _, f := range []string{want, filepath.Join(day, "rollout-2026-12-14T09-50-00-ff01a2-38.jsonl")} {
		if err := os.WriteFile(f, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := (Driver{}).ResumeFile(home, "01a2-38"); got != want {
		t.Fatalf("%q", got)
	}
	if got := (Driver{}).ResumeFile(home, "missing"); got != "" {
		t.Fatalf("%q", got)
	}
}

func TestRolloutLookupPreservesOrderingAndFindsFilesAfterMovesAndMisses(t *testing.T) {
	home := t.TempDir()
	driver, account := Driver{}, Account{}
	const session = "session"
	write := func(day string) string {
		t.Helper()
		path := filepath.Join(home, "sessions", "2026", "12", day, "rollout-day-"+session+".jsonl")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	if got := account.Transcript(home, session); got != "" {
		t.Fatalf("before the file appears: %q", got)
	}
	first, last := write("01"), write("02")
	if got := driver.ResumeFile(home, session); got != last {
		t.Fatalf("resume: %q, want %q", got, last)
	}
	if got := account.Transcript(home, session); got != first {
		t.Fatalf("limit check after the initial miss: %q, want %q", got, first)
	}
	if err := os.Remove(last); err != nil {
		t.Fatal(err)
	}
	if got := driver.ResumeFile(home, session); got != first {
		t.Fatalf("resume after deleting the last match: %q, want %q", got, first)
	}
	moved := filepath.Join(home, "sessions", "2027", "01", "01", filepath.Base(first))
	if err := os.MkdirAll(filepath.Dir(moved), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(first, moved); err != nil {
		t.Fatal(err)
	}
	if got := account.Transcript(home, session); got != moved {
		t.Fatalf("limit check after the move: %q, want %q", got, moved)
	}
}

// The agent's memory reaches codex as Claude Code's own does: its folder writable in the sandbox, and the folder and its index in the
// instructions after the rules. The index is read at the launch and bounded; none yet is said to be empty.
func TestLaunchArgvCarriesTheMemory(t *testing.T) {
	stubVersions(t, nil)
	mem := t.TempDir()
	var index []string
	for i := range memoryIndexLines + 1 {
		index = append(index, fmt.Sprintf("- [m%d](m%d.md) — hook", i, i))
	}
	if err := os.WriteFile(filepath.Join(mem, "MEMORY.md"), []byte(strings.Join(index, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := Driver{}.LaunchArgv("codex", agent.LaunchArgs{Preamble: "rules", MemoryDir: mem})
	if i := slices.Index(got, mem); i < 1 || got[i-1] != "--add-dir" {
		t.Errorf("the memory folder is not writable: %q", got)
	}
	last := got[len(got)-1]
	for _, want := range []string{`developer_instructions="rules\n\n# Memory`, "Your persistent memory is the folder " + mem,
		`MEMORY.md now:\n- [m0](m0.md)`, fmt.Sprintf(`- [m%d](m%d.md) — hook"`, memoryIndexLines-1, memoryIndexLines-1)} {
		if !strings.Contains(last, want) {
			t.Errorf("no %q in %s", want, last)
		}
	}
	if strings.Contains(last, fmt.Sprintf("[m%d]", memoryIndexLines)) {
		t.Error("the index is not bounded")
	}
	got = Driver{}.LaunchArgv("codex", agent.LaunchArgs{MemoryDir: filepath.Join(mem, "none"), SandboxOff: true})
	if last := got[len(got)-1]; !strings.HasPrefix(last, `developer_instructions="# Memory`) || !strings.HasSuffix(last, `MEMORY.md now:\n(empty)"`) {
		t.Errorf("%s", last)
	}
	if slices.Contains(got, "--add-dir") {
		t.Errorf("sandbox off asks for no folder: %q", got)
	}
}

// The worktree's git dir, which codex keeps read-only inside the workspace, is added writable on either sandbox: a linked worktree's from
// its .git file (absolute or relative), a checkout's own .git folder; a folder with neither adds none, and neither does sandbox off.
func TestLaunchArgvLetsTheWorktreeCommit(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "codex")
	if err := os.WriteFile(exe, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	stubVersions(t, map[string][3]int{exe: {0, 174, 0}})
	gitDir := filepath.Join(dir, "repo", ".git", "worktrees", "linked")
	added := func(argv []string) []string {
		var out []string
		for i, a := range argv {
			if a == "--add-dir" {
				out = append(out, argv[i+1])
			}
		}
		return out
	}
	for _, d := range []Driver{{Host: agent.Host{Socket: "/h/d.sock"}}, {}} { // with the daemon socket, and without
		if got := added(d.LaunchArgv(exe, agent.LaunchArgs{GitDir: gitDir})); !slices.Equal(got, []string{gitDir}) {
			t.Errorf("linked worktree: %q", got)
		}
	}
	if got := added(Driver{}.LaunchArgv(exe, agent.LaunchArgs{GitDir: gitDir, SandboxOff: true})); got != nil {
		t.Errorf("sandbox off: %q", got)
	}
}

// An index of long lines is cut at a line by size as well, so the launch line stays well under the system's limit.
func TestLaunchArgvBoundsTheMemoryIndexBySize(t *testing.T) {
	stubVersions(t, nil)
	mem := t.TempDir()
	long := strings.Repeat("x", 10<<10)
	if err := os.WriteFile(filepath.Join(mem, "MEMORY.md"), []byte("a"+long+"\nb"+long+"\nc"+long+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := Driver{}.LaunchArgv("codex", agent.LaunchArgs{MemoryDir: mem, SandboxOff: true})
	last := got[len(got)-1]
	if !strings.Contains(last, "\\na"+long+"\\nb"+long+`"`) || strings.Contains(last, "c"+long) {
		t.Errorf("not cut after the second line: %d bytes", len(last))
	}
}
