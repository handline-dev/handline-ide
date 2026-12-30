package term_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/handline/handline/go/agentctl/agent/claudecode"
	"github.com/handline/handline/go/agentctl/term"
)

var rule = strings.Repeat("─", 60)

// Screens captured off Claude Code: a question prompt and a permission prompt.
var (
	singleDefault = []string{rule, " ☐ Library", "", "Which library should we use for dates?", "",
		"❯ 1. date-fns", "     small, tree-shakeable", "  2. dayjs", "     momentjs-compatible API",
		"  3. luxon", "     built-in timezone support", "  4. Type something.",
		rule, "  5. Chat about this", "", "Enter to select · ↑/↓ to navigate · Esc to cancel"}
	permissionPrompt = []string{"earlier output", rule, "   Bash command", "     rm -rf build",
		"   Do you want to proceed?", "   ❯ 1. Yes", "     2. No", "   Esc to cancel · Tab to amend"}
)

// fakeHost shows a screen until a key is sent; screenAt says what it shows once n keys have been sent.
type fakeHost struct {
	mu       sync.Mutex
	sent     []string
	screenAt func(n int) []string
}

func (h *fakeHost) Name() string                                   { return "fake" }
func (h *fakeHost) Available() bool                                { return true }
func (h *fakeHost) ListTerminals() map[string]bool                 { return nil }
func (h *fakeHost) WaitIdle(string, int, func([]string) bool) bool { return true }
func (h *fakeHost) ReadScreen(string, int) *term.Screen {
	h.mu.Lock()
	defer h.mu.Unlock()
	return &term.Screen{Tail: h.screenAt(len(h.sent)), Source: "screen"}
}
func (h *fakeHost) Send(_, text string, enter bool) (bool, string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sent = append(h.sent, fmt.Sprintf("%s/%v", text, enter))
	return true, ""
}

func newTerm(h *fakeHost) *term.Term {
	return term.New(h, claudecode.ScreenFor)
}

func TestDialogParsingTakesTheRuleAboveTheFooterAndNeverGuesses(t *testing.T) {
	scr := []string{"output", "▔▔▔▔▔▔▔▔▔▔▔▔", "  Overwrite?", "  ❯ 1. Yes", "    2. No", "  Enter to confirm · Esc to cancel"}
	d := term.ParseDialog(scr, term.FooterRow(scr))
	if d == nil || d.Title != "Overwrite?" || len(d.Options) != 2 || d.Options[1].Label != "No" {
		t.Fatalf("%+v", d)
	}
	noRule := []string{"  1. Yes", "  2. No", "  Enter to confirm · Esc to cancel"}
	if term.ParseDialog(noRule, 2) != nil {
		t.Fatal("no rule opening the panel is no dialog")
	}
	skipped := []string{"▔▔▔▔▔▔▔▔▔▔▔▔", "  T", "  1. Yes", "  3. No", "  Enter to confirm · Esc to cancel"}
	if term.ParseDialog(skipped, 4) != nil {
		t.Fatal("options not numbered 1, 2, ... in order are not read")
	}
}

func TestADialogIsAnExitConfirmationByItsOptions(t *testing.T) {
	if term.DialogKind([]string{"Yes", "No"}) != "dialog" || term.DialogKind([]string{"Exit now", "Stay"}) != "exit_confirm" {
		t.Fatal("a dialog is an exit confirmation by an option that exits")
	}
}

func TestComposerAndShellReadings(t *testing.T) {
	box := []string{rule, "❯ draft text here", rule, "  ⏵⏵ auto mode on · 2 monitors · ↓ to manage"}
	if txt, ok := term.ComposerText(box); !ok || txt != "drafttexthere" {
		t.Fatalf("%q %v", txt, ok)
	}
	if bg, ok := term.FooterBackground(box); !ok || bg != "2 monitors" {
		t.Fatalf("%q %v", bg, ok)
	}
	if term.ShellPromptIn(box) {
		t.Fatal("a box with a hint under it is a session")
	}
	if !term.ShellPromptIn(append(append([]string{}, box[:3]...), "me@host ~ %")) {
		t.Fatal("a prompt under the box is a shell")
	}
	if !(claudecode.Screen{}).IdleWithBackground(box) || (claudecode.Screen{}).IdleWithBackground(append(append([]string{}, box...), "esc to interrupt")) {
		t.Fatal("idle with background work is the count without a turn drawn")
	}
}

func TestTheFolderTrustScreenNamesItsFolderAndIsNotAPrompt(t *testing.T) {
	scr := []string{"Quick safety check: Is this a project you created or one you trust?", "", " Accessing workspace:", " /Users/me/pro", "ject", "",
		"❯ 1. Yes, I trust this folder", "  2. No, exit"}
	if folder, shown := (claudecode.Screen{}).TrustScreen(scr); !shown || folder != "/Users/me/project" {
		t.Fatalf("%q %v", folder, shown)
	}
	titled := []string{"────", " Accessing workspace:", "", " /Users/me/workspaces/handline.worktrees.noindex/desk-2", "",
		" Quick safety check: Is this a project you created or one you trust?", "", " ⚠ This folder pre-approves 42 tool permissions in .claude/settings.local.json:",
		"", " ❯ No, continue without these permissions", "   Yes, I trust this folder"}
	if folder, shown := (claudecode.Screen{}).TrustScreen(titled); !shown || folder != "/Users/me/workspaces/handline.worktrees.noindex/desk-2" {
		t.Fatalf("the folder under the box's title: %q %v", folder, shown)
	}
	if _, shown := (claudecode.Screen{}).TrustScreen(singleDefault); shown {
		t.Fatal("not the trust screen")
	}
}
