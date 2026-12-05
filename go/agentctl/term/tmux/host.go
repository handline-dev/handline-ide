package tmux

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/handline/handline/go/agentctl/term"
	"golang.org/x/sys/unix"
)

const (
	// A detached session has no client to size it, and a TUI drawn at 80x24 hides what the screen readers look for.
	sessionCols, sessionRows = "200", "50"
)

var windowNameRE = regexp.MustCompile(`[.:]`)

func (t Tmux) serverUp() bool {
	code, _, _ := t.tmux(tmuxTimeout, "", "has-session", "-t", tmuxSession)
	return code == 0
}

// AgentOption is the tmux pane option that says which agent the daemon opened the pane for; a pane without it is not ours to close.
const AgentOption = "@hl_agent"

func (t Tmux) CreateTerminal(command, cwd, title, agent string) (string, string) {
	if why := t.keychainRefusal(); why != "" {
		return "", why
	}
	pane, why := t.newPane(cwd, title, "")
	if pane == "" {
		return "", why
	}
	if agent != "" {
		if code, _, err := t.tmux(tmuxTimeout, "", "set-option", "-p", "-t", pane, AgentOption, agent); code != 0 {
			t.CloseTerminal(pane, true)
			return "", "could not stamp the new window with its agent: " + err
		}
	}
	if command == "" { // the caller types it once it has done what must come first
		return pane, ""
	}
	if ok, why := t.Send(pane, command, true); !ok {
		t.CloseTerminal(pane, true)
		return "", "could not type the command into the new window: " + why
	}
	return pane, ""
}

// ShellOption is the tmux pane option that names the agent a plain shell was opened beside; such a pane is the person's, not an agent's.
const ShellOption = "@hl_shell"

// CreateShell opens a window in cwd running the user's login shell, stamped as a shell of agent.
func (t Tmux) CreateShell(cwd, title, agent string) (string, string) {
	pane, why := t.newPane(cwd, title, `exec "${SHELL:-/bin/zsh}" -l`)
	if pane == "" {
		return "", why
	}
	if code, _, err := t.tmux(tmuxTimeout, "", "set-option", "-p", "-t", pane, ShellOption, agent); code != 0 {
		t.CloseTerminal(pane, true)
		return "", "could not stamp the new window as a shell: " + err
	}
	return pane, ""
}

// RunOption is the tmux pane option that tags a window the daemon opened to run a command ("<message id>:<n>@<start>"); a pane id comes
// back after a restart of the tmux server, the tag does not.
const RunOption = "@hl_run"

// CreateRun opens a window in cwd, stamped as a shell of agent and tagged tag, whose own command is `$SHELL -lc command`. The window
// stays after the command ends (remain-on-exit), so tmux keeps its exit status and end time; with keepDone false only a failed one stays
// (remain-on-exit failed, which a tmux before 3.2 refuses: its windows all stay). The options are set on a plain window that is then
// respawned with the command, so a command that ends at once cannot close it first. Its last line says how the command ended
// (endedFormat); a tmux before 3.3, which has no remain-on-exit-format, keeps its own "Pane is dead" line.
func (t Tmux) CreateRun(cwd, title, agent, tag, command string, keepDone bool) (string, string) {
	pane, why := t.newPane(cwd, title, "")
	if pane == "" {
		return "", why
	}
	for _, o := range [][]string{{ShellOption, agent}, {RunOption, tag}, {"remain-on-exit", "on"}} {
		if code, _, err := t.tmux(tmuxTimeout, "", "set-option", "-p", "-t", pane, o[0], o[1]); code != 0 {
			t.CloseTerminal(pane, true)
			return "", "could not set up the new window: " + err
		}
	}
	if !keepDone {
		t.tmux(tmuxTimeout, "", "set-option", "-p", "-t", pane, "remain-on-exit", "failed")
	}
	t.tmux(tmuxTimeout, "", "set-option", "-p", "-t", pane, "remain-on-exit-format", endedFormat)
	if code, _, err := t.tmux(tmuxTimeout, "", "respawn-pane", "-k", "-t", pane, "/bin/sh", "-c", `exec "${SHELL:-/bin/zsh}" -lc "$1"`, "sh", command); code != 0 {
		t.CloseTerminal(pane, true)
		return "", "could not run the command in the new window: " + err
	}
	return pane, ""
}

// endedFormat is the line a run window shows once its command ends: "Done." for exit 0, else "Failed (exit N)." or "Failed (signal S).".
const endedFormat = "#{?pane_dead_signal,Failed (signal #{pane_dead_signal}).,#{?#{==:#{pane_dead_status},0},Done.,Failed (exit #{pane_dead_status}).}}"

// endedLine matches what tmux draws at the foot of a run window once its command ends: endedFormat's line, or an older tmux's own.
var endedLine = regexp.MustCompile(`^(Done\.|Failed \((exit|signal) [^)]*\)\.|Pane is dead.*)$`)

