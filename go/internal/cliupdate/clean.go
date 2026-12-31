package cliupdate

import (
	"regexp"
	"strings"
)

const (
	// OutputLines and OutputBytes bound what an update's output keeps: the last lines, cut from the top.
	OutputLines = 20
	OutputBytes = 2048
)

var (
	ansi     = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07]*\x07`)
	userinfo = regexp.MustCompile(`(://)[^/\s:@]+:[^@\s]+@`)
	email    = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	bearer   = regexp.MustCompile(`(?i)(bearer|basic)\s+[A-Za-z0-9._~+/=\-]+`)
	named    = regexp.MustCompile(`(?i)((?:token|secret|password|passwd|api[_-]?key|auth)[A-Za-z0-9_\-]*\s*[=:]\s*)\S+`)
	longWord = regexp.MustCompile(`[A-Za-z0-9_\-]{24,}`)
	prefixed = regexp.MustCompile(`\b(?:sk|pk|ghp|gho|ghu|ghs|github_pat|xox[abprs]|AKIA)[A-Za-z0-9_\-]{8,}`)
)

// Clean is what an update's output may be sent and kept as: colour codes removed, tokens, keys and emails replaced, the last OutputLines
// lines and OutputBytes bytes, cut from the top. The cleaning is the only one for this: it reads the text, not the secrets the device holds,
// so a word that merely looks like a key (24 or more letters, digits, - and _) goes too.
func Clean(out string) string {
	out = strings.ReplaceAll(out, "\r\n", "\n")
	out = strings.ReplaceAll(out, "\r", "\n") // a progress bar redraws its line: each frame is a line, not one long one
	out = ansi.ReplaceAllString(out, "")
	out = strings.Map(func(r rune) rune {
		if r < ' ' && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, out)
	out = userinfo.ReplaceAllString(out, "${1}[secret]@")
	out = email.ReplaceAllString(out, "[email]")
	out = bearer.ReplaceAllString(out, "$1 [secret]")
	out = named.ReplaceAllString(out, "${1}[secret]")
	out = prefixed.ReplaceAllString(out, "[secret]")
	out = longWord.ReplaceAllString(out, "[secret]")
	lines := strings.Split(strings.TrimRight(out, "\n "), "\n")
	if len(lines) > OutputLines {
		lines = lines[len(lines)-OutputLines:]
	}
	out = strings.Join(lines, "\n")
	if len(out) > OutputBytes {
		out = out[len(out)-OutputBytes:]
		if i := strings.IndexByte(out, '\n'); i >= 0 && i < len(out)-1 {
			out = out[i+1:] // not half a line
		}
	}
	return out
}
