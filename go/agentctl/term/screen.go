package term

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/handline/handline/go/agentctl/internal/oneline"
)

// What Claude Code draws under a modal it opens itself ("Teach auto mode about your environment?", trust prompts).
var modalMarkers = []string{"Enter to confirm", "Esc to cancel"}

const (
	modalRows = 3
	// DetailChars is how much of a dialog describeModal quotes.
	DetailChars = 200
	// Escape is the byte the Esc key sends. Esc was checked on live Claude Code dialogs that closed on the next read.
	Escape = "\x1b"
)

// A dialog's panel opens with a rule; the title is the first line under it. The exit confirmation draws it with U+2594, the
// tool permission prompt with U+2500.
var (
	ruleRE        = regexp.MustCompile(`^[\x{2594}\x{2500}]{8,}$`)
	optionRE      = regexp.MustCompile(`^(?:\x{276f}\s*)?\d+\.\s+\S`)
	OptionLabelRE = regexp.MustCompile(`^(?:\x{276f}\s*)?(\d+)\.\s+(\S.*)$`)
)

// Option is a numbered choice of a dialog.
type Option struct {
	Number int
	Label  string
}

// Dialog is a confirmation dialog read whole: its title and its numbered options.
type Dialog struct {
	Title   string
	Options []Option
}

func Oneline(s string) string { return oneline.Oneline(strings.TrimSpace(s)) }

func lastRule(lines []string) (int, bool) {
	for i := len(lines) - 1; i >= 0; i-- {
		if ruleRE.MatchString(lines[i]) {
			return i, true
		}
	}
	return 0, false
}

func nonEmpty(lines []string) []string {
	var out []string
	for _, ln := range lines {
		if ln != "" {
			out = append(out, ln)
		}
	}
	return out
}

// numbered is the options among body, or nil unless there are two or more numbered 1, 2, ... in order.
func numbered(body []string) []Option {
	var opts []Option
	for _, ln := range body {
		if m := OptionLabelRE.FindStringSubmatch(ln); m != nil {
			n, _ := strconv.Atoi(m[1])
			opts = append(opts, Option{n, strings.TrimSpace(m[2])})
		}
	}
	if len(opts) < 2 {
		return nil
	}
	for i, o := range opts {
		if o.Number != i+1 {
			return nil
		}
	}
	return opts
}

// footerRow is the index of the dialog's footer among the bottom rows, or -1.
func FooterRow(tail []string) int {
	for i := max(0, len(tail)-modalRows); i < len(tail); i++ {
		for _, m := range modalMarkers {
			if strings.Contains(tail[i], m) {
				return i
			}
		}
	}
	return -1
}

func cleaned(tail []string, n int) []string {
	out := make([]string, n)
	for i := 0; i < n; i++ {
		out[i] = Oneline(tail[i])
	}
	return out
}

// DescribeModal is the dialog above row footer in its own words: its title, then its numbered options. Where no rule marks where
// the dialog begins, the last three lines above the footer, verbatim, so a layout not seen still says something true.
func DescribeModal(tail []string, footer int) string {
	lines := cleaned(tail, footer)
	top, ok := lastRule(lines)
	if !ok {
		var shown []string
		for _, ln := range lines {
			if ln != "" {
				shown = append(shown, ln)
			}
		}
		if len(shown) > 3 {
			shown = shown[len(shown)-3:]
		}
		return Cut(strings.Join(shown, " / "), DetailChars)
	}
	body := nonEmpty(lines[top+1:])
	var opts []string
	for _, ln := range body {
		if optionRE.MatchString(ln) {
			opts = append(opts, strings.TrimSpace(strings.TrimPrefix(ln, "❯")))
		}
	}
	text := ""
	if len(body) > 0 {
		text = `"` + body[0] + `"`
	}
	if len(opts) > 0 {
		text += " - " + strings.Join(opts, " / ")
	}
	return Cut(text, DetailChars)
}

// cut is s cut to n characters.
func Cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// ParseDialog is the dialog above row footer as data, or nil when any part of it is not there to read: no rule opening the
// panel, no title, or fewer than two options numbered 1, 2, ... in order. What cannot be parsed is not guessed.
func ParseDialog(tail []string, footer int) *Dialog {
	lines := cleaned(tail, footer)
	top, ok := lastRule(lines)
	if !ok {
		return nil
	}
	body := nonEmpty(lines[top+1:])
	if len(body) == 0 || OptionLabelRE.MatchString(body[0]) {
		return nil
	}
	opts := numbered(body[1:])
	if opts == nil {
		return nil
	}
	return &Dialog{body[0], opts}
}

// usageLimitDialog is what Claude Code asks when a turn ends on the session limit. Named by the two options that make it this
// dialog, by their start only, since the second carries the reset time.
func usageLimitDialog(d *Dialog) bool {
	a, b := false, false
	for _, o := range d.Options {
		a = a || strings.HasPrefix(o.Label, "Stop and wait for limit to reset")
		b = b || strings.HasPrefix(o.Label, "Wait here, then continue automatically")
	}
	return a && b
}