// signalNumber is the number of the signal pane_dead_signal names, as a number, a name with or without SIG in any case, or the system's
// words for it ("interrupt"); 0 when it is none of these.
func signalNumber(name string) int {
	if n, err := strconv.Atoi(name); err == nil {
		return n
	}
	if n := int(unix.SignalNum("SIG" + strings.TrimPrefix(strings.ToUpper(name), "SIG"))); n != 0 {
		return n
	}
	for n := 1; n < 32; n++ {
		if strings.EqualFold(syscall.Signal(n).String(), name) {
			return n
		}
	}
	return 0
}

// PaneRuns is every pane that carries a run tag, by handle; nil when tmux cannot say (a pane absent from a non-nil answer is gone).
func (t Tmux) PaneRuns() map[string]term.PaneRun {
	code, out, err := t.tmux(tmuxTimeout, "", "list-panes", "-a", "-F", "#{pane_id}\t#{"+RunOption+"}\t#{pane_dead}\t#{pane_dead_status}\t#{pane_dead_time}\t#{pane_dead_signal}")
	if code != 0 {
		if noServerSays(err) {
			return map[string]term.PaneRun{}
		}
		return nil
	}
	return parsePaneRuns(out)
}

// parsePaneRuns reads PaneRuns' listing. A line it cannot read makes the whole answer nil, "cannot say": skipped, its window would be
// read as gone and the command running there told stopped.
func parsePaneRuns(out string) map[string]term.PaneRun {
	runs := map[string]term.PaneRun{}
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 6 || !paneRE.MatchString(f[0]) {
			return nil
		}
		if f[1] == "" {
			continue
		}
		r := term.PaneRun{Tag: f[1], Dead: f[2] == "1"}
		r.Status, _ = strconv.Atoi(f[3])
		r.DeadTime, _ = strconv.ParseInt(f[4], 10, 64)
		if f[5] != "" { // killed by a signal: tmux leaves the status empty and names the signal; a shell would say 128 plus its number
			r.Status = 128 + signalNumber(f[5])
		}
		runs[f[0]] = r
	}
	return runs
}

// RunOutput is the last rows of a run window above what tmux draws once its command ends (endedLine, at the foot of the screen): the
// output sits at the top of a screen taller than it, so the blank rows between are dropped too.
func (t Tmux) RunOutput(handle string, rows int) []string {
	if !paneRE.MatchString(handle) {
		return nil
	}
	code, out, _ := t.tmux(30*time.Second, "", "capture-pane", "-p", "-t", handle, "-S", "-"+strconv.Itoa(max(rows, 1)))
	if code != 0 {
		return nil
	}
	lines := strings.Split(out, "\n")
	for i := range lines {
		lines[i] = strings.TrimRightFunc(lines[i], unicode.IsSpace)
	}
	lines = dropBlankFoot(lines)
	if n := len(lines); n > 0 && endedLine.MatchString(lines[n-1]) {
		lines = dropBlankFoot(lines[:n-1])
	}
	return lines[max(len(lines)-rows, 0):]
}

// inputQuiet is how long a window at a prompt prints nothing before it is taken as waiting for typing, in tmux's whole seconds.
const inputQuiet = 2

// RunNow is one tmux call, so the cursor and the rows are of the same moment. Rows below the cursor are never read, and the cursor's own
// row only while it is a quiet prompt: what is typed there with echo on is not read while it is typed. A prompt that does not echo
// (sudo's) shows nothing typed; one that echoes shows it once the typing pauses for inputQuiet, and every program shows what it prints.
func (t Tmux) RunNow(handle string, rows int) (term.RunNow, bool) {
	if !paneRE.MatchString(handle) {
		return term.RunNow{}, false
	}
	code, out, _ := t.tmux(tmuxTimeout, "", "display-message", "-p", "-t", handle, "#{cursor_x} #{cursor_y} #{pane_height} #{window_activity} #{pane_dead}",
		";", "capture-pane", "-p", "-t", handle, "-S", "-"+strconv.Itoa(max(rows, 1)))
	head, body, _ := strings.Cut(out, "\n")
	n := digits(strings.Fields(head), 5)
	if code != 0 || n == nil {
		return term.RunNow{}, false
	}
	lines := strings.Split(strings.TrimSuffix(body, "\n"), "\n")
	for i := range lines {
		lines[i] = strings.TrimRightFunc(lines[i], unicode.IsSpace)
	}
	if n[4] == 1 { // ended since it was listed: the window's foot is tmux's line, and nothing waits
		lines = dropBlankFoot(lines)
		if k := len(lines); k > 0 && endedLine.MatchString(lines[k-1]) {
			lines = lines[:k-1]
		}
		return term.RunNow{Tail: lastRows(lines, rows)}, true
	}
	cursor := len(lines) - n[2] + n[1] // the capture is the history asked for, then the whole screen
	if cursor < 0 || cursor >= len(lines) {
		return term.RunNow{}, false
	}
	return runNow(lines[:cursor+1], n[0], time.Now().Unix()-int64(n[3]) >= inputQuiet, rows), true
}

