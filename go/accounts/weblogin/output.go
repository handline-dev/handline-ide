package weblogin

import (
	"bufio"
	"io"
	"regexp"
	"strings"
	"sync"

	"github.com/handline/handline/go/kit/textsafe"
)

// printed is what a login printed to answer with: its URL, and a device login's code.
type printed struct{ url, code string }

// ansi is a terminal colour or other escape sequence (CSI or OSC), which codex wraps its URL and code in.
var ansi = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)

// deviceCode is a one-time code as codex prints it: groups of capitals and digits joined by dashes (AB12-CD3EF).
var deviceCode = regexp.MustCompile(`^[A-Z0-9]{4,}(?:-[A-Z0-9]{4,})+$`)

// readPrinted sends the first https:// word on r, with withCode the first code word after it, and then reads the rest out unread.
func readPrinted(r io.Reader, withCode bool, said chan<- printed) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	sc.Split(bufio.ScanWords) // a word, not a line: the URL is answered without waiting for its line to end
	var p printed
	sent := false
	for sc.Scan() {
		if sent {
			continue
		}
		switch w := ansi.ReplaceAllString(sc.Text(), ""); {
		case p.url == "" && strings.HasPrefix(w, "https://") && !textsafe.HasUnsafe(w):
			p.url = w
		case p.url != "" && withCode && deviceCode.MatchString(w):
			p.code = w
		}
		if p.url != "" && (!withCode || p.code != "") {
			said <- p
			sent = true
		}
	}
	_, _ = io.Copy(io.Discard, r)
}

// SubscriptionURL is where a person without a Claude subscription gets one.
const SubscriptionURL = "https://claude.ai/upgrade"

// failedWhy is why a login whose command exited with an error failed, from the last line it printed on stderr, else on stdout.
func failedWhy(errs, out string) string {
	if strings.HasPrefix(out, "https://") { // the login link, not a reason
		out = ""
	}
	said := errs
	if said == "" {
		said = out
	}
	for _, line := range []string{errs, out} {
		if strings.Contains(strings.ToLower(line), "subscription") {
			return "this needs a Claude Pro or Max subscription: get one at " + SubscriptionURL + ", then log in again (" + line + ")"
		}
	}
	if said != "" {
		return "the login command exited with an error: " + said
	}
	return "the login command exited with an error"
}

// lastLine keeps the last non-blank line written to it, printable and at most 300 characters.
type lastLine struct {
	mu        sync.Mutex
	line, cur []byte
}

func (l *lastLine) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, b := range p {
		if b != '\n' {
			if len(l.cur) < 4096 {
				l.cur = append(l.cur, b)
			}
			continue
		}
		l.keep()
	}
	return len(p), nil
}

func (l *lastLine) keep() {
	if t := textsafe.Strip(textsafe.Oneline(ansi.ReplaceAllString(string(l.cur), ""))); t != "" {
		if r := []rune(t); len(r) > 300 {
			t = string(r[:300])
		}
		l.line = []byte(t)
	}
	l.cur = l.cur[:0]
}

// String is the last line, an unfinished one counted. Call it once the writers are done: it ends the unfinished line.
func (l *lastLine) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.keep()
	return string(l.line)
}
