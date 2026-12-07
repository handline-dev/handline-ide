package reads

import "testing"

func TestPlainLineDropsMarkdownAndTheMarksBlock(t *testing.T) {
	for in, want := range map[string]string{
		"**Ship** it":                        "Ship it",
		"*urgent* and _soon_":                "urgent and soon",
		"a ** b":                             "a ** b",
		"snake_case_name":                    "snake_case_name",
		"~~old~~ new":                        "old new",
		"## Title\n> quote\n- item\n2. next": "Title quote item next",
		"see [PR](http://x) and `ls -l`":     "see PR and ls -l",
		"look\n```marks\n[{\"n\":1}]\n```":   "look",
	} {
		if got := plainLine(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