// runNow is the last rows non-blank lines of a window read down to its cursor's row (the last line), and whether it waits for typing: the
// cursor stands after its row's text and the window was quiet. A progress line that stalls without a newline reads as waiting too.
func runNow(lines []string, cursorX int, quiet bool, rows int) term.RunNow {
	k := len(lines) - 1
	input := k >= 0 && lines[k] != "" && quiet && cursorX >= cells(lines[k])
	if !input && k >= 0 {
		lines = lines[:k]
	}
	return term.RunNow{Tail: lastRows(lines, rows), Input: input}
}

// lastRows is the last rows non-blank lines, oldest first.
func lastRows(lines []string, rows int) []string {
	out := []string{}
	for i := len(lines) - 1; i >= 0 && len(out) < rows; i-- {
		if lines[i] != "" {
			out = append(out, lines[i])
		}
	}
	slices.Reverse(out)
	return out
}

// cells is how many columns s takes on a terminal: a wide character (CJK, Hangul, full-width forms, most emoji) takes two.
func cells(s string) int {
	n := 0
	for _, r := range s {
		n++
		if wide(r) {
			n++
		}
	}
	return n
}

// wide is whether r is in the East Asian wide or full-width blocks, or the emoji ones.
func wide(r rune) bool {
	for _, b := range [][2]rune{{0x1100, 0x115F}, {0x2E80, 0xA4CF}, {0xAC00, 0xD7A3}, {0xF900, 0xFAFF}, {0xFE30, 0xFE4F}, {0xFF00, 0xFF60},
		{0xFFE0, 0xFFE6}, {0x1F300, 0x1F64F}, {0x1F900, 0x1F9FF}, {0x20000, 0x3FFFD}} {
		if r >= b[0] && r <= b[1] {
			return true
		}
	}
	return false
}

func dropBlankFoot(lines []string) []string {
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// PaneShell is the agent a shell pane was opened beside; "" for any other pane, known false when tmux cannot say.
func (t Tmux) PaneShell(handle string) (agent string, known bool) {
	f, ok := t.fact(handle)
	return f.shell, ok
}

// newPane opens a window in cwd that runs shellCmd (the default shell when empty) and answers its pane's handle.
func (t Tmux) newPane(cwd, title, shellCmd string) (string, string) {
	var args []string
	if title != "" {
		args = append(args, "-n", windowNameRE.ReplaceAllString(title, "_"))
	}
	if cwd != "" {
		args = append(args, "-c", cwd)
	}
	// The place's variables go into the window's environment so what runs there reads them and not whatever the tmux server or the
	// program's own environment was started with.
	for _, kv := range t.Env {
		args = append(args, "-e", kv)
	}
	args = append(args, "-P", "-F", "#{pane_id}")
	if shellCmd != "" {
		args = append(args, shellCmd)
	}
	var code int
	var out, err string
	if t.serverUp() {
		code, out, err = t.tmux(tmuxTimeout, "", append([]string{"new-window", "-t", tmuxSession + ":"}, args...)...)
	} else {
		code, out, err = t.tmux(tmuxTimeout, "", append([]string{"new-session", "-d", "-s", tmuxSession, "-x", sessionCols, "-y", sessionRows}, args...)...)
	}
	pane := strings.TrimSpace(out)
	if code != 0 || !paneRE.MatchString(pane) {
		if err == "" {
			err = "tmux gave no pane id (" + term.Quote(term.Cut(pane, 80)) + ")"
		}
		return "", err
	}
	return pane, ""
}

func (t Tmux) CloseTerminal(handle string, tab bool) (bool, string) {
	if !paneRE.MatchString(handle) {
		return false, "not a tmux pane: " + term.Quote(handle)
	}
	kill := "kill-pane"
	if tab {
		kill = "kill-window"
	}
	code, _, err := t.tmux(tmuxTimeout, "", kill, "-t", handle)
	return code == 0, err
}

func (t Tmux) RespawnTerminal(handle string) (bool, string) {
	if !paneRE.MatchString(handle) {
		return false, "not a tmux pane: " + term.Quote(handle)
	}
	code, _, err := t.tmux(tmuxTimeout, "", "respawn-pane", "-k", "-t", handle)
	return code == 0, err
}

// PaneAgent is the agent the daemon stamped the pane with; "" for a pane it did not open for an agent, known false when tmux cannot say.
func (t Tmux) PaneAgent(handle string) (agent string, known bool) {
	f, ok := t.fact(handle)
	return f.agent, ok
}

// PanePid is the pid of the process the pane runs (its shell); 0 when tmux cannot say.
func (t Tmux) PanePid(handle string) int {
	f, _ := t.fact(handle)
	return f.pid
}
