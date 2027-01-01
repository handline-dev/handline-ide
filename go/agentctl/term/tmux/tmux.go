// Package tmux is the terminal host on macOS and Linux: terminals are windows of one session on a tmux server the program owns
// (term.Place.Socket), driven through the tmux CLI.
package tmux

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/handline/handline/go/agentctl/agentstart"
	"github.com/handline/handline/go/agentctl/internal/oneline"
	"github.com/handline/handline/go/agentctl/term"
)

const (
	tmuxTimeout = 15 * time.Second
	// Between typing a line and its Enter: a shell or TUI that gets both at once can take the Enter as part of a paste.
	enterDelay = 400 * time.Millisecond
)

// run is one command as (exit code, stdout, stderr); a program that cannot run is (127, "", why). Stderr is clean at the source.
// Once stop closes (nil never does) the program has stopGrace left to answer. Past that, or past the time limit, run returns even
// if the program does not end: a process stuck in the kernel outlives its kill.
func run(stop <-chan struct{}, timeout time.Duration, stdin string, name string, args ...string) (int, string, string) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	// Through the agent helper a kill reaches the helper alone and its tmux holds the output open: the helper passes a TERM on, and the
	// wait for the output ends.
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 2 * time.Second
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Start(); err != nil {
		return 127, "", oneline.Oneline(err.Error())
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	// The kill at the limit and the one WaitDelay after it have both had their turn by then.
	giveUp := time.NewTimer(timeout + 2*cmd.WaitDelay)
	defer giveUp.Stop()
	var err error
	select {
	case err = <-done:
	case <-stop:
		select {
		case err = <-done:
		case <-time.After(stopGrace): // out and errb are still the abandoned command's: not read
			_ = cmd.Process.Kill()
			return 127, "", name + " did not answer a stopping program"
		}
	case <-giveUp.C:
		return 127, "", name + " did not end after its time limit"
	}
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode(), out.String(), oneline.Oneline(strings.TrimSpace(errb.String()))
		}
		return 127, "", oneline.Oneline(err.Error())
	}
	return 0, out.String(), oneline.Oneline(strings.TrimSpace(errb.String()))
}

var paneRE = regexp.MustCompile(`^%\d+$`)

var pasteSequence atomic.Uint64

// A lone terminal escape sequence is sent as the key tmux names, not as bytes tmux may deliver one at a time.
var tmuxKeys = map[string]string{"\x1b[A": "Up", "\x1b[B": "Down", "\x1b[C": "Right", "\x1b[D": "Left", "\x1b": "Escape", "\x03": "C-c"}

// What tmux says when nothing listens: not "error connecting" alone, which a socket the caller may not use says too.
var noServer = []string{"no server running", "no sessions", "can't find session", "(no such file or directory)", "(connection refused)"}

// Tmux drives panes through the tmux CLI, on the tmux server of its Place.
type Tmux struct{ term.Place }

func (Tmux) Name() string { return "tmux" }

// tmux runs one tmux command on t's server. -u: a program started with no UTF-8 locale (a daemon an app launches has no LANG) gets tmux's
// output with every tab and character past ASCII drawn as "_", which no reader here can split or read.
func (t Tmux) tmux(timeout time.Duration, stdin string, args ...string) (int, string, string) {
	if len(args) > 0 && mutating[args[0]] {
		m := t.memo()
		m.drop()
		defer m.drop() // a read that ran beside the change is not kept either
	}
	argv := append([]string{"tmux", "-u", "-L", t.Socket}, args...)
	if len(args) > 0 && args[0] == "new-session" { // it starts the server every agent's program runs under
		argv = agentstart.Wrap(argv)
	}
	var stop <-chan struct{}
	if len(args) > 0 && args[0] == "list-panes" {
		stop = listingStop
	}
	return run(stop, timeout, stdin, argv[0], argv[1:]...)
}

func (Tmux) Available() bool { _, err := exec.LookPath("tmux"); return err == nil }

func (t Tmux) ListTerminals() map[string]bool {
	facts := t.panes(true)
	if facts == nil {
		return nil
	}
	set := make(map[string]bool, len(facts))
	for h := range facts {
		set[h] = true
	}
	return set
}

// ReadScreen is the bottom limit rows of the pane. The rows below the last drawn one are dropped, so the bottom of Tail is the
// bottom of what is on screen. A limit taller than the pane reaches into its scrollback, which is how a reader widens its read
// when a dialog's top border has scrolled out of the frame.
func (t Tmux) ReadScreen(handle string, limit int) *term.Screen {
	if !paneRE.MatchString(handle) {
		return nil
	}
	code, out, _ := t.tmux(30*time.Second, "", "capture-pane", "-p", "-t", handle, "-S", "-"+strconv.Itoa(max(limit, 1)))
	if code != 0 {
		return nil
	}
	rows := strings.Split(out, "\n")
	for i := range rows {
		rows[i] = strings.TrimRightFunc(rows[i], func(r rune) bool { return r == ' ' || r == '\t' || r == '\r' || r == '\f' || r == '\v' })
	}
	for len(rows) > 0 && rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
	}
	if len(rows) > limit {
		rows = rows[len(rows)-limit:]
	}
	return &term.Screen{Tail: rows, Source: "screen"}
}

func (t Tmux) Send(handle, text string, enter bool) (bool, string) {
	return t.send(handle, text, enter, strings.Contains(text, "\n"))
}

func (t Tmux) Paste(handle, text string) (bool, string) {
	const pressEnter, bracketedPaste = true, true
	return t.send(handle, text, pressEnter, bracketedPaste)
}

func (t Tmux) send(handle, text string, enter, paste bool) (bool, string) {
	if !paneRE.MatchString(handle) {
		return false, "not a tmux pane: " + term.Quote(handle)
	}
	if text != "" {
		var code int
		var err string
		switch {
		case !paste && tmuxKeys[text] != "":
			code, _, err = t.tmux(tmuxTimeout, "", "send-keys", "-t", handle, tmuxKeys[text])
		case paste:
			// Codex can absorb Enter into a stream of literal keystrokes. Paste the text as one input before submitting.
			buffer := fmt.Sprintf("handline-send-%d-%d", os.Getpid(), pasteSequence.Add(1))
			code, _, err = t.tmux(tmuxTimeout, text, "load-buffer", "-b", buffer, "-")
			if code == 0 {
				code, _, err = t.tmux(tmuxTimeout, "", "paste-buffer", "-p", "-d", "-b", buffer, "-t", handle)
				if code != 0 {
					t.tmux(tmuxTimeout, "", "delete-buffer", "-b", buffer)
				}
			}
		default:
			code, _, err = t.tmux(tmuxTimeout, "", "send-keys", "-t", handle, "-l", "--", text)
		}
		if code != 0 {
			return false, err
		}
	}
	if enter {
		if text != "" {
			time.Sleep(enterDelay)
		}
		if code, _, err := t.tmux(tmuxTimeout, "", "send-keys", "-t", handle, "Enter"); code != 0 {
			return false, err
		}
	}
	return true, ""
}

// WaitIdle reads the pane's frame until it is still (term.ScreenIdle).
func (t Tmux) WaitIdle(handle string, timeoutMs int, turn func([]string) bool) bool {
	return term.ScreenIdle(func() *term.Screen { return t.ReadScreen(handle, 40) }, timeoutMs, turn)
}
