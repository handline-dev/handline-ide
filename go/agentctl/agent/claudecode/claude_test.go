package claudecode

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
)

// fixture is tests/fixtures/claude_driver.json: the argv and settings the Claude driver writes for each case.
type fixture struct {
	Wanted []string `json:"wanted"`
	Launch []struct {
		Name        string   `json:"name"`
		Exe         *string  `json:"exe"`
		Model       *string  `json:"model"`
		Effort      *string  `json:"effort"`
		Disallowed  *string  `json:"disallowed"`
		Preamble    *string  `json:"preamble"`
		MemoryDir   *string  `json:"memory_dir"`
		MCP         []string `json:"mcp"`
		Hide        []string `json:"hide"`
		NoWrite     []string `json:"no_write"`
		Trusted     []string `json:"trusted"`
		AllowWrite  []string `json:"allow_write"`
		AllowDomain []string `json:"allow_domains"`
		CacheDir    string   `json:"cache_dir"`
		Weaker      bool     `json:"weaker_network"`
		Excluded    []string `json:"excluded"`
		Chrome      bool     `json:"chrome"`
		Sandbox     *bool    `json:"sandbox"`
		Argv        []string `json:"argv"`
	} `json:"launch"`
	Settings []struct {
		Name           string  `json:"name"`
		Before         *string `json:"before"`
		After          *string `json:"after"`
		EnsureRefused  bool    `json:"ensure_refused"`
		Missing        bool    `json:"missing"`
		StatusLineKept bool    `json:"statusline_kept"`
	} `json:"settings"`
	IsResume      map[string]bool `json:"is_resume"`
	TranscriptDir string          `json:"transcript_dir"`
}

