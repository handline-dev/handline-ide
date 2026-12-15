package handoff

import (
	"strconv"
	"strings"
	"testing"
)

func TestTheBuiltInAskListsEveryNoteItemInOrder(t *testing.T) {
	text := AskText("/n/a.md")
	at := 0
	for i, item := range NoteItems {
		n := strings.Index(text[at:], "("+strconv.Itoa(i+1)+") "+item)
		if n < 0 {
			t.Fatalf("item %d missing or out of order: %q\n%s", i+1, item, text)
		}
		at += n
	}
	for _, want := range []string{"/n/a.md", strconv.Itoa(NoteMax) + " characters", "verbatim, each with its time", "not committed",
		"'next: none'", "Do not invent work", "T<n>/#<n>", "'Slowed:'", "'Slowed: none'", "cite its T or # number", "`hl lesson add`",
		"the single word: nothing"} {
		if !strings.Contains(text, want) {
			t.Fatalf("ask lacks %q:\n%s", want, text)
		}
	}
	for _, gone := range []string{"preferences and the pitfalls", "memory first", "{max}", "{path}"} {
		if strings.Contains(text, gone) {
			t.Fatalf("ask still has %q:\n%s", gone, text)
		}
	}
}
