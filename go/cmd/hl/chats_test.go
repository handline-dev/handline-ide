package main

import (
	"strings"
	"testing"
)

func TestChatsReadTextNamesThePageAndTheNext(t *testing.T) {
	got := chatsReadText(obj{"id": "abc12345", "tool": "claude", "folder": "/repo", "page": 1.0, "pages": 3.0, "text": "you: hi\n"})
	for _, want := range []string{"page 1 of 3", "you: hi", "next: hl chats read abc12345 --page 2"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is missing from %q", want, got)
		}
	}
	if last := chatsReadText(obj{"id": "abc12345", "page": 3.0, "pages": 3.0}); strings.Contains(last, "next:") {
		t.Errorf("the last page points on: %q", last)
	}
}

func TestChatsSearchTextAndEmpty(t *testing.T) {
	got := chatsSearchText(obj{"hits": []any{obj{"id": "abc12345", "page": 2.0, "line": "you: login"}}})
	if got != "abc12345 page 2: you: login\n" {
		t.Errorf("search = %q", got)
	}
	if chatsSearchText(obj{}) != "no chat says that\n" {
		t.Error("an empty search says nothing found")
	}
}

func TestChatsRefusesFormsItDoesNotTake(t *testing.T) {
	for _, args := range [][]string{nil, {"read"}, {"list", "x"}, {"search"}, {"list", "--since", "soon"}, {"read", "abc12345", "--page", "x"}, {"watch"}} {
		if _, ok := chatsCmd(nil, args); ok {
			t.Errorf("%v is taken", args)
		}
	}
}
