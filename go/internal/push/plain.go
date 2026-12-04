package push

import (
	"regexp"
	"strings"
)

var (
	marksBlock = regexp.MustCompile("[ \t]*```marks\\s*\\[(?s:.*?)\\]\\s*```")
	mdLink     = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	mdCode     = regexp.MustCompile("`([^`\n]+)`")
	mdLead     = regexp.MustCompile(`(?m)^[ \t]*(?:#{1,6}|>|[-*+]|\d+\.)[ \t]+`)
	// mdEmphasis is each emphasis mark around words, longest first; a lone mark (a ** b) stays.
	mdEmphasis = func() []*regexp.Regexp {
		var out []*regexp.Regexp
		for _, m := range []string{`\*\*`, `__`, `~~`, `\*`, `_`} {
			out = append(out, regexp.MustCompile(`(^|\W)`+m+`(\S|\S[^\n]*?\S)`+m+`(\W|$)`))
		}
		return out
	}()
)

// plainLine is Markdown as one line of plain words for a phone's notice, as the app's own plainLine: a marks block, link targets, code
// ticks, emphasis, heading, quote and list marks dropped.
func plainLine(text string) string {
	s := marksBlock.ReplaceAllString(text, "")
	s = mdLink.ReplaceAllString(s, "$1")
	s = mdCode.ReplaceAllString(s, "$1")
	for _, re := range mdEmphasis {
		s = re.ReplaceAllString(s, "$1$2$3")
	}
	s = mdLead.ReplaceAllString(s, "")
	return strings.Join(strings.Fields(s), " ")
}
