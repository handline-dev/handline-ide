// Package waitnote is what an agent stopped at a permission prompt leaves for the rest of the daemon: the path of its wait file and
// the one line that says what the tool was asked to do. The hook that sees the prompt writes it; the session code compares against it.
package waitnote

import (
	"path/filepath"
	"strings"
	"unicode"

	"github.com/handline/handline/go/kit/jsontext"
)

// ShownChars is how much of a tool's input a wait shows.
const ShownChars = 120

// spaced is v as the one fixed text a hash or comparison can rest on: keys sorted, non-ASCII escaped.
func spaced(v any) string {
	const sortKeys, ensureASCII = true, true
	return jsontext.Spaced(v, sortKeys, ensureASCII)
}

var inputFields = []string{"command", "file_path", "path", "pattern", "url", "query", "description"}

// File is the path of the agent's wait file under home.
func File(home, agent string) string { return filepath.Join(home, "waiting", agent+".json") }

// Printable is s with every character that is not printable turned into a space, cut to ShownChars.
func Printable(s string) string {
	r := []rune(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, s))
	if len(r) > ShownChars {
		r = r[:ShownChars]
	}
	return string(r)
}

// Summary is the one line that says what the tool was asked to do: the first of the usual fields that says something, else the
// input as spaced JSON.
func Summary(toolInput any) string {
	text := ""
	switch t := toolInput.(type) {
	case nil:
	case string:
		text = t
	case map[string]any:
		found := false
		for _, k := range inputFields {
			if v, ok := t[k].(string); ok && strings.TrimSpace(v) != "" {
				text, found = v, true
				break
			}
		}
		if !found {
			text = spaced(t)
		}
	default:
		text = spaced(t)
	}
	return Printable(text)
}
