package settings

import (
	"os"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/taskboard/handoff"
)

// settingsWith is a home with config.yaml holding config and, given any, agent ann with these settings as key, value pairs.
func settingsWith(t *testing.T, config string, ann ...any) *Settings {
	t.Helper()
	home := t.TempDir()
	s := &Settings{Home: home}
	if config != "" {
		if err := os.WriteFile(paths.ConfigFile(home), []byte(config), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if len(ann) > 0 {
		teamtest.Set(t, home, "ann", ann...)
	}
	s.Roster = team.NewRoster(home) // after the seed: a roster of a home with no database yet has none
	return s
}

func TestSettingsReadTheAgentsOwnThenTheGlobalThenTheDefault(t *testing.T) {
	s := settingsWith(t, "notice_digest_s: 0\nmove_background_wait_s: 100\npark_timeout_s: 7\n", "bg_grace_s", 9, "park_timeout_s", 0)
	if s.BgGraceS("ann") != 9 || s.BgGraceS("bob") != BgGraceS {
		t.Fatal("grace")
	}
	if s.MoveBackgroundWaitS("ann") != 100 {
		t.Fatal("global")
	}
	if s.NoticeDigestS("ann") != NoticeDigestS {
		t.Fatal("a zero is not a positive number of seconds")
	}
	if s.CloseTimeoutS("ann") != 0 || s.CloseTimeoutS("bob") != 7 || s.Never() != Never {
		t.Fatal("park timeout: the agent's zero means never")
	}
	if got := s.ConfigSeconds("move_background_wait_s", 5); got != 100 {
		t.Fatal(got)
	}
	if got := s.ConfigSeconds("missing", 5); got != 5 {
		t.Fatal(got)
	}
	// A config nobody can read is empty, not a failure.
	if bad := settingsWith(t, "{{{"); bad.BgGraceS("ann") != BgGraceS {
		t.Fatal("unreadable config")
	}
}

// The move's wait on background work is off unless set: the agent's own wins, its 0 too, over the global.
func TestTheMovesBackgroundWaitIsOffUnlessSetAndAnAgentsZeroTurnsItOff(t *testing.T) {
	if s := settingsWith(t, ""); s.MoveBackgroundWaitS("ann") != 0 {
		t.Fatal("on by default")
	}
	s := settingsWith(t, "move_background_wait_s: 900\n", "move_background_wait_s", 0)
	if s.MoveBackgroundWaitS("ann") != 0 || s.MoveBackgroundWaitS("bob") != 900 {
		t.Fatal(s.MoveBackgroundWaitS("ann"), s.MoveBackgroundWaitS("bob"))
	}
	if s := settingsWith(t, "", "move_background_wait_s", 300); s.MoveBackgroundWaitS("ann") != 300 {
		t.Fatal("the agent's own")
	}
}

func TestAHeldScreenGoesBackAfter30sUnlessSetAndZeroKeepsIt(t *testing.T) {
	if s := settingsWith(t, ""); s.ScreenGiveBackS("ann") != 30 {
		t.Fatal("the default")
	}
	s := settingsWith(t, "screen_give_back_s: 0\n", "screen_give_back_s", 90)
	if s.ScreenGiveBackS("ann") != 90 || s.ScreenGiveBackS("bob") != 0 {
		t.Fatal(s.ScreenGiveBackS("ann"), s.ScreenGiveBackS("bob"))
	}
}

func TestPercentOrIsAWholePercentOrTheDefault(t *testing.T) {
	s := settingsWith(t, "zero: 0\nfull: 100\nover: 101\nneg: -1\nword: x\n")
	for key, want := range map[string]int{"zero": 0, "full": 100, "over": 90, "neg": 90, "word": 90, "absent": 90} {
		if got := s.PercentOr(key, 90); got != want {
			t.Fatalf("%s: %d, want %d", key, got, want)
		}
	}
}

func TestSetFlagKeepsTheOtherSettingsAndRefusesToOverwriteWhatIsNotAMapping(t *testing.T) {
	s := settingsWith(t, "park_timeout_s: 7\nignore_cache_expiry: false\n")
	if s.Flag("ignore_cache_expiry", true) {
		t.Fatal("read false as true")
	}
	if !s.Flag("absent", true) {
		t.Fatal("default lost")
	}
	if err := s.SetFlag("ignore_cache_expiry", true); err != nil || !s.Flag("ignore_cache_expiry", false) {
		t.Fatal(err)
	}
	if err := s.SetFlag("new_flag", true); err != nil || s.DefaultCloseTimeoutS() != 7 || !s.Flag("new_flag", false) {
		t.Fatal(err)
	}
	list := settingsWith(t, "- a\n- b\n")
	if err := list.SetFlag("x", true); err == nil {
		t.Fatal("a list was overwritten")
	}
	if b, _ := os.ReadFile(paths.ConfigFile(list.Home)); string(b) != "- a\n- b\n" {
		t.Fatalf("%q", b)
	}
	if fresh := settingsWith(t, ""); fresh.SetFlag("x", true) != nil || !fresh.Flag("x", false) {
		t.Fatal("no config.yaml yet")
	}
}

func TestTheHandoffAskIsTheAgentsOwnPromptThenTheGlobalThenTheBuiltIn(t *testing.T) {
	ask := func(s *Settings, agent string) string {
		return handoff.AskText(s.TextSetting(agent, handoff.PromptKey), "/n/"+agent+".md")
	}
	s := settingsWith(t, `handoff_prompt: "Note to {path}, under {max} chars, 100% honest."`+"\n", "handoff_prompt", "ann: write {path}")
	if got := ask(s, "ann"); got != "ann: write /n/ann.md" {
		t.Fatalf("the agent's own: %q", got)
	}
	if got := ask(s, "bob"); got != "Note to /n/bob.md, under 3000 chars, 100% honest." {
		t.Fatalf("the global one, a %% left as it is: %q", got)
	}
	s = settingsWith(t, `handoff_prompt: ""`+"\n", "handoff_prompt", "")
	if got := ask(s, "ann"); !strings.HasPrefix(got, "Write your handoff to /n/ann.md now,") || !strings.Contains(got, "At most 3000 characters") {
		t.Fatalf("both empty, the built-in: %q", got)
	}
	s = settingsWith(t, "handoff_prompt: Write your handoff note now.\n")
	if got := ask(s, "bob"); got != "Write your handoff note now.\nWrite it to /n/bob.md" {
		t.Fatalf("no {path}: %q", got)
	}
}

func TestTheNoticeDigestWindowIsFiveMinutesUnlessAnAgentSetsItsOwn(t *testing.T) {
	s := settingsWith(t, "", "notice_digest_s", 60)
	if s.NoticeDigestS("bob") != 300 || s.NoticeDigestS("ann") != 60 {
		t.Fatalf("bob %d, ann %d", s.NoticeDigestS("bob"), s.NoticeDigestS("ann"))
	}
}