func load(t *testing.T) fixture {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "tests", "fixtures", "claude_driver.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f fixture
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func str(p *string, def string) string {
	if p == nil {
		return def
	}
	return *p
}

func TestLaunchArgvMatchesTheFixture(t *testing.T) {
	f := load(t)
	if len(f.Launch) < 8 {
		t.Fatalf("only %d cases", len(f.Launch))
	}
	for _, c := range f.Launch {
		o := agent.LaunchArgs{Model: str(c.Model, ""), Effort: str(c.Effort, "high"), Disallowed: str(c.Disallowed, "Task"),
			MCPArgs: c.MCP, Preamble: str(c.Preamble, ""), Hide: c.Hide, NoWrite: c.NoWrite, MemoryDir: str(c.MemoryDir, ""),
			Trusted: c.Trusted, Chrome: c.Chrome, SandboxOff: c.Sandbox != nil && !*c.Sandbox,
			AllowWrite: c.AllowWrite, AllowDomains: c.AllowDomain, CacheDir: c.CacheDir,
			WeakerNetwork: c.Weaker, Excluded: c.Excluded}
		if got := (Driver{}).LaunchArgv(str(c.Exe, "/bin/claude"), o); !reflect.DeepEqual(got, c.Argv) {
			t.Errorf("%s:\n got  %q\n want %q", c.Name, got, c.Argv)
		}
	}
}

func TestTheSmallMethodsMatchTheFixture(t *testing.T) {
	f := load(t)
	want := slices.Clone(Wanted)
	slices.Sort(want)
	if !reflect.DeepEqual(want, f.Wanted) {
		t.Errorf("wanted events %v, want %v", want, f.Wanted)
	}
	for line, resume := range f.IsResume {
		if got := (Driver{}).IsResume(strings.Fields(line)); got != resume {
			t.Errorf("IsResume(%q) = %v", line, got)
		}
	}
	if got, _ := (Driver{}).TranscriptDir("/c", "/Users/user/my repo.v2"); got != f.TranscriptDir {
		t.Errorf("TranscriptDir %q, want %q", got, f.TranscriptDir)
	}
}

func TestKeepingTheSharedSettingsCurrentWritesTheFixture(t *testing.T) {
	f := load(t)
	// The home is reached through a symlink, so its real path differs on every platform (a macOS tmp dir does by itself, a Linux one does not).
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "real"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.Settings {
		t.Run(c.Name, func(t *testing.T) {
			home := filepath.Join(root, "link", c.Name)
			real, err := filepath.EvalSymlinks(filepath.Join(root, "link"))
			if err != nil {
				t.Fatal(err)
			}
			real = filepath.Join(real, c.Name)
			h := hooksAt(home)
			if c.Before != nil {
				if err := os.MkdirAll(filepath.Dir(h.Target()), 0o755); err != nil {
					t.Fatal(err)
				}
				text := strings.NewReplacer("{home}", home, "{realhome}", real).Replace(*c.Before)
				if err := os.WriteFile(h.Target(), []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(filepath.Dir(h.Target()), "statusline.sh"), []byte("old"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			// What a launch does to keep them current (lifecycle.Launcher.Build).
			if err := h.EnsureShared(); (err != nil) != c.EnsureRefused {
				t.Fatalf("EnsureShared: %v, want refused: %v", err, c.EnsureRefused)
			}
			if !c.EnsureRefused {
				if m := h.Missing(); m != c.Missing {
					t.Errorf("Missing %v, want %v", m, c.Missing)
				} else if m {
					if err := h.Install("/opt/bin/hl"); err != nil {
						t.Fatal(err)
					}
				}
				if err := h.AllowHomeSocket(); err != nil {
					t.Fatal(err)
				}
			}
			var after *string
			if b, err := os.ReadFile(h.Target()); err == nil {
				s := strings.ReplaceAll(strings.ReplaceAll(string(b), real, "{realhome}"), home, "{home}")
				after = &s
			}
			// The fixtures' hooks time out at 10s; the permission hook waits up to an hour for the founder (permission.ask), and the PreToolUse one for a land_check.
			want := str(c.After, "<none>")
			for _, ev := range []string{"PermissionRequest", "PreToolUse"} {
				want = strings.Replace(want, "hook "+ev+"\",\n            \"timeout\": 10",
					fmt.Sprintf("hook "+ev+"\",\n            \"timeout\": %d", hookTimeoutS(ev)), 1)
				// the founder's own entry of ours, with no timeout, is given the longer one too
				bare := regexp.MustCompile(`(?m)^( *)("command": "hl hook ` + ev + `")$`)
				want = bare.ReplaceAllString(want, fmt.Sprintf("$1$2,\n$1\"timeout\": %d", hookTimeoutS(ev)))
			}
			if str(after, "<none>") != want {
				t.Errorf("settings\n got  %s\n want %s", str(after, "<none>"), want)
			}
			_, err = os.Stat(filepath.Join(filepath.Dir(h.Target()), "statusline.sh"))
			if (err == nil) != c.StatusLineKept {
				t.Errorf("statusline.sh kept: %v, want %v", err == nil, c.StatusLineKept)
			}
			// A second launch changes nothing.
			if !c.EnsureRefused {
				before := str(after, "")
				_ = h.EnsureShared()
				if h.Missing() {
					t.Error("still missing after Install")
				}
				_ = h.AllowHomeSocket()
				if b, _ := os.ReadFile(h.Target()); strings.ReplaceAll(strings.ReplaceAll(string(b), real, "{realhome}"), home, "{home}") != before {
					t.Error("a second launch changed the settings")
				}
			}
		})
	}
}

// An install from before the permission hook waited for the founder has its 10 s timeout: it counts as missing, and installing again
// gives it the hour.
func TestAnOldPermissionHookTimeoutIsPutRight(t *testing.T) {
	h := hooksAt(t.TempDir())
	if err := h.EnsureShared(); err != nil {
		t.Fatal(err)
	}
	if err := h.Install("/opt/bin/hl"); err != nil || h.Missing() {
		t.Fatalf("%v %v", err, h.Missing())
	}
	b, _ := os.ReadFile(h.Target())
	old := strings.Replace(string(b), fmt.Sprintf(`"timeout": %d`, hookTimeoutS("PermissionRequest")), `"timeout": 10`, 1)
	if old == string(b) {
		t.Fatal("no permission hook timeout to age")
	}
	os.WriteFile(h.Target(), []byte(old), 0o644)
	if !h.Missing() {
		t.Fatal("an old timeout reads as current")
	}
	if err := h.Install("/opt/bin/hl"); err != nil || h.Missing() {
		t.Fatalf("%v %v", err, h.Missing())
	}
}

// A path the session may read is allowed as itself, for a granted file, and with everything under it, for a folder.
func TestReadAllowAllowsThePathAndWhatIsUnderIt(t *testing.T) {
	argv := (Driver{}).LaunchArgv("/bin/claude", agent.LaunchArgs{Effort: "high", Disallowed: "Task", ReadAllow: []string{"/h/attachments/", "/etc/hosts"}})
	want := `"Read(//h/attachments)","Read(//h/attachments/**)","Read(//etc/hosts)","Read(//etc/hosts/**)"]`
	if s := argv[len(argv)-1]; !strings.Contains(strings.ReplaceAll(s, " ", ""), want) {
		t.Fatalf("%s\nwant %s", s, want)
	}
}

// The land_by agent's push to its repository's default branch runs without asking by its exact text, and nobody else's does; a branch
// name that could close or widen the rule gets none.
func TestLandPushAllowsOnlyTheExactPushCommand(t *testing.T) {
	last := func(branch string) string {
		argv := (Driver{}).LaunchArgv("/bin/claude", agent.LaunchArgs{Effort: "high", Disallowed: "Task", LandPush: branch})
		return argv[len(argv)-1]
	}
	for _, branch := range []string{"main", "master", "release/1.x"} {
		if !strings.Contains(last(branch), `"Bash(git push origin HEAD:`+branch+`)"`) {
			t.Fatalf("the lander's push to %s is not allowed: %s", branch, last(branch))
		}
	}
	if strings.Contains(last("master"), "HEAD:main") {
		t.Fatal("a master repository's lander is allowed a push to main")
	}
	for _, branch := range []string{"", "a)b", "-x", "a b", "a:*"} {
		if strings.Contains(last(branch), "git push") {
			t.Fatalf("%q made a push rule: %s", branch, last(branch))
		}
	}
}

// The founder's always-allowed rules start the session allowed.
func TestAlwaysAllowedRulesAreInTheAllowList(t *testing.T) {
	argv := (Driver{}).LaunchArgv("/bin/claude", agent.LaunchArgs{Effort: "high", Disallowed: "Task", AlwaysAllow: []string{"Bash(npm test)"}})
	if s := argv[len(argv)-1]; !strings.Contains(s, `"Bash(npm test)"`) {
		t.Fatalf("%s", s)
	}
}

// Every agent's board-only hl commands start allowed, each as a narrow prefix, and never the whole of hl.
func TestBoardCommandsAreAllowedAsNarrowPrefixes(t *testing.T) {
	argv := (Driver{}).LaunchArgv("/bin/claude", agent.LaunchArgs{Effort: "high", Disallowed: "Task"})
	s := argv[len(argv)-1]
	for _, rule := range []string{"hl task comment", "hl task done", "hl task new", "hl say", "hl progress", "hl propose run", "hl task handoff"} {
		if !strings.Contains(s, `"Bash(`+rule+`:*)"`) {
			t.Fatalf("%s is not allowed: %s", rule, s)
		}
	}
	for _, rule := range []string{"Bash(hl:*)", "Bash(hl *)", "hl use"} {
		if strings.Contains(s, rule) {
			t.Fatalf("%s is allowed: %s", rule, s)
		}
	}
}

func TestALeanPromptDropsUnusedToolsSkillsAndAccountConnectors(t *testing.T) {
	o := agent.LaunchArgs{Effort: "high", Disallowed: "SendMessage,CronCreate", MCPArgs: []string{"--mcp-config", "workspace-mcp.json"}}
	off := (Driver{}).LaunchArgv("/bin/claude", o)
	o.LeanPrompt = true
	on := (Driver{}).LaunchArgv("/bin/claude", o)
	if i := slices.Index(on, "--disallowedTools"); on[i+1] != "SendMessage,CronCreate,Workflow,ListAgents" {
		t.Fatal(on[i+1])
	}
	s := strings.ReplaceAll(on[len(on)-1], " ", "")
	if !strings.Contains(s, `"disableBundledSkills":true`) || !strings.Contains(s, `"syncClaudeAiSkills":false`) ||
		!strings.Contains(s, `"disableClaudeAiConnectors":true`) {
		t.Fatal(s)
	}
	if i := slices.Index(on, "--mcp-config"); i < 0 || on[i+1] != "workspace-mcp.json" {
		t.Fatalf("missing workspace MCP config: %v", on)
	}
	if i := slices.Index(off, "--disallowedTools"); off[i+1] != "SendMessage,CronCreate" {
		t.Fatal(off[i+1])
	}
	if s := off[len(off)-1]; strings.Contains(s, "disableBundledSkills") || strings.Contains(s, "syncClaudeAiSkills") ||
		strings.Contains(s, "disableClaudeAiConnectors") {
		t.Fatal(s)
	}
}

// A hidden folder in AskRead is still denied to Bash, but its Read tool asks; the rest of Hide is refused outright.
func TestAskReadAsksForTheReadToolAndStillHidesFromBash(t *testing.T) {
	argv := (Driver{}).LaunchArgv("/bin/claude", agent.LaunchArgs{Effort: "high", Disallowed: "Task",
		Hide: []string{"/h/agents/b/memory", "/h/keys"}, AskRead: []string{"/h/agents/b/memory"}})
	s := strings.ReplaceAll(argv[len(argv)-1], " ", "")
	for _, want := range []string{`"denyRead":["/h/agents/b/memory","/h/keys"]`, `"ask":["Read(//h/agents/b/memory/**)"]`,
		`"deny":["Bash(goclean:*)","Read(//h/keys/**)"]`} {
		if !strings.Contains(s, want) {
			t.Errorf("%s\nwant %s", s, want)
		}
	}
}

// Both keychain reads ask with keychainFind.
func TestBothKeychainReadsUseKeychainFind(t *testing.T) {
	t.Setenv("USER", "ron")
	oldGoos, oldRun := goos, run
	t.Cleanup(func() { goos, run = oldGoos, oldRun })
	var asked [][]string
	goos = "darwin"
	run = func(_ time.Duration, _ []string, argv ...string) (int, string) {
		asked = append(asked, argv)
		return 0, `    "mdat"<timedate>=0x00  "20261106000000Z\000"`
	}
	dir := t.TempDir()
	if present, known := (Driver{}).CredentialPresent(dir); !present || !known {
		t.Fatalf("present %v known %v", present, known)
	}
	if got := (Driver{}).CredentialModified(dir); got == nil || *got != 1793923200 {
		t.Fatalf("modified %v", got)
	}
	want := keychainFind(dir)
	if len(asked) != 2 || !slices.Equal(asked[0], want) || !slices.Equal(asked[1], want) {
		t.Fatalf("asked %q, want %q twice", asked, want)
	}
}

// The keychain item is asked for under the user's name, as claude files it.
func TestTheKeychainIsAskedUnderTheUsersName(t *testing.T) {
	dir := "/home/x/accounts/a/.claude"
	for user, want := range map[string]string{"ron": "ron", "a b": "claude-code-user"} {
		t.Setenv("USER", user)
		got := keychainFind(dir)
		if !slices.Equal(got, []string{"security", "find-generic-password", "-a", want, "-s", KeychainService(dir)}) {
			t.Errorf("USER=%q: %q", user, got)
		}
	}
}

// A restart prompt opens with a "----------" separator line; claude must get it as the prompt, not as an option.
func TestPromptArgvEndsOptions(t *testing.T) {
	p := "---------- restarted by the daemon ----------\nRestarted."
	if got, want := (Driver{}).PromptArgv(p), []string{"--", p}; !reflect.DeepEqual(got, want) {
		t.Fatalf("PromptArgv = %q, want %q", got, want)
	}
}

// The founder's own transcript period stays, whatever it is.
func TestTranscriptsAreKeptSevenDaysByDefault(t *testing.T) {
	for before, want := range map[string]string{
		`{}`: `"cleanupPeriodDays": 7`, `{"cleanupPeriodDays": 30}`: `"cleanupPeriodDays": 30`, `{"cleanupPeriodDays": null}`: `"cleanupPeriodDays": null`,
	} {
		h := hooksAt(t.TempDir())
		if err := os.MkdirAll(filepath.Dir(h.Target()), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(h.Target(), []byte(before), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := h.EnsureShared(); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(h.Target())
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(b), `"cleanupPeriodDays"`) != 1 || !strings.Contains(string(b), want) {
			t.Errorf("from %q: %s", before, b)
		}
	}
}

// The other folders of the agent's workspace come as --add-dir, one each.
func TestLaunchArgvAddsTheWorkspacesOtherFolders(t *testing.T) {
	argv := (Driver{}).LaunchArgv("/bin/claude", agent.LaunchArgs{Effort: "high", AddDirs: []string{"/w/api", "/w/notes"}})
	if s := strings.Join(argv, " "); !strings.Contains(s, " --add-dir /w/api --add-dir /w/notes") {
		t.Fatalf("%q", argv)
	}
}

// A subagent may use the agent's own model family or a lower one; an unknown model or none sets no list.
func TestModelsUpToListsTheOwnFamilyAndBelow(t *testing.T) {
	for model, want := range map[string][]string{
		"haiku":                 {"haiku"},
		"sonnet":                {"haiku", "sonnet"},
		"opus":                  {"haiku", "sonnet", "opus"},
		"fable":                 {"haiku", "sonnet", "opus", "fable", "mythos"},
		"mythos":                {"haiku", "sonnet", "opus", "fable", "mythos"},
		"claude-opus-5-5":       {"haiku", "sonnet", "opus"},
		"claude-sonnet-5-5[1m]": {"haiku", "sonnet"},
		"Opus[1M]":              {"haiku", "sonnet", "opus"},
		"opusplan":              {"haiku", "sonnet", "opus"},
		"gpt-5":                 nil,
		"":                      nil,
	} {
		if got := modelsUpTo(model); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %v, want %v", model, got, want)
		}
		argv := (Driver{}).LaunchArgv("/bin/claude", agent.LaunchArgs{Model: model, Effort: "high", Disallowed: "Task"})
		if has := strings.Contains(argv[len(argv)-1], "availableModels"); has != (want != nil) {
			t.Errorf("%q: availableModels in settings = %v", model, has)
		}
	}
}
